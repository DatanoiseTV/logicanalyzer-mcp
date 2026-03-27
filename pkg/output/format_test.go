package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestFormatJSON(t *testing.T) {
	result := schema.CaptureResult{
		Capture:    schema.CaptureInfo{ID: "cap_001", Device: "Test"},
		Statistics: schema.Statistics{TotalFrames: 5},
	}
	var buf bytes.Buffer
	if err := FormatJSON(&buf, result); err != nil {
		t.Fatalf("format: %v", err)
	}

	var decoded schema.CaptureResult
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Capture.ID != "cap_001" {
		t.Errorf("id: got %q", decoded.Capture.ID)
	}
}

func TestFormatTable(t *testing.T) {
	result := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID: "cap_001", Device: "Test",
			SampleRateHz: 10_000_000, DurationNs: 500_000_000,
		},
		Protocols: []schema.ProtocolResult{
			{
				Decoder: "spi", FrameCount: 3, ErrorCount: 0,
				Frames: []schema.Frame{
					{Index: 0, StartNs: 100, EndNs: 200, Data: map[string]any{"mosi": "0x9F"}, Annotation: "JEDEC Read"},
				},
			},
		},
		Anomalies: []schema.Anomaly{
			{Severity: "warning", Type: "timing_violation", Message: "CS deasserted mid-byte"},
		},
		Statistics: schema.Statistics{TotalFrames: 3, AnomalyCount: 1},
	}

	var buf bytes.Buffer
	FormatTable(&buf, result)
	out := buf.String()

	if !strings.Contains(out, "cap_001") {
		t.Error("output missing capture ID")
	}
	if !strings.Contains(out, "spi") {
		t.Error("output missing protocol name")
	}
	if !strings.Contains(out, "warning") || !strings.Contains(out, "timing_violation") {
		t.Error("output missing anomaly info")
	}
}

func TestFormatDecoderList(t *testing.T) {
	var buf bytes.Buffer
	FormatDecoderList(&buf, []DecoderSummary{
		{ID: "uart", Name: "UART", Tier: "native", Description: "Async serial"},
		{ID: "spi", Name: "SPI", Tier: "native", Description: "SPI bus"},
	})
	out := buf.String()
	if !strings.Contains(out, "uart") || !strings.Contains(out, "spi") {
		t.Error("output missing decoder IDs")
	}
}
