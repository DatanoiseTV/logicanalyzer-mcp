package i2c

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

func TestI2CDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

func TestDecodeWrite(t *testing.T) {
	// Build I2C write: START, Address 0x50+W, ACK, Data 0xAB, ACK, STOP
	// I2C: SDA changes when SCL low, sampled when SCL high
	// START: SDA falls while SCL high
	// STOP: SDA rises while SCL high
	sampleRate := uint64(1_000_000)
	clockHz := uint64(100_000)
	samplesPerHalfClock := sampleRate / (clockHz * 2) // = 5

	numSamples := samplesPerHalfClock * 2 * 50
	buf := &hal.SampleBuffer{
		NumChannels: 2,
		NumSamples:  numSamples,
		SampleRate:  sampleRate,
		Data:        make([]byte, numSamples),
	}

	idx := uint64(0)
	set := func(scl, sda byte, count uint64) {
		for i := uint64(0); i < count && idx < numSamples; i++ {
			val := scl | (sda << 1)
			buf.Data[idx] = val
			idx++
		}
	}

	// Idle: SCL=1, SDA=1
	set(1, 1, samplesPerHalfClock*4)
	// START: SDA falls while SCL high
	set(1, 0, samplesPerHalfClock)
	// Address 0x50 = 1010000 + W(0) = 10100000, then ACK(0)
	bits := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, bit := range bits {
		set(0, bit, samplesPerHalfClock)
		set(1, bit, samplesPerHalfClock)
	}
	// Data 0xAB = 10101011, then ACK(0)
	dataBits := []byte{1, 0, 1, 0, 1, 0, 1, 1, 0}
	for _, bit := range dataBits {
		set(0, bit, samplesPerHalfClock)
		set(1, bit, samplesPerHalfClock)
	}
	// STOP: SCL high, then SDA rises
	set(0, 0, samplesPerHalfClock)
	set(1, 0, samplesPerHalfClock)
	set(1, 1, samplesPerHalfClock*4)
	// Fill rest idle
	for idx < numSamples {
		buf.Data[idx] = 0x03
		idx++
	}

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"scl": 0, "sda": 1},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatalf("frames: got %d, want >= 1", len(result.Frames))
	}
	frame := result.Frames[0]
	if frame.Data["type"] != "write" {
		t.Errorf("type: got %v, want write", frame.Data["type"])
	}
	if frame.Data["address"] != "0x50" {
		t.Errorf("address: got %v, want 0x50", frame.Data["address"])
	}
}
