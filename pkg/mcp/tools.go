package mcp

import (
	"encoding/json"
	"fmt"
)

// ToolHandler processes a tool call and returns a result.
type ToolHandler func(args json.RawMessage) (*ToolResult, error)

// ToolRegistry maps tool names to handlers and definitions.
type ToolRegistry struct {
	state    *State
	tools    []Tool
	handlers map[string]ToolHandler
}

// NewToolRegistry creates a registry with all tools registered.
func NewToolRegistry(state *State) *ToolRegistry {
	r := &ToolRegistry{
		state:    state,
		handlers: make(map[string]ToolHandler),
	}
	r.registerDeviceTools()
	r.registerCaptureTools()
	r.registerAnalysisTools()
	r.registerSessionTools()
	r.registerDecoderTools()
	r.registerInvestigateTools()
	return r
}

// Register adds a tool to the registry.
func (r *ToolRegistry) Register(tool Tool, handler ToolHandler) {
	r.tools = append(r.tools, tool)
	r.handlers[tool.Name] = handler
}

// List returns all tool definitions.
func (r *ToolRegistry) List() []Tool {
	return r.tools
}

// Call invokes a tool by name.
func (r *ToolRegistry) Call(name string, args json.RawMessage) (*ToolResult, error) {
	handler, ok := r.handlers[name]
	if !ok {
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
	return handler(args)
}

// textResult creates a simple text result.
func textResult(text string) *ToolResult {
	return &ToolResult{
		Content: []ContentBlock{{Type: "text", Text: text}},
	}
}

// jsonTextResult creates a result with JSON-formatted text.
func jsonTextResult(v any) (*ToolResult, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return textResult(string(data)), nil
}

// prop creates a JSON Schema property.
func prop(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

// propWithDefault creates a JSON Schema property with a default.
func propWithDefault(typ, desc string, def any) map[string]any {
	return map[string]any{"type": typ, "description": desc, "default": def}
}
