package main

import (
	"fmt"
	"os"
)

const usage = `logicanalyzer — Logic analyzer tool for firmware debugging and CI/CD

Usage:
  logicanalyzer <command> [flags]

Commands:
  devices     List connected logic analyzer devices
  survey      Quick channel activity survey
  capture     Capture signals from the logic analyzer
  decode      Decode a captured file with protocol decoders
  assert      Assert conditions on a capture (CI/CD)
  diff        Compare two captures
  search      Search decoded frames
  session     Manage capture sessions
  decoder     List and inspect protocol decoders
  serve       Start the web viewer
  mcp         Start MCP server (stdio)

Use "logicanalyzer <command> -h" for help on a command.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(0)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "devices":
		cmdDevices(args)
	case "survey":
		cmdSurvey(args)
	case "capture":
		cmdCapture(args)
	case "decode":
		cmdDecode(args)
	case "assert":
		cmdAssert(args)
	case "diff":
		cmdDiff(args)
	case "search":
		cmdSearch(args)
	case "session":
		cmdSession(args)
	case "decoder":
		cmdDecoder(args)
	case "serve":
		fmt.Fprintln(os.Stderr, "web viewer not yet implemented (Phase 5)")
		os.Exit(1)
	case "mcp":
		fmt.Fprintln(os.Stderr, "MCP server not yet implemented (Phase 3)")
		os.Exit(1)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		fmt.Print(usage)
		os.Exit(1)
	}
}
