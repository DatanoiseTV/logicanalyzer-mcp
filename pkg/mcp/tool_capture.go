package mcp

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/capture"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func (r *ToolRegistry) registerCaptureTools() {
	r.Register(Tool{
		Name: "capture_start",
		Description: "Start a signal capture from the logic analyzer. This is the primary way to acquire data. " +
			"Specify which channels to capture, the sample rate, and how long to capture. " +
			"If you know the protocol, set decode to the protocol name (e.g. \"uart\", \"i2c\", \"spi\") to automatically " +
			"decode frames after capture. Use \"auto\" to try all available decoders. " +
			"Returns a capture_id you can pass to capture_status, capture_get, and analysis tools. " +
			"Tip: for UART at 115200 baud, use sample_rate_hz=1152000 (10x oversampling). " +
			"For I2C at 400kHz, use sample_rate_hz=4000000. For SPI at 1MHz, use sample_rate_hz=10000000.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"channels": map[string]any{
					"type":        "array",
					"description": "Channels to capture. Each entry: {index: int, label: string, enabled: bool}. If omitted, all channels are captured.",
					"items":       map[string]any{"type": "object"},
				},
				"sample_rate_hz": propWithDefault("number",
					"Sample rate in Hz. Higher rates capture faster signals but use more memory. Common values: 1000000 (1 MHz), 10000000 (10 MHz), 100000000 (100 MHz).",
					10_000_000),
				"duration_ms": propWithDefault("number",
					"Capture duration in milliseconds. Controls how much data is recorded. Default 100ms is sufficient for most protocol frames.",
					100),
				"mode": propWithDefault("string",
					"Capture mode: \"single\" (one capture), \"triggered\" (wait for trigger). Default: single.",
					"single"),
				"decode": prop("string",
					"Protocol to auto-decode after capture: \"uart\", \"i2c\", \"spi\", or \"auto\" to try all decoders. Omit to skip decoding."),
				"decode_options": map[string]any{
					"type":        "object",
					"description": "Protocol-specific decode options passed to the decoder (e.g. {\"baud_rate\": 115200} for UART).",
				},
				"tags": map[string]any{
					"type":        "array",
					"description": "Tags to attach to this capture for later session retrieval.",
					"items":       map[string]any{"type": "string"},
				},
			},
		},
	}, r.handleCaptureStart)

	r.Register(Tool{
		Name: "capture_status",
		Description: "Check the status of a capture by ID. Returns \"complete\", \"running\", \"error\", or \"idle\". " +
			"Use this to poll an asynchronous capture. For the mock device, captures complete synchronously so status is always \"complete\".",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID returned by capture_start."),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleCaptureStatus)

	r.Register(Tool{
		Name:        "capture_stop",
		Description: "Stop an in-progress capture early. Returns the partial data collected so far. Use this if the capture is taking too long or you have enough data.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID returned by capture_start."),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleCaptureStop)

	r.Register(Tool{
		Name: "capture_get",
		Description: "Retrieve a stored capture result by ID. Returns the full capture data including protocol frames, " +
			"anomalies, and statistics. Use summary_only=true to get just counts and metadata without all the frames — " +
			"this is useful when there are thousands of frames and you only need an overview. " +
			"Always call this after capture_start to get the decoded data.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id":   prop("string", "The capture ID returned by capture_start."),
				"summary_only": propWithDefault("boolean", "If true, return only metadata and counts, not all frames. Useful for large captures.", false),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleCaptureGet)
}

type captureChannelParam struct {
	Index   int    `json:"index"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

func (r *ToolRegistry) handleCaptureStart(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Channels      []captureChannelParam `json:"channels"`
		SampleRateHz  uint64                `json:"sample_rate_hz"`
		DurationMs    float64               `json:"duration_ms"`
		Mode          string                `json:"mode"`
		Decode        string                `json:"decode"`
		DecodeOptions map[string]any        `json:"decode_options"`
		Tags          []string              `json:"tags"`
	}
	// Defaults
	params.SampleRateHz = 10_000_000
	params.DurationMs = 100
	params.Mode = "single"

	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid capture_start params: %w", err)
	}

	// Build channel configs
	var channels []hal.ChannelConfig
	for _, ch := range params.Channels {
		channels = append(channels, hal.ChannelConfig{
			Index:   ch.Index,
			Label:   ch.Label,
			Enabled: ch.Enabled,
		})
	}

	duration := time.Duration(params.DurationMs) * time.Millisecond

	cfg := capture.Config{
		Channels:   channels,
		SampleRate: params.SampleRateHz,
		Duration:   duration,
		Tags:       params.Tags,
	}

	// Set decode protocols
	if params.Decode != "" {
		cfg.DecodeProtocols = []string{params.Decode}
		cfg.DecodeOptions = params.DecodeOptions
	}

	// Decide sync vs async: short single-shot captures run synchronously.
	isShortSingleShot := params.Mode == "single" && duration < 5*time.Second
	if isShortSingleShot {
		result, err := r.state.CaptureMgr.Run(cfg)
		if err != nil {
			return nil, fmt.Errorf("capture failed: %w", err)
		}

		// Build CaptureResult
		info := r.state.Device.Info()
		captureResult := &schema.CaptureResult{
			Capture: schema.CaptureInfo{
				ID:           result.ID,
				Timestamp:    time.Now().Format(time.RFC3339),
				Device:       info.Name,
				SampleRateHz: params.SampleRateHz,
				SampleCount:  result.SampleCount,
				DurationNs:   result.SampleCount * 1_000_000_000 / params.SampleRateHz,
			},
			Statistics: schema.Statistics{
				AnomaliesBySeverity: map[string]int{},
				ProtocolSummary:     map[string]ProtocolStats{},
			},
		}

		// Auto-decode if requested
		if params.Decode != "" && result.Buffer != nil {
			var requests []decoder.DecodeRequest
			if params.Decode == "auto" {
				suggestions := r.state.Pipeline.AutoDetect(result.Buffer)
				for _, s := range suggestions {
					requests = append(requests, decoder.DecodeRequest{
						DecoderID: s.DecoderID,
						Options:   params.DecodeOptions,
					})
				}
			} else {
				requests = []decoder.DecodeRequest{{
					DecoderID: params.Decode,
					Options:   params.DecodeOptions,
				}}
			}

			if len(requests) > 0 {
				protos, decErr := r.state.Pipeline.Decode(result.Buffer, requests)
				if decErr == nil {
					captureResult.Protocols = protos
					totalFrames := 0
					for _, p := range protos {
						totalFrames += p.FrameCount
					}
					captureResult.Statistics.TotalFrames = totalFrames
				}
			}
		}

		r.state.StoreCapture(result.ID, captureResult, result.Buffer)

		return jsonTextResult(map[string]any{
			"capture_id":   result.ID,
			"status":       result.Status.String(),
			"sample_count": result.SampleCount,
			"elapsed_ms":   result.ElapsedMs,
			"protocols":    len(captureResult.Protocols),
			"total_frames": captureResult.Statistics.TotalFrames,
		})
	}

	// Long or non-single-shot: run asynchronously.
	captureID, err := r.state.CaptureMgr.RunAsync(cfg)
	if err != nil {
		return nil, fmt.Errorf("async capture failed: %w", err)
	}
	return jsonTextResult(map[string]any{
		"capture_id": captureID,
		"status":     "running",
	})
}

func (r *ToolRegistry) handleCaptureStatus(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}

	// Check async capture manager first.
	if result, err := r.state.CaptureMgr.Status(params.CaptureID); err == nil {
		resp := map[string]any{
			"capture_id": result.ID,
			"status":     result.Status.String(),
		}
		if result.Status == capture.StatusComplete {
			resp["sample_count"] = result.SampleCount
		}
		return jsonTextResult(resp)
	}

	// Fall back to stored captures.
	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", params.CaptureID)
	}

	return jsonTextResult(map[string]any{
		"capture_id":   cap.Capture.ID,
		"status":       "complete",
		"sample_count": cap.Capture.SampleCount,
		"protocols":    len(cap.Protocols),
	})
}

func (r *ToolRegistry) handleCaptureStop(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}

	// Try stopping an async capture first.
	if err := r.state.CaptureMgr.Stop(params.CaptureID); err == nil {
		return jsonTextResult(map[string]any{
			"capture_id": params.CaptureID,
			"status":     "stopped",
		})
	}

	// Fall back to stored captures.
	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", params.CaptureID)
	}

	return jsonTextResult(map[string]any{
		"capture_id":   cap.Capture.ID,
		"status":       "stopped",
		"sample_count": cap.Capture.SampleCount,
	})
}

func (r *ToolRegistry) handleCaptureGet(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID   string `json:"capture_id"`
		SummaryOnly bool   `json:"summary_only"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}

	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", params.CaptureID)
	}

	if params.SummaryOnly {
		// Return just metadata
		summary := map[string]any{
			"capture_id":   cap.Capture.ID,
			"timestamp":    cap.Capture.Timestamp,
			"device":       cap.Capture.Device,
			"sample_rate_hz": cap.Capture.SampleRateHz,
			"sample_count": cap.Capture.SampleCount,
			"duration_ns":  cap.Capture.DurationNs,
			"total_frames": cap.Statistics.TotalFrames,
			"anomaly_count": cap.Statistics.AnomalyCount,
			"protocols": func() []string {
				names := make([]string, len(cap.Protocols))
				for i, p := range cap.Protocols {
					names[i] = p.Decoder
				}
				return names
			}(),
		}
		return jsonTextResult(summary)
	}

	return jsonTextResult(cap)
}

// ProtocolStats is a local alias used for statistics building.
type ProtocolStats = schema.ProtocolStats
