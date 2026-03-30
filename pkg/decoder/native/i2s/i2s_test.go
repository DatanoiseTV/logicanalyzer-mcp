package i2s

import (
	"fmt"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

// TestI2SDecoderInterface is a compile-time check that *Decoder satisfies the
// decoder.Decoder interface.
func TestI2SDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

// setBit sets channel ch at sample index idx to value (0 or 1) in buf.
func setBit(buf *hal.SampleBuffer, ch int, idx uint64, value byte) {
	if ch >= buf.NumChannels || idx >= buf.NumSamples {
		return
	}
	bytesPerSample := (buf.NumChannels + 7) / 8
	byteOffset := uint64(bytesPerSample)*idx + uint64(ch/8)
	bitOffset := uint(ch % 8)
	if byteOffset >= uint64(len(buf.Data)) {
		return
	}
	if value == 1 {
		buf.Data[byteOffset] |= 1 << bitOffset
	} else {
		buf.Data[byteOffset] &^= 1 << bitOffset
	}
}

// buildI2SBuffer creates a SampleBuffer containing a synthetic I2S waveform
// using left-justified framing.
//
// Layout:
//   - channel 0: SCK (bit clock)
//   - channel 1: WS  (word select; 0=left, 1=right)
//   - channel 2: SD  (serial data)
//
// Left-justified I2S: WS transitions simultaneously with the MSB (on the
// falling SCK edge that precedes the first rising edge of the new channel).
// At the rising SCK edge where WS is first seen to have changed, SD already
// carries the MSB, so the decoder collects it immediately.
//
// Signal structure:
//   - Idle: SCK=0, WS=1 (right), SD=0  (2 cycles)
//   - Left word (WS=0): wordSize SCK cycles, MSB first
//   - Right word (WS=1): wordSize SCK cycles, MSB first
//   - Idle tail
func buildI2SBuffer(t *testing.T, wordSize int, leftWord, rightWord uint32) *hal.SampleBuffer {
	t.Helper()

	const sampleRate = uint64(10_000_000) // 10 MHz
	const sckHz = uint64(500_000)         // 500 kHz SCK → 20 samples/period

	samplesPerHalf := sampleRate / (sckHz * 2) // 10 samples per SCK half
	// Total: 2 idle + wordSize left + wordSize right + 2 idle tail.
	totalCycles := uint64(2 + wordSize*2 + 2)
	numSamples := totalCycles * samplesPerHalf * 2

	numChannels := 3
	bytesPerSample := (numChannels + 7) / 8
	buf := &hal.SampleBuffer{
		NumChannels: numChannels,
		NumSamples:  numSamples,
		SampleRate:  sampleRate,
		Data:        make([]byte, uint64(bytesPerSample)*numSamples),
	}

	// Helper: set a range of samples for one channel.
	setRange := func(ch int, from, to uint64, val byte) {
		for i := from; i < to && i < numSamples; i++ {
			setBit(buf, ch, i, val)
		}
	}

	cursor := uint64(0)

	// 2 idle cycles: SCK=0/1 alternating, WS=1 (right), SD=0.
	for i := 0; i < 2; i++ {
		setRange(0, cursor, cursor+samplesPerHalf, 0) // SCK=0
		setRange(1, cursor, cursor+samplesPerHalf, 1) // WS=1
		cursor += samplesPerHalf
		setRange(0, cursor, cursor+samplesPerHalf, 1) // SCK=1
		setRange(1, cursor, cursor+samplesPerHalf, 1) // WS=1
		cursor += samplesPerHalf
	}
	// After the idle cycles, cursor is at the start of the falling edge that
	// will change WS to 0 (left). In left-justified framing the WS change and
	// the MSB appear on the same falling edge, and the decoder reads them on
	// the following rising edge.

	// Left word (WS=0), wordSize SCK cycles.
	for bit := wordSize - 1; bit >= 0; bit-- {
		sdVal := byte((leftWord >> uint(bit)) & 1)
		// SCK low half: WS=0, SD=sdVal (data and WS are set on the falling edge).
		setRange(0, cursor, cursor+samplesPerHalf, 0) // SCK=0
		setRange(1, cursor, cursor+samplesPerHalf, 0) // WS=0 (left)
		setRange(2, cursor, cursor+samplesPerHalf, sdVal)
		cursor += samplesPerHalf
		// SCK high half: WS=0, SD=sdVal (stable on rising edge — sampling point).
		setRange(0, cursor, cursor+samplesPerHalf, 1) // SCK=1
		setRange(1, cursor, cursor+samplesPerHalf, 0) // WS=0
		setRange(2, cursor, cursor+samplesPerHalf, sdVal)
		cursor += samplesPerHalf
	}

	// Right word (WS=1), wordSize SCK cycles.
	for bit := wordSize - 1; bit >= 0; bit-- {
		sdVal := byte((rightWord >> uint(bit)) & 1)
		// SCK low half: WS=1, SD=sdVal.
		setRange(0, cursor, cursor+samplesPerHalf, 0) // SCK=0
		setRange(1, cursor, cursor+samplesPerHalf, 1) // WS=1 (right)
		setRange(2, cursor, cursor+samplesPerHalf, sdVal)
		cursor += samplesPerHalf
		// SCK high half: WS=1, SD=sdVal.
		setRange(0, cursor, cursor+samplesPerHalf, 1) // SCK=1
		setRange(1, cursor, cursor+samplesPerHalf, 1) // WS=1
		setRange(2, cursor, cursor+samplesPerHalf, sdVal)
		cursor += samplesPerHalf
	}

	// Idle tail: SCK=0, WS=1, SD=0.
	setRange(1, cursor, numSamples, 1)

	return buf
}

// TestDecodeI2S verifies that the I2S decoder correctly decodes left and right
// channel audio samples from a manually constructed waveform.
func TestDecodeI2S(t *testing.T) {
	const wordSize = 16

	// Use known values: left = 0x1234 (positive), right = 0xF000 (negative when sign-extended).
	const leftVal = uint32(0x1234)
	const rightVal = uint32(0xF000) // sign bit set → negative for 16-bit

	buf := buildI2SBuffer(t, wordSize, leftVal, rightVal)

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"sck": 0, "ws": 1, "sd": 2},
		Options: map[string]any{
			"word_size": wordSize,
			"format":    "left-justified",
		},
	})
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}

	if len(result.Frames) < 2 {
		t.Fatalf("expected at least 2 frames, got %d", len(result.Frames))
	}

	// Find left and right frames.
	leftFound := false
	rightFound := false

	for i, f := range result.Frames {
		ch, ok := f.Data["channel"].(string)
		if !ok {
			t.Errorf("frame %d: missing or invalid 'channel' field", i)
			continue
		}
		val, ok := f.Data["value"].(int64)
		if !ok {
			t.Errorf("frame %d: missing or invalid 'value' field (got %T)", i, f.Data["value"])
			continue
		}
		hexStr, ok := f.Data["hex"].(string)
		if !ok {
			t.Errorf("frame %d: missing or invalid 'hex' field", i)
			continue
		}
		_ = hexStr

		switch ch {
		case "left":
			if !leftFound {
				leftFound = true
				wantSigned := signExtend(uint64(leftVal), wordSize)
				if val != wantSigned {
					t.Errorf("left channel value: got %d, want %d", val, wantSigned)
				}
				wantHex := fmt.Sprintf("0x%04X", leftVal)
				if hexStr != wantHex {
					t.Errorf("left channel hex: got %s, want %s", hexStr, wantHex)
				}
				if f.Annotation != fmt.Sprintf("L: %d", wantSigned) {
					t.Errorf("left annotation: got %q, want %q", f.Annotation, fmt.Sprintf("L: %d", wantSigned))
				}
			}
		case "right":
			if !rightFound {
				rightFound = true
				wantSigned := signExtend(uint64(rightVal), wordSize)
				if val != wantSigned {
					t.Errorf("right channel value: got %d, want %d", val, wantSigned)
				}
				wantHex := fmt.Sprintf("0x%04X", rightVal)
				if hexStr != wantHex {
					t.Errorf("right channel hex: got %s, want %s", hexStr, wantHex)
				}
				if f.Annotation != fmt.Sprintf("R: %d", wantSigned) {
					t.Errorf("right annotation: got %q, want %q", f.Annotation, fmt.Sprintf("R: %d", wantSigned))
				}
			}
		}
	}

	if !leftFound {
		t.Error("no left channel frame found")
	}
	if !rightFound {
		t.Error("no right channel frame found")
	}
}

// TestDetectApplicabilityI2S verifies that DetectApplicability returns a
// non-zero confidence for an I2S-like signal (regular SCK, slower WS).
func TestDetectApplicabilityI2S(t *testing.T) {
	// Build a recognizable I2S signal (2 complete stereo frames).
	buf := buildI2SBuffer(t, 16, 0x1234, 0x5678)

	dec := New()
	confidence := dec.DetectApplicability(buf)
	if confidence <= 0 {
		t.Errorf("expected positive confidence for I2S-like signal, got %f", confidence)
	}
}

// TestDetectApplicabilityNilBuf verifies that DetectApplicability handles nil
// buffers gracefully.
func TestDetectApplicabilityNilBuf(t *testing.T) {
	dec := New()
	if c := dec.DetectApplicability(nil); c != 0 {
		t.Errorf("expected 0 for nil buf, got %f", c)
	}
}

// TestDecodeNilBuffer verifies that Decode returns an error for a nil buffer.
func TestDecodeNilBuffer(t *testing.T) {
	dec := New()
	_, err := dec.Decode(nil, decoder.DecoderOptions{
		Channels: map[string]int{"sck": 0, "ws": 1, "sd": 2},
	})
	if err == nil {
		t.Error("expected error for nil buffer, got nil")
	}
}

// TestDecodeI2SMissingChannel verifies that Decode returns an error when a
// required channel is not specified.
func TestDecodeI2SMissingChannel(t *testing.T) {
	buf := buildI2SBuffer(t, 16, 0, 0)
	dec := New()

	_, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"sck": 0, "ws": 1},
		// "sd" is missing
	})
	if err == nil {
		t.Error("expected error for missing 'sd' channel, got nil")
	}
}

// TestDecodeI2SWithMockDevice verifies the decoder using the mock device
// infrastructure (DetectApplicability confidence check on a clock + WS signal).
func TestDecodeI2SWithMockDevice(t *testing.T) {
	const sampleRate = uint64(10_000_000)
	const numSamples = uint64(2000)

	// Use ClockSignal for SCK and a slower clock for WS.
	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(500_000)}, // SCK at 500 kHz
			{Channel: 1, Generator: mock.ClockSignal(15_625)},  // WS at ~SCK/32 (16-bit stereo)
			// SD channel left as zero (silence)
		},
	})
	dev.Start()
	buf, err := dev.Read()
	dev.Stop()
	if err != nil {
		t.Fatalf("mock read: %v", err)
	}

	dec := New()
	confidence := dec.DetectApplicability(buf)
	if confidence <= 0 {
		t.Errorf("expected positive confidence for I2S-like mock signal, got %f", confidence)
	}
}
