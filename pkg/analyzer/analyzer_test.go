package analyzer

import (
	"testing"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestOpenMock(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 4,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
			{Channel: 1, Generator: mock.UARTSignal(115200, []byte{0x48, 0x69})},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()
	info := a.DeviceInfo()
	if info.MaxChannels != 4 {
		t.Errorf("channels: %d", info.MaxChannels)
	}
}

func TestCaptureAndDecode(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 1,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(CaptureConfig{
		Channels:   []ChannelConfig{{Index: 0, Label: "UART_TX"}},
		SampleRate: 1_152_000,
		Duration:   30 * time.Millisecond,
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
	if len(decoded.Frames) < 1 {
		t.Error("expected >= 1 frame")
	}
}

func TestSurveyChannels(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 3,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()

	report, err := a.Survey(100 * time.Millisecond)
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	if len(report) != 3 {
		t.Fatalf("report: %d channels", len(report))
	}
	if report[0].EdgeCount == 0 {
		t.Error("ch0 should have edges")
	}
}

func TestListDecoders(t *testing.T) {
	a, _ := OpenMock(MockConfig{NumChannels: 1})
	defer a.Close()
	decoders := a.ListDecoders()
	if len(decoders) < 3 {
		t.Errorf("expected >= 3, got %d", len(decoders))
	}
}
