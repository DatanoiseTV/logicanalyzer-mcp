package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func cmdAssert(args []string) {
	fs := flag.NewFlagSet("assert", flag.ExitOnError)
	noAnomalies := fs.Bool("no-anomalies", false, "Fail if any anomalies")
	noErrors := fs.Bool("no-errors", false, "Fail if any error-severity anomalies")
	frameCount := fs.String("frame-count", "", "Assert frame count (e.g. 'spi >= 10')")
	field := fs.String("field", "", "Assert field value (e.g. 'spi[0].mosi == 0x9F')")
	fs.Parse(args)

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer assert <capture.json> [flags]")
		fs.PrintDefaults()
		os.Exit(2)
	}

	capturePath := fs.Arg(0)
	data, err := os.ReadFile(capturePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: read capture: %v\n", err)
		os.Exit(2)
	}
	var capture schema.CaptureResult
	if err := json.Unmarshal(data, &capture); err != nil {
		fmt.Fprintf(os.Stderr, "error: parse capture: %v\n", err)
		os.Exit(2)
	}

	failures := []string{}

	// --no-anomalies
	if *noAnomalies && len(capture.Anomalies) > 0 {
		failures = append(failures, fmt.Sprintf("found %d anomalies (expected 0)", len(capture.Anomalies)))
		for _, a := range capture.Anomalies {
			failures = append(failures, fmt.Sprintf("  [%s] %s: %s", a.Severity, a.Type, a.Message))
		}
	}

	// --no-errors
	if *noErrors {
		errorCount := 0
		for _, a := range capture.Anomalies {
			if a.Severity == "error" {
				errorCount++
			}
		}
		if errorCount > 0 {
			failures = append(failures, fmt.Sprintf("found %d error-severity anomalies", errorCount))
		}
	}

	// --frame-count "spi >= 10"
	if *frameCount != "" {
		if err := assertFrameCount(capture, *frameCount); err != nil {
			failures = append(failures, err.Error())
		}
	}

	// --field "spi[0].mosi == 0x9F"
	if *field != "" {
		if err := assertField(capture, *field); err != nil {
			failures = append(failures, err.Error())
		}
	}

	if len(failures) > 0 {
		fmt.Fprintln(os.Stderr, "FAIL: assertion(s) failed:")
		for _, f := range failures {
			fmt.Fprintf(os.Stderr, "  %s\n", f)
		}
		os.Exit(1)
	}

	fmt.Println("PASS: all assertions passed")
	os.Exit(0)
}

// assertFrameCount checks "protocol op count" e.g. "spi >= 10"
func assertFrameCount(capture schema.CaptureResult, expr string) error {
	parts := strings.Fields(expr)
	if len(parts) != 3 {
		return fmt.Errorf("invalid frame-count expression: %q (expected 'protocol op count')", expr)
	}
	protocol := parts[0]
	op := parts[1]
	expected, err := strconv.Atoi(parts[2])
	if err != nil {
		return fmt.Errorf("invalid count in frame-count: %q", parts[2])
	}

	actual := 0
	for _, p := range capture.Protocols {
		if p.Decoder == protocol {
			actual = p.FrameCount
			break
		}
	}

	pass := false
	switch op {
	case "==":
		pass = actual == expected
	case "!=":
		pass = actual != expected
	case ">=":
		pass = actual >= expected
	case "<=":
		pass = actual <= expected
	case ">":
		pass = actual > expected
	case "<":
		pass = actual < expected
	default:
		return fmt.Errorf("unknown operator: %q", op)
	}

	if !pass {
		return fmt.Errorf("frame-count: %s has %d frames (expected %s %d)", protocol, actual, op, expected)
	}
	return nil
}

// assertField checks "protocol[index].field op value" e.g. "spi[0].mosi == 0x9F"
func assertField(capture schema.CaptureResult, expr string) error {
	// Parse: spi[0].mosi == 0x9F
	// Split on space to get path, op, value
	parts := strings.Fields(expr)
	if len(parts) != 3 {
		return fmt.Errorf("invalid field expression: %q", expr)
	}
	path := parts[0]
	op := parts[1]
	expected := parts[2]

	// Parse path: protocol[index].field
	bracketIdx := strings.Index(path, "[")
	dotIdx := strings.LastIndex(path, ".")
	if bracketIdx < 0 || dotIdx < 0 {
		return fmt.Errorf("invalid field path: %q (expected protocol[index].field)", path)
	}

	protocol := path[:bracketIdx]
	indexStr := path[bracketIdx+1 : strings.Index(path, "]")]
	fieldName := path[dotIdx+1:]

	index, err := strconv.Atoi(indexStr)
	if err != nil {
		return fmt.Errorf("invalid index: %q", indexStr)
	}

	// Find protocol
	for _, p := range capture.Protocols {
		if p.Decoder != protocol {
			continue
		}
		if index >= len(p.Frames) {
			return fmt.Errorf("frame index %d out of range (protocol %s has %d frames)", index, protocol, len(p.Frames))
		}
		actual := fmt.Sprintf("%v", p.Frames[index].Data[fieldName])

		pass := false
		switch op {
		case "==":
			pass = actual == expected
		case "!=":
			pass = actual != expected
		default:
			return fmt.Errorf("unsupported operator for field assertion: %q", op)
		}

		if !pass {
			return fmt.Errorf("field: %s = %q (expected %s %q)", path, actual, op, expected)
		}
		return nil
	}

	return fmt.Errorf("protocol %q not found in capture", protocol)
}
