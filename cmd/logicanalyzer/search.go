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

func cmdSearch(args []string) {
	fs := flag.NewFlagSet("search", flag.ExitOnError)
	protocol := fs.String("protocol", "", "Limit search to protocol")
	limit := fs.Int("limit", 50, "Max results")
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	if fs.NArg() < 2 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer search <capture.json> <query> [flags]")
		os.Exit(1)
	}

	capture := loadCaptureForSearch(fs.Arg(0))
	query := fs.Arg(1)

	var allFrames []schema.Frame
	for _, p := range capture.Protocols {
		if *protocol != "" && p.Decoder != *protocol {
			continue
		}
		allFrames = append(allFrames, p.Frames...)
	}

	results := analysis.SearchFrames(allFrames, query, *limit)

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, results)
	default:
		if len(results) == 0 {
			fmt.Println("No matches found.")
			return
		}
		fmt.Printf("Found %d matches:\n", len(results))
		for _, f := range results {
			fmt.Printf("  #%d [%s] %s\n", f.Index, formatNsHelper(f.StartNs), f.Annotation)
			for k, v := range f.Data {
				fmt.Printf("    %s = %v\n", k, v)
			}
		}
	}
}

func loadCaptureForSearch(path string) schema.CaptureResult {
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

func formatNsHelper(ns uint64) string {
	if ns >= 1_000_000 {
		return fmt.Sprintf("%.2fms", float64(ns)/1_000_000)
	}
	if ns >= 1_000 {
		return fmt.Sprintf("%.2fus", float64(ns)/1_000)
	}
	return fmt.Sprintf("%dns", ns)
}
