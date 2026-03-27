package mock

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

func TestMockDeviceImplementsInterface(t *testing.T) {
	var _ hal.Device = (*MockDevice)(nil)
}

func TestMockDeviceLifecycle(t *testing.T) {
	dev := New(Config{
		Name:        "Mock Logic Analyzer",
		NumChannels: 4,
		SampleRate:  10_000_000,
		NumSamples:  1000,
		Signals: []SignalConfig{
			{Channel: 0, Generator: ClockSignal(1_000_000)},
		},
	})

	info := dev.Info()
	if info.Name != "Mock Logic Analyzer" {
		t.Errorf("name: got %q, want %q", info.Name, "Mock Logic Analyzer")
	}
	if info.MaxChannels != 4 {
		t.Errorf("channels: got %d, want 4", info.MaxChannels)
	}

	if err := dev.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}

	buf, err := dev.Read()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if buf.NumSamples != 1000 {
		t.Errorf("samples: got %d, want 1000", buf.NumSamples)
	}
	if buf.SampleRate != 10_000_000 {
		t.Errorf("sample rate: got %d, want 10000000", buf.SampleRate)
	}
	if buf.Sample(0, 0) != 1 {
		t.Errorf("ch0 sample 0: got %d, want 1", buf.Sample(0, 0))
	}

	if err := dev.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := dev.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}
