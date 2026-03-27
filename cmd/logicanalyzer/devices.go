package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
)

func cmdDevices(args []string) {
	fs := flag.NewFlagSet("devices", flag.ExitOnError)
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	// Without hardware support (Phase 4), list mock device
	fmt.Fprintln(os.Stderr, "Note: hardware device support requires CGo build (Phase 4)")
	fmt.Fprintln(os.Stderr, "Showing mock device capabilities:")
	fmt.Println()

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, map[string]any{
			"devices": []map[string]any{
				{
					"id":              "mock-001",
					"name":            "Mock Logic Analyzer",
					"vendor":          "Mock",
					"max_channels":    16,
					"max_sample_rate": 100_000_000,
					"capabilities":    []string{"trigger", "continuous"},
				},
			},
		})
	default:
		fmt.Println("ID            Name                    Channels  Max Rate")
		fmt.Println("--            ----                    --------  --------")
		fmt.Println("mock-001      Mock Logic Analyzer     16        100.0 MHz")
	}
}
