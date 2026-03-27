package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func cmdDecode(args []string) {
	fs := flag.NewFlagSet("decode", flag.ExitOnError)
	protocol := fs.String("protocol", "", "Protocol to decode (e.g. spi, uart, i2c)")
	autoDetect := fs.Bool("auto-detect", false, "Auto-detect protocols")
	channelMap := fs.String("channel-map", "", "Channel mapping (e.g. clk=0,mosi=1,cs=2)")
	opts := fs.String("options", "", "Decoder options (e.g. cpol=0,cpha=0)")
	format := fs.String("format", "table", "Output format: json, table, csv")
	outputFile := fs.String("output", "", "Output file (default: stdout)")
	fs.Parse(args)

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer decode <capture.json> [flags]")
		fs.PrintDefaults()
		os.Exit(1)
	}

	capturePath := fs.Arg(0)

	// Load capture
	data, err := os.ReadFile(capturePath)
	if err != nil {
		fatal("read capture: %v", err)
	}
	var capture schema.CaptureResult
	if err := json.Unmarshal(data, &capture); err != nil {
		fatal("parse capture: %v", err)
	}

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	if *autoDetect {
		fmt.Fprintln(os.Stderr, "Auto-detecting protocols...")
		// Need a sample buffer — but replay files don't have raw data.
		// For now, just show existing decoded data from the file.
		fmt.Fprintln(os.Stderr, "Note: auto-detect requires raw sample data. Showing existing decoded data.")
		writeOutput(*format, *outputFile, capture)
		return
	}

	if *protocol == "" {
		// Show existing decoded data
		writeOutput(*format, *outputFile, capture)
		return
	}

	// If we have raw sample data, we could re-decode here.
	// For replay files without raw data, report what's already decoded.
	fmt.Fprintf(os.Stderr, "Note: re-decoding requires raw sample data. Showing protocol %s from capture.\n", *protocol)

	// Filter to requested protocol
	filtered := capture
	filtered.Protocols = nil
	for _, p := range capture.Protocols {
		if p.Decoder == *protocol {
			filtered.Protocols = append(filtered.Protocols, p)
		}
	}

	_ = channelMap
	_ = opts
	_ = pipeline

	writeOutput(*format, *outputFile, filtered)
}

func writeOutput(format, outputFile string, result schema.CaptureResult) {
	w := os.Stdout
	if outputFile != "" {
		f, err := os.Create(outputFile)
		if err != nil {
			fatal("create output: %v", err)
		}
		defer f.Close()
		w = f
	}

	switch format {
	case "json":
		output.FormatJSON(w, result)
	case "csv":
		output.FormatCSV(w, result)
	case "table":
		output.FormatTable(w, result)
	default:
		fatal("unknown format: %s", format)
	}
}
