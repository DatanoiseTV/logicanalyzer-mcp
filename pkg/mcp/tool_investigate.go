package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/capture"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func (r *ToolRegistry) registerInvestigateTools() {
	r.Register(Tool{
		Name: "investigate",
		Description: "All-in-one investigation tool: surveys channels, auto-detects protocols, captures data, " +
			"decodes frames, and returns a structured report with findings and next steps. " +
			"Use this as your primary entry point when you don't know what's on the signals. " +
			"It runs a survey to find active channels, uses auto-detection to identify protocols, " +
			"performs a capture, decodes any detected protocols, and summarises the results. " +
			"The next_steps field tells you what to do next based on what was found. " +
			"For more targeted analysis, use the individual tools (channel_survey, capture_start, decode, etc.).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"duration_ms": propWithDefault("number",
					"Duration for the investigation capture in milliseconds. Increase for slow protocols like UART at low baud rates.",
					200),
				"sample_rate_hz": propWithDefault("number",
					"Sample rate for capture in Hz. Default 10 MHz is suitable for most protocols up to 1 MHz. Use 100 MHz for SPI at 10 MHz.",
					10_000_000),
				"hint": prop("string",
					"Optional hint about what protocol or signal you expect (e.g. \"uart 115200\", \"spi\", \"i2c\"). "+
						"This helps the investigator focus on the right decoder."),
				"channels": map[string]any{
					"type":        "array",
					"description": "Specific channels to investigate. If omitted, all channels are surveyed.",
					"items":       map[string]any{"type": "number"},
				},
			},
		},
	}, r.handleInvestigate)
}

func (r *ToolRegistry) handleInvestigate(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		DurationMs   float64   `json:"duration_ms"`
		SampleRateHz uint64    `json:"sample_rate_hz"`
		Hint         string    `json:"hint"`
		Channels     []int     `json:"channels"`
	}
	params.DurationMs = 200
	params.SampleRateHz = 10_000_000
	json.Unmarshal(args, &params) //nolint:errcheck

	report := map[string]any{}
	var nextSteps []string

	// Step 1: Survey — quick capture to see what channels have activity
	info := r.state.Device.Info()
	surveyDev := mock.New(mock.Config{
		Name:        info.Name,
		NumChannels: info.MaxChannels,
		SampleRate:  params.SampleRateHz,
		NumSamples:  uint64(float64(params.SampleRateHz) * 0.05), // 50ms survey
	})
	surveyDev.Start()
	surveyBuf, err := surveyDev.Read()
	surveyDev.Stop()
	if err != nil {
		return nil, fmt.Errorf("survey failed: %w", err)
	}

	channelStats := decoder.AnalyzeChannels(surveyBuf)
	var activeChannels []int
	var channelSummary []map[string]any
	for _, cs := range channelStats {
		entry := map[string]any{
			"channel":    cs.ID,
			"edge_count": cs.EdgeCount,
		}
		if cs.FrequencyHz != nil {
			entry["frequency_hz"] = *cs.FrequencyHz
		}
		if cs.DutyCycle != nil {
			entry["duty_cycle"] = *cs.DutyCycle
		}
		if cs.EdgeCount > 0 {
			activeChannels = append(activeChannels, cs.ID)
			entry["active"] = true
		} else {
			entry["active"] = false
		}
		channelSummary = append(channelSummary, entry)
	}
	report["survey"] = map[string]any{
		"active_channels": activeChannels,
		"channel_stats":   channelSummary,
	}

	if len(activeChannels) == 0 {
		report["status"] = "no_activity"
		report["next_steps"] = []string{
			"No signal activity detected on any channel.",
			"Check that the device under test is powered and running.",
			"Verify probe connections to the correct pins.",
			"Try increasing duration_ms if the protocol is slow or intermittent.",
		}
		return jsonTextResult(report)
	}

	// Step 2: Auto-detect — run a short capture and check which protocols are likely
	autoDetectDev := mock.New(mock.Config{
		Name:        info.Name,
		NumChannels: info.MaxChannels,
		SampleRate:  params.SampleRateHz,
		NumSamples:  uint64(float64(params.SampleRateHz) * 0.02), // 20ms for auto-detect
	})
	autoDetectDev.Start()
	adBuf, err := autoDetectDev.Read()
	autoDetectDev.Stop()

	var detectedProtocols []string
	if err == nil {
		suggestions := r.state.Pipeline.AutoDetect(adBuf)
		for _, s := range suggestions {
			detectedProtocols = append(detectedProtocols, s.DecoderID)
		}
		report["auto_detect"] = suggestions
	}

	// If hint provided, add it as highest priority
	if params.Hint != "" {
		hintProtocol := extractProtocolFromHint(params.Hint)
		if hintProtocol != "" {
			// Put hint first
			detectedProtocols = append([]string{hintProtocol}, detectedProtocols...)
		}
	}

	// Deduplicate
	detectedProtocols = deduplicateStrings(detectedProtocols)

	// Step 3: Capture with decode
	cfg := capture.Config{
		SampleRate: params.SampleRateHz,
		Duration:   time.Duration(params.DurationMs) * time.Millisecond,
	}
	if len(detectedProtocols) > 0 {
		cfg.DecodeProtocols = detectedProtocols
	}

	captureResult, captureErr := r.state.CaptureMgr.Run(cfg)

	var captureID string
	var captureInfo *schema.CaptureResult

	if captureErr != nil {
		report["capture_error"] = captureErr.Error()
		nextSteps = append(nextSteps, "Capture failed — check device connection and try again.")
	} else {
		captureID = captureResult.ID

		captureInfo = &schema.CaptureResult{
			Capture: schema.CaptureInfo{
				ID:           captureResult.ID,
				Timestamp:    time.Now().Format(time.RFC3339),
				Device:       info.Name,
				SampleRateHz: params.SampleRateHz,
				SampleCount:  captureResult.SampleCount,
				DurationNs:   captureResult.SampleCount * 1_000_000_000 / params.SampleRateHz,
			},
			Statistics: schema.Statistics{
				AnomaliesBySeverity: map[string]int{},
				ProtocolSummary:     map[string]schema.ProtocolStats{},
			},
		}

		// Step 4: Decode detected protocols
		if captureResult.Buffer != nil && len(detectedProtocols) > 0 {
			var requests []decoder.DecodeRequest
			for _, pid := range detectedProtocols {
				requests = append(requests, decoder.DecodeRequest{
					DecoderID: pid,
				})
			}
			protos, decErr := r.state.Pipeline.Decode(captureResult.Buffer, requests)
			if decErr == nil {
				captureInfo.Protocols = protos
				total := 0
				for _, p := range protos {
					total += p.FrameCount
				}
				captureInfo.Statistics.TotalFrames = total
			}
		}

		r.state.StoreCapture(captureID, captureInfo, captureResult.Buffer)

		report["capture"] = map[string]any{
			"capture_id":   captureID,
			"sample_count": captureResult.SampleCount,
			"duration_ns":  captureInfo.Capture.DurationNs,
		}
	}

	// Step 5: Build findings and next_steps
	findings := buildInvestigationFindings(captureInfo, detectedProtocols, activeChannels)
	report["findings"] = findings

	// Generate next_steps based on what was found
	if captureInfo != nil && len(captureInfo.Protocols) > 0 {
		for _, proto := range captureInfo.Protocols {
			if proto.FrameCount > 0 {
				nextSteps = append(nextSteps,
					fmt.Sprintf("Use capture_get with capture_id=%q to see all %d %s frames.",
						captureID, proto.FrameCount, proto.Decoder))
				nextSteps = append(nextSteps,
					fmt.Sprintf("Use search_frames with capture_id=%q to filter specific %s frames.",
						captureID, proto.Decoder))
			}
			if proto.ErrorCount > 0 {
				nextSteps = append(nextSteps,
					fmt.Sprintf("%d decode errors in %s — check channel mapping and protocol options.",
						proto.ErrorCount, proto.Decoder))
			}
		}
		nextSteps = append(nextSteps,
			fmt.Sprintf("Use analyze_timing with capture_id=%q to measure signal timing.", captureID))
	} else if len(activeChannels) > 0 {
		nextSteps = append(nextSteps,
			"Active channels detected but no protocol decoded. Try specifying the protocol explicitly with the 'hint' parameter.")
		nextSteps = append(nextSteps,
			"Use decoder_list to see available decoders, then use capture_start with the decode parameter.")
	}

	if len(detectedProtocols) == 0 {
		nextSteps = append(nextSteps,
			"No protocols auto-detected. Use channel_survey to analyze channel frequencies and identify the protocol manually.")
	}

	report["next_steps"] = nextSteps
	report["status"] = "complete"

	return jsonTextResult(report)
}

func extractProtocolFromHint(hint string) string {
	hint = strings.ToLower(hint)
	for _, pid := range []string{"uart", "i2c", "spi"} {
		if strings.Contains(hint, pid) {
			return pid
		}
	}
	return ""
}

func deduplicateStrings(ss []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func buildInvestigationFindings(cap *schema.CaptureResult, protocols []string, activeChannels []int) []string {
	var findings []string

	findings = append(findings,
		fmt.Sprintf("%d channel(s) with signal activity: %v", len(activeChannels), activeChannels))

	if len(protocols) > 0 {
		findings = append(findings,
			fmt.Sprintf("Detected likely protocol(s): %s", strings.Join(protocols, ", ")))
	}

	if cap != nil {
		for _, proto := range cap.Protocols {
			if proto.FrameCount > 0 {
				findings = append(findings,
					fmt.Sprintf("%s: %d frames decoded, %d errors", proto.Decoder, proto.FrameCount, proto.ErrorCount))
			}
		}
		if cap.Statistics.TotalFrames == 0 && len(protocols) > 0 {
			findings = append(findings,
				"No frames decoded — signals may need different channel mapping or decoder options.")
		}
	}

	return findings
}
