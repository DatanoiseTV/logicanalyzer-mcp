package decoder

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestDetectEdges(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  10_000_000,
		NumSamples:  100,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	edges := DetectEdges(buf, 0)
	if len(edges) == 0 {
		t.Fatal("no edges detected")
	}
	if edges[0].Direction != Falling {
		t.Errorf("first edge: got %v, want Falling", edges[0].Direction)
	}
}

func TestChannelActivity(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  10_000_000,
		NumSamples:  1000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	report := AnalyzeChannels(buf)
	if len(report) != 3 {
		t.Fatalf("expected 3 channel reports, got %d", len(report))
	}
	if report[0].EdgeCount == 0 {
		t.Error("ch0: expected edges")
	}
	if report[0].FrequencyHz == nil {
		t.Error("ch0: expected frequency estimate")
	} else {
		freq := *report[0].FrequencyHz
		if freq < 900_000 || freq > 1_100_000 {
			t.Errorf("ch0 frequency: got %f, want ~1000000", freq)
		}
	}
	if report[1].EdgeCount != 0 {
		t.Errorf("ch1: expected 0 edges, got %d", report[1].EdgeCount)
	}
}

func TestEdgeStreamIteration(t *testing.T) {
	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  10,
		SampleRate:  10_000_000,
		Data:        make([]byte, 10),
	}
	// Manual signal: 0,0,1,1,1,0,0,1,1,0
	for _, i := range []uint64{2, 3, 4, 7, 8} {
		buf.Data[i] = 1
	}

	edges := DetectEdges(buf, 0)

	expected := []struct {
		idx uint64
		dir EdgeDirection
	}{
		{2, Rising},
		{5, Falling},
		{7, Rising},
		{9, Falling},
	}

	if len(edges) != len(expected) {
		t.Fatalf("got %d edges, want %d", len(edges), len(expected))
	}

	for i, e := range expected {
		if edges[i].SampleIndex != e.idx {
			t.Errorf("edge %d index: got %d, want %d", i, edges[i].SampleIndex, e.idx)
		}
		if edges[i].Direction != e.dir {
			t.Errorf("edge %d direction: got %v, want %v", i, edges[i].Direction, e.dir)
		}
	}
}
