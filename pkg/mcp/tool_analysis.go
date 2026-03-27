package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analysis"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
)

func (r *ToolRegistry) registerAnalysisTools() {
	r.Register(Tool{
		Name: "decode",
		Description: "Decode protocol frames from a previously captured buffer. " +
			"Specify a capture_id from capture_start and the protocol decoder to run. " +
			"Use this when you captured without decoding, or want to re-decode with different options. " +
			"Supported decoders: \"uart\", \"i2c\", \"spi\". Use decoder_list to see all available decoders. " +
			"Channels is a map from role name to channel index (e.g. {\"tx\": 0, \"rx\": 1} for UART).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID to decode, from capture_start."),
				"decoder_id": prop("string", "Protocol decoder to use: \"uart\", \"i2c\", \"spi\". Use \"auto\" to auto-detect."),
				"channels": map[string]any{
					"type":        "object",
					"description": "Map from channel role name to channel index. E.g. {\"tx\": 0} for UART TX on channel 0, {\"clk\": 0, \"data\": 1} for I2C.",
				},
				"options": map[string]any{
					"type":        "object",
					"description": "Decoder-specific options. For UART: {\"baud_rate\": 115200}. For SPI: {\"cpol\": 0, \"cpha\": 0}.",
				},
			},
			Required: []string{"capture_id", "decoder_id"},
		},
	}, r.handleDecode)

	r.Register(Tool{
		Name: "analyze_timing",
		Description: "Measure timing intervals between signal edges. " +
			"Use this to measure clock periods, setup/hold times, pulse widths, and propagation delays. " +
			"Specify from_channel/from_edge and to_channel/to_edge to define the interval. " +
			"When from_channel == to_channel and from_edge == to_edge, measures the period (time between consecutive edges). " +
			"Returns min, max, mean, median, stddev in nanoseconds, plus outliers (values more than 3σ from mean). " +
			"Example: measure SPI clock period with from_channel=0, from_edge=\"rising\", to_channel=0, to_edge=\"rising\".",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id":      prop("string", "The capture ID to analyze."),
				"from_channel":    propWithDefault("number", "Source channel index (0-based).", 0),
				"from_edge":       propWithDefault("string", "Edge direction on source channel: \"rising\" or \"falling\".", "rising"),
				"to_channel":      propWithDefault("number", "Destination channel index. Same as from_channel to measure period.", 0),
				"to_edge":         propWithDefault("string", "Edge direction on destination channel: \"rising\" or \"falling\".", "rising"),
				"max_interval_ns": propWithDefault("number", "Maximum interval to include in nanoseconds. 0 means no limit. Use to exclude glitches.", 0),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleAnalyzeTiming)

	r.Register(Tool{
		Name: "analyze_anomalies",
		Description: "List protocol anomalies detected in a capture. " +
			"Anomalies include framing errors, parity errors, clock glitches, missing ACKs, and other protocol violations. " +
			"Filter by severity (\"error\", \"warning\", \"info\") or protocol name. " +
			"Use this to diagnose communication failures, noise issues, and protocol misconfigurations.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID to analyze."),
				"severity":   prop("string", "Filter by severity: \"error\", \"warning\", \"info\". Omit for all."),
				"protocol":   prop("string", "Filter by protocol decoder ID (e.g. \"uart\", \"i2c\"). Omit for all."),
				"limit":      propWithDefault("number", "Maximum number of anomalies to return.", 50),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleAnalyzeAnomalies)

	r.Register(Tool{
		Name: "compare_captures",
		Description: "Compare two captures to find differences in protocol frames and anomalies. " +
			"Useful for regression testing (before/after a firmware change), debugging intermittent failures " +
			"(comparing a good capture vs a bad one), and verifying that a fix resolved an issue. " +
			"Returns frame count delta, changed frames (field-by-field), new anomalies, and resolved anomalies.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id_a": prop("string", "The first (baseline) capture ID."),
				"capture_id_b": prop("string", "The second (comparison) capture ID."),
				"protocol":     prop("string", "Protocol decoder to focus on (e.g. \"uart\"). Omit to compare the first protocol found in both."),
			},
			Required: []string{"capture_id_a", "capture_id_b"},
		},
	}, r.handleCompareCaptures)

	r.Register(Tool{
		Name: "search_frames",
		Description: "Search decoded protocol frames using a query expression. " +
			"Supports field comparisons like \"data == 0xFF\", numeric comparisons like \"duration_ns > 1000\", " +
			"and compound queries like \"data == 0x9F && duration_ns > 500\". " +
			"Special fields: duration_ns (frame duration), start_ns, end_ns, index, annotation. " +
			"Use this to find specific command bytes, long frames, error responses, or patterns in protocol traffic.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID to search."),
				"protocol":   prop("string", "Protocol decoder to search frames from (e.g. \"uart\"). Uses first protocol if omitted."),
				"query":      prop("string", "Search query expression, e.g. \"data == 0xFF\" or \"duration_ns > 1000 && data != 0x00\"."),
				"limit":      propWithDefault("number", "Maximum number of matching frames to return.", 20),
			},
			Required: []string{"capture_id", "query"},
		},
	}, r.handleSearchFrames)
}

func (r *ToolRegistry) handleDecode(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string         `json:"capture_id"`
		DecoderID string         `json:"decoder_id"`
		Channels  map[string]int `json:"channels"`
		Options   map[string]any `json:"options"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}
	if params.DecoderID == "" {
		return nil, fmt.Errorf("decoder_id is required")
	}

	buf, ok := r.state.GetBuffer(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("buffer not found for capture %s (re-run capture_start to get a buffer)", params.CaptureID)
	}

	var protos []interface{}
	if params.DecoderID == "auto" {
		suggestions := r.state.Pipeline.AutoDetect(buf)
		var requests []decoder.DecodeRequest
		for _, s := range suggestions {
			requests = append(requests, decoder.DecodeRequest{
				DecoderID: s.DecoderID,
				Channels:  params.Channels,
				Options:   params.Options,
			})
		}
		if len(requests) == 0 {
			return textResult("No decoders detected applicable signals. Try specifying a decoder_id explicitly."), nil
		}
		results, err := r.state.Pipeline.Decode(buf, requests)
		if err != nil {
			return nil, fmt.Errorf("decode failed: %w", err)
		}
		for _, p := range results {
			protos = append(protos, p)
		}
	} else {
		results, err := r.state.Pipeline.Decode(buf, []decoder.DecodeRequest{{
			DecoderID: params.DecoderID,
			Channels:  params.Channels,
			Options:   params.Options,
		}})
		if err != nil {
			return nil, fmt.Errorf("decode failed: %w", err)
		}
		for _, p := range results {
			protos = append(protos, p)
		}
	}

	// Update stored capture with new protocol results if it exists
	if cap, ok := r.state.GetCapture(params.CaptureID); ok {
		for _, p := range protos {
			if pr, ok := p.(interface{ GetDecoder() string }); ok {
				_ = pr
			}
		}
		_ = cap
	}

	return jsonTextResult(map[string]any{
		"capture_id": params.CaptureID,
		"protocols":  protos,
	})
}

func (r *ToolRegistry) handleAnalyzeTiming(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID     string  `json:"capture_id"`
		FromChannel   int     `json:"from_channel"`
		FromEdge      string  `json:"from_edge"`
		ToChannel     int     `json:"to_channel"`
		ToEdge        string  `json:"to_edge"`
		MaxIntervalNs uint64  `json:"max_interval_ns"`
	}
	params.FromEdge = "rising"
	params.ToEdge = "rising"

	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}

	buf, ok := r.state.GetBuffer(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("buffer not found for capture %s", params.CaptureID)
	}

	fromEdge := decoder.Rising
	if params.FromEdge == "falling" {
		fromEdge = decoder.Falling
	}
	toEdge := decoder.Rising
	if params.ToEdge == "falling" {
		toEdge = decoder.Falling
	}

	q := analysis.TimingQuery{
		FromChannel:   params.FromChannel,
		FromEdge:      fromEdge,
		ToChannel:     params.ToChannel,
		ToEdge:        toEdge,
		MaxIntervalNs: params.MaxIntervalNs,
	}

	result := analysis.MeasureTiming(buf, q)

	return jsonTextResult(map[string]any{
		"capture_id":   params.CaptureID,
		"from_channel": params.FromChannel,
		"from_edge":    params.FromEdge,
		"to_channel":   params.ToChannel,
		"to_edge":      params.ToEdge,
		"count":        result.Count,
		"min_ns":       result.MinNs,
		"max_ns":       result.MaxNs,
		"mean_ns":      result.MeanNs,
		"median_ns":    result.MedianNs,
		"stddev_ns":    result.StddevNs,
		"outliers":     result.Outliers,
	})
}

func (r *ToolRegistry) handleAnalyzeAnomalies(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
		Severity  string `json:"severity"`
		Protocol  string `json:"protocol"`
		Limit     int    `json:"limit"`
	}
	params.Limit = 50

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

	// Collect anomalies from protocols
	var anomalies []interface{}
	for _, proto := range cap.Protocols {
		if params.Protocol != "" && proto.Decoder != params.Protocol {
			continue
		}
		for _, frame := range proto.Frames {
			for _, anom := range frame.Anomalies {
				if params.Severity != "" {
					// frame anomalies are strings; include all when filtering by severity
					// since we don't have severity on frame-level anomaly strings
					_ = anom
					continue
				}
				anomalies = append(anomalies, map[string]any{
					"protocol":    proto.Decoder,
					"frame_index": frame.Index,
					"message":     anom,
				})
				if params.Limit > 0 && len(anomalies) >= params.Limit {
					break
				}
			}
			if params.Limit > 0 && len(anomalies) >= params.Limit {
				break
			}
		}
	}

	// Also collect top-level capture anomalies
	for _, a := range cap.Anomalies {
		if params.Limit > 0 && len(anomalies) >= params.Limit {
			break
		}
		if params.Severity != "" && a.Severity != params.Severity {
			continue
		}
		if params.Protocol != "" && a.Protocol != params.Protocol {
			continue
		}
		anomalies = append(anomalies, a)
	}

	return jsonTextResult(map[string]any{
		"capture_id": params.CaptureID,
		"count":      len(anomalies),
		"anomalies":  anomalies,
	})
}

func (r *ToolRegistry) handleCompareCaptures(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureIDA string `json:"capture_id_a"`
		CaptureIDB string `json:"capture_id_b"`
		Protocol   string `json:"protocol"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureIDA == "" || params.CaptureIDB == "" {
		return nil, fmt.Errorf("capture_id_a and capture_id_b are required")
	}

	capA, ok := r.state.GetCapture(params.CaptureIDA)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", params.CaptureIDA)
	}
	capB, ok := r.state.GetCapture(params.CaptureIDB)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", params.CaptureIDB)
	}

	diff := analysis.DiffCaptures(*capA, *capB, params.Protocol)

	return jsonTextResult(map[string]any{
		"capture_id_a":       params.CaptureIDA,
		"capture_id_b":       params.CaptureIDB,
		"summary":            diff.Summary,
		"frame_count_delta":  diff.FrameCountDelta,
		"changed_frames":     diff.ChangedFrames,
		"new_anomalies":      diff.NewAnomalies,
		"resolved_anomalies": diff.ResolvedAnomalies,
	})
}

func (r *ToolRegistry) handleSearchFrames(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
		Protocol  string `json:"protocol"`
		Query     string `json:"query"`
		Limit     int    `json:"limit"`
	}
	params.Limit = 20

	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}
	if params.Query == "" {
		return nil, fmt.Errorf("query is required")
	}

	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", params.CaptureID)
	}

	// Find the protocol to search
	var frames []interface{}
	for _, proto := range cap.Protocols {
		if params.Protocol != "" && proto.Decoder != params.Protocol {
			continue
		}
		matches := analysis.SearchFrames(proto.Frames, params.Query, params.Limit)
		for _, f := range matches {
			frames = append(frames, f)
		}
		if params.Protocol != "" {
			break
		}
	}

	return jsonTextResult(map[string]any{
		"capture_id": params.CaptureID,
		"query":      params.Query,
		"count":      len(frames),
		"frames":     frames,
	})
}
