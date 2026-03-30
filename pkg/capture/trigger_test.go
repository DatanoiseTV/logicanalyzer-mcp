package capture

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestEdgeTriggerRising(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 1, SampleRate: 10_000_000, NumSamples: 1000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	result := EvaluateTrigger(buf, hal.TriggerConfig{
		Type: "edge", Channel: 0, Edge: "rising",
	})
	if !result.Fired {
		t.Fatal("trigger did not fire")
	}
	// Clock starts high, goes low at sample 5, rises at sample 10
	if result.SampleIndex == 0 {
		t.Error("trigger fired at sample 0, expected later")
	}
}

func TestEdgeTriggerFalling(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 1, SampleRate: 10_000_000, NumSamples: 1000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	result := EvaluateTrigger(buf, hal.TriggerConfig{
		Type: "edge", Channel: 0, Edge: "falling",
	})
	if !result.Fired {
		t.Fatal("trigger did not fire")
	}
}

func TestPatternTrigger(t *testing.T) {
	// 3 channels, look for pattern where ch0=1, ch1=0, ch2=X
	buf := &hal.SampleBuffer{
		NumChannels: 3, NumSamples: 20, SampleRate: 10_000_000,
		Data: make([]byte, 20),
	}
	// Set sample 10: ch0=1, ch1=0, ch2=1 (pattern "10X" should match)
	buf.Data[10] = 0x05 // bits: ch0=1, ch1=0, ch2=1

	result := EvaluateTrigger(buf, hal.TriggerConfig{
		Type: "pattern", Channels: []int{0, 1, 2}, Pattern: "10X",
	})
	if !result.Fired {
		t.Fatal("pattern trigger did not fire")
	}
	if result.SampleIndex != 10 {
		t.Errorf("expected sample 10, got %d", result.SampleIndex)
	}
}

func TestTimeoutTrigger(t *testing.T) {
	// Create a signal that goes idle after some activity
	buf := &hal.SampleBuffer{
		NumChannels: 1, NumSamples: 1000, SampleRate: 1_000_000,
		Data: make([]byte, 1000),
	}
	// First 100 samples: toggle every 10 samples (activity)
	for i := uint64(0); i < 100; i++ {
		if (i/10)%2 == 0 {
			buf.Data[i] = 1
		}
	}
	// Samples 100-999: all zeros (idle for 900us at 1MHz)

	result := EvaluateTrigger(buf, hal.TriggerConfig{
		Type: "timeout", Channel: 0, IdleMs: 0.5, // 500us idle
	})
	if !result.Fired {
		t.Fatal("timeout trigger did not fire")
	}
	// Should fire around sample 600 (100 + 500us * 1MHz)
	if result.SampleIndex < 500 || result.SampleIndex > 700 {
		t.Errorf("expected trigger around sample 600, got %d", result.SampleIndex)
	}
}

func TestCompoundTriggerOR(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 2, SampleRate: 10_000_000, NumSamples: 1000,
		Signals: []mock.SignalConfig{
			{Channel: 1, Generator: mock.ClockSignal(500_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	result := EvaluateTrigger(buf, hal.TriggerConfig{
		Type: "compound", Operator: "or",
		Conditions: []hal.TriggerConfig{
			{Type: "edge", Channel: 0, Edge: "rising"}, // ch0 has no signal
			{Type: "edge", Channel: 1, Edge: "rising"}, // ch1 has clock
		},
	})
	if !result.Fired {
		t.Fatal("compound OR did not fire")
	}
}

func TestNoTrigger(t *testing.T) {
	buf := &hal.SampleBuffer{
		NumChannels: 1, NumSamples: 100, SampleRate: 10_000_000,
		Data: make([]byte, 100), // all zeros, no edges
	}
	result := EvaluateTrigger(buf, hal.TriggerConfig{
		Type: "edge", Channel: 0, Edge: "rising",
	})
	if result.Fired {
		t.Error("trigger should not fire on constant signal")
	}
}
