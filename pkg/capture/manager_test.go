package capture

import (
	"testing"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestSingleShotCapture(t *testing.T) {
	dev := mock.New(mock.Config{
		Name:        "Test",
		NumChannels: 1,
		SampleRate:  10_000_000,
		NumSamples:  10000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})

	mgr := NewManager(dev)
	result, err := mgr.Run(Config{
		Channels: []hal.ChannelConfig{
			{Index: 0, Label: "CLK", Enabled: true},
		},
		SampleRate: 10_000_000,
		Duration:   1 * time.Millisecond,
		Mode:       ModeSingleShot,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	if result.Status != StatusComplete {
		t.Errorf("status: got %v, want complete", result.Status)
	}
	if result.Buffer == nil {
		t.Fatal("buffer is nil")
	}
	if result.Buffer.NumSamples == 0 {
		t.Error("no samples captured")
	}
}

func TestAutoSampleRate(t *testing.T) {
	rate := AutoSampleRate("uart")
	if rate != 1_152_000 {
		t.Errorf("uart rate: got %d, want 1152000", rate)
	}
	rate = AutoSampleRate("spi")
	if rate != 10_000_000 {
		t.Errorf("spi rate: got %d, want 10000000", rate)
	}
	rate = AutoSampleRate("unknown")
	if rate != 10_000_000 {
		t.Errorf("default rate: got %d, want 10000000", rate)
	}
}

func TestRepeatedCapture(t *testing.T) {
	dev := mock.New(mock.Config{
		Name:        "Test",
		NumChannels: 1,
		SampleRate:  1_000_000,
		NumSamples:  1000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(100_000)},
		},
	})

	mgr := NewManager(dev)
	results, err := mgr.RunRepeated(Config{
		Channels: []hal.ChannelConfig{
			{Index: 0, Label: "CLK", Enabled: true},
		},
		SampleRate:  1_000_000,
		Duration:    500 * time.Microsecond,
		Mode:        ModeRepeated,
		RepeatCount: 3,
		RepeatDelay: 1 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("repeated capture: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results: got %d, want 3", len(results))
	}
	for i, r := range results {
		if r.Status != StatusComplete {
			t.Errorf("result %d status: %v", i, r.Status)
		}
	}
}

func TestCaptureManagerID(t *testing.T) {
	dev := mock.New(mock.Config{
		Name: "Test", NumChannels: 1, SampleRate: 1_000_000, NumSamples: 100,
	})
	mgr := NewManager(dev)
	result, _ := mgr.Run(Config{
		SampleRate: 1_000_000,
		Duration:   100 * time.Microsecond,
		Mode:       ModeSingleShot,
	})
	if result.ID == "" {
		t.Error("capture ID is empty")
	}
}

func TestAsyncCapture(t *testing.T) {
	dev := mock.New(mock.Config{
		Name: "Test", NumChannels: 1, SampleRate: 10_000_000, NumSamples: 10000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})

	mgr := NewManager(dev)
	id, err := mgr.RunAsync(Config{
		SampleRate: 10_000_000,
		Duration:   1 * time.Millisecond,
		Mode:       ModeSingleShot,
	})
	if err != nil {
		t.Fatalf("start async: %v", err)
	}
	if id == "" {
		t.Fatal("empty capture ID")
	}

	// Wait for completion
	var result *Result
	for i := 0; i < 100; i++ {
		result, _ = mgr.Status(id)
		if result != nil && result.Status == StatusComplete {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if result == nil || result.Status != StatusComplete {
		t.Fatal("async capture did not complete")
	}
	if result.Buffer == nil {
		t.Error("no buffer in result")
	}
}
