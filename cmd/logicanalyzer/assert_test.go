package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func makeCapture(protocols []schema.ProtocolResult, anomalies []schema.Anomaly, channelStats []schema.ChannelStats) schema.CaptureResult {
	return schema.CaptureResult{
		Protocols: protocols,
		Anomalies: anomalies,
		Statistics: schema.Statistics{
			ChannelActivity: channelStats,
		},
	}
}

// ---- assertFrameCount ----

func TestAssertFrameCountPass(t *testing.T) {
	cap := makeCapture([]schema.ProtocolResult{
		{Decoder: "spi", FrameCount: 10},
	}, nil, nil)
	if err := assertFrameCount(cap, "spi >= 10"); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssertFrameCountFail(t *testing.T) {
	cap := makeCapture([]schema.ProtocolResult{
		{Decoder: "spi", FrameCount: 5},
	}, nil, nil)
	if err := assertFrameCount(cap, "spi >= 10"); err == nil {
		t.Error("expected failure, got nil")
	}
}

func TestAssertFrameCountInvalidExpr(t *testing.T) {
	cap := makeCapture(nil, nil, nil)
	if err := assertFrameCount(cap, "spi"); err == nil {
		t.Error("expected error for invalid expression")
	}
}

// ---- assertField ----

func TestAssertFieldPass(t *testing.T) {
	cap := makeCapture([]schema.ProtocolResult{
		{
			Decoder:    "spi",
			FrameCount: 1,
			Frames: []schema.Frame{
				{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
			},
		},
	}, nil, nil)
	if err := assertField(cap, "spi[0].mosi == 0x9F"); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssertFieldFail(t *testing.T) {
	cap := makeCapture([]schema.ProtocolResult{
		{
			Decoder:    "spi",
			FrameCount: 1,
			Frames: []schema.Frame{
				{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
			},
		},
	}, nil, nil)
	if err := assertField(cap, "spi[0].mosi == 0x00"); err == nil {
		t.Error("expected failure, got nil")
	}
}

// ---- assertTiming ----

func TestAssertTimingNotAvailable(t *testing.T) {
	cap := makeCapture(nil, nil, nil)
	err := assertTiming(cap, "cs_to_clk < 100ns")
	if err == nil {
		t.Fatal("expected NOT_AVAILABLE error")
	}
	if !contains(err.Error(), "NOT_AVAILABLE") {
		t.Errorf("expected NOT_AVAILABLE in error, got: %v", err)
	}
}

func TestAssertTimingWithStats(t *testing.T) {
	freq := float64(1_000_000) // 1 MHz => half period = 500ns
	cap := makeCapture(nil, nil, []schema.ChannelStats{
		{ID: 0, Label: "cs", FrequencyHz: &freq},
		{ID: 1, Label: "clk", FrequencyHz: &freq},
	})
	// half period of 1 MHz = 500ns; assert < 1000ns should pass
	if err := assertTiming(cap, "cs_to_clk < 1000ns"); err != nil {
		t.Errorf("unexpected timing failure: %v", err)
	}
}

func TestAssertTimingFail(t *testing.T) {
	freq := float64(1_000_000) // half period = 500ns
	cap := makeCapture(nil, nil, []schema.ChannelStats{
		{ID: 0, Label: "cs", FrequencyHz: &freq},
		{ID: 1, Label: "clk", FrequencyHz: &freq},
	})
	// 500ns is not < 100ns
	if err := assertTiming(cap, "cs_to_clk < 100ns"); err == nil {
		t.Error("expected failure for timing assert")
	}
}

func TestAssertTimingInvalidExpr(t *testing.T) {
	cap := makeCapture(nil, nil, nil)
	if err := assertTiming(cap, "bad"); err == nil {
		t.Error("expected error for invalid expression")
	}
}

func TestAssertTimingInvalidUnit(t *testing.T) {
	cap := makeCapture(nil, nil, nil)
	if err := assertTiming(cap, "cs_to_clk < 100hz"); err == nil {
		t.Error("expected error for invalid unit")
	}
}

func TestParseTimingValue(t *testing.T) {
	tests := []struct {
		input    string
		wantNs   uint64
		wantErr  bool
	}{
		{"100ns", 100, false},
		{"5us", 5000, false},
		{"2ms", 2_000_000, false},
		{"1s", 1_000_000_000, false},
		{"bad", 0, true},
		{"100hz", 0, true},
	}
	for _, tc := range tests {
		got, err := parseTimingValue(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseTimingValue(%q): expected error", tc.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseTimingValue(%q): unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.wantNs {
			t.Errorf("parseTimingValue(%q): got %d, want %d", tc.input, got, tc.wantNs)
		}
	}
}

// ---- assertCustomJS ----

func TestAssertCustomJSPass(t *testing.T) {
	js := `
function assert(capture) {
    return {pass: true};
}
`
	path := writeTempJS(t, js)
	cap := makeCapture(nil, nil, nil)
	if err := assertCustomJS(cap, path); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssertCustomJSFail(t *testing.T) {
	js := `
function assert(capture) {
    return {pass: false, message: "custom failure message"};
}
`
	path := writeTempJS(t, js)
	cap := makeCapture(nil, nil, nil)
	err := assertCustomJS(cap, path)
	if err == nil {
		t.Fatal("expected failure")
	}
	if !contains(err.Error(), "custom failure message") {
		t.Errorf("expected custom message in error, got: %v", err)
	}
}

func TestAssertCustomJSFrameCount(t *testing.T) {
	js := `
function assert(capture) {
    var total = capture.statistics.total_frames;
    if (total < 5) {
        return {pass: false, message: "Expected at least 5 frames, got " + total};
    }
    return {pass: true};
}
`
	path := writeTempJS(t, js)

	// Should fail with 0 frames
	cap := makeCapture(nil, nil, nil)
	if err := assertCustomJS(cap, path); err == nil {
		t.Error("expected failure for 0 frames")
	}
}

func TestAssertCustomJSMissingFunction(t *testing.T) {
	js := `var x = 1;`
	path := writeTempJS(t, js)
	cap := makeCapture(nil, nil, nil)
	err := assertCustomJS(cap, path)
	if err == nil {
		t.Fatal("expected error for missing assert function")
	}
}

func TestAssertCustomJSInvalidFile(t *testing.T) {
	cap := makeCapture(nil, nil, nil)
	err := assertCustomJS(cap, "/nonexistent/path/assert.js")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestAssertCustomJSCaptureFields(t *testing.T) {
	// Test that the capture object is properly exposed (protocols, anomalies).
	js := `
function assert(capture) {
    if (!capture.protocols) {
        return {pass: false, message: "no protocols field"};
    }
    if (capture.protocols.length !== 1) {
        return {pass: false, message: "expected 1 protocol, got " + capture.protocols.length};
    }
    if (capture.protocols[0].decoder !== "spi") {
        return {pass: false, message: "expected spi decoder"};
    }
    return {pass: true};
}
`
	path := writeTempJS(t, js)
	cap := makeCapture([]schema.ProtocolResult{
		{Decoder: "spi", FrameCount: 3},
	}, nil, nil)

	// Round-trip through JSON so FrameCount becomes frame_count in JS.
	if err := assertCustomJS(cap, path); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// ---- helpers ----

func writeTempJS(t *testing.T, code string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "assert.js")
	if err := os.WriteFile(path, []byte(code), 0600); err != nil {
		t.Fatalf("write temp JS: %v", err)
	}
	return path
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		func() bool {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		}())
}

// Ensure json import is used (it's used in assertCustomJS indirectly — no direct use here, but the
// helpers file compiles fine; this blank import check is just a sanity marker).
var _ = json.Marshal
