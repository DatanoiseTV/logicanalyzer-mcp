package schema

import (
	"encoding/json"
	"testing"
)

func TestCaptureResultJSON(t *testing.T) {
	result := CaptureResult{
		Capture: CaptureInfo{
			ID:           "cap_001",
			Timestamp:    "2026-03-26T14:30:22Z",
			Device:       "DSLogic Plus",
			SampleRateHz: 10_000_000,
			SampleCount:  5_000_000,
			DurationNs:   500_000_000,
			Channels: []ChannelActivity{
				{ID: 0, Label: "SPI_CLK", Active: true},
			},
		},
		Protocols: []ProtocolResult{
			{
				Decoder:     "spi",
				DecoderTier: "native",
				Channels:    map[string]int{"clk": 0, "mosi": 1},
				Frames: []Frame{
					{
						Index:      0,
						StartNs:    12340,
						EndNs:      45670,
						Data:       map[string]any{"mosi": "0x9F"},
						Annotation: "JEDEC Read ID command",
					},
				},
				FrameCount: 1,
				ErrorCount: 0,
			},
		},
		Anomalies: []Anomaly{
			{
				Severity:    "warning",
				Protocol:    "spi",
				FrameIndex:  intPtr(5),
				TimestampNs: 230100,
				Type:        "timing_violation",
				Message:     "CS deasserted mid-byte",
				Context:     map[string]any{"expected_bits": 8, "actual_bits": 6},
			},
		},
		Statistics: Statistics{
			TotalFrames:  42,
			AnomalyCount: 1,
			AnomaliesBySeverity: map[string]int{
				"warning": 1,
			},
			ChannelActivity: []ChannelStats{
				{ID: 0, Label: "SPI_CLK", EdgeCount: 336, FrequencyHz: floatPtr(1_000_000)},
			},
			ProtocolSummary: map[string]ProtocolStats{
				"spi": {Transactions: 12, BytesTransferred: 84, ErrorRate: 0.0},
			},
		},
		Session: SessionInfo{
			ID:           "sess_001",
			CaptureIndex: 0,
			Tags:         []string{"debug"},
			Notes:        "",
		},
	}

	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded CaptureResult
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Capture.ID != "cap_001" {
		t.Errorf("capture ID: got %q, want %q", decoded.Capture.ID, "cap_001")
	}
	if len(decoded.Protocols) != 1 {
		t.Fatalf("protocols: got %d, want 1", len(decoded.Protocols))
	}
	if decoded.Protocols[0].Frames[0].Data["mosi"] != "0x9F" {
		t.Errorf("mosi: got %v, want 0x9F", decoded.Protocols[0].Frames[0].Data["mosi"])
	}
	if decoded.Anomalies[0].Type != "timing_violation" {
		t.Errorf("anomaly type: got %q, want %q", decoded.Anomalies[0].Type, "timing_violation")
	}
	if decoded.Statistics.TotalFrames != 42 {
		t.Errorf("total frames: got %d, want 42", decoded.Statistics.TotalFrames)
	}
	if *decoded.Statistics.ChannelActivity[0].FrequencyHz != 1_000_000 {
		t.Errorf("frequency: got %f, want 1000000", *decoded.Statistics.ChannelActivity[0].FrequencyHz)
	}
}

func intPtr(i int) *int       { return &i }
func floatPtr(f float64) *float64 { return &f }
