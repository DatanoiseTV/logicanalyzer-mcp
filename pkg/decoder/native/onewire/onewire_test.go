package onewire

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

// TestOneWireDecoderInterface verifies the decoder satisfies the interface at compile time.
func TestOneWireDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

// oneWireSignal is a test-local signal generator that emits a 1-Wire reset
// pulse, presence pulse, and then a sequence of bytes.
type oneWireSignal struct {
	sampleRate uint64
	bytes      []byte
}

// setBit sets the value of a channel at a given sample in buf.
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

// setRange sets channel value from startIdx (inclusive) to endIdx (exclusive).
func setRange(buf *hal.SampleBuffer, ch int, startIdx, endIdx uint64, value byte) {
	for i := startIdx; i < endIdx && i < buf.NumSamples; i++ {
		setBit(buf, ch, i, value)
	}
}

func (w *oneWireSignal) Fill(buf *hal.SampleBuffer, ch int) {
	if buf.SampleRate == 0 {
		return
	}

	usToSamples := func(us int) uint64 {
		return uint64(float64(us) * float64(buf.SampleRate) / 1e6)
	}

	// Idle high everywhere.
	for i := uint64(0); i < buf.NumSamples; i++ {
		setBit(buf, ch, i, 1)
	}

	cursor := usToSamples(10) // small idle preamble

	// --- Reset pulse: master pulls low for 480 µs ---
	resetLow := usToSamples(500) // 500 µs > 480 µs minimum
	setRange(buf, ch, cursor, cursor+resetLow, 0)
	cursor += resetLow

	// Master releases; line goes high briefly (recovery ~15 µs).
	recovery := usToSamples(15)
	setRange(buf, ch, cursor, cursor+recovery, 1)
	cursor += recovery

	// --- Presence pulse: slave pulls low for 120 µs ---
	presenceLow := usToSamples(120)
	setRange(buf, ch, cursor, cursor+presenceLow, 0)
	cursor += presenceLow

	// Line returns high (slave releases).
	interFrameGap := usToSamples(300) // gap before first byte
	setRange(buf, ch, cursor, cursor+interFrameGap, 1)
	cursor += interFrameGap

	// --- Encode bytes, LSB first ---
	// Each bit slot: master pulls low for 1 µs (write-1) or 60 µs (write-0).
	// For simplicity we use 5 µs for write-1 and 60 µs for write-0.
	// The receiver samples at ~15 µs; we make sure write-1 goes high before 15 µs.
	writeOneLow := usToSamples(5)   // short low → bit = 1
	writeZeroLow := usToSamples(60) // long low → bit = 0
	slotTotal := usToSamples(70)    // total slot duration

	for _, b := range w.bytes {
		for bit := 0; bit < 8; bit++ {
			bitVal := (b >> uint(bit)) & 1
			slotStart := cursor

			if bitVal == 1 {
				// Write 1: short low then high.
				setRange(buf, ch, slotStart, slotStart+writeOneLow, 0)
				setRange(buf, ch, slotStart+writeOneLow, slotStart+slotTotal, 1)
			} else {
				// Write 0: long low then high.
				setRange(buf, ch, slotStart, slotStart+writeZeroLow, 0)
				setRange(buf, ch, slotStart+writeZeroLow, slotStart+slotTotal, 1)
			}
			cursor += slotTotal
		}
		// Inter-byte gap (line stays high).
		cursor += usToSamples(5)
	}
}

func TestDecodeBasicOneWireFrame(t *testing.T) {
	const sampleRate = uint64(2_000_000) // 2 MHz → 2 samples/µs
	// Enough samples for: 10µs idle + 500µs reset + 15µs recovery + 120µs presence
	// + 300µs gap + 2 bytes × 8 bits × 70µs/bit = ~1835 µs total
	// → ~3670 samples; allocate 10000 for safety.
	numSamples := uint64(10_000)

	testBytes := []byte{0xCC} // Skip ROM

	sig := &oneWireSignal{
		sampleRate: sampleRate,
		bytes:      testBytes,
	}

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
		Channels: map[string]int{"dq": 0},
		Options:  map[string]any{"overdrive": false},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Expect: reset frame, presence frame, and byte frame(s).
	if len(result.Frames) < 2 {
		t.Fatalf("expected at least 2 frames (reset + presence), got %d", len(result.Frames))
	}

	// First frame should be reset.
	if result.Frames[0].Data["type"] != "reset" {
		t.Errorf("frame 0 type: got %v, want reset", result.Frames[0].Data["type"])
	}

	// Second frame should be presence.
	if result.Frames[1].Data["type"] != "presence" {
		t.Errorf("frame 1 type: got %v, want presence", result.Frames[1].Data["type"])
	}

	// Should have no "no_presence_pulse" anomaly.
	for _, a := range result.Anomalies {
		if a.Type == "no_presence_pulse" {
			t.Errorf("unexpected no_presence_pulse anomaly: %s", a.Message)
		}
	}

	// Should have a byte frame for 0xCC.
	found := false
	for _, f := range result.Frames {
		if f.Data["type"] == "byte" && f.Data["value"] == "0xCC" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected byte frame 0xCC (Skip ROM), frames: %+v", result.Frames)
	}
}

func TestOneWireDetectApplicability(t *testing.T) {
	const sampleRate = uint64(2_000_000)
	numSamples := uint64(10_000)

	sig := &oneWireSignal{
		sampleRate: sampleRate,
		bytes:      []byte{0x44},
	}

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
		t.Errorf("expected confidence > 0 for 1-Wire signal, got %f", confidence)
	}
}
