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
