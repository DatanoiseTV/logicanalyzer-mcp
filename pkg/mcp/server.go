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
