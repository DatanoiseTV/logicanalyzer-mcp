package analysis

import (
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestSearchByFieldValue(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
		{Index: 1, Data: map[string]any{"mosi": "0x00"}},
		{Index: 2, Data: map[string]any{"mosi": "0x9F"}},
		{Index: 3, Data: map[string]any{"mosi": "0x03"}},
	}
	results := SearchFrames(frames, "mosi == 0x9F", 50)
	if len(results) != 2 {
		t.Fatalf("got %d, want 2", len(results))
	}
	if results[0].Index != 0 {
		t.Errorf("first: got %d, want 0", results[0].Index)
	}
	if results[1].Index != 2 {
		t.Errorf("second: got %d, want 2", results[1].Index)
	}
}

func TestSearchByFieldComparison(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, StartNs: 100, EndNs: 200},
		{Index: 1, StartNs: 200, EndNs: 5000},
		{Index: 2, StartNs: 5000, EndNs: 5100},
	}
	results := SearchFrames(frames, "duration_ns > 1000", 50)
	if len(results) != 1 {
		t.Fatalf("got %d, want 1", len(results))
	}
	if results[0].Index != 1 {
		t.Errorf("got %d, want 1", results[0].Index)
	}
}

func TestSearchWithLimit(t *testing.T) {
	frames := make([]schema.Frame, 100)
	for i := range frames {
		frames[i] = schema.Frame{Index: i, Data: map[string]any{"value": "0x55"}}
	}
	results := SearchFrames(frames, "value == 0x55", 5)
	if len(results) != 5 {
		t.Fatalf("got %d, want 5", len(results))
	}
}

func TestSearchNoMatch(t *testing.T) {
	frames := []schema.Frame{{Index: 0, Data: map[string]any{"mosi": "0x9F"}}}
	results := SearchFrames(frames, "mosi == 0xFF", 50)
	if len(results) != 0 {
		t.Fatalf("got %d, want 0", len(results))
	}
}
