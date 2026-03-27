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
