package uart

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestUARTDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

func TestDecodeSimpleByte(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	numSamples := samplesPerBit * 20

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) != 1 {
		t.Fatalf("frames: got %d, want 1", len(result.Frames))
	}
	if result.Frames[0].Data["value"] != "0x55" {
		t.Errorf("value: got %v, want 0x55", result.Frames[0].Data["value"])
	}
}

func TestDecodeMultipleBytes(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	data := []byte{0x48, 0x65, 0x6C}
	numSamples := samplesPerBit * uint64(20+len(data)*12)

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, data)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) != 3 {
		t.Fatalf("frames: got %d, want 3", len(result.Frames))
	}
	expected := []string{"0x48", "0x65", "0x6C"}
	for i, exp := range expected {
		if result.Frames[i].Data["value"] != exp {
			t.Errorf("frame %d: got %v, want %s", i, result.Frames[i].Data["value"], exp)
		}
	}
}

func TestDetectApplicability(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	numSamples := samplesPerBit * 30

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	confidence := dec.DetectApplicability(buf)
	if confidence < 0.3 {
		t.Errorf("confidence too low for UART signal: %f", confidence)
	}
}
