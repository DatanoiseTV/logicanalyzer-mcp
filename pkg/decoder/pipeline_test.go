package decoder_test

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native/spiflash"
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

func TestPipelineStackedDecoder(t *testing.T) {
	// We need a real SampleBuffer — use mock device with 1 channel, trivial data.
	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  1000,
		NumSamples:  100,
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	// Build a pipeline with the spi decoder (which will return some frames from the
	// mock buffer) but for the stacked test we inject pre-canned SPI frames via a
	// custom pipeline setup.
	//
	// Strategy: use the native SPI decoder on the buffer (it may return 0 frames,
	// that is fine) and separately test stacked decoding by building an isolated
	// pipeline with a FrameDecoder only.

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	// Register the spiflash frame decoder.
	pipeline.AddFrameDecoder(spiflash.New())

	// Run SPI decode (even with 0 frames is OK for stacking).
	results, err := pipeline.Decode(buf, []decoder.DecodeRequest{
		{
			DecoderID: "spi",
			Channels:  map[string]int{"clk": 0, "mosi": 0, "cs": 0},
			Options:   map[string]any{},
			Stack: []decoder.StackConfig{
				{
					DecoderID:     "spi_flash",
					SourceDecoder: "spi",
					Options:       map[string]any{},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("stacked decode: %v", err)
	}
	// We expect at least 2 results: the base "spi" and the stacked "spi_flash".
	if len(results) < 2 {
		t.Fatalf("expected >= 2 results, got %d", len(results))
	}
	foundFlash := false
	for _, r := range results {
		if r.Decoder == "spi_flash" {
			foundFlash = true
		}
	}
	if !foundFlash {
		t.Error("spi_flash result not found in stacked decode output")
	}
}

func TestPipelineStackedDecoderMissingSource(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  1000,
		NumSamples:  100,
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())
	pipeline.AddFrameDecoder(spiflash.New())

	// Reference a non-existent source decoder.
	_, err := pipeline.Decode(buf, []decoder.DecodeRequest{
		{
			DecoderID: "spi",
			Channels:  map[string]int{"clk": 0, "mosi": 0, "cs": 0},
			Stack: []decoder.StackConfig{
				{
					DecoderID:     "spi_flash",
					SourceDecoder: "nonexistent",
				},
			},
		},
	})
	if err == nil {
		t.Fatal("expected error for missing source decoder, got nil")
	}
}

func TestPipelineStackedDecoderMissingFrameDecoder(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  1000,
		NumSamples:  100,
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())
	// Do NOT add spiflash frame decoder.

	_, err := pipeline.Decode(buf, []decoder.DecodeRequest{
		{
			DecoderID: "spi",
			Channels:  map[string]int{"clk": 0, "mosi": 0, "cs": 0},
			Stack: []decoder.StackConfig{
				{
					DecoderID:     "spi_flash",
					SourceDecoder: "spi",
				},
			},
		},
	})
	if err == nil {
		t.Fatal("expected error for missing frame decoder, got nil")
	}
}
