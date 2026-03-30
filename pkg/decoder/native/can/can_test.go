package can

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

// TestCANDecoderInterface verifies the decoder satisfies the interface at compile time.
func TestCANDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

// canFrameSignal is a test-local signal generator that emits a single CAN 2.0A
// data frame onto the buffer. The signal idles recessive (1) and encodes
// dominant as 0. Bit stuffing is applied to the SOF..CRC region.
type canFrameSignal struct {
	bitrate uint64
	canID   uint32 // 11-bit
	data    []byte
}

func (c *canFrameSignal) Fill(buf *hal.SampleBuffer, ch int) {
	samplesPerBit := buf.SampleRate / c.bitrate
	if samplesPerBit == 0 {
		samplesPerBit = 1
	}

	// Idle high everywhere first.
	for i := uint64(0); i < buf.NumSamples; i++ {
		setBit(buf, ch, i, 1)
	}

	// Build raw bit stream (before stuffing).
	var bits []byte

	addBit := func(b byte) { bits = append(bits, b&1) }

	dlc := byte(len(c.data))
	if dlc > 8 {
		dlc = 8
	}

	// SOF
	addBit(0)
	// ID (11 bits, MSB first)
	for i := 10; i >= 0; i-- {
		addBit(byte((c.canID >> uint(i)) & 1))
	}
	// RTR (0 = data frame)
	addBit(0)
	// IDE (0 = standard)
	addBit(0)
	// r0
	addBit(0)
	// DLC (4 bits)
	for i := 3; i >= 0; i-- {
		addBit(byte((dlc >> uint(i)) & 1))
	}
	// Data
	for _, b := range c.data[:dlc] {
		for i := 7; i >= 0; i-- {
			addBit(byte((b >> uint(i)) & 1))
		}
	}
	// CRC
	crc := computeCANCRC(c.canID, 0, dlc, c.data[:dlc])
	for i := 14; i >= 0; i-- {
		addBit(byte((crc >> uint(i)) & 1))
	}

	// Apply bit stuffing to bits[0..len(bits)-1].
	stuffed := make([]byte, 0, len(bits)*2)
	consecutive := 0
	lastBit := byte(0xFF)
	for _, b := range bits {
		if b == lastBit {
			consecutive++
		} else {
			consecutive = 1
		}
		stuffed = append(stuffed, b)
		lastBit = b
		if consecutive == 5 {
			// Insert stuff bit.
			stuffBit := 1 - b
			stuffed = append(stuffed, stuffBit)
			lastBit = stuffBit
			consecutive = 1
		}
	}

	// Append fixed fields (no stuffing): CRC_DEL(1) ACK_SLOT(1) ACK_DEL(1) EOF(7×1) IFS(3×1)
	fixed := []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	stuffed = append(stuffed, fixed...)

	// Write bits into buffer starting at sample 10 (small idle preamble).
	cursor := uint64(10)
	for _, b := range stuffed {
		for s := uint64(0); s < samplesPerBit; s++ {
			setBit(buf, ch, cursor+s, b)
		}
		cursor += samplesPerBit
		if cursor >= buf.NumSamples {
			break
		}
	}
}

// setBit is a local copy of the mock helper for use in the test signal generator.
func setBit(buf *hal.SampleBuffer, channel int, sampleIdx uint64, value byte) {
	if channel >= buf.NumChannels || sampleIdx >= buf.NumSamples {
		return
	}
	bytesPerSample := (buf.NumChannels + 7) / 8
	byteOffset := uint64(bytesPerSample)*sampleIdx + uint64(channel/8)
	bitOffset := uint(channel % 8)
	if byteOffset >= uint64(len(buf.Data)) {
		return
	}
	if value == 1 {
		buf.Data[byteOffset] |= 1 << bitOffset
	} else {
		buf.Data[byteOffset] &^= 1 << bitOffset
	}
}

func TestDecodeBasicCANFrame(t *testing.T) {
	const bitrate = uint64(500_000)
	const sampleRate = uint64(10_000_000) // 10 MHz — 20 samples/bit
	samplesPerBit := sampleRate / bitrate
	// Allocate enough samples for a worst-case CAN frame (stuffing, ~130 bits) + slack.
	numSamples := samplesPerBit * 200

	canID := uint32(0x123)
	data := []byte{0x01, 0x02, 0x03}

	sig := &canFrameSignal{bitrate: bitrate, canID: canID, data: data}

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: sig},
		},
	})
	dev.Start()
	buf, err := dev.Read()
	dev.Stop()
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"rx": 0},
		Options: map[string]any{
			"bitrate":      int(bitrate),
			"sample_point": 0.75,
		},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatalf("expected at least 1 frame, got %d", len(result.Frames))
	}

	frame := result.Frames[0]
	if frame.Data["id"] != "0x123" {
		t.Errorf("id: got %v, want 0x123", frame.Data["id"])
	}
	if frame.Data["dlc"] != 3 {
		t.Errorf("dlc: got %v, want 3", frame.Data["dlc"])
	}
	if frame.Data["type"] != "data" {
		t.Errorf("type: got %v, want data", frame.Data["type"])
	}

	// Check for CRC errors (there should be none).
	for _, a := range result.Anomalies {
		if a.Type == "crc_error" {
			t.Errorf("unexpected CRC error: %s", a.Message)
		}
	}
}

func TestCANDetectApplicability(t *testing.T) {
	const bitrate = uint64(500_000)
	const sampleRate = uint64(10_000_000)
	samplesPerBit := sampleRate / bitrate
	numSamples := samplesPerBit * 200

	sig := &canFrameSignal{bitrate: bitrate, canID: 0x456, data: []byte{0xAB, 0xCD}}

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: sig},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	confidence := dec.DetectApplicability(buf)
	if confidence <= 0 {
		t.Errorf("expected confidence > 0 for CAN signal, got %f", confidence)
	}
}
