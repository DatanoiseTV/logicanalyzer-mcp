package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/js"
)

func (r *ToolRegistry) registerDecoderTools() {
	r.Register(Tool{
		Name: "decoder_list",
		Description: "List all available protocol decoders with their IDs, names, and tier (native/sigrok/js). " +
			"Use this to see what decoders are available before calling decode or capture_start with a decode option. " +
			"Each decoder has an ID you pass to the decode tool, required channel roles (e.g. \"tx\", \"rx\" for UART), " +
			"and configurable options (e.g. baud rate for UART).",
		InputSchema: ToolInputSchema{
			Type:       "object",
			Properties: map[string]any{},
		},
	}, r.handleDecoderList)

	r.Register(Tool{
		Name: "decoder_install",
		Description: "Load a JavaScript protocol decoder from a file path or inline source code. Use this to add custom decoders for proprietary or uncommon protocols. The decoder must export the standard decoder interface (id, name, requiredChannels, decode function). Once installed, the decoder appears in decoder_list and can be used like any built-in decoder.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"file_path": prop("string", "Path to a .js decoder file."),
				"source":    prop("string", "Inline JavaScript source. Provide either file_path or source."),
			},
		},
	}, r.handleDecoderInstall)

	r.Register(Tool{
		Name: "decoder_info",
		Description: "Get detailed information about a specific decoder including all required and optional channel roles, " +
			"configurable options with types and defaults, and a full description. " +
			"Use this before calling decode to understand how to configure the channel mapping and options for a protocol.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"decoder_id": prop("string", "The decoder ID from decoder_list (e.g. \"uart\", \"i2c\", \"spi\")."),
			},
			Required: []string{"decoder_id"},
		},
	}, r.handleDecoderInfo)
}

func (r *ToolRegistry) handleDecoderList(args json.RawMessage) (*ToolResult, error) {
	infos := r.state.Pipeline.ListDecoders()

	// Sort by ID for stable output
	sort.Slice(infos, func(i, j int) bool {
		return infos[i].ID < infos[j].ID
	})

	// Build a summary list
	type decoderSummary struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Tier        string `json:"tier"`
	}

	summaries := make([]decoderSummary, len(infos))
	for i, info := range infos {
		summaries[i] = decoderSummary{
			ID:          info.ID,
			Name:        info.Name,
			Description: info.Description,
			Tier:        string(info.Tier),
		}
	}

	return jsonTextResult(map[string]any{
		"count":    len(summaries),
		"decoders": summaries,
	})
}

func (r *ToolRegistry) handleDecoderInstall(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		FilePath string `json:"file_path"`
		Source   string `json:"source"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}

	source := params.Source
	if params.FilePath != "" {
		data, err := os.ReadFile(params.FilePath)
		if err != nil {
			return nil, fmt.Errorf("reading decoder file: %w", err)
		}
		source = string(data)
	}
	if source == "" {
		return nil, fmt.Errorf("provide either file_path or source")
	}

	dec, err := js.LoadDecoder("user_decoder", source)
	if err != nil {
		return nil, fmt.Errorf("loading decoder: %w", err)
	}

	r.state.Pipeline.AddDecoder(dec)

	info := dec.Describe()
	return jsonTextResult(map[string]any{
		"installed": true,
		"decoder":   info,
	})
}

func (r *ToolRegistry) handleDecoderInfo(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		DecoderID string `json:"decoder_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.DecoderID == "" {
		return nil, fmt.Errorf("decoder_id is required")
	}

	dec, ok := r.state.Registry.Get(params.DecoderID)
	if !ok {
		return nil, fmt.Errorf("decoder not found: %s (use decoder_list to see available decoders)", params.DecoderID)
	}

	info := dec.Describe()
	return jsonTextResult(info)
}
