package mock

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

func TestClockSignal(t *testing.T) {
	gen := ClockSignal(1_000_000)
	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  20,
		SampleRate:  10_000_000,
		Data:        make([]byte, 20),
	}
	gen.Fill(buf, 0)

	for i := uint64(0); i < 5; i++ {
		if buf.Sample(0, i) != 1 {
			t.Errorf("sample %d: got %d, want 1 (high)", i, buf.Sample(0, i))
		}
	}
	for i := uint64(5); i < 10; i++ {
		if buf.Sample(0, i) != 0 {
			t.Errorf("sample %d: got %d, want 0 (low)", i, buf.Sample(0, i))
		}
	}
	if buf.Sample(0, 10) != 1 {
		t.Errorf("sample 10: got %d, want 1 (repeat)", buf.Sample(0, 10))
	}
}

func TestUARTSignal(t *testing.T) {
	gen := UARTSignal(115200, []byte{0x55})
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200

	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  samplesPerBit * 12,
		SampleRate:  sampleRate,
		Data:        make([]byte, samplesPerBit*12),
	}
	gen.Fill(buf, 0)

	if buf.Sample(0, 0) != 1 {
		t.Errorf("idle: got %d, want 1", buf.Sample(0, 0))
	}
}

func TestSPISignal(t *testing.T) {
	gen := SPISignal(1_000_000, []byte{0x9F}, 0, 0)
	sampleRate := uint64(10_000_000)
	numSamples := uint64(200)

	buf := &hal.SampleBuffer{
		NumChannels: 3,
		NumSamples:  numSamples,
		SampleRate:  sampleRate,
		Data:        make([]byte, numSamples),
	}
	gen.Fill(buf, 0)

	csWentLow := false
	for i := uint64(0); i < numSamples; i++ {
		if buf.Sample(2, i) == 0 {
			csWentLow = true
			break
		}
	}
	if !csWentLow {
		t.Error("CS never went low")
	}
}
