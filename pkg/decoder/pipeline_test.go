package decoder_test

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestPipelineDecode(t *testing.T) {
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

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	results, err := pipeline.Decode(buf, []decoder.DecodeRequest{
		{
			DecoderID: "uart",
			Channels:  map[string]int{"rx": 0},
			Options:   map[string]any{"baud_rate": 115200},
		},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results: got %d, want 1", len(results))
	}
	if results[0].Decoder != "uart" {
		t.Errorf("decoder: got %q, want uart", results[0].Decoder)
	}
	if len(results[0].Frames) < 1 {
		t.Error("expected at least 1 frame")
	}
}

func TestPipelineAutoDetect(t *testing.T) {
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

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	suggestions := pipeline.AutoDetect(buf)
	if len(suggestions) == 0 {
		t.Fatal("no auto-detect suggestions")
	}
	found := false
	for _, s := range suggestions {
		if s.DecoderID == "uart" {
			found = true
			if s.Confidence < 0.2 {
				t.Errorf("UART confidence too low: %f", s.Confidence)
			}
			break
		}
	}
	if !found {
		t.Error("UART not in auto-detect suggestions")
	}
}
