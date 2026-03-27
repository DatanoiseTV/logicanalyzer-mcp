package main

import (
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/mcp"
)

// cmdMCP starts the MCP server on stdin/stdout.
func cmdMCP(args []string) {
	// Check for help flag
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			fmt.Fprintln(os.Stderr, "Usage: logicanalyzer mcp")
			fmt.Fprintln(os.Stderr, "")
			fmt.Fprintln(os.Stderr, "Start the MCP (Model Context Protocol) server on stdin/stdout.")
			fmt.Fprintln(os.Stderr, "Used by LLM clients to control the logic analyzer via tool calls.")
			fmt.Fprintln(os.Stderr, "")
			fmt.Fprintln(os.Stderr, "The server reads JSON-RPC 2.0 messages from stdin and writes")
			fmt.Fprintln(os.Stderr, "responses to stdout. Each message is a single line of JSON.")
			return
		}
	}

	state := mcp.NewState()
	server := mcp.NewServer(state)
	server.Run(os.Stdin, os.Stdout)
}
