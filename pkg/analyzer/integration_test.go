package analyzer

import (
	"testing"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestEndToEndSPICaptureDecode(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 3,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F, 0x00, 0x00}, 0, 0)},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(CaptureConfig{
		Channels:   []ChannelConfig{{Index: 0, Label: "CLK"}, {Index: 1, Label: "MOSI"}, {Index: 2, Label: "CS"}},
		SampleRate: 10_000_000,
		Duration:   100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	decoded, err := result.Decode("spi", DecodeOpts{
		Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
		Options:  map[string]any{"cpol": 0, "cpha": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(decoded.Frames) < 3 {
		t.Fatalf("expected >= 3 frames, got %d", len(decoded.Frames))
	}
	if decoded.Frames[0].Data["mosi"] != "0x9F" {
		t.Errorf("first byte: %v", decoded.Frames[0].Data["mosi"])
	}
}

func TestEndToEndUARTCaptureDecode(t *testing.T) {
	message := []byte("Hello")
	a, err := OpenMock(MockConfig{
		NumChannels: 1,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, message)},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(CaptureConfig{
		Channels:   []ChannelConfig{{Index: 0, Label: "TX"}},
		SampleRate: 1_152_000,
		Duration:   10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	decoded, err := result.Decode("uart", DecodeOpts{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(decoded.Frames) != 5 {
		t.Fatalf("expected 5 frames, got %d", len(decoded.Frames))
	}
	expected := []string{"0x48", "0x65", "0x6C", "0x6C", "0x6F"}
	for i, exp := range expected {
		if decoded.Frames[i].Data["value"] != exp {
			t.Errorf("frame %d: got %v, want %s", i, decoded.Frames[i].Data["value"], exp)
		}
	}
}

func TestReplayGoldenCapture(t *testing.T) {
	a, err := OpenReplay("../../testdata/golden/spi_flash_init.json")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()
	info := a.DeviceInfo()
	if info.Name != "DSLogic Plus" {
		t.Errorf("name: %q", info.Name)
	}
}
