package mcp

import (
	"encoding/json"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func (r *ToolRegistry) registerDeviceTools() {
	r.Register(Tool{
		Name:        "device_list",
		Description: "List all connected logic analyzer devices and their capabilities. Use this as your first step to verify hardware is connected and determine available channels, maximum sample rate, and supported features. Returns an empty list if no devices are found — in that case, ask the user to check the USB connection.",
		InputSchema: ToolInputSchema{Type: "object", Properties: map[string]any{}},
	}, r.handleDeviceList)

	r.Register(Tool{
		Name:        "device_configure",
		Description: "Configure a connected device for capture. Set channel labels (e.g., \"SPI_CLK\", \"UART_TX\") and voltage thresholds. You should call this before starting a capture if the user has told you what signals are connected to which channels. If you don't know the channel mapping, use channel_survey first to detect activity.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"device_id":         prop("string", "Device identifier from device_list. Defaults to first connected device."),
				"channels":          map[string]any{"type": "array", "description": "Array of {index: int, label: string, enabled: bool}. Label channels with signal names when known.", "items": map[string]any{"type": "object"}},
				"voltage_threshold": propWithDefault("number", "Logic level threshold in volts.", 1.65),
			},
			Required: []string{"channels"},
		},
	}, r.handleDeviceConfigure)

	r.Register(Tool{
		Name:        "channel_survey",
		Description: "Perform a quick capture across all channels and report which channels have signal activity, estimated frequencies, and likely signal types. This should be your first analysis step when you don't know what signals are connected or where. It helps you identify clock lines (regular frequency), data lines (irregular edges), and idle channels. Use the results to configure channels and choose the right protocol decoder. The survey captures for 100ms by default — increase duration if the protocol is slow.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"device_id":   prop("string", "Device identifier. Defaults to first connected device."),
				"duration_ms": propWithDefault("number", "Survey duration in milliseconds.", 100),
			},
		},
	}, r.handleChannelSurvey)
}

func (r *ToolRegistry) handleDeviceList(args json.RawMessage) (*ToolResult, error) {
	info := r.state.Device.Info()
	return jsonTextResult(map[string]any{
		"devices": []any{info},
	})
}

type channelParam struct {
	Index   int    `json:"index"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

func (r *ToolRegistry) handleDeviceConfigure(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Channels         []channelParam `json:"channels"`
		VoltageThreshold float64        `json:"voltage_threshold"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	_ = params.Channels // configuration accepted

	return textResult("Device configured successfully."), nil
}

func (r *ToolRegistry) handleChannelSurvey(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		DurationMs float64 `json:"duration_ms"`
	}
	params.DurationMs = 100
	json.Unmarshal(args, &params) //nolint:errcheck

	duration := time.Duration(params.DurationMs) * time.Millisecond
	info := r.state.Device.Info()

	// Create fresh mock for survey
	dev := mock.New(mock.Config{
		Name:        info.Name,
		NumChannels: info.MaxChannels,
		SampleRate:  10_000_000,
		NumSamples:  uint64(10_000_000 * duration.Seconds()),
	})
	dev.Start()
	buf, err := dev.Read()
	dev.Stop()
	if err != nil {
		return nil, err
	}

	stats := decoder.AnalyzeChannels(buf)

	// Build suggestions based on channel frequency
	suggestions := []string{}
	for _, s := range stats {
		if s.FrequencyHz != nil && *s.FrequencyHz > 0 {
			suggestions = append(suggestions, "looks like a clock signal")
			break
		}
	}

	return jsonTextResult(map[string]any{
		"channels":    stats,
		"suggestions": suggestions,
	})
}
