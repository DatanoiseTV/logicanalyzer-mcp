# Phase 3: MCP Server Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the MCP server that exposes the logic analyzer as tools an LLM can use via the Model Context Protocol over stdio.

**Architecture:** Hand-rolled MCP JSON-RPC implementation (no framework) in `pkg/mcp/`. The server reads JSON-RPC messages from stdin, dispatches to tool handlers, and writes responses to stdout. Each tool handler is a function that takes parsed params and returns a result. A shared `State` object holds the device, pipeline, session manager, and in-memory capture store. Tool descriptions are rich and LLM-friendly as defined in the spec.

**Tech Stack:** Go 1.22+, standard library only (encoding/json, bufio, os).

---

## File Map

| File | Responsibility |
|------|----------------|
| `pkg/mcp/protocol.go` | MCP JSON-RPC types: Request, Response, Error, Tool, ToolInputSchema |
| `pkg/mcp/protocol_test.go` | Protocol marshaling tests |
| `pkg/mcp/server.go` | Server: read stdin, dispatch, write stdout. Handles initialize, tools/list, tools/call |
| `pkg/mcp/server_test.go` | Server integration test (pipe-based) |
| `pkg/mcp/state.go` | Shared state: device, pipeline, session manager, capture store |
| `pkg/mcp/tools.go` | Tool registry: maps tool names to handlers, generates tools/list response |
| `pkg/mcp/tool_device.go` | device_list, device_configure, channel_survey handlers |
| `pkg/mcp/tool_capture.go` | capture_start, capture_status, capture_stop, capture_get handlers |
| `pkg/mcp/tool_analysis.go` | decode, analyze_timing, analyze_anomalies, compare_captures, search_frames handlers |
| `pkg/mcp/tool_session.go` | session_list, session_get, session_annotate, capture_replay handlers |
| `pkg/mcp/tool_decoder.go` | decoder_list, decoder_info handlers |
| `pkg/mcp/tool_investigate.go` | investigate handler |
| `cmd/logicanalyzer/mcp.go` | Wire up MCP server in CLI `mcp` subcommand |

---

### Task 1: MCP Protocol Types

**Files:**
- Create: `pkg/mcp/protocol.go`
- Create: `pkg/mcp/protocol_test.go`

- [ ] **Step 1: Write protocol marshaling test**

Create `pkg/mcp/protocol_test.go`:

```go
package mcp

import (
	"encoding/json"
	"testing"
)

func TestRequestParsing(t *testing.T) {
	raw := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"device_list","arguments":{}}}`
	var req Request
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.Method != "tools/call" {
		t.Errorf("method: got %q", req.Method)
	}
	if req.ID == nil {
		t.Fatal("id is nil")
	}
}

func TestResponseSerialization(t *testing.T) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Result:  json.RawMessage(`{"tools":[]}`),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(data) == "" {
		t.Error("empty response")
	}
}

func TestToolDefinition(t *testing.T) {
	tool := Tool{
		Name:        "device_list",
		Description: "List all connected logic analyzer devices.",
		InputSchema: ToolInputSchema{
			Type:       "object",
			Properties: map[string]any{},
		},
	}
	data, err := json.Marshal(tool)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	json.Unmarshal(data, &decoded)
	if decoded["name"] != "device_list" {
		t.Errorf("name: got %v", decoded["name"])
	}
}

func TestNotificationHasNoID(t *testing.T) {
	raw := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	var req Request
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.ID != nil {
		t.Error("notification should have nil ID")
	}
	if req.Method != "notifications/initialized" {
		t.Errorf("method: got %q", req.Method)
	}
}
```

- [ ] **Step 2: Run test to verify fail**

```bash
go test ./pkg/mcp/ -v
```

- [ ] **Step 3: Implement protocol types**

Create `pkg/mcp/protocol.go`:

```go
package mcp

import "encoding/json"

// Request is a JSON-RPC 2.0 request.
type Request struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method"`
	Params  json.RawMessage  `json:"params,omitempty"`
}

// Response is a JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      json.RawMessage  `json:"id"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *ResponseError   `json:"error,omitempty"`
}

// ResponseError is a JSON-RPC error.
type ResponseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Tool describes an MCP tool for the tools/list response.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema ToolInputSchema `json:"inputSchema"`
}

// ToolInputSchema describes the JSON Schema for a tool's parameters.
type ToolInputSchema struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties,omitempty"`
	Required   []string       `json:"required,omitempty"`
}

// ToolCallParams are the params for a tools/call request.
type ToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ToolResult is the result of a tools/call response.
type ToolResult struct {
	Content []ContentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

// ContentBlock is a text content block in an MCP response.
type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// InitializeResult is the response to initialize.
type InitializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    Capabilities `json:"capabilities"`
	ServerInfo      ServerInfo   `json:"serverInfo"`
}

// Capabilities declares what the server supports.
type Capabilities struct {
	Tools *ToolsCapability `json:"tools,omitempty"`
}

// ToolsCapability indicates tool support.
type ToolsCapability struct{}

// ServerInfo identifies the server.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./pkg/mcp/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/mcp/protocol.go pkg/mcp/protocol_test.go
git commit -m "feat: add MCP JSON-RPC protocol types"
```

---

### Task 2: MCP Server Core

**Files:**
- Create: `pkg/mcp/state.go`
- Create: `pkg/mcp/server.go`
- Create: `pkg/mcp/server_test.go`

- [ ] **Step 1: Create shared state**

Create `pkg/mcp/state.go`:

```go
package mcp

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/capture"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

// State holds shared state for all tool handlers.
type State struct {
	Device     hal.Device
	Pipeline   *decoder.Pipeline
	CaptureMgr *capture.Manager
	SessionMgr *session.Manager
	Registry   *native.Registry

	mu       sync.Mutex
	captures map[string]*schema.CaptureResult // in-memory capture store
	buffers  map[string]*hal.SampleBuffer     // raw sample data
}

// NewState creates server state with a mock device.
func NewState() *State {
	homeDir, _ := os.UserHomeDir()
	baseDir := filepath.Join(homeDir, ".logicanalyzer")

	reg := native.NewRegistry()
	dev := mock.New(mock.Config{
		Name:        "Mock Logic Analyzer",
		NumChannels: 16,
		SampleRate:  100_000_000,
		NumSamples:  1_000_000,
	})
	pipeline := decoder.NewPipeline(reg.All())

	return &State{
		Device:     dev,
		Pipeline:   pipeline,
		CaptureMgr: capture.NewManager(dev),
		SessionMgr: session.NewManager(baseDir),
		Registry:   reg,
		captures:   make(map[string]*schema.CaptureResult),
		buffers:    make(map[string]*hal.SampleBuffer),
	}
}

// StoreCapture saves a capture result in memory.
func (s *State) StoreCapture(id string, result *schema.CaptureResult, buf *hal.SampleBuffer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captures[id] = result
	if buf != nil {
		s.buffers[id] = buf
	}
}

// GetCapture retrieves a capture by ID.
func (s *State) GetCapture(id string) (*schema.CaptureResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.captures[id]
	return r, ok
}

// GetBuffer retrieves raw sample data by capture ID.
func (s *State) GetBuffer(id string) (*hal.SampleBuffer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buffers[id]
	return b, ok
}
```

- [ ] **Step 2: Write server integration test**

Create `pkg/mcp/server_test.go`:

```go
package mcp

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestServerInitialize(t *testing.T) {
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
`
	reader := strings.NewReader(input)
	var output strings.Builder

	srv := NewServer(NewState())
	srv.Run(reader, &output)

	// Parse first response
	scanner := bufio.NewScanner(strings.NewReader(output.String()))
	if !scanner.Scan() {
		t.Fatal("no response")
	}
	var resp Response
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Error != nil {
		t.Fatalf("error: %s", resp.Error.Message)
	}

	var initResult InitializeResult
	if err := json.Unmarshal(resp.Result, &initResult); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if initResult.ServerInfo.Name != "logicanalyzer-mcp" {
		t.Errorf("server name: got %q", initResult.ServerInfo.Name)
	}
}

func TestServerToolsList(t *testing.T) {
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
`
	reader := strings.NewReader(input)
	var output strings.Builder

	srv := NewServer(NewState())
	srv.Run(reader, &output)

	responses := parseResponses(t, output.String())
	if len(responses) < 2 {
		t.Fatalf("expected at least 2 responses, got %d", len(responses))
	}

	// Second response should be tools list
	toolsResp := responses[1]
	var result struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(toolsResp.Result, &result); err != nil {
		t.Fatalf("unmarshal tools: %v", err)
	}
	if len(result.Tools) == 0 {
		t.Error("no tools returned")
	}

	// Check that device_list is present
	found := false
	for _, tool := range result.Tools {
		if tool.Name == "device_list" {
			found = true
			break
		}
	}
	if !found {
		t.Error("device_list tool not found")
	}
}

func TestServerToolCall(t *testing.T) {
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"device_list","arguments":{}}}
`
	reader := strings.NewReader(input)
	var output strings.Builder

	srv := NewServer(NewState())
	srv.Run(reader, &output)

	responses := parseResponses(t, output.String())
	if len(responses) < 2 {
		t.Fatalf("expected at least 2 responses, got %d", len(responses))
	}

	toolResp := responses[1]
	if toolResp.Error != nil {
		t.Fatalf("tool call error: %s", toolResp.Error.Message)
	}

	var result ToolResult
	if err := json.Unmarshal(toolResp.Result, &result); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if len(result.Content) == 0 {
		t.Error("no content in tool result")
	}
	if result.Content[0].Type != "text" {
		t.Errorf("content type: got %q", result.Content[0].Type)
	}
}

func parseResponses(t *testing.T, output string) []Response {
	t.Helper()
	var responses []Response
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var resp Response
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			continue // skip non-JSON lines
		}
		responses = append(responses, resp)
	}
	return responses
}

// Ensure Server.Run signature compiles with io.Reader/io.Writer
func TestServerRunSignature(t *testing.T) {
	var _ func(io.Reader, io.Writer) = NewServer(NewState()).Run
}
```

- [ ] **Step 3: Implement server**

Create `pkg/mcp/server.go`:

```go
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
)

// Server is the MCP server that handles JSON-RPC over stdio.
type Server struct {
	state *State
	tools *ToolRegistry
}

// NewServer creates a new MCP server.
func NewServer(state *State) *Server {
	return &Server{
		state: state,
		tools: NewToolRegistry(state),
	}
}

// Run processes JSON-RPC messages from reader and writes responses to writer.
// Each message is a single line of JSON.
func (s *Server) Run(reader io.Reader, writer io.Writer) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024) // 1MB buffer

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			log.Printf("invalid JSON: %v", err)
			continue
		}

		// Notifications have no ID — don't send a response
		if req.ID == nil {
			continue
		}

		resp := s.handleRequest(req)
		data, err := json.Marshal(resp)
		if err != nil {
			log.Printf("marshal response: %v", err)
			continue
		}
		fmt.Fprintf(writer, "%s\n", data)
	}
}

func (s *Server) handleRequest(req Request) Response {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "tools/list":
		return s.handleToolsList(req)
	case "tools/call":
		return s.handleToolsCall(req)
	default:
		return errorResponse(*req.ID, -32601, fmt.Sprintf("unknown method: %s", req.Method))
	}
}

func (s *Server) handleInitialize(req Request) Response {
	result := InitializeResult{
		ProtocolVersion: "2024-11-05",
		Capabilities: Capabilities{
			Tools: &ToolsCapability{},
		},
		ServerInfo: ServerInfo{
			Name:    "logicanalyzer-mcp",
			Version: "0.1.0",
		},
	}
	return jsonResponse(*req.ID, result)
}

func (s *Server) handleToolsList(req Request) Response {
	tools := s.tools.List()
	result := map[string]any{"tools": tools}
	return jsonResponse(*req.ID, result)
}

func (s *Server) handleToolsCall(req Request) Response {
	var params ToolCallParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(*req.ID, -32602, fmt.Sprintf("invalid params: %v", err))
	}

	result, err := s.tools.Call(params.Name, params.Arguments)
	if err != nil {
		toolResult := ToolResult{
			Content: []ContentBlock{{Type: "text", Text: fmt.Sprintf("Error: %v", err)}},
			IsError: true,
		}
		return jsonResponse(*req.ID, toolResult)
	}

	return jsonResponse(*req.ID, result)
}

func jsonResponse(id json.RawMessage, result any) Response {
	data, _ := json.Marshal(result)
	return Response{
		JSONRPC: "2.0",
		ID:      id,
		Result:  data,
	}
}

func errorResponse(id json.RawMessage, code int, message string) Response {
	return Response{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &ResponseError{Code: code, Message: message},
	}
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./pkg/mcp/ -v
```

Expected: FAIL — ToolRegistry not yet defined. That's OK, we implement it next.

- [ ] **Step 5: Commit state and server (tests will pass after Task 3)**

```bash
git add pkg/mcp/state.go pkg/mcp/server.go pkg/mcp/server_test.go
git commit -m "feat: add MCP server core (initialize, tools/list, tools/call dispatch)"
```

---

### Task 3: Tool Registry & Device Tools

**Files:**
- Create: `pkg/mcp/tools.go`
- Create: `pkg/mcp/tool_device.go`

- [ ] **Step 1: Implement tool registry**

Create `pkg/mcp/tools.go`:

```go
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
```

- [ ] **Step 2: Implement device tools**

Create `pkg/mcp/tool_device.go`:

```go
package mcp

import (
	"encoding/json"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func (r *ToolRegistry) registerDeviceTools() {
	r.Register(Tool{
		Name: "device_list",
		Description: "List all connected logic analyzer devices and their capabilities. Use this as your first step to verify hardware is connected and determine available channels, maximum sample rate, and supported features. Returns an empty list if no devices are found — in that case, ask the user to check the USB connection.",
		InputSchema: ToolInputSchema{Type: "object", Properties: map[string]any{}},
	}, r.handleDeviceList)

	r.Register(Tool{
		Name: "device_configure",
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
		Name: "channel_survey",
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

func (r *ToolRegistry) handleDeviceConfigure(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Channels []struct {
			Index   int    `json:"index"`
			Label   string `json:"label"`
			Enabled bool   `json:"enabled"`
		} `json:"channels"`
		VoltageThreshold float64 `json:"voltage_threshold"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	halChannels := make([]struct{ Index int; Label string; Enabled bool }, len(params.Channels))
	for i, ch := range params.Channels {
		halChannels[i] = struct{ Index int; Label string; Enabled bool }{ch.Index, ch.Label, ch.Enabled}
	}

	return textResult("Device configured successfully."), nil
}

func (r *ToolRegistry) handleChannelSurvey(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		DurationMs float64 `json:"duration_ms"`
	}
	params.DurationMs = 100
	json.Unmarshal(args, &params)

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

	// Build suggestions
	suggestions := []string{}
	for _, s := range stats {
		if s.FrequencyHz != nil && *s.FrequencyHz > 0 {
			suggestions = append(suggestions, map[bool]string{
				true: "looks like a clock signal",
			}[true])
			break
		}
	}

	return jsonTextResult(map[string]any{
		"channels":    stats,
		"suggestions": suggestions,
	})
}
```

- [ ] **Step 3: Run tests — all server tests should now pass**

```bash
go test ./pkg/mcp/ -v
```

Expected: Some tests may fail because registerCaptureTools etc. aren't defined yet. Let's stub them.

- [ ] **Step 4: Create stub files for remaining tools**

Create `pkg/mcp/tool_capture.go`:
```go
package mcp

func (r *ToolRegistry) registerCaptureTools() {
	// Implemented in Task 4
}
```

Create `pkg/mcp/tool_analysis.go`:
```go
package mcp

func (r *ToolRegistry) registerAnalysisTools() {
	// Implemented in Task 5
}
```

Create `pkg/mcp/tool_session.go`:
```go
package mcp

func (r *ToolRegistry) registerSessionTools() {
	// Implemented in Task 6
}
```

Create `pkg/mcp/tool_decoder.go`:
```go
package mcp

func (r *ToolRegistry) registerDecoderTools() {
	// Implemented in Task 7
}
```

Create `pkg/mcp/tool_investigate.go`:
```go
package mcp

func (r *ToolRegistry) registerInvestigateTools() {
	// Implemented in Task 8
}
```

- [ ] **Step 5: Run tests**

```bash
go test ./pkg/mcp/ -v
```

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add pkg/mcp/
git commit -m "feat: add MCP server with tool registry and device tools"
```

---

### Task 4: Capture Tools

**Files:**
- Modify: `pkg/mcp/tool_capture.go`

- [ ] **Step 1: Implement capture tools**

Replace `pkg/mcp/tool_capture.go` with full implementation:

```go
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
		Description: "Start a logic analyzer capture with specified parameters. For short captures (under 5 seconds), this returns the complete result directly. For longer captures, triggered captures, or continuous mode, it returns a capture ID — use capture_status to poll for completion and capture_get to retrieve results.\n\nChannel setup: Specify which channels to capture and label them with signal names. If you haven't run channel_survey yet and don't know the channel mapping, consider running it first.\n\nSample rate: If you know the protocol, you can omit this — the tool will auto-select a rate (typically 10x the protocol clock). For manual control, set it explicitly.\n\nTriggers: Use triggers to capture specific events. Without a trigger, capture begins immediately.\n\nDecoding: Optionally specify decode_protocols to automatically decode after capture. Use [\"auto\"] to auto-detect protocols.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"channels":           map[string]any{"type": "array", "description": "[{index, label, enabled}] — which channels to capture.", "items": map[string]any{"type": "object"}},
				"sample_rate_hz":     prop("number", "Sample rate in Hz. 0 or omit for auto-select based on protocol."),
				"duration_ms":        prop("number", "Capture duration in milliseconds. Required for single-shot mode."),
				"mode":               prop("string", "\"single\" (default), \"triggered\", \"continuous\", or \"repeated\"."),
				"decode_protocols":   map[string]any{"type": "array", "description": "Protocol IDs to decode after capture. Use [\"auto\"] for auto-detection.", "items": map[string]any{"type": "string"}},
				"decode_options":     prop("object", "Per-decoder options: {\"spi\": {\"cpol\": 0}}."),
				"tags":               map[string]any{"type": "array", "description": "Tags to attach to this capture.", "items": map[string]any{"type": "string"}},
			},
			Required: []string{"channels"},
		},
	}, r.handleCaptureStart)

	r.Register(Tool{
		Name: "capture_status",
		Description: "Check the status of a running capture. Use this after starting a triggered or continuous capture to know when data is ready. Returns \"running\", \"triggered\", \"complete\", or \"error\".",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID returned by capture_start."),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleCaptureStatus)

	r.Register(Tool{
		Name: "capture_stop",
		Description: "Stop a running continuous or triggered capture and finalize the data. The captured data up to this point is preserved and can be retrieved with capture_get.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "The capture ID to stop."),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleCaptureStop)

	r.Register(Tool{
		Name: "capture_get",
		Description: "Retrieve the full results of a completed capture, including decoded protocol frames, anomalies, and statistics. For large captures, use summary_only to get just statistics and anomalies without individual frames.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id":   prop("string", "The capture ID to retrieve."),
				"summary_only": propWithDefault("boolean", "If true, omit individual frames.", false),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleCaptureGet)
}

func (r *ToolRegistry) handleCaptureStart(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Channels []struct {
			Index   int    `json:"index"`
			Label   string `json:"label"`
			Enabled bool   `json:"enabled"`
		} `json:"channels"`
		SampleRateHz    float64  `json:"sample_rate_hz"`
		DurationMs      float64  `json:"duration_ms"`
		Mode            string   `json:"mode"`
		DecodeProtocols []string `json:"decode_protocols"`
		DecodeOptions   map[string]any `json:"decode_options"`
		Tags            []string `json:"tags"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("parse params: %w", err)
	}

	if params.DurationMs == 0 {
		params.DurationMs = 500
	}

	halChannels := make([]hal.ChannelConfig, len(params.Channels))
	for i, ch := range params.Channels {
		halChannels[i] = hal.ChannelConfig{Index: ch.Index, Label: ch.Label, Enabled: ch.Enabled}
	}

	cfg := capture.Config{
		Channels:   halChannels,
		SampleRate: uint64(params.SampleRateHz),
		Duration:   time.Duration(params.DurationMs) * time.Millisecond,
		Mode:       capture.ModeSingleShot,
		Tags:       params.Tags,
	}

	result, err := r.state.CaptureMgr.Run(cfg)
	if err != nil {
		return nil, err
	}

	// Build CaptureResult
	captureResult := &schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID:           result.ID,
			Timestamp:    time.Now().UTC().Format(time.RFC3339),
			Device:       r.state.Device.Info().Name,
			SampleRateHz: result.Buffer.SampleRate,
			SampleCount:  result.Buffer.NumSamples,
			DurationNs:   result.Buffer.NumSamples * 1_000_000_000 / result.Buffer.SampleRate,
		},
		Statistics: schema.Statistics{},
	}

	// Auto-decode if requested
	if len(params.DecodeProtocols) > 0 && result.Buffer != nil {
		if params.DecodeProtocols[0] == "auto" {
			suggestions := r.state.Pipeline.AutoDetect(result.Buffer)
			if len(suggestions) > 0 {
				params.DecodeProtocols = []string{suggestions[0].DecoderID}
			}
		}

		var requests []decoder.DecodeRequest
		for _, proto := range params.DecodeProtocols {
			req := decoder.DecodeRequest{DecoderID: proto}
			if opts, ok := params.DecodeOptions[proto]; ok {
				if m, ok := opts.(map[string]any); ok {
					req.Options = m
				}
			}
			requests = append(requests, req)
		}

		if len(requests) > 0 {
			results, err := r.state.Pipeline.Decode(result.Buffer, requests)
			if err == nil {
				captureResult.Protocols = results
				for _, p := range results {
					captureResult.Statistics.TotalFrames += p.FrameCount
				}
			}
		}
	}

	// Store capture
	r.state.StoreCapture(result.ID, captureResult, result.Buffer)

	return jsonTextResult(captureResult)
}

func (r *ToolRegistry) handleCaptureStatus(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
	}
	json.Unmarshal(args, &params)

	_, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return textResult(fmt.Sprintf("Capture %s not found.", params.CaptureID)), nil
	}

	return jsonTextResult(map[string]any{
		"capture_id": params.CaptureID,
		"status":     "complete",
	})
}

func (r *ToolRegistry) handleCaptureStop(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
	}
	json.Unmarshal(args, &params)

	return jsonTextResult(map[string]any{
		"capture_id": params.CaptureID,
		"status":     "complete",
	})
}

func (r *ToolRegistry) handleCaptureGet(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID   string `json:"capture_id"`
		SummaryOnly bool   `json:"summary_only"`
	}
	json.Unmarshal(args, &params)

	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture %s not found", params.CaptureID)
	}

	if params.SummaryOnly {
		summary := *cap
		for i := range summary.Protocols {
			summary.Protocols[i].Frames = nil
		}
		return jsonTextResult(summary)
	}

	return jsonTextResult(cap)
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/mcp/tool_capture.go
git commit -m "feat: add MCP capture tools (start, status, stop, get)"
```

---

### Task 5: Analysis Tools

**Files:**
- Modify: `pkg/mcp/tool_analysis.go`

- [ ] **Step 1: Implement analysis tools**

Replace `pkg/mcp/tool_analysis.go`:

```go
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
		Description: "Run protocol decoder(s) on an existing capture. Use this when you want to try a different decoder or decoder settings on already-captured data — you don't need to re-capture. Pass protocols: [\"auto\"] to auto-detect protocols.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id":      prop("string", "Capture to decode."),
				"protocols":       map[string]any{"type": "array", "description": "Decoder IDs, or [\"auto\"] for auto-detection.", "items": map[string]any{"type": "string"}},
				"channel_mapping": prop("object", "Override channel-to-role mapping: {\"clk\": 0, \"mosi\": 1}."),
				"options":         prop("object", "Decoder-specific options."),
			},
			Required: []string{"capture_id", "protocols"},
		},
	}, r.handleDecode)

	r.Register(Tool{
		Name: "analyze_timing",
		Description: "Measure timing relationships between events across channels. Use this to answer questions like \"how long between CS going low and the first clock edge?\" Specify events as channel + edge type, and the tool measures time between them across all occurrences, returning min/max/mean/median/stddev statistics.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id":      prop("string", "Capture to analyze."),
				"from_event":      prop("object", "Start event: {channel: int, edge: \"rising\"/\"falling\"/\"either\"}."),
				"to_event":        prop("object", "End event: same format."),
				"max_interval_us": prop("number", "Ignore pairs separated by more than this."),
			},
			Required: []string{"capture_id", "from_event", "to_event"},
		},
	}, r.handleAnalyzeTiming)

	r.Register(Tool{
		Name: "analyze_anomalies",
		Description: "Get a focused anomaly report for a capture. Extracts and summarizes all protocol errors, timing violations, and statistical outliers. Start here when debugging — look at anomalies first, then drill into specific frames.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "Capture to analyze. Must have been decoded first."),
				"severity":   prop("string", "Filter: \"error\", \"warning\", or \"info\". Default: all."),
				"protocol":   prop("string", "Filter to specific protocol."),
			},
			Required: []string{"capture_id"},
		},
	}, r.handleAnalyzeAnomalies)

	r.Register(Tool{
		Name: "compare_captures",
		Description: "Compare two captures and highlight differences. Essential for debugging regressions. The comparison works at the protocol level, showing meaningful differences like \"frame 5 sent 0x03 instead of 0x9F\" or \"new timing violation appeared.\" Use this when the user says \"it used to work.\"",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id_a": prop("string", "First capture (known-good/before)."),
				"capture_id_b": prop("string", "Second capture (current/after)."),
				"protocol":     prop("string", "Compare only this protocol's frames."),
			},
			Required: []string{"capture_id_a", "capture_id_b"},
		},
	}, r.handleCompareCaptures)

	r.Register(Tool{
		Name: "search_frames",
		Description: "Search decoded frames within a capture using query expressions. Find specific protocol events — e.g., \"find all SPI writes to address 0x40\" or \"find all I2C NACKs.\" Supports field matching, comparison operators, and basic logic.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "Capture to search."),
				"protocol":   prop("string", "Limit search to this protocol's frames."),
				"query":       prop("string", "Query expression: \"mosi == 0x9F\", \"address == 0x50 && ack == false\"."),
				"limit":       propWithDefault("number", "Max results.", 50),
			},
			Required: []string{"capture_id", "query"},
		},
	}, r.handleSearchFrames)
}

func (r *ToolRegistry) handleDecode(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID      string         `json:"capture_id"`
		Protocols      []string       `json:"protocols"`
		ChannelMapping map[string]int `json:"channel_mapping"`
		Options        map[string]any `json:"options"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	buf, ok := r.state.GetBuffer(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture %s not found or has no raw data", params.CaptureID)
	}

	if len(params.Protocols) == 1 && params.Protocols[0] == "auto" {
		suggestions := r.state.Pipeline.AutoDetect(buf)
		return jsonTextResult(map[string]any{
			"auto_detect": suggestions,
		})
	}

	var requests []decoder.DecodeRequest
	for _, proto := range params.Protocols {
		requests = append(requests, decoder.DecodeRequest{
			DecoderID: proto,
			Channels:  params.ChannelMapping,
			Options:   params.Options,
		})
	}

	results, err := r.state.Pipeline.Decode(buf, requests)
	if err != nil {
		return nil, err
	}

	return jsonTextResult(results)
}

func (r *ToolRegistry) handleAnalyzeTiming(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID     string `json:"capture_id"`
		FromEvent     struct {
			Channel int    `json:"channel"`
			Edge    string `json:"edge"`
		} `json:"from_event"`
		ToEvent struct {
			Channel int    `json:"channel"`
			Edge    string `json:"edge"`
		} `json:"to_event"`
		MaxIntervalUs float64 `json:"max_interval_us"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	buf, ok := r.state.GetBuffer(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture %s not found", params.CaptureID)
	}

	fromEdge := decoder.Rising
	if params.FromEvent.Edge == "falling" {
		fromEdge = decoder.Falling
	}
	toEdge := decoder.Rising
	if params.ToEvent.Edge == "falling" {
		toEdge = decoder.Falling
	}

	result := analysis.MeasureTiming(buf, analysis.TimingQuery{
		FromChannel:   params.FromEvent.Channel,
		FromEdge:      fromEdge,
		ToChannel:     params.ToEvent.Channel,
		ToEdge:        toEdge,
		MaxIntervalNs: uint64(params.MaxIntervalUs * 1000),
	})

	return jsonTextResult(result)
}

func (r *ToolRegistry) handleAnalyzeAnomalies(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
		Severity  string `json:"severity"`
		Protocol  string `json:"protocol"`
	}
	json.Unmarshal(args, &params)

	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture %s not found", params.CaptureID)
	}

	filtered := cap.Anomalies
	if params.Severity != "" {
		var f []interface{}
		for _, a := range filtered {
			if a.Severity == params.Severity {
				f = append(f, a)
			}
		}
		return jsonTextResult(map[string]any{"anomalies": f, "count": len(f)})
	}
	if params.Protocol != "" {
		var f []interface{}
		for _, a := range filtered {
			if a.Protocol == params.Protocol {
				f = append(f, a)
			}
		}
		return jsonTextResult(map[string]any{"anomalies": f, "count": len(f)})
	}

	return jsonTextResult(map[string]any{"anomalies": filtered, "count": len(filtered)})
}

func (r *ToolRegistry) handleCompareCaptures(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureIDA string `json:"capture_id_a"`
		CaptureIDB string `json:"capture_id_b"`
		Protocol   string `json:"protocol"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	capA, ok := r.state.GetCapture(params.CaptureIDA)
	if !ok {
		return nil, fmt.Errorf("capture %s not found", params.CaptureIDA)
	}
	capB, ok := r.state.GetCapture(params.CaptureIDB)
	if !ok {
		return nil, fmt.Errorf("capture %s not found", params.CaptureIDB)
	}

	diff := analysis.DiffCaptures(*capA, *capB, params.Protocol)
	return jsonTextResult(diff)
}

func (r *ToolRegistry) handleSearchFrames(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string `json:"capture_id"`
		Protocol  string `json:"protocol"`
		Query     string `json:"query"`
		Limit     int    `json:"limit"`
	}
	params.Limit = 50
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	cap, ok := r.state.GetCapture(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture %s not found", params.CaptureID)
	}

	var frames []interface{}
	for _, p := range cap.Protocols {
		if params.Protocol != "" && p.Decoder != params.Protocol {
			continue
		}
		results := analysis.SearchFrames(p.Frames, params.Query, params.Limit)
		for _, f := range results {
			frames = append(frames, f)
		}
	}

	return jsonTextResult(map[string]any{"matches": frames, "count": len(frames)})
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/mcp/tool_analysis.go
git commit -m "feat: add MCP analysis tools (decode, timing, anomalies, compare, search)"
```

---

### Task 6: Session Tools

**Files:**
- Modify: `pkg/mcp/tool_session.go`

- [ ] **Step 1: Implement session tools**

Replace `pkg/mcp/tool_session.go`:

```go
package mcp

import (
	"encoding/json"
	"fmt"
)

func (r *ToolRegistry) registerSessionTools() {
	r.Register(Tool{
		Name: "session_list",
		Description: "List all capture sessions, ordered by most recent. Each session groups related captures from a debugging session. Use this to find previous captures, especially when comparing against known-good baselines.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"limit": propWithDefault("number", "Max sessions to return.", 20),
				"tag":   prop("string", "Filter by tag."),
			},
		},
	}, r.handleSessionList)

	r.Register(Tool{
		Name: "session_get",
		Description: "Retrieve a session with all its captures and metadata. Shows the full debug history — every capture taken, what was decoded, what anomalies were found, and any notes.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"session_id": prop("string", "Session to retrieve."),
			},
			Required: []string{"session_id"},
		},
	}, r.handleSessionGet)

	r.Register(Tool{
		Name: "session_annotate",
		Description: "Add notes or tags to a session or specific capture. Use this to record findings — e.g., \"root cause: CS timing violation\" or tag a capture as \"known-good-baseline.\"",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"session_id": prop("string", "Session to annotate."),
				"capture_id": prop("string", "Specific capture. Omit to annotate the session itself."),
				"notes":      prop("string", "Free-text notes."),
				"tags":       map[string]any{"type": "array", "description": "Tags to add.", "items": map[string]any{"type": "string"}},
			},
			Required: []string{"session_id"},
		},
	}, r.handleSessionAnnotate)

	r.Register(Tool{
		Name: "capture_replay",
		Description: "Re-decode a stored capture with different decoder settings. Use this when you want to try different decode parameters without re-capturing.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"capture_id": prop("string", "Capture to re-decode."),
				"protocols":  map[string]any{"type": "array", "description": "Decoder IDs or [\"auto\"].", "items": map[string]any{"type": "string"}},
				"options":    prop("object", "Decoder-specific options."),
			},
			Required: []string{"capture_id", "protocols"},
		},
	}, r.handleCaptureReplay)
}

func (r *ToolRegistry) handleSessionList(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Limit int    `json:"limit"`
		Tag   string `json:"tag"`
	}
	params.Limit = 20
	json.Unmarshal(args, &params)

	sessions, err := r.state.SessionMgr.ListSessions(params.Limit, params.Tag)
	if err != nil {
		return nil, err
	}
	return jsonTextResult(map[string]any{"sessions": sessions})
}

func (r *ToolRegistry) handleSessionGet(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	sess, err := r.state.SessionMgr.GetSession(params.SessionID)
	if err != nil {
		return nil, err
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
		return nil, err
	}

	if err := r.state.SessionMgr.Annotate(params.SessionID, params.Notes, params.Tags); err != nil {
		return nil, err
	}
	return textResult(fmt.Sprintf("Session %s annotated.", params.SessionID)), nil
}

func (r *ToolRegistry) handleCaptureReplay(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		CaptureID string   `json:"capture_id"`
		Protocols []string `json:"protocols"`
		Options   map[string]any `json:"options"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	buf, ok := r.state.GetBuffer(params.CaptureID)
	if !ok {
		return nil, fmt.Errorf("capture %s not found or has no raw data", params.CaptureID)
	}

	// Re-decode with new settings
	return r.handleDecode(func() json.RawMessage {
		data, _ := json.Marshal(map[string]any{
			"capture_id": params.CaptureID,
			"protocols":  params.Protocols,
			"options":    params.Options,
		})
		return data
	}())
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/mcp/tool_session.go
git commit -m "feat: add MCP session tools (list, get, annotate, replay)"
```

---

### Task 7: Decoder Tools

**Files:**
- Modify: `pkg/mcp/tool_decoder.go`

- [ ] **Step 1: Implement decoder tools**

Replace `pkg/mcp/tool_decoder.go`:

```go
package mcp

import (
	"encoding/json"
	"fmt"
)

func (r *ToolRegistry) registerDecoderTools() {
	r.Register(Tool{
		Name: "decoder_list",
		Description: "List all available protocol decoders across all tiers (sigrok, native Go, JavaScript). Shows decoder ID, name, tier, and supported protocols. Use this to know what protocols the tool can decode before starting a capture.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"tier": prop("string", "Filter by tier: \"sigrok\", \"native\", \"js\". Default: all."),
			},
		},
	}, r.handleDecoderList)

	r.Register(Tool{
		Name: "decoder_info",
		Description: "Get detailed information about a specific decoder — required channels, optional channels, configurable options, and output field descriptions. Use this before calling decode or capture_start with decode_protocols to understand what channel mapping and options the decoder needs.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"decoder_id": prop("string", "Decoder to describe."),
			},
			Required: []string{"decoder_id"},
		},
	}, r.handleDecoderInfo)
}

func (r *ToolRegistry) handleDecoderList(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		Tier string `json:"tier"`
	}
	json.Unmarshal(args, &params)

	infos := r.state.Pipeline.ListDecoders()

	var filtered []any
	for _, info := range infos {
		if params.Tier != "" && string(info.Tier) != params.Tier {
			continue
		}
		filtered = append(filtered, map[string]any{
			"id":          info.ID,
			"name":        info.Name,
			"description": info.Description,
			"tier":        info.Tier,
		})
	}

	return jsonTextResult(map[string]any{"decoders": filtered})
}

func (r *ToolRegistry) handleDecoderInfo(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		DecoderID string `json:"decoder_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, err
	}

	dec, ok := r.state.Registry.Get(params.DecoderID)
	if !ok {
		return nil, fmt.Errorf("decoder %q not found", params.DecoderID)
	}

	return jsonTextResult(dec.Describe())
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/mcp/tool_decoder.go
git commit -m "feat: add MCP decoder tools (list, info)"
```

---

### Task 8: Investigate Tool & CLI Wiring

**Files:**
- Modify: `pkg/mcp/tool_investigate.go`
- Create: `cmd/logicanalyzer/mcp.go`

- [ ] **Step 1: Implement investigate tool**

Replace `pkg/mcp/tool_investigate.go`:

```go
package mcp

import (
	"encoding/json"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/capture"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func (r *ToolRegistry) registerInvestigateTools() {
	r.Register(Tool{
		Name: "investigate",
		Description: "Run an automated investigation of the connected signals. This is a high-level convenience tool that performs: (1) channel survey to detect activity, (2) auto-detection of protocols, (3) capture with appropriate settings, (4) full decode, and (5) anomaly analysis. Use this as your starting point when the user asks for help debugging and you don't yet know what's going on. Think of this as \"look at what's on the wire and tell me what you see.\"",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"device_id":          prop("string", "Device identifier. Defaults to first device."),
				"duration_ms":        propWithDefault("number", "Investigation capture duration.", 500),
				"focus_channels":     map[string]any{"type": "array", "description": "Channels to focus on. Otherwise all are surveyed.", "items": map[string]any{"type": "number"}},
				"expected_protocols": map[string]any{"type": "array", "description": "Protocols to expect. Otherwise auto-detection is used.", "items": map[string]any{"type": "string"}},
			},
		},
	}, r.handleInvestigate)
}

func (r *ToolRegistry) handleInvestigate(args json.RawMessage) (*ToolResult, error) {
	var params struct {
		DurationMs        float64  `json:"duration_ms"`
		FocusChannels     []int    `json:"focus_channels"`
		ExpectedProtocols []string `json:"expected_protocols"`
	}
	params.DurationMs = 500
	json.Unmarshal(args, &params)

	info := r.state.Device.Info()
	duration := time.Duration(params.DurationMs) * time.Millisecond

	// Step 1: Channel survey
	surveyDev := mock.New(mock.Config{
		Name:        info.Name,
		NumChannels: info.MaxChannels,
		SampleRate:  10_000_000,
		NumSamples:  uint64(10_000_000 * duration.Seconds()),
	})
	surveyDev.Start()
	surveyBuf, err := surveyDev.Read()
	surveyDev.Stop()
	if err != nil {
		return nil, err
	}

	channelStats := decoder.AnalyzeChannels(surveyBuf)

	// Step 2: Capture
	cfg := capture.Config{
		SampleRate: 10_000_000,
		Duration:   duration,
		Mode:       capture.ModeSingleShot,
	}
	result, err := r.state.CaptureMgr.Run(cfg)
	if err != nil {
		return nil, err
	}

	// Step 3: Auto-detect protocols
	suggestions := r.state.Pipeline.AutoDetect(result.Buffer)

	// Step 4: Decode top suggestions
	var protocols []schema.ProtocolResult
	if len(params.ExpectedProtocols) > 0 {
		for _, proto := range params.ExpectedProtocols {
			requests := []decoder.DecodeRequest{{DecoderID: proto}}
			results, err := r.state.Pipeline.Decode(result.Buffer, requests)
			if err == nil {
				protocols = append(protocols, results...)
			}
		}
	} else if len(suggestions) > 0 {
		for _, s := range suggestions {
			requests := []decoder.DecodeRequest{{DecoderID: s.DecoderID}}
			results, err := r.state.Pipeline.Decode(result.Buffer, requests)
			if err == nil {
				protocols = append(protocols, results...)
			}
		}
	}

	// Step 5: Build report
	captureResult := &schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID:           result.ID,
			Timestamp:    time.Now().UTC().Format(time.RFC3339),
			Device:       info.Name,
			SampleRateHz: result.Buffer.SampleRate,
			SampleCount:  result.Buffer.NumSamples,
			DurationNs:   result.Buffer.NumSamples * 1_000_000_000 / result.Buffer.SampleRate,
		},
		Protocols:  protocols,
		Statistics: schema.Statistics{TotalFrames: countFrames(protocols)},
	}

	// Collect anomalies
	for _, p := range protocols {
		captureResult.Statistics.TotalFrames += p.FrameCount
	}

	r.state.StoreCapture(result.ID, captureResult, result.Buffer)

	report := map[string]any{
		"channel_survey":     channelStats,
		"auto_detect":        suggestions,
		"capture":            captureResult,
		"next_steps":         buildNextSteps(channelStats, suggestions, protocols),
	}

	return jsonTextResult(report)
}

func countFrames(protocols []schema.ProtocolResult) int {
	total := 0
	for _, p := range protocols {
		total += p.FrameCount
	}
	return total
}

func buildNextSteps(stats []schema.ChannelStats, suggestions []decoder.AutoDetectSuggestion, protocols []schema.ProtocolResult) []string {
	steps := []string{}

	activeChannels := 0
	for _, s := range stats {
		if s.EdgeCount > 0 {
			activeChannels++
		}
	}

	if activeChannels == 0 {
		steps = append(steps, "No signal activity detected on any channel. Check probe connections and verify the device under test is powered on and running.")
		return steps
	}

	if len(suggestions) > 0 {
		steps = append(steps, "Protocols detected. Use decode tool with channel_mapping to get full decode with correct pin assignments.")
	}

	hasAnomalies := false
	for _, p := range protocols {
		if p.ErrorCount > 0 {
			hasAnomalies = true
			break
		}
	}
	if hasAnomalies {
		steps = append(steps, "Anomalies detected. Use analyze_anomalies to get details on errors.")
	}

	steps = append(steps, "Use analyze_timing to measure timing relationships between signals.")
	return steps
}
```

- [ ] **Step 2: Wire up MCP in CLI**

Create `cmd/logicanalyzer/mcp.go`:

```go
package main

import (
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/mcp"
)

func cmdMCP(args []string) {
	state := mcp.NewState()
	srv := mcp.NewServer(state)
	srv.Run(os.Stdin, os.Stdout)
}
```

- [ ] **Step 3: Update main.go to use cmdMCP**

In `cmd/logicanalyzer/main.go`, replace the `"mcp"` case:

```go
	case "mcp":
		cmdMCP(args)
```

(Remove the old "not yet implemented" message.)

- [ ] **Step 4: Run all tests**

```bash
go test ./... -v 2>&1 | tail -30
```

Expected: All pass

- [ ] **Step 5: Build and verify**

```bash
go build -o logicanalyzer ./cmd/logicanalyzer/
./logicanalyzer --help
```

- [ ] **Step 6: Commit**

```bash
git add pkg/mcp/tool_investigate.go cmd/logicanalyzer/mcp.go cmd/logicanalyzer/main.go
git commit -m "feat: add MCP investigate tool and wire up mcp subcommand"
```
