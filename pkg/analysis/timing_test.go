package analysis

import (
	"math"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestMeasureTimingBetweenEdges(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 2,
		SampleRate:  10_000_000,
		NumSamples:  10000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
			{Channel: 1, Generator: mock.ClockSignal(500_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	result := MeasureTiming(buf, TimingQuery{
		FromChannel: 0, FromEdge: decoder.Rising,
		ToChannel: 0, ToEdge: decoder.Rising,
		MaxIntervalNs: 2000,
	})
	if result.Count == 0 {
		t.Fatal("no measurements")
	}
	if math.Abs(result.MeanNs-1000) > 100 {
		t.Errorf("mean: got %f, want ~1000", result.MeanNs)
	}
}

func TestMeasureTimingEmpty(t *testing.T) {
	buf := &hal.SampleBuffer{
		NumChannels: 2, NumSamples: 100, SampleRate: 10_000_000,
		Data: make([]byte, 100),
	}
	result := MeasureTiming(buf, TimingQuery{
		FromChannel: 0, FromEdge: decoder.Rising,
		ToChannel: 1, ToEdge: decoder.Rising,
	})
	if result.Count != 0 {
		t.Errorf("expected 0 measurements, got %d", result.Count)
	}
}
