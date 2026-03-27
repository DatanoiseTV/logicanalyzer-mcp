package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

func (r *ToolRegistry) registerSessionTools() {
	r.Register(Tool{
		Name: "session_list",
		Description: "List capture sessions stored on disk. Sessions group related captures together for " +
			"easy retrieval and comparison. Use this to find previous captures, review historical data, " +
			"or load a capture for replay. Filter by tag to find sessions for a specific project or device.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"limit": propWithDefault("number", "Maximum number of sessions to return, most recent first.", 20),
				"tag":   prop("string", "Filter sessions by tag. Only sessions with this exact tag are returned."),
			},
		},
	}, r.handleSessionList)

	r.Register(Tool{
		Name: "session_get",
		Description: "Get detailed information about a specific session including its captures list, " +
			"tags, notes, and creation time. Use this before loading captures from a session to see " +
			"what data is available.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"session_id": prop("string", "The session ID from session_list."),
			},
			Required: []string{"session_id"},
		},
	}, r.handleSessionGet)

	r.Register(Tool{
		Name: "session_annotate",
		Description: "Add or update notes and tags on a session. Use this to document what you found, " +
			"what the signal is, or what the issue is. Good notes make it easy to find sessions later. " +
			"Tags should be short keywords like \"uart\", \"spi-flash\", \"bugfix-123\", \"good\", \"bad\".",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"session_id": prop("string", "The session ID to annotate."),
				"notes":      prop("string", "Human-readable notes about this session (what was captured, findings, etc)."),
				"tags": map[string]any{
					"type":        "array",
					"description": "Tags to set on the session. Replaces existing tags.",
					"items":       map[string]any{"type": "string"},
				},
			},
			Required: []string{"session_id"},
		},
	}, r.handleSessionAnnotate)

	r.Register(Tool{
		Name: "capture_replay",
		Description: "Load a previously saved capture from a session and make it available for analysis. " +
			"This lets you re-analyze historical data without recapturing from hardware. " +
			"Useful for: testing new decoders on old data, reproducing a bug, or comparing analysis results. " +
			"Returns a new capture_id you can pass to analysis tools like decode, analyze_timing, and search_frames.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"session_id": prop("string", "The session ID containing the capture."),
				"capture_id": prop("string", "The capture ID within the session to load."),
				"decode":     prop("string", "Protocol to decode: \"uart\", \"i2c\", \"spi\", or \"auto\". Omit to use stored decode results."),
				"decode_options": map[string]any{
					"type":        "object",
					"description": "Decoder options to apply.",
				},
			},
			Required: []string{"session_id", "capture_id"},
		},
	}, r.handleCaptureReplay)
}

func (r *ToolRegistry) handleSessionList(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Limit int    `json:"limit"`
		Tag   string `json:"tag"`
	}
	params.Limit = 20
	json.Unmarshal(args, &params) //nolint:errcheck

	sessions, err := r.state.SessionMgr.ListSessions(params.Limit, params.Tag)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}

	if sessions == nil {
		sessions = []*session.Session{}
	}

	return jsonTextResult(map[string]any{
		"count":    len(sessions),
		"sessions": sessions,
	})
}

func (r *ToolRegistry) handleSessionGet(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.SessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}

	sess, err := r.state.SessionMgr.GetSession(params.SessionID)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	return jsonTextResult(sess)
}

func (r *ToolRegistry) handleSessionAnnotate(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		SessionID string   `json:"session_id"`
		Notes     string   `json:"notes"`
		Tags      []string `json:"tags"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.SessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}

	if err := r.state.SessionMgr.Annotate(params.SessionID, params.Notes, params.Tags); err != nil {
		return nil, fmt.Errorf("annotate session: %w", err)
	}

	return textResult(fmt.Sprintf("Session %s annotated successfully.", params.SessionID)), nil
}

func (r *ToolRegistry) handleCaptureReplay(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		SessionID     string         `json:"session_id"`
		CaptureID     string         `json:"capture_id"`
		Decode        string         `json:"decode"`
		DecodeOptions map[string]any `json:"decode_options"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if params.SessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	if params.CaptureID == "" {
		return nil, fmt.Errorf("capture_id is required")
	}

	// Load the capture result from the session
	storedCapture, err := r.state.SessionMgr.LoadCapture(params.SessionID, params.CaptureID)
	if err != nil {
		return nil, fmt.Errorf("load capture from session: %w", err)
	}

	// Generate a new capture ID for the replayed capture
	newCaptureID := fmt.Sprintf("%s_replay", params.CaptureID)

	// Build a new capture result, optionally re-decoding
	newCapture := &schema.CaptureResult{
		Capture:    storedCapture.Capture,
		Protocols:  storedCapture.Protocols,
		Anomalies:  storedCapture.Anomalies,
		Statistics: storedCapture.Statistics,
		Session:    storedCapture.Session,
	}
	newCapture.Capture.ID = newCaptureID

	// If decode is requested and we have a buffer, try to decode
	// (replay doesn't have raw sample data, so we report what we have)
	if params.Decode != "" {
		buf, hasBuf := r.state.GetBuffer(params.CaptureID)
		if hasBuf {
			var requests []decoder.DecodeRequest
			if params.Decode == "auto" {
				suggestions := r.state.Pipeline.AutoDetect(buf)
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
				protos, decErr := r.state.Pipeline.Decode(buf, requests)
				if decErr == nil {
					newCapture.Protocols = protos
				}
			}
		}
	}

	r.state.StoreCapture(newCaptureID, newCapture, nil)

	return jsonTextResult(map[string]any{
		"capture_id":   newCaptureID,
		"status":       "complete",
		"sample_count": storedCapture.Capture.SampleCount,
		"protocols":    len(newCapture.Protocols),
		"source":       fmt.Sprintf("session:%s/capture:%s", params.SessionID, params.CaptureID),
	})
}
