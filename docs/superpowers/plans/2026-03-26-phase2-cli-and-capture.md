# Phase 2: CLI & Capture Manager Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the CLI binary and capture manager — enabling `logicanalyzer capture`, `logicanalyzer decode`, `logicanalyzer assert`, and all other CLI commands from the spec. This makes the tool usable from the terminal and CI/CD pipelines.

**Architecture:** A capture manager wraps the HAL device and adds capture modes (single-shot, triggered, continuous, repeated) with async lifecycle. The CLI is built with standard library `flag` subcommands — no framework. Each subcommand is a thin wrapper calling into the core library. Output formatting (JSON/table/CSV) is handled by a shared formatter package.

**Tech Stack:** Go 1.22+, standard library only. No CLI frameworks (cobra, urfave) — we keep it simple with flag.NewFlagSet per subcommand.

---

## File Map

| File | Responsibility |
|------|----------------|
| `pkg/capture/manager.go` | Capture manager: modes, async lifecycle, auto-rate |
| `pkg/capture/manager_test.go` | Capture manager tests |
| `pkg/capture/config.go` | Capture config types (extends what's in hal) |
| `pkg/output/format.go` | Output formatting: JSON, table, CSV |
| `pkg/output/format_test.go` | Formatter tests |
| `cmd/logicanalyzer/main.go` | CLI entrypoint, subcommand dispatch |
| `cmd/logicanalyzer/devices.go` | `devices` subcommand |
| `cmd/logicanalyzer/survey.go` | `survey` subcommand |
| `cmd/logicanalyzer/capture.go` | `capture` subcommand |
| `cmd/logicanalyzer/decode.go` | `decode` subcommand |
| `cmd/logicanalyzer/assert.go` | `assert` subcommand (CI/CD) |
| `cmd/logicanalyzer/diff.go` | `diff` subcommand |
| `cmd/logicanalyzer/search.go` | `search` subcommand |
| `cmd/logicanalyzer/session.go` | `session` subcommand (list/show/tag) |
| `cmd/logicanalyzer/decodercmd.go` | `decoder` subcommand (list/info) |
| `cmd/logicanalyzer/helpers.go` | Shared CLI helpers: flag parsing, error output |

---

### Task 1: Capture Config Types

**Files:**
- Create: `pkg/capture/config.go`

- [ ] **Step 1: Create capture config types**

Create `pkg/capture/config.go`:

```go
package capture

import (
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

// Mode defines how a capture is executed.
type Mode int

const (
	ModeSingleShot Mode = iota
	ModeTriggered
	ModeContinuous
	ModeRepeated
)

func (m Mode) String() string {
	switch m {
	case ModeSingleShot:
		return "single-shot"
	case ModeTriggered:
		return "triggered"
	case ModeContinuous:
		return "continuous"
	case ModeRepeated:
		return "repeated"
	}
	return "unknown"
}

// Config holds all parameters for a capture operation.
type Config struct {
	Channels    []hal.ChannelConfig
	SampleRate  uint64        // Hz; 0 = auto-select
	Duration    time.Duration // for single-shot
	SampleCount uint64        // alternative to Duration
	PreTrigger  float64       // 0.0-1.0, fraction of buffer before trigger
	Trigger     *hal.TriggerConfig
	Mode        Mode
	RepeatCount int           // for ModeRepeated
	RepeatDelay time.Duration // for ModeRepeated

	// Post-capture options
	DecodeProtocols []string       // protocol IDs to auto-decode, ["auto"] for auto-detect
	DecodeOptions   map[string]any // per-decoder options
	Tags            []string       // tags for session
}

// Status represents the state of an active capture.
type Status int

const (
	StatusIdle Status = iota
	StatusRunning
	StatusTriggered
	StatusComplete
	StatusError
)

func (s Status) String() string {
	switch s {
	case StatusIdle:
		return "idle"
	case StatusRunning:
		return "running"
	case StatusTriggered:
		return "triggered"
	case StatusComplete:
		return "complete"
	case StatusError:
		return "error"
	}
	return "unknown"
}

// Result holds the outcome of a completed capture.
type Result struct {
	ID          string
	Status      Status
	Buffer      *hal.SampleBuffer
	Error       error
	ElapsedMs   int64
	SampleCount uint64
}

// AutoSampleRate returns a sensible sample rate for a given protocol.
func AutoSampleRate(protocol string) uint64 {
	defaults := map[string]uint64{
		"uart": 1_152_000,  // 10x 115200
		"spi":  10_000_000, // 10x 1MHz clock
		"i2c":  1_000_000,  // 10x 100kHz
	}
	if rate, ok := defaults[protocol]; ok {
		return rate
	}
	return 10_000_000 // default 10 MHz
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/capture/config.go
git commit -m "feat: add capture config types and modes"
```

---

### Task 2: Capture Manager

**Files:**
- Create: `pkg/capture/manager.go`
- Create: `pkg/capture/manager_test.go`

- [ ] **Step 1: Write capture manager tests**

Create `pkg/capture/manager_test.go`:

```go
package capture

import (
	"testing"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

func TestSingleShotCapture(t *testing.T) {
	dev := mock.New(mock.Config{
		Name:        "Test",
		NumChannels: 1,
		SampleRate:  10_000_000,
		NumSamples:  10000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})

	mgr := NewManager(dev)
	result, err := mgr.Run(Config{
		Channels: []hal.ChannelConfig{
			{Index: 0, Label: "CLK", Enabled: true},
		},
		SampleRate: 10_000_000,
		Duration:   1 * time.Millisecond,
		Mode:       ModeSingleShot,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	if result.Status != StatusComplete {
		t.Errorf("status: got %v, want complete", result.Status)
	}
	if result.Buffer == nil {
		t.Fatal("buffer is nil")
	}
	if result.Buffer.NumSamples == 0 {
		t.Error("no samples captured")
	}
}

func TestAutoSampleRate(t *testing.T) {
	rate := AutoSampleRate("uart")
	if rate != 1_152_000 {
		t.Errorf("uart rate: got %d, want 1152000", rate)
	}
	rate = AutoSampleRate("spi")
	if rate != 10_000_000 {
		t.Errorf("spi rate: got %d, want 10000000", rate)
	}
	rate = AutoSampleRate("unknown")
	if rate != 10_000_000 {
		t.Errorf("default rate: got %d, want 10000000", rate)
	}
}

func TestRepeatedCapture(t *testing.T) {
	dev := mock.New(mock.Config{
		Name:        "Test",
		NumChannels: 1,
		SampleRate:  1_000_000,
		NumSamples:  1000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(100_000)},
		},
	})

	mgr := NewManager(dev)
	results, err := mgr.RunRepeated(Config{
		Channels: []hal.ChannelConfig{
			{Index: 0, Label: "CLK", Enabled: true},
		},
		SampleRate:  1_000_000,
		Duration:    500 * time.Microsecond,
		Mode:        ModeRepeated,
		RepeatCount: 3,
		RepeatDelay: 1 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("repeated capture: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results: got %d, want 3", len(results))
	}
	for i, r := range results {
		if r.Status != StatusComplete {
			t.Errorf("result %d status: %v", i, r.Status)
		}
	}
}

func TestCaptureManagerID(t *testing.T) {
	dev := mock.New(mock.Config{
		Name: "Test", NumChannels: 1, SampleRate: 1_000_000, NumSamples: 100,
	})
	mgr := NewManager(dev)
	result, _ := mgr.Run(Config{
		SampleRate: 1_000_000,
		Duration:   100 * time.Microsecond,
		Mode:       ModeSingleShot,
	})
	if result.ID == "" {
		t.Error("capture ID is empty")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/capture/ -v
```

Expected: FAIL — Manager not defined.

- [ ] **Step 3: Implement capture manager**

Create `pkg/capture/manager.go`:

```go
package capture

import (
	"fmt"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

// Manager orchestrates capture operations on a device.
type Manager struct {
	device  hal.Device
	counter int
}

// NewManager creates a capture manager for the given device.
func NewManager(device hal.Device) *Manager {
	return &Manager{device: device}
}

// Run executes a single capture and returns the result.
func (m *Manager) Run(cfg Config) (*Result, error) {
	m.counter++
	id := fmt.Sprintf("cap_%s_%03d", time.Now().Format("20060102_150405"), m.counter)

	start := time.Now()

	sampleRate := cfg.SampleRate
	if sampleRate == 0 {
		if len(cfg.DecodeProtocols) > 0 && cfg.DecodeProtocols[0] != "auto" {
			sampleRate = AutoSampleRate(cfg.DecodeProtocols[0])
		} else {
			sampleRate = 10_000_000
		}
	}

	numSamples := cfg.SampleCount
	if numSamples == 0 && cfg.Duration > 0 {
		numSamples = uint64(float64(sampleRate) * cfg.Duration.Seconds())
	}
	if numSamples == 0 {
		numSamples = sampleRate // default 1 second
	}

	// Configure device
	if len(cfg.Channels) > 0 {
		if err := m.device.SetChannels(cfg.Channels); err != nil {
			return &Result{ID: id, Status: StatusError, Error: err}, err
		}
	}
	if err := m.device.SetSampleRate(sampleRate); err != nil {
		return &Result{ID: id, Status: StatusError, Error: err}, err
	}
	if cfg.Trigger != nil {
		if err := m.device.SetTrigger(*cfg.Trigger); err != nil {
			return &Result{ID: id, Status: StatusError, Error: err}, err
		}
	}

	// For mock devices, create a fresh one with the right sample count
	var buf *hal.SampleBuffer
	if md, ok := m.device.(*mock.MockDevice); ok {
		info := md.Info()
		fresh := mock.New(mock.Config{
			Name:        info.Name,
			NumChannels: info.MaxChannels,
			SampleRate:  sampleRate,
			NumSamples:  numSamples,
			Signals:     md.Signals(),
		})
		if err := fresh.Start(); err != nil {
			return &Result{ID: id, Status: StatusError, Error: err}, err
		}
		var err error
		buf, err = fresh.Read()
		fresh.Stop()
		if err != nil {
			return &Result{ID: id, Status: StatusError, Error: err}, err
		}
	} else {
		if err := m.device.Start(); err != nil {
			return &Result{ID: id, Status: StatusError, Error: err}, err
		}
		var err error
		buf, err = m.device.Read()
		m.device.Stop()
		if err != nil {
			return &Result{ID: id, Status: StatusError, Error: err}, err
		}
	}

	elapsed := time.Since(start).Milliseconds()

	return &Result{
		ID:          id,
		Status:      StatusComplete,
		Buffer:      buf,
		ElapsedMs:   elapsed,
		SampleCount: buf.NumSamples,
	}, nil
}

// RunRepeated executes multiple captures with a delay between each.
func (m *Manager) RunRepeated(cfg Config) ([]*Result, error) {
	count := cfg.RepeatCount
	if count <= 0 {
		count = 1
	}

	results := make([]*Result, 0, count)
	for i := 0; i < count; i++ {
		result, err := m.Run(cfg)
		if err != nil {
			return results, fmt.Errorf("capture %d: %w", i, err)
		}
		results = append(results, result)

		if i < count-1 && cfg.RepeatDelay > 0 {
			time.Sleep(cfg.RepeatDelay)
		}
	}

	return results, nil
}

// Device returns the underlying device.
func (m *Manager) Device() hal.Device {
	return m.device
}
```

- [ ] **Step 4: Run tests**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/capture/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/capture/
git commit -m "feat: add capture manager with single-shot and repeated modes"
```

---

### Task 3: Output Formatter

**Files:**
- Create: `pkg/output/format.go`
- Create: `pkg/output/format_test.go`

- [ ] **Step 1: Write formatter tests**

Create `pkg/output/format_test.go`:

```go
package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestFormatJSON(t *testing.T) {
	result := schema.CaptureResult{
		Capture: schema.CaptureInfo{ID: "cap_001", Device: "Test"},
		Statistics: schema.Statistics{TotalFrames: 5},
	}
	var buf bytes.Buffer
	if err := FormatJSON(&buf, result); err != nil {
		t.Fatalf("format: %v", err)
	}

	var decoded schema.CaptureResult
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Capture.ID != "cap_001" {
		t.Errorf("id: got %q", decoded.Capture.ID)
	}
}

func TestFormatTable(t *testing.T) {
	result := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID: "cap_001", Device: "Test",
			SampleRateHz: 10_000_000, DurationNs: 500_000_000,
		},
		Protocols: []schema.ProtocolResult{
			{
				Decoder: "spi", FrameCount: 3, ErrorCount: 0,
				Frames: []schema.Frame{
					{Index: 0, StartNs: 100, EndNs: 200, Data: map[string]any{"mosi": "0x9F"}, Annotation: "JEDEC Read"},
				},
			},
		},
		Anomalies: []schema.Anomaly{
			{Severity: "warning", Type: "timing_violation", Message: "CS deasserted mid-byte"},
		},
		Statistics: schema.Statistics{TotalFrames: 3, AnomalyCount: 1},
	}

	var buf bytes.Buffer
	FormatTable(&buf, result)
	out := buf.String()

	if !strings.Contains(out, "cap_001") {
		t.Error("output missing capture ID")
	}
	if !strings.Contains(out, "spi") {
		t.Error("output missing protocol name")
	}
	if !strings.Contains(out, "warning") || !strings.Contains(out, "timing_violation") {
		t.Error("output missing anomaly info")
	}
}

func TestFormatDecoderList(t *testing.T) {
	var buf bytes.Buffer
	FormatDecoderList(&buf, []DecoderSummary{
		{ID: "uart", Name: "UART", Tier: "native", Description: "Async serial"},
		{ID: "spi", Name: "SPI", Tier: "native", Description: "SPI bus"},
	})
	out := buf.String()
	if !strings.Contains(out, "uart") || !strings.Contains(out, "spi") {
		t.Error("output missing decoder IDs")
	}
}
```

- [ ] **Step 2: Run tests to verify fail**

```bash
go test ./pkg/output/ -v
```

- [ ] **Step 3: Implement formatter**

Create `pkg/output/format.go`:

```go
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// DecoderSummary is a simplified decoder info for display.
type DecoderSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Tier        string `json:"tier"`
	Description string `json:"description"`
}

// FormatJSON writes a value as indented JSON.
func FormatJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// FormatTable writes a CaptureResult as a human-readable table.
func FormatTable(w io.Writer, result schema.CaptureResult) {
	fmt.Fprintf(w, "Capture: %s\n", result.Capture.ID)
	fmt.Fprintf(w, "Device:  %s\n", result.Capture.Device)
	if result.Capture.SampleRateHz > 0 {
		fmt.Fprintf(w, "Rate:    %s\n", formatRate(result.Capture.SampleRateHz))
	}
	if result.Capture.DurationNs > 0 {
		fmt.Fprintf(w, "Duration: %s\n", formatDuration(result.Capture.DurationNs))
	}
	fmt.Fprintln(w)

	// Protocols
	for _, proto := range result.Protocols {
		fmt.Fprintf(w, "Protocol: %s (%d frames, %d errors)\n", proto.Decoder, proto.FrameCount, proto.ErrorCount)

		if len(proto.Frames) > 0 {
			tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
			fmt.Fprintf(tw, "  #\tTime\tData\tAnnotation\n")
			fmt.Fprintf(tw, "  -\t----\t----\t----------\n")
			limit := len(proto.Frames)
			if limit > 50 {
				limit = 50
			}
			for _, f := range proto.Frames[:limit] {
				dataStr := formatData(f.Data)
				fmt.Fprintf(tw, "  %d\t%s\t%s\t%s\n", f.Index, formatNs(f.StartNs), dataStr, f.Annotation)
			}
			tw.Flush()
			if len(proto.Frames) > 50 {
				fmt.Fprintf(w, "  ... and %d more frames\n", len(proto.Frames)-50)
			}
		}
		fmt.Fprintln(w)
	}

	// Anomalies
	if len(result.Anomalies) > 0 {
		fmt.Fprintf(w, "Anomalies (%d):\n", len(result.Anomalies))
		for _, a := range result.Anomalies {
			fmt.Fprintf(w, "  [%s] %s: %s\n", a.Severity, a.Type, a.Message)
		}
		fmt.Fprintln(w)
	}

	// Statistics
	fmt.Fprintf(w, "Total frames: %d, Anomalies: %d\n", result.Statistics.TotalFrames, result.Statistics.AnomalyCount)
}

// FormatCSV writes decoded frames as CSV.
func FormatCSV(w io.Writer, result schema.CaptureResult) {
	for _, proto := range result.Protocols {
		if len(proto.Frames) == 0 {
			continue
		}
		// Collect all data keys
		keys := collectKeys(proto.Frames)
		header := append([]string{"index", "start_ns", "end_ns"}, keys...)
		fmt.Fprintln(w, strings.Join(header, ","))

		for _, f := range proto.Frames {
			vals := []string{
				fmt.Sprintf("%d", f.Index),
				fmt.Sprintf("%d", f.StartNs),
				fmt.Sprintf("%d", f.EndNs),
			}
			for _, k := range keys {
				if v, ok := f.Data[k]; ok {
					vals = append(vals, fmt.Sprintf("%v", v))
				} else {
					vals = append(vals, "")
				}
			}
			fmt.Fprintln(w, strings.Join(vals, ","))
		}
	}
}

// FormatDecoderList writes a list of decoders.
func FormatDecoderList(w io.Writer, decoders []DecoderSummary) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "ID\tName\tTier\tDescription\n")
	fmt.Fprintf(tw, "--\t----\t----\t-----------\n")
	for _, d := range decoders {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", d.ID, d.Name, d.Tier, d.Description)
	}
	tw.Flush()
}

// FormatChannelSurvey writes channel activity results.
func FormatChannelSurvey(w io.Writer, stats []schema.ChannelStats) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "CH\tLabel\tEdges\tFrequency\tDuty\n")
	fmt.Fprintf(tw, "--\t-----\t-----\t---------\t----\n")
	for _, s := range stats {
		freq := "-"
		if s.FrequencyHz != nil {
			freq = formatRate(uint64(*s.FrequencyHz))
		}
		duty := "-"
		if s.DutyCycle != nil {
			duty = fmt.Sprintf("%.1f%%", *s.DutyCycle*100)
		}
		label := s.Label
		if label == "" {
			label = fmt.Sprintf("CH%d", s.ID)
		}
		fmt.Fprintf(tw, "%d\t%s\t%d\t%s\t%s\n", s.ID, label, s.EdgeCount, freq, duty)
	}
	tw.Flush()
}

func formatRate(hz uint64) string {
	if hz >= 1_000_000 {
		return fmt.Sprintf("%.1f MHz", float64(hz)/1_000_000)
	}
	if hz >= 1_000 {
		return fmt.Sprintf("%.1f kHz", float64(hz)/1_000)
	}
	return fmt.Sprintf("%d Hz", hz)
}

func formatDuration(ns uint64) string {
	if ns >= 1_000_000_000 {
		return fmt.Sprintf("%.2f s", float64(ns)/1_000_000_000)
	}
	if ns >= 1_000_000 {
		return fmt.Sprintf("%.2f ms", float64(ns)/1_000_000)
	}
	if ns >= 1_000 {
		return fmt.Sprintf("%.2f us", float64(ns)/1_000)
	}
	return fmt.Sprintf("%d ns", ns)
}

func formatNs(ns uint64) string {
	return formatDuration(ns)
}

func formatData(data map[string]any) string {
	if len(data) == 0 {
		return ""
	}
	parts := make([]string, 0, len(data))
	for k, v := range data {
		parts = append(parts, fmt.Sprintf("%s=%v", k, v))
	}
	return strings.Join(parts, " ")
}

func collectKeys(frames []schema.Frame) []string {
	seen := make(map[string]bool)
	var keys []string
	for _, f := range frames {
		for k := range f.Data {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return keys
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./pkg/output/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/output/
git commit -m "feat: add output formatters (JSON, table, CSV)"
```

---

### Task 4: CLI Entrypoint & Helpers

**Files:**
- Create: `cmd/logicanalyzer/main.go`
- Create: `cmd/logicanalyzer/helpers.go`

- [ ] **Step 1: Create CLI helpers**

Create `cmd/logicanalyzer/helpers.go`:

```go
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(2)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

// parseChannels parses "0,1,2" into []int
func parseChannels(s string) []int {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	channels := make([]int, 0, len(parts))
	for _, p := range parts {
		ch, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			fatal("invalid channel: %q", p)
		}
		channels = append(channels, ch)
	}
	return channels
}

// parseLabels parses "CLK,MOSI,CS" into []string
func parseLabels(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// parseRate parses "10MHz", "1kHz", "115200" into Hz
func parseRate(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "auto" || s == "0" {
		return 0
	}
	multiplier := uint64(1)
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "mhz") {
		multiplier = 1_000_000
		s = strings.TrimSuffix(lower, "mhz")
	} else if strings.HasSuffix(lower, "khz") {
		multiplier = 1_000
		s = strings.TrimSuffix(lower, "khz")
	} else if strings.HasSuffix(lower, "hz") {
		s = strings.TrimSuffix(lower, "hz")
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		fatal("invalid rate: %q", s)
	}
	return uint64(val * float64(multiplier))
}

// parseDuration parses "500ms", "1s", "100us" into time.Duration
func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		fatal("invalid duration: %q", s)
	}
	return d
}

// parseKeyValuePairs parses "key=val,key2=val2" into map[string]any
func parseKeyValuePairs(s string) map[string]any {
	if s == "" {
		return nil
	}
	result := make(map[string]any)
	for _, pair := range strings.Split(s, ",") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			fatal("invalid key=value: %q", pair)
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		// Try int first, then float, then string
		if i, err := strconv.Atoi(val); err == nil {
			result[key] = i
		} else if f, err := strconv.ParseFloat(val, 64); err == nil {
			result[key] = f
		} else {
			result[key] = val
		}
	}
	return result
}

// parseChannelMap parses "clk=0,mosi=1,cs=2" into map[string]int
func parseChannelMap(s string) map[string]int {
	if s == "" {
		return nil
	}
	result := make(map[string]int)
	for _, pair := range strings.Split(s, ",") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			fatal("invalid channel map: %q", pair)
		}
		ch, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			fatal("invalid channel number: %q", parts[1])
		}
		result[strings.TrimSpace(parts[0])] = ch
	}
	return result
}
```

- [ ] **Step 2: Create main entrypoint**

Create `cmd/logicanalyzer/main.go`:

```go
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
```

- [ ] **Step 3: Commit**

```bash
git add cmd/logicanalyzer/main.go cmd/logicanalyzer/helpers.go
git commit -m "feat: add CLI entrypoint and flag parsing helpers"
```

---

### Task 5: CLI decode Command

**Files:**
- Create: `cmd/logicanalyzer/decode.go`

- [ ] **Step 1: Implement decode command**

Create `cmd/logicanalyzer/decode.go`:

```go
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
```

- [ ] **Step 2: Commit**

```bash
git add cmd/logicanalyzer/decode.go
git commit -m "feat: add CLI decode command"
```

---

### Task 6: CLI assert Command

**Files:**
- Create: `cmd/logicanalyzer/assert.go`

- [ ] **Step 1: Implement assert command**

Create `cmd/logicanalyzer/assert.go`:

```go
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
```

- [ ] **Step 2: Commit**

```bash
git add cmd/logicanalyzer/assert.go
git commit -m "feat: add CLI assert command for CI/CD assertions"
```

---

### Task 7: CLI diff, search, devices, survey Commands

**Files:**
- Create: `cmd/logicanalyzer/diff.go`
- Create: `cmd/logicanalyzer/search.go`
- Create: `cmd/logicanalyzer/devices.go`
- Create: `cmd/logicanalyzer/survey.go`

- [ ] **Step 1: Implement diff command**

Create `cmd/logicanalyzer/diff.go`:

```go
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
```

- [ ] **Step 2: Implement search command**

Create `cmd/logicanalyzer/search.go`:

```go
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
```

- [ ] **Step 3: Implement devices command**

Create `cmd/logicanalyzer/devices.go`:

```go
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
```

- [ ] **Step 4: Implement survey command**

Create `cmd/logicanalyzer/survey.go`:

```go
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analyzer"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
)

func cmdSurvey(args []string) {
	fs := flag.NewFlagSet("survey", flag.ExitOnError)
	duration := fs.String("duration", "100ms", "Survey duration")
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	d := parseDuration(*duration)

	// Without hardware, use mock device for demo
	fmt.Fprintln(os.Stderr, "Note: using mock device (hardware support in Phase 4)")

	a, err := analyzer.OpenMock(analyzer.MockConfig{
		NumChannels: 4,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	if err != nil {
		fatal("open mock: %v", err)
	}
	defer a.Close()

	report, err := a.Survey(d)
	if err != nil {
		fatal("survey: %v", err)
	}

	_ = time.Second // keep import

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, report)
	default:
		output.FormatChannelSurvey(os.Stdout, report)
	}
}
```

- [ ] **Step 5: Commit**

```bash
git add cmd/logicanalyzer/diff.go cmd/logicanalyzer/search.go cmd/logicanalyzer/devices.go cmd/logicanalyzer/survey.go
git commit -m "feat: add CLI diff, search, devices, and survey commands"
```

---

### Task 8: CLI session and decoder Commands

**Files:**
- Create: `cmd/logicanalyzer/session.go`
- Create: `cmd/logicanalyzer/decodercmd.go`

- [ ] **Step 1: Implement session command**

Create `cmd/logicanalyzer/session.go`:

```go
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

func cmdSession(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer session <list|show|tag> [flags]")
		os.Exit(1)
	}

	homeDir, _ := os.UserHomeDir()
	baseDir := filepath.Join(homeDir, ".logicanalyzer")
	mgr := session.NewManager(baseDir)

	subcmd := args[0]
	subargs := args[1:]

	switch subcmd {
	case "list":
		cmdSessionList(mgr, subargs)
	case "show":
		cmdSessionShow(mgr, subargs)
	case "tag":
		cmdSessionTag(mgr, subargs)
	default:
		fmt.Fprintf(os.Stderr, "unknown session subcommand: %s\n", subcmd)
		os.Exit(1)
	}
}

func cmdSessionList(mgr *session.Manager, args []string) {
	fs := flag.NewFlagSet("session list", flag.ExitOnError)
	limit := fs.Int("limit", 20, "Max sessions")
	tag := fs.String("tag", "", "Filter by tag")
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	sessions, err := mgr.ListSessions(*limit, *tag)
	if err != nil {
		fatal("list sessions: %v", err)
	}

	if len(sessions) == 0 {
		fmt.Println("No sessions found.")
		return
	}

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, sessions)
	default:
		fmt.Printf("Sessions (%d):\n", len(sessions))
		for _, s := range sessions {
			tags := ""
			if len(s.Tags) > 0 {
				tags = " [" + strings.Join(s.Tags, ", ") + "]"
			}
			captures := fmt.Sprintf("%d captures", len(s.Captures))
			fmt.Printf("  %s  %s  %s%s\n", s.ID, s.CreatedAt, captures, tags)
		}
	}
}

func cmdSessionShow(mgr *session.Manager, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer session show <session-id>")
		os.Exit(1)
	}
	id := args[0]

	sess, err := mgr.GetSession(id)
	if err != nil {
		fatal("get session: %v", err)
	}

	fmt.Printf("Session: %s\n", sess.ID)
	fmt.Printf("Created: %s\n", sess.CreatedAt)
	if len(sess.Tags) > 0 {
		fmt.Printf("Tags:    %s\n", strings.Join(sess.Tags, ", "))
	}
	if sess.Notes != "" {
		fmt.Printf("Notes:   %s\n", sess.Notes)
	}
	fmt.Printf("Captures: %d\n", len(sess.Captures))
	for i, capID := range sess.Captures {
		fmt.Printf("  %d. %s\n", i+1, capID)
	}
}

func cmdSessionTag(mgr *session.Manager, args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer session tag <session-id> <tag1,tag2,...>")
		os.Exit(1)
	}
	id := args[0]
	tags := strings.Split(args[1], ",")

	if err := mgr.Annotate(id, "", tags); err != nil {
		fatal("annotate: %v", err)
	}
	fmt.Printf("Tagged session %s with: %s\n", id, strings.Join(tags, ", "))
}
```

- [ ] **Step 2: Implement decoder command**

Create `cmd/logicanalyzer/decodercmd.go`:

```go
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
)

func cmdDecoder(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer decoder <list|info> [flags]")
		os.Exit(1)
	}

	subcmd := args[0]
	subargs := args[1:]

	switch subcmd {
	case "list":
		cmdDecoderList(subargs)
	case "info":
		cmdDecoderInfo(subargs)
	default:
		fmt.Fprintf(os.Stderr, "unknown decoder subcommand: %s\n", subcmd)
		os.Exit(1)
	}
}

func cmdDecoderList(args []string) {
	fs := flag.NewFlagSet("decoder list", flag.ExitOnError)
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	reg := native.NewRegistry()
	decoders := reg.All()

	summaries := make([]output.DecoderSummary, 0, len(decoders))
	for _, d := range decoders {
		info := d.Describe()
		summaries = append(summaries, output.DecoderSummary{
			ID:          info.ID,
			Name:        info.Name,
			Tier:        string(info.Tier),
			Description: info.Description,
		})
	}

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, summaries)
	default:
		output.FormatDecoderList(os.Stdout, summaries)
	}
}

func cmdDecoderInfo(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer decoder info <decoder-id>")
		os.Exit(1)
	}
	id := args[0]

	reg := native.NewRegistry()
	dec, ok := reg.Get(id)
	if !ok {
		fatal("decoder %q not found", id)
	}

	info := dec.Describe()
	fmt.Printf("Decoder: %s (%s)\n", info.Name, info.ID)
	fmt.Printf("Tier:    %s\n", info.Tier)
	fmt.Printf("Description: %s\n", info.Description)

	if len(info.RequiredChannels) > 0 {
		fmt.Println("\nRequired channels:")
		for _, ch := range info.RequiredChannels {
			fmt.Printf("  %s — %s\n", ch.Name, ch.Description)
		}
	}
	if len(info.OptionalChannels) > 0 {
		fmt.Println("\nOptional channels:")
		for _, ch := range info.OptionalChannels {
			fmt.Printf("  %s — %s\n", ch.Name, ch.Description)
		}
	}
	if len(info.Options) > 0 {
		fmt.Println("\nOptions:")
		for _, opt := range info.Options {
			fmt.Printf("  %s (%s) — %s [default: %v]\n", opt.ID, opt.Type, opt.Description, opt.Default)
			if len(opt.EnumValues) > 0 {
				fmt.Printf("    values: %v\n", opt.EnumValues)
			}
		}
	}
}
```

- [ ] **Step 3: Commit**

```bash
git add cmd/logicanalyzer/session.go cmd/logicanalyzer/decodercmd.go
git commit -m "feat: add CLI session and decoder commands"
```

---

### Task 9: CLI capture Command

**Files:**
- Create: `cmd/logicanalyzer/capture.go`

- [ ] **Step 1: Implement capture command**

Create `cmd/logicanalyzer/capture.go`:

```go
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analyzer"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func cmdCapture(args []string) {
	fs := flag.NewFlagSet("capture", flag.ExitOnError)
	channels := fs.String("channels", "", "Channels to capture (e.g. 0,1,2)")
	labels := fs.String("labels", "", "Channel labels (e.g. CLK,MOSI,CS)")
	rate := fs.String("rate", "auto", "Sample rate (e.g. 10MHz, auto)")
	duration := fs.String("duration", "500ms", "Capture duration")
	decodeProto := fs.String("decode", "", "Protocol to decode after capture")
	decodeOpt := fs.String("decode-opt", "", "Decoder options (e.g. cpol=0,cpha=0)")
	channelMap := fs.String("channel-map", "", "Channel mapping for decode (e.g. clk=0,mosi=1,cs=2)")
	format := fs.String("format", "table", "Output format: json, table, csv")
	outputFile := fs.String("output", "", "Output file")
	fs.Parse(args)

	fmt.Fprintln(os.Stderr, "Note: using mock device (hardware support in Phase 4)")

	// Parse flags
	chList := parseChannels(*channels)
	lblList := parseLabels(*labels)
	sampleRate := parseRate(*rate)
	dur := parseDuration(*duration)

	if len(chList) == 0 {
		chList = []int{0}
	}

	// Build channel configs
	chConfigs := make([]analyzer.ChannelConfig, len(chList))
	for i, ch := range chList {
		label := fmt.Sprintf("CH%d", ch)
		if i < len(lblList) {
			label = lblList[i]
		}
		chConfigs[i] = analyzer.ChannelConfig{Index: ch, Label: label}
	}

	numChannels := 0
	for _, ch := range chList {
		if ch+1 > numChannels {
			numChannels = ch + 1
		}
	}
	if numChannels < 1 {
		numChannels = 1
	}

	a, err := analyzer.OpenMock(analyzer.MockConfig{
		NumChannels: numChannels,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	if err != nil {
		fatal("open device: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(analyzer.CaptureConfig{
		Channels:   chConfigs,
		SampleRate: sampleRate,
		Duration:   dur,
	})
	if err != nil {
		fatal("capture: %v", err)
	}

	// Build CaptureResult
	captureResult := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID:           "cap_cli",
			Device:       "Mock",
			SampleRateHz: result.Buffer.SampleRate,
			SampleCount:  result.Buffer.NumSamples,
			DurationNs:   result.Buffer.NumSamples * 1_000_000_000 / result.Buffer.SampleRate,
		},
		Statistics: schema.Statistics{},
	}

	// Decode if requested
	if *decodeProto != "" {
		reg := native.NewRegistry()
		pipeline := decoder.NewPipeline(reg.All())

		chMap := parseChannelMap(*channelMap)
		opts := parseKeyValuePairs(*decodeOpt)

		results, err := pipeline.Decode(result.Buffer, []decoder.DecodeRequest{
			{DecoderID: *decodeProto, Channels: chMap, Options: opts},
		})
		if err != nil {
			fatal("decode: %v", err)
		}
		captureResult.Protocols = results
		for _, p := range results {
			captureResult.Statistics.TotalFrames += p.FrameCount
		}
	}

	// Output
	w := os.Stdout
	if *outputFile != "" {
		f, err := os.Create(*outputFile)
		if err != nil {
			fatal("create output: %v", err)
		}
		defer f.Close()
		w = f
	}

	switch *format {
	case "json":
		output.FormatJSON(w, captureResult)
	case "csv":
		output.FormatCSV(w, captureResult)
	default:
		output.FormatTable(w, captureResult)
	}
}
```

- [ ] **Step 2: Commit**

```bash
git add cmd/logicanalyzer/capture.go
git commit -m "feat: add CLI capture command"
```

---

### Task 10: Build Verification & CLI Smoke Test

**Files:**
- None created — this is a verification task

- [ ] **Step 1: Build the CLI binary**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go build -o logicanalyzer ./cmd/logicanalyzer/
```

Expected: Compiles without errors.

- [ ] **Step 2: Test help output**

```bash
./logicanalyzer --help
```

Expected: Usage text with all commands listed.

- [ ] **Step 3: Test decoder list**

```bash
./logicanalyzer decoder list
```

Expected: Table showing uart, spi, i2c decoders.

- [ ] **Step 4: Test decode on golden file**

```bash
./logicanalyzer decode testdata/golden/spi_flash_init.json
```

Expected: Table output showing SPI frames.

- [ ] **Step 5: Test assert on golden file**

```bash
./logicanalyzer assert testdata/golden/spi_flash_init.json --no-anomalies --frame-count "spi >= 2" --field "spi[0].mosi == 0x9F"
```

Expected: "PASS: all assertions passed"

- [ ] **Step 6: Test assert failure**

```bash
./logicanalyzer assert testdata/golden/spi_flash_init.json --frame-count "spi >= 100" ; echo "exit: $?"
```

Expected: "FAIL: assertion(s) failed" with exit code 1.

- [ ] **Step 7: Run all unit tests**

```bash
go test ./... -v 2>&1 | tail -20
```

Expected: All packages pass.

- [ ] **Step 8: Add binary to .gitignore and commit**

```bash
echo "logicanalyzer" >> .gitignore
git add .gitignore
git commit -m "chore: add binary to .gitignore"
```
