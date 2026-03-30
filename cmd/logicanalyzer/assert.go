package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func cmdAssert(args []string) {
	fs := flag.NewFlagSet("assert", flag.ExitOnError)
	noAnomalies := fs.Bool("no-anomalies", false, "Fail if any anomalies")
	noErrors := fs.Bool("no-errors", false, "Fail if any error-severity anomalies")
	frameCount := fs.String("frame-count", "", "Assert frame count (e.g. 'spi >= 10')")
	field := fs.String("field", "", "Assert field value (e.g. 'spi[0].mosi == 0x9F')")
	timing := fs.String("timing", "", "Assert timing relationship (e.g. 'cs_to_clk < 100ns')")
	custom := fs.String("custom", "", "Path to a JS file with an assert(capture) function")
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

	// --timing "cs_to_clk < 100ns"
	if *timing != "" {
		if err := assertTiming(capture, *timing); err != nil {
			failures = append(failures, err.Error())
		}
	}

	// --custom path/to/assert.js
	if *custom != "" {
		if err := assertCustomJS(capture, *custom); err != nil {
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

// timingUnit converts a unit string ("ns", "us", "ms") to nanoseconds multiplier.
func timingUnit(unit string) (uint64, error) {
	switch strings.ToLower(unit) {
	case "ns":
		return 1, nil
	case "us":
		return 1_000, nil
	case "ms":
		return 1_000_000, nil
	case "s":
		return 1_000_000_000, nil
	default:
		return 0, fmt.Errorf("unknown time unit %q (expected ns, us, ms, or s)", unit)
	}
}

// parseTimingValue parses a value+unit string like "100ns", "5us", "2ms".
func parseTimingValue(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	for _, unit := range []string{"ms", "us", "ns", "s"} {
		if strings.HasSuffix(s, unit) {
			numStr := strings.TrimSuffix(s, unit)
			n, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
			if err != nil {
				return 0, fmt.Errorf("invalid timing value %q: %v", s, err)
			}
			mult, _ := timingUnit(unit)
			return uint64(n * float64(mult)), nil
		}
	}
	return 0, fmt.Errorf("invalid timing value %q: missing unit (ns/us/ms/s)", s)
}

// assertTiming checks timing expressions like "cs_to_clk < 100ns".
// The expression format is: "label1_to_label2 op value_with_unit"
// If the capture does not contain raw timing data (e.g. channel frequency
// statistics), it reports NOT_AVAILABLE with a helpful message.
func assertTiming(capture schema.CaptureResult, expr string) error {
	parts := strings.Fields(expr)
	if len(parts) != 3 {
		return fmt.Errorf("timing: invalid expression %q (expected 'label1_to_label2 op Nns/us/ms')", expr)
	}

	relationship := parts[0]
	op := parts[1]
	thresholdNs, err := parseTimingValue(parts[2])
	if err != nil {
		return fmt.Errorf("timing: %v", err)
	}

	// Validate operator.
	switch op {
	case "<", "<=", ">", ">=", "==", "!=":
	default:
		return fmt.Errorf("timing: unknown operator %q", op)
	}

	// Parse relationship: expect "label1_to_label2".
	toIdx := strings.Index(relationship, "_to_")
	if toIdx < 0 {
		return fmt.Errorf("timing: relationship %q must be in the form 'label1_to_label2'", relationship)
	}
	fromLabel := relationship[:toIdx]
	toLabel := relationship[toIdx+4:]

	// Look up channel statistics for both labels to estimate timing from frequency.
	var fromStats, toStats *schema.ChannelStats
	for i := range capture.Statistics.ChannelActivity {
		ch := &capture.Statistics.ChannelActivity[i]
		if ch.Label == fromLabel {
			fromStats = ch
		}
		if ch.Label == toLabel {
			toStats = ch
		}
	}

	// If either channel has no frequency data, we cannot compute timing from
	// statistics alone. Report NOT_AVAILABLE.
	if fromStats == nil || toStats == nil ||
		fromStats.FrequencyHz == nil || toStats.FrequencyHz == nil {
		return fmt.Errorf(
			"timing: NOT_AVAILABLE — channel_activity statistics for %q and/or %q not found "+
				"or have no frequency data; re-run capture with raw timing analysis enabled",
			fromLabel, toLabel,
		)
	}

	// Estimate one half-period of the source channel as the CS-to-CLK setup time.
	// This is a heuristic: (0.5 / frequencyHz) * 1e9 nanoseconds.
	estimatedNs := uint64(0.5 / *fromStats.FrequencyHz * 1e9)

	pass := false
	switch op {
	case "<":
		pass = estimatedNs < thresholdNs
	case "<=":
		pass = estimatedNs <= thresholdNs
	case ">":
		pass = estimatedNs > thresholdNs
	case ">=":
		pass = estimatedNs >= thresholdNs
	case "==":
		pass = estimatedNs == thresholdNs
	case "!=":
		pass = estimatedNs != thresholdNs
	}

	if !pass {
		return fmt.Errorf(
			"timing: %s estimated %dns (expected %s %dns)",
			relationship, estimatedNs, op, thresholdNs,
		)
	}
	return nil
}

// assertCustomJS runs a JavaScript file against the capture data.
// The JS file must export an assert(capture) function that returns
// {pass: bool, message?: string}.
func assertCustomJS(capture schema.CaptureResult, jsPath string) error {
	jsCode, err := os.ReadFile(jsPath)
	if err != nil {
		return fmt.Errorf("custom: read JS file %q: %v", jsPath, err)
	}

	// Serialize capture to a JSON-compatible Go value so goja can consume it.
	captureJSON, err := json.Marshal(capture)
	if err != nil {
		return fmt.Errorf("custom: marshal capture: %v", err)
	}
	var captureObj any
	if err := json.Unmarshal(captureJSON, &captureObj); err != nil {
		return fmt.Errorf("custom: unmarshal capture for JS: %v", err)
	}

	vm := goja.New()

	// Expose the capture object as a global.
	if err := vm.Set("capture", captureObj); err != nil {
		return fmt.Errorf("custom: set capture global: %v", err)
	}

	// Execute the JS file to define the assert function.
	if _, err := vm.RunString(string(jsCode)); err != nil {
		return fmt.Errorf("custom: JS error: %v", err)
	}

	// Call assert(capture).
	assertFnVal := vm.Get("assert")
	if assertFnVal == nil || goja.IsUndefined(assertFnVal) || goja.IsNull(assertFnVal) {
		return fmt.Errorf("custom: JS file does not define an assert() function")
	}
	assertFn, ok := goja.AssertFunction(assertFnVal)
	if !ok {
		return fmt.Errorf("custom: assert is not a function in %q", jsPath)
	}

	captureVal := vm.Get("capture")
	resultVal, err := assertFn(goja.Undefined(), captureVal)
	if err != nil {
		return fmt.Errorf("custom: assert() threw: %v", err)
	}

	// Inspect result.pass.
	resultObj := resultVal.ToObject(vm)
	if resultObj == nil {
		return fmt.Errorf("custom: assert() did not return an object")
	}

	passVal := resultObj.Get("pass")
	if passVal == nil || goja.IsUndefined(passVal) {
		return fmt.Errorf("custom: assert() result has no 'pass' field")
	}

	if !passVal.ToBoolean() {
		msg := "assertion failed"
		if msgVal := resultObj.Get("message"); msgVal != nil && !goja.IsUndefined(msgVal) {
			msg = msgVal.String()
		}
		return fmt.Errorf("custom: %s", msg)
	}

	return nil
}
