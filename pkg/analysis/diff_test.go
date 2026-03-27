package analysis

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestDiffIdentical(t *testing.T) {
	a := schema.CaptureResult{
		Protocols: []schema.ProtocolResult{{
			Decoder: "spi",
			Frames: []schema.Frame{
				{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
				{Index: 1, Data: map[string]any{"mosi": "0x00"}},
			},
			FrameCount: 2,
		}},
	}
	diff := DiffCaptures(a, a, "")
	if diff.FrameCountDelta != 0 {
		t.Errorf("delta: got %d", diff.FrameCountDelta)
	}
	if len(diff.ChangedFrames) != 0 {
		t.Errorf("changes: got %d", len(diff.ChangedFrames))
	}
}

func TestDiffChangedFrame(t *testing.T) {
	a := schema.CaptureResult{Protocols: []schema.ProtocolResult{{
		Decoder: "spi",
		Frames: []schema.Frame{
			{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
			{Index: 1, Data: map[string]any{"mosi": "0x00"}},
		},
		FrameCount: 2,
	}}}
	b := schema.CaptureResult{Protocols: []schema.ProtocolResult{{
		Decoder: "spi",
		Frames: []schema.Frame{
			{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
			{Index: 1, Data: map[string]any{"mosi": "0xFF"}},
		},
		FrameCount: 2,
	}}}
	diff := DiffCaptures(a, b, "")
	if len(diff.ChangedFrames) != 1 {
		t.Fatalf("changes: got %d, want 1", len(diff.ChangedFrames))
	}
	if diff.ChangedFrames[0].FrameIndex != 1 {
		t.Errorf("index: got %d, want 1", diff.ChangedFrames[0].FrameIndex)
	}
}

func TestDiffFrameCountMismatch(t *testing.T) {
	a := schema.CaptureResult{Protocols: []schema.ProtocolResult{{
		Decoder: "spi", Frames: []schema.Frame{{}, {}, {}}, FrameCount: 3,
	}}}
	b := schema.CaptureResult{Protocols: []schema.ProtocolResult{{
		Decoder: "spi", Frames: []schema.Frame{{}}, FrameCount: 1,
	}}}
	diff := DiffCaptures(a, b, "spi")
	if diff.FrameCountDelta != -2 {
		t.Errorf("delta: got %d, want -2", diff.FrameCountDelta)
	}
}

func TestDiffNewAnomalies(t *testing.T) {
	a := schema.CaptureResult{}
	b := schema.CaptureResult{Anomalies: []schema.Anomaly{{Type: "framing_error", Message: "bad stop bit"}}}
	diff := DiffCaptures(a, b, "")
	if len(diff.NewAnomalies) != 1 {
		t.Fatalf("new anomalies: got %d, want 1", len(diff.NewAnomalies))
	}
}
