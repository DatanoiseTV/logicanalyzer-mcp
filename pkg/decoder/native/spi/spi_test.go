package spi

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestSPIDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

func TestDecodeSingleByte(t *testing.T) {
	sampleRate := uint64(10_000_000)
	numSamples := uint64(500)

	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F}, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
		Options:  map[string]any{"cpol": 0, "cpha": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) < 1 {
		t.Fatalf("frames: got %d, want >= 1", len(result.Frames))
	}
	mosi, ok := result.Frames[0].Data["mosi"]
	if !ok {
		t.Fatal("frame missing 'mosi' field")
	}
	if mosi != "0x9F" {
		t.Errorf("mosi: got %v, want 0x9F", mosi)
	}
}

func TestDecodeMultipleBytes(t *testing.T) {
	sampleRate := uint64(10_000_000)
	numSamples := uint64(1000)
	data := []byte{0x9F, 0x00, 0x00}

	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, data, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
		Options:  map[string]any{"cpol": 0, "cpha": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Frames) != 3 {
		t.Fatalf("frames: got %d, want 3", len(result.Frames))
	}
	expected := []string{"0x9F", "0x00", "0x00"}
	for i, exp := range expected {
		if result.Frames[i].Data["mosi"] != exp {
			t.Errorf("frame %d mosi: got %v, want %s", i, result.Frames[i].Data["mosi"], exp)
		}
	}
}

func TestDetectApplicability(t *testing.T) {
	sampleRate := uint64(10_000_000)
	numSamples := uint64(500)

	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F}, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	confidence := dec.DetectApplicability(buf)
	if confidence < 0.3 {
		t.Errorf("confidence too low for SPI signal: %f", confidence)
	}
}
