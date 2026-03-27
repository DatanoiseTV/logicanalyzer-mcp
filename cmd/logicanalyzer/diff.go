package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analysis"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func cmdDiff(args []string) {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	protocol := fs.String("protocol", "", "Compare only this protocol")
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	if fs.NArg() < 2 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer diff <file1> <file2> [flags]")
		os.Exit(1)
	}

	a := loadCapture(fs.Arg(0))
	b := loadCapture(fs.Arg(1))

	diff := analysis.DiffCaptures(a, b, *protocol)

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, diff)
	default:
		fmt.Printf("Diff: %s\n\n", diff.Summary)
		if diff.FrameCountDelta != 0 {
			fmt.Printf("Frame count delta: %+d\n", diff.FrameCountDelta)
		}
		for _, c := range diff.ChangedFrames {
			fmt.Printf("Changed: %s frame %d field %q: %v -> %v\n", c.Protocol, c.FrameIndex, c.Field, c.ValueA, c.ValueB)
		}
		if len(diff.NewAnomalies) > 0 {
			fmt.Printf("\nNew anomalies (%d):\n", len(diff.NewAnomalies))
			for _, a := range diff.NewAnomalies {
				fmt.Printf("  [%s] %s: %s\n", a.Severity, a.Type, a.Message)
			}
		}
		if len(diff.ResolvedAnomalies) > 0 {
			fmt.Printf("\nResolved anomalies (%d):\n", len(diff.ResolvedAnomalies))
			for _, a := range diff.ResolvedAnomalies {
				fmt.Printf("  [%s] %s: %s\n", a.Severity, a.Type, a.Message)
			}
		}
	}
}

func loadCapture(path string) schema.CaptureResult {
	data, err := os.ReadFile(path)
	if err != nil {
		fatal("read %s: %v", path, err)
	}
	var capture schema.CaptureResult
	if err := json.Unmarshal(data, &capture); err != nil {
		fatal("parse %s: %v", path, err)
	}
	return capture
}
