# Phase 1: Core Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the core engine that can decode protocol data from recorded/mock captures — the foundation all frontends depend on.

**Architecture:** Bottom-up build: types first, then HAL interfaces with mock/replay backends, edge detection, native protocol decoders (UART, SPI, I2C), anomaly detection, decoder pipeline with auto-detect, session storage, and the public Go library API. Everything is testable without hardware.

**Tech Stack:** Go 1.22+, standard library only (no external deps in Phase 1). goja and CGo come in Phase 4.

---

## File Map

| File | Responsibility |
|------|----------------|
| `go.mod` | Module definition |
| `pkg/schema/types.go` | All shared types: CaptureResult, Frame, Anomaly, ChannelInfo, etc. |
| `pkg/schema/json_test.go` | Verify types serialize/deserialize correctly |
| `pkg/hal/device.go` | Device interface, DeviceInfo, DeviceConfig, SampleBuffer |
| `pkg/hal/mock/mock.go` | Mock device: generates synthetic signals |
| `pkg/hal/mock/mock_test.go` | Tests for mock device |
| `pkg/hal/mock/signals.go` | Signal generators: clock, UART, SPI, I2C waveforms |
| `pkg/hal/mock/signals_test.go` | Tests for signal generators |
| `pkg/hal/replay/replay.go` | Replay device: reads from captured JSON files |
| `pkg/hal/replay/replay_test.go` | Tests for replay device |
| `pkg/decoder/edge.go` | Edge detector: raw samples to timestamped edges |
| `pkg/decoder/edge_test.go` | Tests for edge detector |
| `pkg/decoder/interface.go` | Decoder interface, DecoderInfo, DecoderOption |
| `pkg/decoder/pipeline.go` | Decoder pipeline: chaining, auto-detect |
| `pkg/decoder/pipeline_test.go` | Tests for pipeline |
| `pkg/decoder/native/registry.go` | Native decoder registry |
| `pkg/decoder/native/uart/uart.go` | UART decoder |
| `pkg/decoder/native/uart/uart_test.go` | UART decoder tests |
| `pkg/decoder/native/spi/spi.go` | SPI decoder |
| `pkg/decoder/native/spi/spi_test.go` | SPI decoder tests |
| `pkg/decoder/native/i2c/i2c.go` | I2C decoder |
| `pkg/decoder/native/i2c/i2c_test.go` | I2C decoder tests |
| `pkg/analysis/timing.go` | Timing analysis |
| `pkg/analysis/timing_test.go` | Timing analysis tests |
| `pkg/analysis/diff.go` | Capture comparison |
| `pkg/analysis/diff_test.go` | Diff tests |
| `pkg/analysis/search.go` | Frame search/query |
| `pkg/analysis/search_test.go` | Search tests |
| `pkg/session/session.go` | Session manager: create, list, annotate, store |
| `pkg/session/session_test.go` | Session tests |
| `pkg/analyzer/analyzer.go` | Public Go library API: Open, OpenReplay, OpenMock |
| `pkg/analyzer/analyzer_test.go` | Integration tests for public API |
| `testdata/golden/spi_flash_init.json` | Golden capture fixture: SPI flash JEDEC read |

---

### Task 1: Project Scaffolding & Core Types

**Files:**
- Create: `go.mod`
- Create: `pkg/schema/types.go`
- Create: `pkg/schema/json_test.go`

- [ ] **Step 1: Initialize Go module**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go mod init github.com/logicanalyzer/logicanalyzer
```

- [ ] **Step 2: Write the JSON serialization test**

Create `pkg/schema/json_test.go`:

```go
package schema

import (
	"encoding/json"
	"testing"
)

func TestCaptureResultJSON(t *testing.T) {
	result := CaptureResult{
		Capture: CaptureInfo{
			ID:           "cap_001",
			Timestamp:    "2026-03-26T14:30:22Z",
			Device:       "DSLogic Plus",
			SampleRateHz: 10_000_000,
			SampleCount:  5_000_000,
			DurationNs:   500_000_000,
			Channels: []ChannelActivity{
				{ID: 0, Label: "SPI_CLK", Active: true},
			},
		},
		Protocols: []ProtocolResult{
			{
				Decoder:     "spi",
				DecoderTier: "native",
				Channels:    map[string]int{"clk": 0, "mosi": 1},
				Frames: []Frame{
					{
						Index:      0,
						StartNs:    12340,
						EndNs:      45670,
						Data:       map[string]any{"mosi": "0x9F"},
						Annotation: "JEDEC Read ID command",
					},
				},
				FrameCount: 1,
				ErrorCount: 0,
			},
		},
		Anomalies: []Anomaly{
			{
				Severity:    "warning",
				Protocol:    "spi",
				FrameIndex:  intPtr(5),
				TimestampNs: 230100,
				Type:        "timing_violation",
				Message:     "CS deasserted mid-byte",
				Context:     map[string]any{"expected_bits": 8, "actual_bits": 6},
			},
		},
		Statistics: Statistics{
			TotalFrames:  42,
			AnomalyCount: 1,
			AnomaliesBySeverity: map[string]int{
				"warning": 1,
			},
			ChannelActivity: []ChannelStats{
				{ID: 0, Label: "SPI_CLK", EdgeCount: 336, FrequencyHz: floatPtr(1_000_000)},
			},
			ProtocolSummary: map[string]ProtocolStats{
				"spi": {Transactions: 12, BytesTransferred: 84, ErrorRate: 0.0},
			},
		},
		Session: SessionInfo{
			ID:           "sess_001",
			CaptureIndex: 0,
			Tags:         []string{"debug"},
			Notes:        "",
		},
	}

	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded CaptureResult
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Capture.ID != "cap_001" {
		t.Errorf("capture ID: got %q, want %q", decoded.Capture.ID, "cap_001")
	}
	if len(decoded.Protocols) != 1 {
		t.Fatalf("protocols: got %d, want 1", len(decoded.Protocols))
	}
	if decoded.Protocols[0].Frames[0].Data["mosi"] != "0x9F" {
		t.Errorf("mosi: got %v, want 0x9F", decoded.Protocols[0].Frames[0].Data["mosi"])
	}
	if decoded.Anomalies[0].Type != "timing_violation" {
		t.Errorf("anomaly type: got %q, want %q", decoded.Anomalies[0].Type, "timing_violation")
	}
	if decoded.Statistics.TotalFrames != 42 {
		t.Errorf("total frames: got %d, want 42", decoded.Statistics.TotalFrames)
	}
	if *decoded.Statistics.ChannelActivity[0].FrequencyHz != 1_000_000 {
		t.Errorf("frequency: got %f, want 1000000", *decoded.Statistics.ChannelActivity[0].FrequencyHz)
	}
}

func intPtr(i int) *int       { return &i }
func floatPtr(f float64) *float64 { return &f }
```

- [ ] **Step 3: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/schema/ -v
```

Expected: FAIL — types not defined.

- [ ] **Step 4: Implement core types**

Create `pkg/schema/types.go`:

```go
package schema

// CaptureResult is the canonical output of a logic analyzer capture.
// All frontends (MCP, CLI, Go library, web viewer) consume this format.
type CaptureResult struct {
	Capture    CaptureInfo      `json:"capture"`
	Protocols  []ProtocolResult `json:"protocols"`
	Anomalies  []Anomaly        `json:"anomalies"`
	Statistics Statistics       `json:"statistics"`
	Session    SessionInfo      `json:"session"`
}

type CaptureInfo struct {
	ID           string            `json:"id"`
	Timestamp    string            `json:"timestamp"`
	Device       string            `json:"device"`
	SampleRateHz uint64            `json:"sample_rate_hz"`
	SampleCount  uint64            `json:"sample_count"`
	DurationNs   uint64            `json:"duration_ns"`
	Channels     []ChannelActivity `json:"channels"`
	Trigger      *TriggerInfo      `json:"trigger,omitempty"`
}

type ChannelActivity struct {
	ID     int    `json:"id"`
	Label  string `json:"label"`
	Active bool   `json:"active"`
}

type TriggerInfo struct {
	Type      string  `json:"type"`
	Condition string  `json:"condition"`
	FiredAtNs *uint64 `json:"fired_at_ns,omitempty"`
}

type ProtocolResult struct {
	Decoder     string         `json:"decoder"`
	DecoderTier string         `json:"decoder_tier"`
	Channels    map[string]int `json:"channels"`
	Options     map[string]any `json:"options,omitempty"`
	Frames      []Frame        `json:"frames"`
	FrameCount  int            `json:"frame_count"`
	ErrorCount  int            `json:"error_count"`
}

type Frame struct {
	Index      int            `json:"index"`
	StartNs    uint64         `json:"start_ns"`
	EndNs      uint64         `json:"end_ns"`
	Data       map[string]any `json:"data"`
	Annotation string         `json:"annotation"`
	Anomalies  []string       `json:"anomalies,omitempty"`
}

type Anomaly struct {
	Severity    string         `json:"severity"`
	Protocol    string         `json:"protocol"`
	FrameIndex  *int           `json:"frame_index,omitempty"`
	TimestampNs uint64         `json:"timestamp_ns"`
	Type        string         `json:"type"`
	Message     string         `json:"message"`
	Context     map[string]any `json:"context,omitempty"`
}

type Statistics struct {
	TotalFrames         int                      `json:"total_frames"`
	AnomalyCount        int                      `json:"anomaly_count"`
	AnomaliesBySeverity map[string]int           `json:"anomalies_by_severity"`
	ChannelActivity     []ChannelStats           `json:"channel_activity"`
	ProtocolSummary     map[string]ProtocolStats `json:"protocol_summary"`
	Timing              *TimingStats             `json:"timing,omitempty"`
}

type ChannelStats struct {
	ID          int      `json:"id"`
	Label       string   `json:"label"`
	EdgeCount   int      `json:"edge_count"`
	FrequencyHz *float64 `json:"frequency_hz,omitempty"`
	DutyCycle   *float64 `json:"duty_cycle,omitempty"`
}

type ProtocolStats struct {
	Transactions     int     `json:"transactions"`
	BytesTransferred int     `json:"bytes_transferred"`
	ErrorRate        float64 `json:"error_rate"`
}

type TimingStats struct {
	CaptureStartNs  uint64  `json:"capture_start_ns"`
	CaptureEndNs    uint64  `json:"capture_end_ns"`
	TriggerOffsetNs *uint64 `json:"trigger_offset_ns,omitempty"`
}

type SessionInfo struct {
	ID           string   `json:"id"`
	CaptureIndex int      `json:"capture_index"`
	Tags         []string `json:"tags"`
	Notes        string   `json:"notes"`
}
```

- [ ] **Step 5: Run test to verify it passes**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/schema/ -v
```

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod pkg/schema/
git commit -m "feat: add core schema types and JSON serialization"
```

---

### Task 2: HAL Device Interface

**Files:**
- Create: `pkg/hal/device.go`

- [ ] **Step 1: Define the Device interface and supporting types**

Create `pkg/hal/device.go`:

```go
package hal

// Device represents a logic analyzer hardware device.
// Implementations: dslogic (CGo), mock (testing), replay (recorded data).
type Device interface {
	Info() DeviceInfo
	Configure(config DeviceConfig) error
	Channels() []ChannelInfo
	SetChannels(channels []ChannelConfig) error
	SetSampleRate(hz uint64) error
	SetTrigger(trigger TriggerConfig) error
	Start() error
	Stop() error
	Read() (*SampleBuffer, error)
	Close() error
}

type DeviceInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Vendor        string   `json:"vendor"`
	MaxChannels   int      `json:"max_channels"`
	MaxSampleRate uint64   `json:"max_sample_rate"`
	MemoryDepth   uint64   `json:"memory_depth"`
	Capabilities  []string `json:"capabilities"`
}

type DeviceConfig struct {
	VoltageThreshold float64 `json:"voltage_threshold"`
}

type ChannelInfo struct {
	Index   int    `json:"index"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

type ChannelConfig struct {
	Index   int    `json:"index"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

// TriggerConfig defines when a capture should start recording.
type TriggerConfig struct {
	Type string `json:"type"` // "edge", "pattern", "timeout"

	// Edge trigger fields
	Channel   int    `json:"channel,omitempty"`
	Edge      string `json:"edge,omitempty"` // "rising", "falling", "either"

	// Pattern trigger fields
	Channels []int  `json:"channels,omitempty"`
	Pattern  string `json:"pattern,omitempty"` // e.g. "1X0"

	// Timeout trigger fields
	IdleMs float64 `json:"idle_ms,omitempty"`

	// Compound trigger fields
	Operator   string          `json:"operator,omitempty"` // "and", "or", "sequence"
	Conditions []TriggerConfig `json:"conditions,omitempty"`
	TimeoutUs  float64         `json:"timeout_us,omitempty"`
}

// SampleBuffer holds raw captured samples.
// Data is stored as a flat byte slice: each sample is one byte per channel,
// with bit 0 of each byte being the channel value (0 or 1).
// For multi-channel captures, channels are interleaved per sample.
// For efficiency with many channels, samples are packed bitwise:
// each sample is ceil(numChannels/8) bytes, with channel N at bit N.
type SampleBuffer struct {
	NumChannels int      `json:"num_channels"`
	NumSamples  uint64   `json:"num_samples"`
	SampleRate  uint64   `json:"sample_rate"`
	Data        []byte   `json:"-"` // raw binary, not serialized to JSON
	StartTimeNs uint64   `json:"start_time_ns"`
}

// Sample returns the value (0 or 1) of a channel at a given sample index.
func (sb *SampleBuffer) Sample(channel int, sampleIdx uint64) byte {
	if channel >= sb.NumChannels || sampleIdx >= sb.NumSamples {
		return 0
	}
	bytesPerSample := (sb.NumChannels + 7) / 8
	byteOffset := uint64(bytesPerSample)*sampleIdx + uint64(channel/8)
	bitOffset := uint(channel % 8)
	if byteOffset >= uint64(len(sb.Data)) {
		return 0
	}
	return (sb.Data[byteOffset] >> bitOffset) & 1
}

// TimestampNs returns the absolute timestamp in nanoseconds for a sample index.
func (sb *SampleBuffer) TimestampNs(sampleIdx uint64) uint64 {
	if sb.SampleRate == 0 {
		return sb.StartTimeNs
	}
	return sb.StartTimeNs + (sampleIdx * 1_000_000_000 / sb.SampleRate)
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/hal/device.go
git commit -m "feat: add HAL device interface and SampleBuffer"
```

---

### Task 3: Mock Device — Signal Generators

**Files:**
- Create: `pkg/hal/mock/signals.go`
- Create: `pkg/hal/mock/signals_test.go`

- [ ] **Step 1: Write the signal generator tests**

Create `pkg/hal/mock/signals_test.go`:

```go
package mock

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
)

func TestClockSignal(t *testing.T) {
	// 1 MHz clock at 10 MHz sample rate = 10 samples per period
	// 5 samples high, 5 samples low
	gen := ClockSignal(1_000_000)
	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  20,
		SampleRate:  10_000_000,
		Data:        make([]byte, 20),
	}
	gen.Fill(buf, 0)

	// First half-period should be high (samples 0-4)
	for i := uint64(0); i < 5; i++ {
		if buf.Sample(0, i) != 1 {
			t.Errorf("sample %d: got %d, want 1 (high)", i, buf.Sample(0, i))
		}
	}
	// Second half-period should be low (samples 5-9)
	for i := uint64(5); i < 10; i++ {
		if buf.Sample(0, i) != 0 {
			t.Errorf("sample %d: got %d, want 0 (low)", i, buf.Sample(0, i))
		}
	}
	// Should repeat: sample 10 = high again
	if buf.Sample(0, 10) != 1 {
		t.Errorf("sample 10: got %d, want 1 (repeat)", buf.Sample(0, 10))
	}
}

func TestUARTSignal(t *testing.T) {
	// UART 115200 baud, 8N1, sending byte 0x55 ('U')
	// 0x55 = 01010101 in binary, LSB first
	// Frame: [START=0] [1] [0] [1] [0] [1] [0] [1] [0] [STOP=1]
	gen := UARTSignal(115200, []byte{0x55})
	sampleRate := uint64(1_152_000) // 10x baud rate
	samplesPerBit := sampleRate / 115200 // = 10

	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  samplesPerBit * 12, // enough for idle + frame
		SampleRate:  sampleRate,
		Data:        make([]byte, samplesPerBit*12),
	}
	gen.Fill(buf, 0)

	// UART idles high, so first sample should be 1 (idle)
	if buf.Sample(0, 0) != 1 {
		t.Errorf("idle: got %d, want 1", buf.Sample(0, 0))
	}
}

func TestSPISignal(t *testing.T) {
	// SPI: CLK on channel 0, MOSI on channel 1, CS on channel 2
	// Send 0x9F (JEDEC Read ID), CPOL=0, CPHA=0
	gen := SPISignal(1_000_000, []byte{0x9F}, 0, 0)
	sampleRate := uint64(10_000_000)
	// Need at least: CS low + 8 clock cycles + CS high
	numSamples := uint64(200)

	buf := &hal.SampleBuffer{
		NumChannels: 3,
		NumSamples:  numSamples,
		SampleRate:  sampleRate,
		Data:        make([]byte, numSamples), // ceil(3/8)=1 byte per sample
	}
	gen.Fill(buf, 0) // fills channels 0,1,2

	// CS (channel 2) should go low at some point
	csWentLow := false
	for i := uint64(0); i < numSamples; i++ {
		if buf.Sample(2, i) == 0 {
			csWentLow = true
			break
		}
	}
	if !csWentLow {
		t.Error("CS never went low")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/hal/mock/ -v
```

Expected: FAIL — package does not exist.

- [ ] **Step 3: Implement signal generators**

Create `pkg/hal/mock/signals.go`:

```go
package mock

import (
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
)

// SignalGenerator fills a SampleBuffer channel with a synthetic signal.
type SignalGenerator interface {
	// Fill writes signal data into the buffer starting at the given channel index.
	// Multi-channel generators (like SPI) write to consecutive channels starting at channelOffset.
	Fill(buf *hal.SampleBuffer, channelOffset int)
}

// setBit sets a single channel value in a sample buffer.
func setBit(buf *hal.SampleBuffer, channel int, sampleIdx uint64, value byte) {
	if channel >= buf.NumChannels || sampleIdx >= buf.NumSamples {
		return
	}
	bytesPerSample := (buf.NumChannels + 7) / 8
	byteOffset := uint64(bytesPerSample)*sampleIdx + uint64(channel/8)
	bitOffset := uint(channel % 8)
	if byteOffset >= uint64(len(buf.Data)) {
		return
	}
	if value == 1 {
		buf.Data[byteOffset] |= 1 << bitOffset
	} else {
		buf.Data[byteOffset] &^= 1 << bitOffset
	}
}

// clockGen generates a square wave at a given frequency.
type clockGen struct {
	frequencyHz uint64
}

// ClockSignal creates a generator for a square wave clock signal.
func ClockSignal(frequencyHz uint64) SignalGenerator {
	return &clockGen{frequencyHz: frequencyHz}
}

func (c *clockGen) Fill(buf *hal.SampleBuffer, channelOffset int) {
	if buf.SampleRate == 0 || c.frequencyHz == 0 {
		return
	}
	samplesPerPeriod := buf.SampleRate / c.frequencyHz
	if samplesPerPeriod == 0 {
		samplesPerPeriod = 1
	}
	halfPeriod := samplesPerPeriod / 2
	if halfPeriod == 0 {
		halfPeriod = 1
	}
	for i := uint64(0); i < buf.NumSamples; i++ {
		posInPeriod := i % samplesPerPeriod
		var val byte
		if posInPeriod < halfPeriod {
			val = 1
		}
		setBit(buf, channelOffset, i, val)
	}
}

// uartGen generates a UART signal (idle high, 8N1).
type uartGen struct {
	baudRate uint64
	data     []byte
}

// UARTSignal creates a generator for a UART TX signal (8N1, idle high).
func UARTSignal(baudRate uint64, data []byte) SignalGenerator {
	return &uartGen{baudRate: baudRate, data: data}
}

func (u *uartGen) Fill(buf *hal.SampleBuffer, channelOffset int) {
	if buf.SampleRate == 0 || u.baudRate == 0 {
		return
	}
	samplesPerBit := buf.SampleRate / u.baudRate
	if samplesPerBit == 0 {
		samplesPerBit = 1
	}

	// Start with idle high
	sampleIdx := uint64(0)
	idleBits := uint64(2) // 2 bit-times of idle before data
	for i := uint64(0); i < idleBits*samplesPerBit && sampleIdx < buf.NumSamples; i++ {
		setBit(buf, channelOffset, sampleIdx, 1)
		sampleIdx++
	}

	// Send each byte: START(0) + 8 data bits LSB first + STOP(1)
	for _, b := range u.data {
		// Start bit (low)
		for i := uint64(0); i < samplesPerBit && sampleIdx < buf.NumSamples; i++ {
			setBit(buf, channelOffset, sampleIdx, 0)
			sampleIdx++
		}
		// 8 data bits, LSB first
		for bit := 0; bit < 8; bit++ {
			val := (b >> uint(bit)) & 1
			for i := uint64(0); i < samplesPerBit && sampleIdx < buf.NumSamples; i++ {
				setBit(buf, channelOffset, sampleIdx, val)
				sampleIdx++
			}
		}
		// Stop bit (high)
		for i := uint64(0); i < samplesPerBit && sampleIdx < buf.NumSamples; i++ {
			setBit(buf, channelOffset, sampleIdx, 1)
			sampleIdx++
		}
	}

	// Fill remaining with idle (high)
	for sampleIdx < buf.NumSamples {
		setBit(buf, channelOffset, sampleIdx, 1)
		sampleIdx++
	}
}

// spiGen generates SPI signals across 3 channels: CLK, MOSI, CS.
type spiGen struct {
	clockHz uint64
	data    []byte
	cpol    byte // clock polarity: 0 or 1
	cpha    byte // clock phase: 0 or 1
}

// SPISignal creates a generator for SPI signals.
// Uses 3 consecutive channels starting at channelOffset: CLK, MOSI, CS.
func SPISignal(clockHz uint64, data []byte, cpol, cpha byte) SignalGenerator {
	return &spiGen{clockHz: clockHz, data: data, cpol: cpol, cpha: cpha}
}

func (s *spiGen) Fill(buf *hal.SampleBuffer, channelOffset int) {
	if buf.SampleRate == 0 || s.clockHz == 0 {
		return
	}
	clkCh := channelOffset
	mosiCh := channelOffset + 1
	csCh := channelOffset + 2

	samplesPerHalfClock := buf.SampleRate / (s.clockHz * 2)
	if samplesPerHalfClock == 0 {
		samplesPerHalfClock = 1
	}

	sampleIdx := uint64(0)
	idleClk := s.cpol

	// Idle period: CS high, CLK at idle, MOSI low
	idleSamples := samplesPerHalfClock * 4
	for i := uint64(0); i < idleSamples && sampleIdx < buf.NumSamples; i++ {
		setBit(buf, clkCh, sampleIdx, idleClk)
		setBit(buf, mosiCh, sampleIdx, 0)
		setBit(buf, csCh, sampleIdx, 1)
		sampleIdx++
	}

	// CS goes low
	for _, b := range s.data {
		// For each byte, clock out 8 bits MSB first
		for bit := 7; bit >= 0; bit-- {
			dataVal := (b >> uint(bit)) & 1

			if s.cpha == 0 {
				// CPHA=0: data setup on leading edge, sampled on trailing edge
				// Leading half: data is set, clock is at idle polarity
				for i := uint64(0); i < samplesPerHalfClock && sampleIdx < buf.NumSamples; i++ {
					setBit(buf, clkCh, sampleIdx, idleClk)
					setBit(buf, mosiCh, sampleIdx, dataVal)
					setBit(buf, csCh, sampleIdx, 0)
					sampleIdx++
				}
				// Trailing half: clock toggles
				for i := uint64(0); i < samplesPerHalfClock && sampleIdx < buf.NumSamples; i++ {
					setBit(buf, clkCh, sampleIdx, 1-idleClk)
					setBit(buf, mosiCh, sampleIdx, dataVal)
					setBit(buf, csCh, sampleIdx, 0)
					sampleIdx++
				}
			} else {
				// CPHA=1: data setup on trailing edge, sampled on next leading
				for i := uint64(0); i < samplesPerHalfClock && sampleIdx < buf.NumSamples; i++ {
					setBit(buf, clkCh, sampleIdx, 1-idleClk)
					setBit(buf, mosiCh, sampleIdx, dataVal)
					setBit(buf, csCh, sampleIdx, 0)
					sampleIdx++
				}
				for i := uint64(0); i < samplesPerHalfClock && sampleIdx < buf.NumSamples; i++ {
					setBit(buf, clkCh, sampleIdx, idleClk)
					setBit(buf, mosiCh, sampleIdx, dataVal)
					setBit(buf, csCh, sampleIdx, 0)
					sampleIdx++
				}
			}
		}
	}

	// CS goes high, return to idle
	for sampleIdx < buf.NumSamples {
		setBit(buf, clkCh, sampleIdx, idleClk)
		setBit(buf, mosiCh, sampleIdx, 0)
		setBit(buf, csCh, sampleIdx, 1)
		sampleIdx++
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/hal/mock/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/hal/mock/signals.go pkg/hal/mock/signals_test.go
git commit -m "feat: add mock signal generators (clock, UART, SPI)"
```

---

### Task 4: Mock Device

**Files:**
- Create: `pkg/hal/mock/mock.go`
- Create: `pkg/hal/mock/mock_test.go`

- [ ] **Step 1: Write the mock device test**

Create `pkg/hal/mock/mock_test.go`:

```go
package mock

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
)

func TestMockDeviceImplementsInterface(t *testing.T) {
	var _ hal.Device = (*MockDevice)(nil)
}

func TestMockDeviceLifecycle(t *testing.T) {
	dev := New(Config{
		Name:        "Mock Logic Analyzer",
		NumChannels: 4,
		SampleRate:  10_000_000,
		NumSamples:  1000,
		Signals: []SignalConfig{
			{Channel: 0, Generator: ClockSignal(1_000_000)},
		},
	})

	info := dev.Info()
	if info.Name != "Mock Logic Analyzer" {
		t.Errorf("name: got %q, want %q", info.Name, "Mock Logic Analyzer")
	}
	if info.MaxChannels != 4 {
		t.Errorf("channels: got %d, want 4", info.MaxChannels)
	}

	if err := dev.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}

	buf, err := dev.Read()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if buf.NumSamples != 1000 {
		t.Errorf("samples: got %d, want 1000", buf.NumSamples)
	}
	if buf.SampleRate != 10_000_000 {
		t.Errorf("sample rate: got %d, want 10000000", buf.SampleRate)
	}

	// Channel 0 should have clock data
	if buf.Sample(0, 0) != 1 {
		t.Errorf("ch0 sample 0: got %d, want 1", buf.Sample(0, 0))
	}

	if err := dev.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := dev.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/hal/mock/ -v -run TestMockDevice
```

Expected: FAIL — MockDevice not defined.

- [ ] **Step 3: Implement mock device**

Create `pkg/hal/mock/mock.go`:

```go
package mock

import (
	"fmt"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
)

// Config configures a mock device.
type Config struct {
	Name        string
	NumChannels int
	SampleRate  uint64
	NumSamples  uint64
	Signals     []SignalConfig
}

// SignalConfig binds a signal generator to a channel.
type SignalConfig struct {
	Channel   int
	Generator SignalGenerator
}

// MockDevice is a mock logic analyzer that generates synthetic signals.
type MockDevice struct {
	config   Config
	channels []hal.ChannelInfo
	started  bool
	closed   bool
}

// New creates a new mock device.
func New(config Config) *MockDevice {
	channels := make([]hal.ChannelInfo, config.NumChannels)
	for i := range channels {
		channels[i] = hal.ChannelInfo{
			Index:   i,
			Label:   fmt.Sprintf("CH%d", i),
			Enabled: true,
		}
	}
	return &MockDevice{
		config:   config,
		channels: channels,
	}
}

func (m *MockDevice) Info() hal.DeviceInfo {
	return hal.DeviceInfo{
		ID:            "mock-001",
		Name:          m.config.Name,
		Vendor:        "Mock",
		MaxChannels:   m.config.NumChannels,
		MaxSampleRate: m.config.SampleRate,
		MemoryDepth:   m.config.NumSamples,
		Capabilities:  []string{"trigger", "continuous"},
	}
}

func (m *MockDevice) Configure(config hal.DeviceConfig) error {
	return nil
}

func (m *MockDevice) Channels() []hal.ChannelInfo {
	return m.channels
}

func (m *MockDevice) SetChannels(channels []hal.ChannelConfig) error {
	for _, ch := range channels {
		if ch.Index >= m.config.NumChannels {
			return fmt.Errorf("channel %d out of range (max %d)", ch.Index, m.config.NumChannels-1)
		}
		m.channels[ch.Index].Label = ch.Label
		m.channels[ch.Index].Enabled = ch.Enabled
	}
	return nil
}

func (m *MockDevice) SetSampleRate(hz uint64) error {
	m.config.SampleRate = hz
	return nil
}

func (m *MockDevice) SetTrigger(trigger hal.TriggerConfig) error {
	return nil
}

func (m *MockDevice) Start() error {
	if m.closed {
		return fmt.Errorf("device is closed")
	}
	m.started = true
	return nil
}

func (m *MockDevice) Stop() error {
	m.started = false
	return nil
}

func (m *MockDevice) Read() (*hal.SampleBuffer, error) {
	if !m.started {
		return nil, fmt.Errorf("device not started")
	}
	bytesPerSample := (m.config.NumChannels + 7) / 8
	buf := &hal.SampleBuffer{
		NumChannels: m.config.NumChannels,
		NumSamples:  m.config.NumSamples,
		SampleRate:  m.config.SampleRate,
		Data:        make([]byte, uint64(bytesPerSample)*m.config.NumSamples),
	}

	for _, sig := range m.config.Signals {
		sig.Generator.Fill(buf, sig.Channel)
	}

	return buf, nil
}

func (m *MockDevice) Close() error {
	m.started = false
	m.closed = true
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/hal/mock/ -v
```

Expected: PASS (all tests including signal generator tests)

- [ ] **Step 5: Commit**

```bash
git add pkg/hal/mock/mock.go pkg/hal/mock/mock_test.go
git commit -m "feat: add mock device implementing HAL interface"
```

---

### Task 5: Edge Detector

**Files:**
- Create: `pkg/decoder/edge.go`
- Create: `pkg/decoder/edge_test.go`

- [ ] **Step 1: Write edge detector tests**

Create `pkg/decoder/edge_test.go`:

```go
package decoder

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestDetectEdges(t *testing.T) {
	// 1 MHz clock at 10 MHz sample rate
	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  10_000_000,
		NumSamples:  100,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	edges := DetectEdges(buf, 0)

	if len(edges) == 0 {
		t.Fatal("no edges detected")
	}

	// First edge should be falling (clock starts high, goes low at half period)
	if edges[0].Direction != Falling {
		t.Errorf("first edge: got %v, want Falling", edges[0].Direction)
	}
}

func TestChannelActivity(t *testing.T) {
	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  10_000_000,
		NumSamples:  1000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
			// Channel 1: no signal (stays 0)
			// Channel 2: no signal (stays 0)
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	report := AnalyzeChannels(buf)

	if len(report) != 3 {
		t.Fatalf("expected 3 channel reports, got %d", len(report))
	}

	// Channel 0 should be active with ~1 MHz
	if report[0].EdgeCount == 0 {
		t.Error("ch0: expected edges")
	}
	if report[0].FrequencyHz == nil {
		t.Error("ch0: expected frequency estimate")
	} else {
		freq := *report[0].FrequencyHz
		if freq < 900_000 || freq > 1_100_000 {
			t.Errorf("ch0 frequency: got %f, want ~1000000", freq)
		}
	}

	// Channel 1 should be inactive
	if report[1].EdgeCount != 0 {
		t.Errorf("ch1: expected 0 edges, got %d", report[1].EdgeCount)
	}
}

func TestEdgeStreamIteration(t *testing.T) {
	buf := &hal.SampleBuffer{
		NumChannels: 1,
		NumSamples:  10,
		SampleRate:  10_000_000,
		Data:        make([]byte, 10),
	}
	// Manual signal: 0,0,1,1,1,0,0,1,1,0
	// Edges: rising at 2, falling at 5, rising at 7, falling at 9
	for _, i := range []uint64{2, 3, 4, 7, 8} {
		buf.Data[i] = 1
	}

	edges := DetectEdges(buf, 0)

	expected := []struct {
		idx uint64
		dir EdgeDirection
	}{
		{2, Rising},
		{5, Falling},
		{7, Rising},
		{9, Falling},
	}

	if len(edges) != len(expected) {
		t.Fatalf("got %d edges, want %d", len(edges), len(expected))
	}

	for i, e := range expected {
		if edges[i].SampleIndex != e.idx {
			t.Errorf("edge %d index: got %d, want %d", i, edges[i].SampleIndex, e.idx)
		}
		if edges[i].Direction != e.dir {
			t.Errorf("edge %d direction: got %v, want %v", i, edges[i].Direction, e.dir)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/ -v
```

Expected: FAIL — types not defined.

- [ ] **Step 3: Implement edge detector**

Create `pkg/decoder/edge.go`:

```go
package decoder

import (
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// EdgeDirection indicates whether an edge is rising or falling.
type EdgeDirection int

const (
	Rising  EdgeDirection = iota
	Falling
)

func (d EdgeDirection) String() string {
	if d == Rising {
		return "rising"
	}
	return "falling"
}

// Edge represents a single signal transition on one channel.
type Edge struct {
	SampleIndex uint64
	TimestampNs uint64
	Direction   EdgeDirection
}

// DetectEdges finds all rising and falling edges on a channel.
func DetectEdges(buf *hal.SampleBuffer, channel int) []Edge {
	if buf.NumSamples < 2 {
		return nil
	}

	edges := make([]Edge, 0, buf.NumSamples/10) // rough estimate
	prev := buf.Sample(channel, 0)

	for i := uint64(1); i < buf.NumSamples; i++ {
		curr := buf.Sample(channel, i)
		if curr != prev {
			dir := Rising
			if curr == 0 {
				dir = Falling
			}
			edges = append(edges, Edge{
				SampleIndex: i,
				TimestampNs: buf.TimestampNs(i),
				Direction:   dir,
			})
		}
		prev = curr
	}

	return edges
}

// AnalyzeChannels produces an activity report for all channels in a buffer.
func AnalyzeChannels(buf *hal.SampleBuffer) []schema.ChannelStats {
	reports := make([]schema.ChannelStats, buf.NumChannels)

	for ch := 0; ch < buf.NumChannels; ch++ {
		edges := DetectEdges(buf, ch)
		reports[ch] = schema.ChannelStats{
			ID:        ch,
			EdgeCount: len(edges),
		}

		if len(edges) < 2 {
			continue
		}

		// Estimate frequency from edge intervals
		// For a clock signal, the period = 2 * average interval between consecutive same-direction edges
		// Simpler: frequency = number_of_rising_edges / total_time
		risingCount := 0
		for _, e := range edges {
			if e.Direction == Rising {
				risingCount++
			}
		}

		if risingCount >= 2 {
			// Find first and last rising edge
			var firstRising, lastRising uint64
			foundFirst := false
			for _, e := range edges {
				if e.Direction == Rising {
					if !foundFirst {
						firstRising = e.TimestampNs
						foundFirst = true
					}
					lastRising = e.TimestampNs
				}
			}
			if lastRising > firstRising {
				intervalNs := float64(lastRising - firstRising)
				freq := float64(risingCount-1) * 1_000_000_000 / intervalNs
				reports[ch].FrequencyHz = &freq
			}
		}

		// Duty cycle: fraction of time the signal is high
		highCount := uint64(0)
		for i := uint64(0); i < buf.NumSamples; i++ {
			if buf.Sample(ch, i) == 1 {
				highCount++
			}
		}
		duty := float64(highCount) / float64(buf.NumSamples)
		reports[ch].DutyCycle = &duty
	}

	return reports
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/decoder/edge.go pkg/decoder/edge_test.go
git commit -m "feat: add edge detector and channel activity analysis"
```

---

### Task 6: Decoder Interface

**Files:**
- Create: `pkg/decoder/interface.go`

- [ ] **Step 1: Define the decoder interface**

Create `pkg/decoder/interface.go`:

```go
package decoder

import (
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// DecoderTier identifies which decoder system produced a result.
type DecoderTier string

const (
	TierSigrok DecoderTier = "sigrok"
	TierNative DecoderTier = "native"
	TierJS     DecoderTier = "js"
)

// Decoder decodes raw samples into protocol frames.
type Decoder interface {
	ID() string
	Describe() DecoderInfo
	Decode(buf *hal.SampleBuffer, opts DecoderOptions) (*DecodeResult, error)
	DetectApplicability(buf *hal.SampleBuffer) float64
}

// DecoderInfo describes a decoder's requirements and capabilities.
type DecoderInfo struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	RequiredChannels []ChannelRole   `json:"required_channels"`
	OptionalChannels []ChannelRole   `json:"optional_channels,omitempty"`
	Options          []DecoderOption `json:"options,omitempty"`
	Tier             DecoderTier     `json:"tier"`
}

// ChannelRole describes a channel's role in a protocol (e.g., "clk", "mosi").
type ChannelRole struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// DecoderOption describes a configurable parameter for a decoder.
type DecoderOption struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Type        string   `json:"type"` // "int", "string", "enum", "bool"
	Default     any      `json:"default"`
	EnumValues  []string `json:"enum_values,omitempty"`
}

// DecoderOptions carries channel mapping and decoder-specific settings.
type DecoderOptions struct {
	Channels map[string]int // role name -> channel index
	Options  map[string]any // decoder-specific options
}

// DecodeResult holds the output of a decoder.
type DecodeResult struct {
	Frames    []schema.Frame   `json:"frames"`
	Anomalies []schema.Anomaly `json:"anomalies"`
}
```

- [ ] **Step 2: Commit**

```bash
git add pkg/decoder/interface.go
git commit -m "feat: add decoder interface and types"
```

---

### Task 7: UART Decoder

**Files:**
- Create: `pkg/decoder/native/uart/uart.go`
- Create: `pkg/decoder/native/uart/uart_test.go`

- [ ] **Step 1: Write UART decoder tests**

Create `pkg/decoder/native/uart/uart_test.go`:

```go
package uart

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestUARTDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

func TestDecodeSimpleByte(t *testing.T) {
	// Generate UART signal: 115200 baud, byte 0x55
	sampleRate := uint64(1_152_000) // 10x baud
	samplesPerBit := sampleRate / 115200
	numSamples := samplesPerBit * 20 // plenty for idle + 1 byte frame

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) != 1 {
		t.Fatalf("frames: got %d, want 1", len(result.Frames))
	}

	frame := result.Frames[0]
	if frame.Data["value"] != "0x55" {
		t.Errorf("value: got %v, want 0x55", frame.Data["value"])
	}
}

func TestDecodeMultipleBytes(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	data := []byte{0x48, 0x65, 0x6C} // "Hel"
	numSamples := samplesPerBit * uint64(20+len(data)*12)

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, data)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) != 3 {
		t.Fatalf("frames: got %d, want 3", len(result.Frames))
	}

	expected := []string{"0x48", "0x65", "0x6C"}
	for i, exp := range expected {
		if result.Frames[i].Data["value"] != exp {
			t.Errorf("frame %d: got %v, want %s", i, result.Frames[i].Data["value"], exp)
		}
	}
}

func TestDetectApplicability(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	numSamples := samplesPerBit * 30

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	confidence := dec.DetectApplicability(buf)

	if confidence < 0.3 {
		t.Errorf("confidence too low for UART signal: %f", confidence)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/uart/ -v
```

Expected: FAIL — package not found.

- [ ] **Step 3: Implement UART decoder**

Create `pkg/decoder/native/uart/uart.go`:

```go
package uart

import (
	"fmt"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// Decoder decodes UART (8N1) signals.
type Decoder struct{}

func New() *Decoder {
	return &Decoder{}
}

func (d *Decoder) ID() string { return "uart" }

func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "uart",
		Name:        "UART",
		Description: "Asynchronous serial (UART/RS-232), 8N1",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "rx", Description: "Receive data line"},
		},
		OptionalChannels: []decoder.ChannelRole{
			{Name: "tx", Description: "Transmit data line"},
		},
		Options: []decoder.DecoderOption{
			{ID: "baud_rate", Name: "Baud Rate", Description: "Baud rate in bps", Type: "int", Default: 115200},
			{ID: "bit_order", Name: "Bit Order", Description: "LSB or MSB first", Type: "enum", Default: "lsb", EnumValues: []string{"lsb", "msb"}},
		},
		Tier: decoder.TierNative,
	}
}

func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	rxCh, ok := opts.Channels["rx"]
	if !ok {
		return nil, fmt.Errorf("uart: required channel 'rx' not mapped")
	}

	baudRate := uint64(115200)
	if br, ok := opts.Options["baud_rate"]; ok {
		switch v := br.(type) {
		case int:
			baudRate = uint64(v)
		case float64:
			baudRate = uint64(v)
		case uint64:
			baudRate = v
		}
	}

	bitOrder := "lsb"
	if bo, ok := opts.Options["bit_order"]; ok {
		if s, ok := bo.(string); ok {
			bitOrder = s
		}
	}

	if buf.SampleRate == 0 || baudRate == 0 {
		return nil, fmt.Errorf("uart: sample rate and baud rate must be > 0")
	}

	samplesPerBit := float64(buf.SampleRate) / float64(baudRate)
	if samplesPerBit < 1 {
		return nil, fmt.Errorf("uart: sample rate %d too low for baud rate %d", buf.SampleRate, baudRate)
	}

	result := &decoder.DecodeResult{}
	frameIndex := 0
	i := uint64(0)

	for i < buf.NumSamples {
		// Look for start bit (falling edge: idle high -> low)
		if buf.Sample(rxCh, i) == 1 {
			i++
			continue
		}

		// Potential start bit found. Verify by sampling at center of start bit.
		startSample := i
		centerOffset := uint64(samplesPerBit / 2)
		if startSample+centerOffset >= buf.NumSamples {
			break
		}
		if buf.Sample(rxCh, startSample+centerOffset) != 0 {
			// Not a real start bit (glitch)
			i++
			continue
		}

		// Read 8 data bits, sampling at center of each bit
		var byteVal byte
		valid := true
		for bit := 0; bit < 8; bit++ {
			bitCenter := startSample + uint64(float64(1+bit)*samplesPerBit+samplesPerBit/2)
			if bitCenter >= buf.NumSamples {
				valid = false
				break
			}
			bitVal := buf.Sample(rxCh, bitCenter)
			if bitOrder == "lsb" {
				byteVal |= bitVal << uint(bit)
			} else {
				byteVal |= bitVal << uint(7-bit)
			}
		}

		if !valid {
			break
		}

		// Check stop bit
		stopCenter := startSample + uint64(9*samplesPerBit+samplesPerBit/2)
		hasFramingError := false
		if stopCenter < buf.NumSamples && buf.Sample(rxCh, stopCenter) != 1 {
			hasFramingError = true
		}

		frameStart := buf.TimestampNs(startSample)
		frameEnd := buf.TimestampNs(startSample + uint64(10*samplesPerBit))

		frame := schema.Frame{
			Index:      frameIndex,
			StartNs:    frameStart,
			EndNs:      frameEnd,
			Data:       map[string]any{"value": fmt.Sprintf("0x%02X", byteVal)},
			Annotation: fmt.Sprintf("0x%02X", byteVal),
		}

		if byteVal >= 0x20 && byteVal < 0x7F {
			frame.Annotation = fmt.Sprintf("0x%02X '%c'", byteVal, byteVal)
		}

		result.Frames = append(result.Frames, frame)

		if hasFramingError {
			result.Anomalies = append(result.Anomalies, schema.Anomaly{
				Severity:    "error",
				Protocol:    "uart",
				FrameIndex:  &frameIndex,
				TimestampNs: frameEnd,
				Type:        "framing_error",
				Message:     fmt.Sprintf("Stop bit not high at frame %d (byte 0x%02X)", frameIndex, byteVal),
				Context:     map[string]any{"byte": fmt.Sprintf("0x%02X", byteVal)},
			})
		}

		frameIndex++
		// Advance past this frame
		i = startSample + uint64(10*samplesPerBit)
	}

	return result, nil
}

func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	// UART detection heuristic:
	// 1. Signal should idle high
	// 2. Should have falling edges (start bits)
	// 3. Pulse widths should be consistent (multiples of bit time)

	bestConfidence := 0.0

	for ch := 0; ch < buf.NumChannels; ch++ {
		edges := decoder.DetectEdges(buf, ch)
		if len(edges) < 2 {
			continue
		}

		// Check if signal idles high (first and last samples)
		if buf.Sample(ch, 0) != 1 {
			continue
		}
		if buf.Sample(ch, buf.NumSamples-1) != 1 {
			continue
		}

		// Count falling edges (potential start bits)
		fallingCount := 0
		for _, e := range edges {
			if e.Direction == decoder.Falling {
				fallingCount++
			}
		}
		if fallingCount == 0 {
			continue
		}

		// Basic heuristic: if it idles high and has falling edges, it might be UART
		confidence := 0.3
		if fallingCount >= 2 {
			confidence = 0.5
		}
		if confidence > bestConfidence {
			bestConfidence = confidence
		}
	}

	return bestConfidence
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/uart/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/decoder/native/uart/
git commit -m "feat: add native UART decoder (8N1)"
```

---

### Task 8: SPI Decoder

**Files:**
- Create: `pkg/decoder/native/spi/spi.go`
- Create: `pkg/decoder/native/spi/spi_test.go`

- [ ] **Step 1: Write SPI decoder tests**

Create `pkg/decoder/native/spi/spi_test.go`:

```go
package spi

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestSPIDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

func TestDecodeSingleByte(t *testing.T) {
	sampleRate := uint64(10_000_000) // 10 MHz
	numSamples := uint64(500)

	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F}, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
		Options:  map[string]any{"cpol": 0, "cpha": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) < 1 {
		t.Fatalf("frames: got %d, want >= 1", len(result.Frames))
	}

	frame := result.Frames[0]
	mosi, ok := frame.Data["mosi"]
	if !ok {
		t.Fatal("frame missing 'mosi' field")
	}
	if mosi != "0x9F" {
		t.Errorf("mosi: got %v, want 0x9F", mosi)
	}
}

func TestDecodeMultipleBytes(t *testing.T) {
	sampleRate := uint64(10_000_000)
	numSamples := uint64(1000)
	data := []byte{0x9F, 0x00, 0x00}

	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, data, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
		Options:  map[string]any{"cpol": 0, "cpha": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) != 3 {
		t.Fatalf("frames: got %d, want 3", len(result.Frames))
	}

	expected := []string{"0x9F", "0x00", "0x00"}
	for i, exp := range expected {
		if result.Frames[i].Data["mosi"] != exp {
			t.Errorf("frame %d mosi: got %v, want %s", i, result.Frames[i].Data["mosi"], exp)
		}
	}
}

func TestDetectApplicability(t *testing.T) {
	sampleRate := uint64(10_000_000)
	numSamples := uint64(500)

	dev := mock.New(mock.Config{
		NumChannels: 3,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F}, 0, 0)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	dec := New()
	confidence := dec.DetectApplicability(buf)

	if confidence < 0.3 {
		t.Errorf("confidence too low for SPI signal: %f", confidence)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/spi/ -v
```

Expected: FAIL — package not found.

- [ ] **Step 3: Implement SPI decoder**

Create `pkg/decoder/native/spi/spi.go`:

```go
package spi

import (
	"fmt"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

type Decoder struct{}

func New() *Decoder { return &Decoder{} }

func (d *Decoder) ID() string { return "spi" }

func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "spi",
		Name:        "SPI",
		Description: "Serial Peripheral Interface bus",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "clk", Description: "Clock signal (SCK)"},
			{Name: "mosi", Description: "Master Out Slave In data"},
			{Name: "cs", Description: "Chip Select (active low)"},
		},
		OptionalChannels: []decoder.ChannelRole{
			{Name: "miso", Description: "Master In Slave Out data"},
		},
		Options: []decoder.DecoderOption{
			{ID: "cpol", Name: "Clock Polarity", Description: "Clock idle state: 0=low, 1=high", Type: "int", Default: 0},
			{ID: "cpha", Name: "Clock Phase", Description: "Data sampling: 0=leading edge, 1=trailing edge", Type: "int", Default: 0},
			{ID: "bit_order", Name: "Bit Order", Description: "MSB or LSB first", Type: "enum", Default: "msb", EnumValues: []string{"msb", "lsb"}},
			{ID: "word_size", Name: "Word Size", Description: "Bits per word", Type: "int", Default: 8},
		},
		Tier: decoder.TierNative,
	}
}

func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	clkCh, ok := opts.Channels["clk"]
	if !ok {
		return nil, fmt.Errorf("spi: required channel 'clk' not mapped")
	}
	mosiCh, ok := opts.Channels["mosi"]
	if !ok {
		return nil, fmt.Errorf("spi: required channel 'mosi' not mapped")
	}
	csCh, ok := opts.Channels["cs"]
	if !ok {
		return nil, fmt.Errorf("spi: required channel 'cs' not mapped")
	}
	misoCh := -1
	if ch, ok := opts.Channels["miso"]; ok {
		misoCh = ch
	}

	cpol := byte(0)
	if v, ok := opts.Options["cpol"]; ok {
		cpol = toByte(v)
	}
	cpha := byte(0)
	if v, ok := opts.Options["cpha"]; ok {
		cpha = toByte(v)
	}
	bitOrder := "msb"
	if v, ok := opts.Options["bit_order"]; ok {
		if s, ok := v.(string); ok {
			bitOrder = s
		}
	}
	wordSize := 8
	if v, ok := opts.Options["word_size"]; ok {
		wordSize = toInt(v)
	}

	// Find clock edges
	clkEdges := decoder.DetectEdges(buf, clkCh)

	// Determine which edges to sample on
	// CPOL=0, CPHA=0: sample on rising edge
	// CPOL=0, CPHA=1: sample on falling edge
	// CPOL=1, CPHA=0: sample on falling edge
	// CPOL=1, CPHA=1: sample on rising edge
	sampleOnRising := (cpol == 0 && cpha == 0) || (cpol == 1 && cpha == 1)

	result := &decoder.DecodeResult{}
	frameIndex := 0
	var mosiByte byte
	var misoByte byte
	bitCount := 0
	var frameStartNs uint64
	inTransaction := false

	for _, edge := range clkEdges {
		// Check CS — only decode when CS is low
		csVal := buf.Sample(csCh, edge.SampleIndex)
		if csVal == 1 {
			// CS high: if we were in a transaction, finalize partial byte
			if inTransaction && bitCount > 0 {
				result.Anomalies = append(result.Anomalies, schema.Anomaly{
					Severity:    "warning",
					Protocol:    "spi",
					FrameIndex:  &frameIndex,
					TimestampNs: edge.TimestampNs,
					Type:        "incomplete_byte",
					Message:     fmt.Sprintf("CS deasserted mid-byte, only %d of %d bits clocked", bitCount, wordSize),
					Context:     map[string]any{"expected_bits": wordSize, "actual_bits": bitCount},
				})
				bitCount = 0
				mosiByte = 0
				misoByte = 0
			}
			inTransaction = false
			continue
		}

		inTransaction = true

		// Only sample on the correct edge
		isRising := edge.Direction == decoder.Rising
		if sampleOnRising != isRising {
			continue
		}

		if bitCount == 0 {
			frameStartNs = edge.TimestampNs
		}

		// Sample MOSI
		mosiBit := buf.Sample(mosiCh, edge.SampleIndex)
		if bitOrder == "msb" {
			mosiByte = (mosiByte << 1) | mosiBit
		} else {
			mosiByte |= mosiBit << uint(bitCount)
		}

		// Sample MISO if available
		if misoCh >= 0 {
			misoBit := buf.Sample(misoCh, edge.SampleIndex)
			if bitOrder == "msb" {
				misoByte = (misoByte << 1) | misoBit
			} else {
				misoByte |= misoBit << uint(bitCount)
			}
		}

		bitCount++

		if bitCount >= wordSize {
			data := map[string]any{
				"mosi": fmt.Sprintf("0x%02X", mosiByte),
			}
			annotation := fmt.Sprintf("MOSI: 0x%02X", mosiByte)
			if misoCh >= 0 {
				data["miso"] = fmt.Sprintf("0x%02X", misoByte)
				annotation = fmt.Sprintf("MOSI: 0x%02X MISO: 0x%02X", mosiByte, misoByte)
			}

			result.Frames = append(result.Frames, schema.Frame{
				Index:      frameIndex,
				StartNs:    frameStartNs,
				EndNs:      edge.TimestampNs,
				Data:       data,
				Annotation: annotation,
			})

			frameIndex++
			bitCount = 0
			mosiByte = 0
			misoByte = 0
		}
	}

	return result, nil
}

func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf.NumChannels < 3 {
		return 0
	}

	// Look for the SPI pattern: one channel with regular clock,
	// another that looks like chip-select (mostly high, goes low)
	bestConfidence := 0.0

	for clkCh := 0; clkCh < buf.NumChannels; clkCh++ {
		clkEdges := decoder.DetectEdges(buf, clkCh)
		if len(clkEdges) < 4 {
			continue
		}

		// Check if clock is regular (edges roughly evenly spaced)
		regular := true
		if len(clkEdges) >= 4 {
			interval0 := clkEdges[1].SampleIndex - clkEdges[0].SampleIndex
			for i := 2; i < len(clkEdges) && i < 10; i++ {
				interval := clkEdges[i].SampleIndex - clkEdges[i-1].SampleIndex
				ratio := float64(interval) / float64(interval0)
				if ratio < 0.7 || ratio > 1.3 {
					regular = false
					break
				}
			}
		}

		if !regular {
			continue
		}

		// Look for a CS-like channel (mostly high, with at least one low period)
		for csCh := 0; csCh < buf.NumChannels; csCh++ {
			if csCh == clkCh {
				continue
			}
			highCount := uint64(0)
			for i := uint64(0); i < buf.NumSamples; i++ {
				if buf.Sample(csCh, i) == 1 {
					highCount++
				}
			}
			highRatio := float64(highCount) / float64(buf.NumSamples)
			// CS should be high most of the time (>30%) but not always (has transactions)
			if highRatio > 0.3 && highRatio < 0.99 {
				confidence := 0.6
				if confidence > bestConfidence {
					bestConfidence = confidence
				}
			}
		}
	}

	return bestConfidence
}

func toByte(v any) byte {
	switch val := v.(type) {
	case int:
		return byte(val)
	case float64:
		return byte(val)
	case byte:
		return val
	}
	return 0
}

func toInt(v any) int {
	switch val := v.(type) {
	case int:
		return val
	case float64:
		return int(val)
	}
	return 8
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/spi/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/decoder/native/spi/
git commit -m "feat: add native SPI decoder"
```

---

### Task 9: I2C Decoder

**Files:**
- Create: `pkg/decoder/native/i2c/i2c.go`
- Create: `pkg/decoder/native/i2c/i2c_test.go`

- [ ] **Step 1: Write I2C decoder tests**

Create `pkg/decoder/native/i2c/i2c_test.go`:

```go
package i2c

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
)

func TestI2CDecoderInterface(t *testing.T) {
	var _ decoder.Decoder = (*Decoder)(nil)
}

func TestDecodeWrite(t *testing.T) {
	// Build an I2C write transaction manually:
	// START, Address 0x50 + W, ACK, Data 0xAB, ACK, STOP
	// I2C: SDA changes when SCL is low, sampled when SCL is high
	// START: SDA falls while SCL is high
	// STOP: SDA rises while SCL is high
	sampleRate := uint64(1_000_000) // 1 MHz sample rate
	clockHz := uint64(100_000)      // 100 kHz I2C
	samplesPerHalfClock := sampleRate / (clockHz * 2) // = 5

	// We need: START + 9 clocks (7 addr + RW + ACK) + 9 clocks (8 data + ACK) + STOP
	// Plus some idle = ~50 clock periods worth of samples
	numSamples := samplesPerHalfClock * 2 * 50
	buf := &hal.SampleBuffer{
		NumChannels: 2,  // SCL=0, SDA=1
		NumSamples:  numSamples,
		SampleRate:  sampleRate,
		Data:        make([]byte, numSamples), // 2 channels, ceil(2/8)=1 byte per sample
	}

	idx := uint64(0)
	set := func(scl, sda byte, count uint64) {
		for i := uint64(0); i < count && idx < numSamples; i++ {
			val := scl | (sda << 1)
			buf.Data[idx] = val
			idx++
		}
	}

	// Idle: SCL=1, SDA=1
	set(1, 1, samplesPerHalfClock*4)

	// START: SDA falls while SCL is high
	set(1, 0, samplesPerHalfClock)

	// Clock out address 0x50 = 1010000 + W(0) = 10100000, then ACK(0)
	bits := []byte{1, 0, 1, 0, 0, 0, 0, 0, 0} // 7-bit addr 0x50 + W + ACK
	for _, bit := range bits {
		// SCL low, set SDA
		set(0, bit, samplesPerHalfClock)
		// SCL high, sample SDA
		set(1, bit, samplesPerHalfClock)
	}

	// Clock out data 0xAB = 10101011, then ACK(0)
	dataBits := []byte{1, 0, 1, 0, 1, 0, 1, 1, 0} // data + ACK
	for _, bit := range dataBits {
		set(0, bit, samplesPerHalfClock)
		set(1, bit, samplesPerHalfClock)
	}

	// STOP: SCL goes high, then SDA goes high
	set(0, 0, samplesPerHalfClock)
	set(1, 0, samplesPerHalfClock)
	set(1, 1, samplesPerHalfClock*4)

	// Fill rest with idle
	for idx < numSamples {
		buf.Data[idx] = 0x03 // SCL=1, SDA=1
		idx++
	}

	dec := New()
	result, err := dec.Decode(buf, decoder.DecoderOptions{
		Channels: map[string]int{"scl": 0, "sda": 1},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(result.Frames) < 1 {
		t.Fatalf("frames: got %d, want >= 1", len(result.Frames))
	}

	frame := result.Frames[0]
	if frame.Data["type"] != "write" {
		t.Errorf("type: got %v, want write", frame.Data["type"])
	}
	if frame.Data["address"] != "0x50" {
		t.Errorf("address: got %v, want 0x50", frame.Data["address"])
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/i2c/ -v
```

Expected: FAIL — package not found.

- [ ] **Step 3: Implement I2C decoder**

Create `pkg/decoder/native/i2c/i2c.go`:

```go
package i2c

import (
	"fmt"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

type Decoder struct{}

func New() *Decoder { return &Decoder{} }

func (d *Decoder) ID() string { return "i2c" }

func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "i2c",
		Name:        "I2C",
		Description: "Inter-Integrated Circuit (I2C/TWI) bus",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "scl", Description: "Clock line"},
			{Name: "sda", Description: "Data line"},
		},
		Options: []decoder.DecoderOption{
			{ID: "address_bits", Name: "Address Bits", Description: "7-bit or 10-bit addressing", Type: "enum", Default: "7", EnumValues: []string{"7", "10"}},
		},
		Tier: decoder.TierNative,
	}
}

type i2cState int

const (
	stateIdle i2cState = iota
	stateAddress
	stateData
)

func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	sclCh, ok := opts.Channels["scl"]
	if !ok {
		return nil, fmt.Errorf("i2c: required channel 'scl' not mapped")
	}
	sdaCh, ok := opts.Channels["sda"]
	if !ok {
		return nil, fmt.Errorf("i2c: required channel 'sda' not mapped")
	}

	result := &decoder.DecodeResult{}

	// Scan for START/STOP conditions and SCL rising edges
	type event struct {
		sampleIdx uint64
		kind      string // "start", "stop", "scl_rising"
		sdaVal    byte
	}

	var events []event
	prevSCL := buf.Sample(sclCh, 0)
	prevSDA := buf.Sample(sdaCh, 0)

	for i := uint64(1); i < buf.NumSamples; i++ {
		scl := buf.Sample(sclCh, i)
		sda := buf.Sample(sdaCh, i)

		// START condition: SDA falls while SCL is high
		if scl == 1 && prevSCL == 1 && prevSDA == 1 && sda == 0 {
			events = append(events, event{i, "start", sda})
		}

		// STOP condition: SDA rises while SCL is high
		if scl == 1 && prevSCL == 1 && prevSDA == 0 && sda == 1 {
			events = append(events, event{i, "stop", sda})
		}

		// SCL rising edge: sample SDA
		if prevSCL == 0 && scl == 1 {
			events = append(events, event{i, "scl_rising", sda})
		}

		prevSCL = scl
		prevSDA = sda
	}

	// Parse events into frames
	frameIndex := 0
	var currentByte byte
	bitCount := 0
	state := stateIdle
	var frameStartSample uint64
	var address byte
	isRead := false
	var dataBytes []byte

	emitFrame := func(endSample uint64) {
		rw := "write"
		if isRead {
			rw = "read"
		}

		data := map[string]any{
			"type":    rw,
			"address": fmt.Sprintf("0x%02X", address),
		}
		annotation := fmt.Sprintf("I2C %s addr=0x%02X", rw, address)

		if len(dataBytes) > 0 {
			hexBytes := make([]string, len(dataBytes))
			for i, b := range dataBytes {
				hexBytes[i] = fmt.Sprintf("0x%02X", b)
			}
			data["data"] = hexBytes
			annotation += fmt.Sprintf(" data=[%d bytes]", len(dataBytes))
		}

		result.Frames = append(result.Frames, schema.Frame{
			Index:      frameIndex,
			StartNs:    buf.TimestampNs(frameStartSample),
			EndNs:      buf.TimestampNs(endSample),
			Data:       data,
			Annotation: annotation,
		})
		frameIndex++
	}

	for _, ev := range events {
		switch ev.kind {
		case "start":
			// If we were in a transaction, emit it (repeated START)
			if state != stateIdle && bitCount == 0 {
				emitFrame(ev.sampleIdx)
			}
			state = stateAddress
			bitCount = 0
			currentByte = 0
			frameStartSample = ev.sampleIdx
			dataBytes = nil

		case "stop":
			if state != stateIdle {
				emitFrame(ev.sampleIdx)
			}
			state = stateIdle
			bitCount = 0
			currentByte = 0

		case "scl_rising":
			if state == stateIdle {
				continue
			}

			if bitCount < 8 {
				currentByte = (currentByte << 1) | ev.sdaVal
				bitCount++
			} else {
				// This is the ACK/NACK bit
				ack := ev.sdaVal == 0

				if state == stateAddress {
					address = currentByte >> 1
					isRead = (currentByte & 1) == 1
					if !ack {
						fidx := frameIndex
						result.Anomalies = append(result.Anomalies, schema.Anomaly{
							Severity:    "warning",
							Protocol:    "i2c",
							FrameIndex:  &fidx,
							TimestampNs: buf.TimestampNs(ev.sampleIdx),
							Type:        "nack",
							Message:     fmt.Sprintf("NACK received for address 0x%02X", address),
							Context:     map[string]any{"address": fmt.Sprintf("0x%02X", address)},
						})
					}
					state = stateData
				} else if state == stateData {
					dataBytes = append(dataBytes, currentByte)
					if !ack {
						// NACK on data — normal for last byte of read, anomaly for write
						if !isRead {
							fidx := frameIndex
							result.Anomalies = append(result.Anomalies, schema.Anomaly{
								Severity:    "warning",
								Protocol:    "i2c",
								FrameIndex:  &fidx,
								TimestampNs: buf.TimestampNs(ev.sampleIdx),
								Type:        "data_nack",
								Message:     fmt.Sprintf("NACK on data byte 0x%02X during write to 0x%02X", currentByte, address),
								Context:     map[string]any{"byte": fmt.Sprintf("0x%02X", currentByte)},
							})
						}
					}
				}

				currentByte = 0
				bitCount = 0
			}
		}
	}

	return result, nil
}

func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf.NumChannels < 2 {
		return 0
	}

	// I2C heuristic: two channels that both idle high,
	// SDA changes primarily when SCL is low
	bestConfidence := 0.0

	for sclCh := 0; sclCh < buf.NumChannels; sclCh++ {
		for sdaCh := 0; sdaCh < buf.NumChannels; sdaCh++ {
			if sdaCh == sclCh {
				continue
			}

			// Both should idle high
			if buf.Sample(sclCh, 0) != 1 || buf.Sample(sdaCh, 0) != 1 {
				continue
			}

			// Check for START condition (SDA falls while SCL high)
			startCount := 0
			prevSDA := buf.Sample(sdaCh, 0)
			for i := uint64(1); i < buf.NumSamples && i < 10000; i++ {
				scl := buf.Sample(sclCh, i)
				sda := buf.Sample(sdaCh, i)
				if scl == 1 && prevSDA == 1 && sda == 0 {
					startCount++
				}
				prevSDA = sda
			}

			if startCount > 0 {
				confidence := 0.5
				if startCount >= 2 {
					confidence = 0.7
				}
				if confidence > bestConfidence {
					bestConfidence = confidence
				}
			}
		}
	}

	return bestConfidence
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/i2c/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/decoder/native/i2c/
git commit -m "feat: add native I2C decoder"
```

---

### Task 10: Decoder Registry

**Files:**
- Create: `pkg/decoder/native/registry.go`
- Create: `pkg/decoder/native/registry_test.go`

- [ ] **Step 1: Write registry test**

Create `pkg/decoder/native/registry_test.go`:

```go
package native

import (
	"testing"
)

func TestRegistryHasAllNativeDecoders(t *testing.T) {
	reg := NewRegistry()

	decoders := reg.List()
	if len(decoders) < 3 {
		t.Fatalf("expected at least 3 decoders, got %d", len(decoders))
	}

	for _, id := range []string{"uart", "spi", "i2c"} {
		dec, ok := reg.Get(id)
		if !ok {
			t.Errorf("decoder %q not found", id)
			continue
		}
		if dec.ID() != id {
			t.Errorf("decoder ID: got %q, want %q", dec.ID(), id)
		}
	}
}

func TestRegistryGetUnknown(t *testing.T) {
	reg := NewRegistry()
	_, ok := reg.Get("nonexistent")
	if ok {
		t.Error("expected false for unknown decoder")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/ -v
```

Expected: FAIL.

- [ ] **Step 3: Implement registry**

Create `pkg/decoder/native/registry.go`:

```go
package native

import (
	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/decoder/native/i2c"
	"github.com/logicanalyzer/logicanalyzer/pkg/decoder/native/spi"
	"github.com/logicanalyzer/logicanalyzer/pkg/decoder/native/uart"
)

// Registry holds all available native Go decoders.
type Registry struct {
	decoders map[string]decoder.Decoder
}

// NewRegistry creates a registry pre-loaded with all native decoders.
func NewRegistry() *Registry {
	r := &Registry{
		decoders: make(map[string]decoder.Decoder),
	}
	r.Register(uart.New())
	r.Register(spi.New())
	r.Register(i2c.New())
	return r
}

// Register adds a decoder to the registry.
func (r *Registry) Register(dec decoder.Decoder) {
	r.decoders[dec.ID()] = dec
}

// Get returns a decoder by ID.
func (r *Registry) Get(id string) (decoder.Decoder, bool) {
	dec, ok := r.decoders[id]
	return dec, ok
}

// List returns all registered decoder IDs.
func (r *Registry) List() []string {
	ids := make([]string, 0, len(r.decoders))
	for id := range r.decoders {
		ids = append(ids, id)
	}
	return ids
}

// All returns all registered decoders.
func (r *Registry) All() []decoder.Decoder {
	decs := make([]decoder.Decoder, 0, len(r.decoders))
	for _, dec := range r.decoders {
		decs = append(decs, dec)
	}
	return decs
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/native/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/decoder/native/registry.go pkg/decoder/native/registry_test.go
git commit -m "feat: add native decoder registry"
```

---

### Task 11: Decoder Pipeline (chaining + auto-detect)

**Files:**
- Create: `pkg/decoder/pipeline.go`
- Create: `pkg/decoder/pipeline_test.go`

- [ ] **Step 1: Write pipeline tests**

Create `pkg/decoder/pipeline_test.go`:

```go
package decoder_test

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/decoder/native"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestPipelineDecode(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	numSamples := samplesPerBit * 30

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	results, err := pipeline.Decode(buf, []decoder.DecodeRequest{
		{
			DecoderID: "uart",
			Channels:  map[string]int{"rx": 0},
			Options:   map[string]any{"baud_rate": 115200},
		},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("results: got %d, want 1", len(results))
	}
	if results[0].Decoder != "uart" {
		t.Errorf("decoder: got %q, want uart", results[0].Decoder)
	}
	if len(results[0].Frames) < 1 {
		t.Error("expected at least 1 frame")
	}
}

func TestPipelineAutoDetect(t *testing.T) {
	sampleRate := uint64(1_152_000)
	samplesPerBit := sampleRate / 115200
	numSamples := samplesPerBit * 30

	dev := mock.New(mock.Config{
		NumChannels: 1,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	suggestions := pipeline.AutoDetect(buf)

	if len(suggestions) == 0 {
		t.Fatal("no auto-detect suggestions")
	}

	// UART should be among suggestions
	found := false
	for _, s := range suggestions {
		if s.DecoderID == "uart" {
			found = true
			if s.Confidence < 0.2 {
				t.Errorf("UART confidence too low: %f", s.Confidence)
			}
			break
		}
	}
	if !found {
		t.Error("UART not in auto-detect suggestions")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/ -v -run TestPipeline
```

Expected: FAIL — Pipeline not defined.

- [ ] **Step 3: Implement pipeline**

Create `pkg/decoder/pipeline.go`:

```go
package decoder

import (
	"fmt"
	"sort"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// DecodeRequest specifies which decoder to run and how.
type DecodeRequest struct {
	DecoderID string
	Channels  map[string]int
	Options   map[string]any
}

// AutoDetectSuggestion is a decoder that might apply to the given data.
type AutoDetectSuggestion struct {
	DecoderID  string  `json:"decoder_id"`
	Name       string  `json:"name"`
	Confidence float64 `json:"confidence"`
}

// Pipeline orchestrates decoding through one or more decoders.
type Pipeline struct {
	decoders map[string]Decoder
}

// NewPipeline creates a pipeline with the given decoders.
func NewPipeline(decoders []Decoder) *Pipeline {
	m := make(map[string]Decoder, len(decoders))
	for _, d := range decoders {
		m[d.ID()] = d
	}
	return &Pipeline{decoders: m}
}

// AddDecoder adds a decoder to the pipeline.
func (p *Pipeline) AddDecoder(dec Decoder) {
	p.decoders[dec.ID()] = dec
}

// Decode runs the specified decoders and returns structured results.
func (p *Pipeline) Decode(buf *hal.SampleBuffer, requests []DecodeRequest) ([]schema.ProtocolResult, error) {
	results := make([]schema.ProtocolResult, 0, len(requests))

	for _, req := range requests {
		dec, ok := p.decoders[req.DecoderID]
		if !ok {
			return nil, fmt.Errorf("decoder %q not found", req.DecoderID)
		}

		opts := DecoderOptions{
			Channels: req.Channels,
			Options:  req.Options,
		}

		decResult, err := dec.Decode(buf, opts)
		if err != nil {
			return nil, fmt.Errorf("decoder %q: %w", req.DecoderID, err)
		}

		info := dec.Describe()
		errorCount := 0
		for _, a := range decResult.Anomalies {
			if a.Severity == "error" {
				errorCount++
			}
		}

		results = append(results, schema.ProtocolResult{
			Decoder:     req.DecoderID,
			DecoderTier: string(info.Tier),
			Channels:    req.Channels,
			Options:     req.Options,
			Frames:      decResult.Frames,
			FrameCount:  len(decResult.Frames),
			ErrorCount:  errorCount,
		})
	}

	return results, nil
}

// AutoDetect runs all decoders' applicability checks and returns ranked suggestions.
func (p *Pipeline) AutoDetect(buf *hal.SampleBuffer) []AutoDetectSuggestion {
	var suggestions []AutoDetectSuggestion

	for _, dec := range p.decoders {
		confidence := dec.DetectApplicability(buf)
		if confidence > 0.1 {
			info := dec.Describe()
			suggestions = append(suggestions, AutoDetectSuggestion{
				DecoderID:  dec.ID(),
				Name:       info.Name,
				Confidence: confidence,
			})
		}
	}

	sort.Slice(suggestions, func(i, j int) bool {
		return suggestions[i].Confidence > suggestions[j].Confidence
	})

	return suggestions
}

// ListDecoders returns info about all available decoders.
func (p *Pipeline) ListDecoders() []DecoderInfo {
	infos := make([]DecoderInfo, 0, len(p.decoders))
	for _, dec := range p.decoders {
		infos = append(infos, dec.Describe())
	}
	return infos
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/decoder/ -v
```

Expected: PASS (all edge detector + pipeline tests)

- [ ] **Step 5: Commit**

```bash
git add pkg/decoder/pipeline.go pkg/decoder/pipeline_test.go
git commit -m "feat: add decoder pipeline with auto-detect"
```

---

### Task 12: Timing Analysis

**Files:**
- Create: `pkg/analysis/timing.go`
- Create: `pkg/analysis/timing_test.go`

- [ ] **Step 1: Write timing analysis tests**

Create `pkg/analysis/timing_test.go`:

```go
package analysis

import (
	"math"
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestMeasureTimingBetweenEdges(t *testing.T) {
	// Two channels: ch0 has a 1MHz clock, ch1 has a 500kHz clock
	// Measure rising-to-rising between ch0 and ch1
	dev := mock.New(mock.Config{
		NumChannels: 2,
		SampleRate:  10_000_000,
		NumSamples:  10000,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
			{Channel: 1, Generator: mock.ClockSignal(500_000)},
		},
	})
	dev.Start()
	buf, _ := dev.Read()
	dev.Stop()

	result := MeasureTiming(buf, TimingQuery{
		FromChannel: 0,
		FromEdge:    decoder.Rising,
		ToChannel:   0,
		ToEdge:      decoder.Rising,
		MaxIntervalNs: 2000, // 2us max
	})

	if result.Count == 0 {
		t.Fatal("no measurements")
	}

	// 1 MHz clock = 1000ns period between rising edges
	if math.Abs(result.MeanNs-1000) > 100 {
		t.Errorf("mean: got %f, want ~1000", result.MeanNs)
	}
}

func TestMeasureTimingEmpty(t *testing.T) {
	buf := &hal.SampleBuffer{
		NumChannels: 2,
		NumSamples:  100,
		SampleRate:  10_000_000,
		Data:        make([]byte, 100),
	}

	result := MeasureTiming(buf, TimingQuery{
		FromChannel: 0,
		FromEdge:    decoder.Rising,
		ToChannel:   1,
		ToEdge:      decoder.Rising,
	})

	if result.Count != 0 {
		t.Errorf("expected 0 measurements, got %d", result.Count)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analysis/ -v
```

Expected: FAIL.

- [ ] **Step 3: Implement timing analysis**

Create `pkg/analysis/timing.go`:

```go
package analysis

import (
	"math"
	"sort"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
)

// TimingQuery defines what to measure.
type TimingQuery struct {
	FromChannel    int
	FromEdge       decoder.EdgeDirection
	ToChannel      int
	ToEdge         decoder.EdgeDirection
	MaxIntervalNs  uint64 // ignore pairs separated by more than this (0 = no limit)
}

// TimingResult holds timing measurement statistics.
type TimingResult struct {
	Count    int            `json:"measurement_count"`
	MinNs    float64        `json:"min_ns"`
	MaxNs    float64        `json:"max_ns"`
	MeanNs   float64        `json:"mean_ns"`
	MedianNs float64        `json:"median_ns"`
	StddevNs float64        `json:"stddev_ns"`
	Outliers []TimingOutlier `json:"outliers,omitempty"`
}

// TimingOutlier is a measurement that deviates significantly from the mean.
type TimingOutlier struct {
	Index       int     `json:"index"`
	ValueNs     float64 `json:"value_ns"`
	TimestampNs uint64  `json:"timestamp_ns"`
}

// MeasureTiming measures time intervals between edge pairs.
func MeasureTiming(buf *hal.SampleBuffer, query TimingQuery) TimingResult {
	fromEdges := filterEdges(decoder.DetectEdges(buf, query.FromChannel), query.FromEdge)
	toEdges := filterEdges(decoder.DetectEdges(buf, query.ToChannel), query.ToEdge)

	if len(fromEdges) == 0 || len(toEdges) == 0 {
		return TimingResult{}
	}

	// If measuring same channel same edge, measure consecutive intervals
	if query.FromChannel == query.ToChannel && query.FromEdge == query.ToEdge {
		return measureConsecutive(fromEdges, query.MaxIntervalNs)
	}

	// Otherwise, for each "from" edge find the next "to" edge
	return measureCrossChannel(fromEdges, toEdges, query.MaxIntervalNs)
}

func filterEdges(edges []decoder.Edge, dir decoder.EdgeDirection) []decoder.Edge {
	filtered := make([]decoder.Edge, 0, len(edges)/2)
	for _, e := range edges {
		if e.Direction == dir {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

func measureConsecutive(edges []decoder.Edge, maxNs uint64) TimingResult {
	if len(edges) < 2 {
		return TimingResult{}
	}

	var intervals []float64
	for i := 1; i < len(edges); i++ {
		intervalNs := float64(edges[i].TimestampNs - edges[i-1].TimestampNs)
		if maxNs > 0 && uint64(intervalNs) > maxNs {
			continue
		}
		intervals = append(intervals, intervalNs)
	}

	return computeStats(intervals, edges)
}

func measureCrossChannel(from, to []decoder.Edge, maxNs uint64) TimingResult {
	var intervals []float64
	toIdx := 0

	for _, fe := range from {
		// Find next "to" edge after this "from" edge
		for toIdx < len(to) && to[toIdx].TimestampNs <= fe.TimestampNs {
			toIdx++
		}
		if toIdx >= len(to) {
			break
		}
		intervalNs := float64(to[toIdx].TimestampNs - fe.TimestampNs)
		if maxNs > 0 && uint64(intervalNs) > maxNs {
			continue
		}
		intervals = append(intervals, intervalNs)
	}

	return computeStats(intervals, from)
}

func computeStats(intervals []float64, edges []decoder.Edge) TimingResult {
	if len(intervals) == 0 {
		return TimingResult{}
	}

	sum := 0.0
	minVal := intervals[0]
	maxVal := intervals[0]
	for _, v := range intervals {
		sum += v
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	mean := sum / float64(len(intervals))

	// Stddev
	varSum := 0.0
	for _, v := range intervals {
		diff := v - mean
		varSum += diff * diff
	}
	stddev := math.Sqrt(varSum / float64(len(intervals)))

	// Median
	sorted := make([]float64, len(intervals))
	copy(sorted, intervals)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]

	// Outliers: > 3 sigma from mean
	var outliers []TimingOutlier
	if stddev > 0 {
		for i, v := range intervals {
			if math.Abs(v-mean) > 3*stddev {
				ts := uint64(0)
				if i < len(edges) {
					ts = edges[i].TimestampNs
				}
				outliers = append(outliers, TimingOutlier{
					Index:       i,
					ValueNs:     v,
					TimestampNs: ts,
				})
			}
		}
	}

	return TimingResult{
		Count:    len(intervals),
		MinNs:    minVal,
		MaxNs:    maxVal,
		MeanNs:   mean,
		MedianNs: median,
		StddevNs: stddev,
		Outliers: outliers,
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analysis/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/analysis/timing.go pkg/analysis/timing_test.go
git commit -m "feat: add timing analysis between edge pairs"
```

---

### Task 13: Frame Search

**Files:**
- Create: `pkg/analysis/search.go`
- Create: `pkg/analysis/search_test.go`

- [ ] **Step 1: Write search tests**

Create `pkg/analysis/search_test.go`:

```go
package analysis

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

func TestSearchByFieldValue(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x9F"}, Annotation: "JEDEC Read ID"},
		{Index: 1, Data: map[string]any{"mosi": "0x00"}, Annotation: "Dummy byte"},
		{Index: 2, Data: map[string]any{"mosi": "0x9F"}, Annotation: "JEDEC Read ID"},
		{Index: 3, Data: map[string]any{"mosi": "0x03"}, Annotation: "Read Data"},
	}

	results := SearchFrames(frames, "mosi == 0x9F", 50)

	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].Index != 0 {
		t.Errorf("first result index: got %d, want 0", results[0].Index)
	}
	if results[1].Index != 2 {
		t.Errorf("second result index: got %d, want 2", results[1].Index)
	}
}

func TestSearchByFieldComparison(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, StartNs: 100, EndNs: 200, Data: map[string]any{"value": "0x48"}},
		{Index: 1, StartNs: 200, EndNs: 5000, Data: map[string]any{"value": "0x65"}},
		{Index: 2, StartNs: 5000, EndNs: 5100, Data: map[string]any{"value": "0x6C"}},
	}

	// Search for frames longer than 1000ns
	results := SearchFrames(frames, "duration_ns > 1000", 50)

	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Index != 1 {
		t.Errorf("result index: got %d, want 1", results[0].Index)
	}
}

func TestSearchWithLimit(t *testing.T) {
	frames := make([]schema.Frame, 100)
	for i := range frames {
		frames[i] = schema.Frame{Index: i, Data: map[string]any{"value": "0x55"}}
	}

	results := SearchFrames(frames, "value == 0x55", 5)

	if len(results) != 5 {
		t.Fatalf("got %d results, want 5 (limit)", len(results))
	}
}

func TestSearchNoMatch(t *testing.T) {
	frames := []schema.Frame{
		{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
	}

	results := SearchFrames(frames, "mosi == 0xFF", 50)

	if len(results) != 0 {
		t.Fatalf("got %d results, want 0", len(results))
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analysis/ -v -run TestSearch
```

Expected: FAIL.

- [ ] **Step 3: Implement frame search**

Create `pkg/analysis/search.go`:

```go
package analysis

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// SearchFrames filters frames matching a query expression.
// Query syntax: "field == value", "field != value", "duration_ns > N", "duration_ns < N".
// Multiple conditions can be joined with "&&".
func SearchFrames(frames []schema.Frame, query string, limit int) []schema.Frame {
	conditions := parseQuery(query)
	if len(conditions) == 0 {
		return nil
	}

	var results []schema.Frame
	for _, frame := range frames {
		if matchesAll(frame, conditions) {
			results = append(results, frame)
			if len(results) >= limit {
				break
			}
		}
	}
	return results
}

type condition struct {
	field    string
	operator string // "==", "!=", ">", "<", ">=", "<="
	value    string
}

func parseQuery(query string) []condition {
	parts := strings.Split(query, "&&")
	var conditions []condition

	for _, part := range parts {
		part = strings.TrimSpace(part)
		for _, op := range []string{">=", "<=", "!=", "==", ">", "<"} {
			idx := strings.Index(part, op)
			if idx >= 0 {
				field := strings.TrimSpace(part[:idx])
				value := strings.TrimSpace(part[idx+len(op):])
				conditions = append(conditions, condition{field: field, operator: op, value: value})
				break
			}
		}
	}

	return conditions
}

func matchesAll(frame schema.Frame, conditions []condition) bool {
	for _, cond := range conditions {
		if !matchesOne(frame, cond) {
			return false
		}
	}
	return true
}

func matchesOne(frame schema.Frame, cond condition) bool {
	// Special fields
	switch cond.field {
	case "duration_ns":
		duration := float64(frame.EndNs - frame.StartNs)
		return compareNumeric(duration, cond.operator, cond.value)
	case "index":
		return compareNumeric(float64(frame.Index), cond.operator, cond.value)
	case "start_ns":
		return compareNumeric(float64(frame.StartNs), cond.operator, cond.value)
	case "end_ns":
		return compareNumeric(float64(frame.EndNs), cond.operator, cond.value)
	case "annotation":
		return compareString(frame.Annotation, cond.operator, cond.value)
	}

	// Data fields
	val, ok := frame.Data[cond.field]
	if !ok {
		return false
	}

	return compareString(fmt.Sprintf("%v", val), cond.operator, cond.value)
}

func compareNumeric(actual float64, operator string, expected string) bool {
	expectedVal, err := strconv.ParseFloat(expected, 64)
	if err != nil {
		return false
	}
	switch operator {
	case "==":
		return actual == expectedVal
	case "!=":
		return actual != expectedVal
	case ">":
		return actual > expectedVal
	case "<":
		return actual < expectedVal
	case ">=":
		return actual >= expectedVal
	case "<=":
		return actual <= expectedVal
	}
	return false
}

func compareString(actual, operator, expected string) bool {
	switch operator {
	case "==":
		return actual == expected
	case "!=":
		return actual != expected
	}
	return false
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analysis/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/analysis/search.go pkg/analysis/search_test.go
git commit -m "feat: add frame search with query expressions"
```

---

### Task 14: Capture Diff

**Files:**
- Create: `pkg/analysis/diff.go`
- Create: `pkg/analysis/diff_test.go`

- [ ] **Step 1: Write diff tests**

Create `pkg/analysis/diff_test.go`:

```go
package analysis

import (
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

func TestDiffIdentical(t *testing.T) {
	a := schema.CaptureResult{
		Protocols: []schema.ProtocolResult{
			{
				Decoder: "spi",
				Frames: []schema.Frame{
					{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
					{Index: 1, Data: map[string]any{"mosi": "0x00"}},
				},
				FrameCount: 2,
			},
		},
		Anomalies: nil,
	}
	b := a

	diff := DiffCaptures(a, b, "")

	if diff.FrameCountDelta != 0 {
		t.Errorf("frame count delta: got %d, want 0", diff.FrameCountDelta)
	}
	if len(diff.ChangedFrames) != 0 {
		t.Errorf("changed frames: got %d, want 0", len(diff.ChangedFrames))
	}
}

func TestDiffChangedFrame(t *testing.T) {
	a := schema.CaptureResult{
		Protocols: []schema.ProtocolResult{
			{
				Decoder: "spi",
				Frames: []schema.Frame{
					{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
					{Index: 1, Data: map[string]any{"mosi": "0x00"}},
				},
				FrameCount: 2,
			},
		},
	}
	b := schema.CaptureResult{
		Protocols: []schema.ProtocolResult{
			{
				Decoder: "spi",
				Frames: []schema.Frame{
					{Index: 0, Data: map[string]any{"mosi": "0x9F"}},
					{Index: 1, Data: map[string]any{"mosi": "0xFF"}}, // changed
				},
				FrameCount: 2,
			},
		},
	}

	diff := DiffCaptures(a, b, "")

	if len(diff.ChangedFrames) != 1 {
		t.Fatalf("changed frames: got %d, want 1", len(diff.ChangedFrames))
	}
	if diff.ChangedFrames[0].FrameIndex != 1 {
		t.Errorf("changed frame index: got %d, want 1", diff.ChangedFrames[0].FrameIndex)
	}
}

func TestDiffFrameCountMismatch(t *testing.T) {
	a := schema.CaptureResult{
		Protocols: []schema.ProtocolResult{
			{
				Decoder:    "spi",
				Frames:     []schema.Frame{{Index: 0}, {Index: 1}, {Index: 2}},
				FrameCount: 3,
			},
		},
	}
	b := schema.CaptureResult{
		Protocols: []schema.ProtocolResult{
			{
				Decoder:    "spi",
				Frames:     []schema.Frame{{Index: 0}},
				FrameCount: 1,
			},
		},
	}

	diff := DiffCaptures(a, b, "spi")

	if diff.FrameCountDelta != -2 {
		t.Errorf("frame count delta: got %d, want -2", diff.FrameCountDelta)
	}
}

func TestDiffNewAnomalies(t *testing.T) {
	a := schema.CaptureResult{
		Anomalies: nil,
	}
	b := schema.CaptureResult{
		Anomalies: []schema.Anomaly{
			{Type: "framing_error", Message: "bad stop bit"},
		},
	}

	diff := DiffCaptures(a, b, "")

	if len(diff.NewAnomalies) != 1 {
		t.Fatalf("new anomalies: got %d, want 1", len(diff.NewAnomalies))
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analysis/ -v -run TestDiff
```

Expected: FAIL.

- [ ] **Step 3: Implement capture diff**

Create `pkg/analysis/diff.go`:

```go
package analysis

import (
	"fmt"

	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// DiffResult describes differences between two captures.
type DiffResult struct {
	FrameCountDelta int             `json:"frame_count_delta"` // positive = B has more
	ChangedFrames   []FrameChange   `json:"changed_frames"`
	NewAnomalies    []schema.Anomaly `json:"new_anomalies"`
	ResolvedAnomalies []schema.Anomaly `json:"resolved_anomalies"`
	Summary         string          `json:"summary"`
}

// FrameChange describes a difference in a single frame between two captures.
type FrameChange struct {
	Protocol   string         `json:"protocol"`
	FrameIndex int            `json:"frame_index"`
	Field      string         `json:"field"`
	ValueA     any            `json:"value_a"`
	ValueB     any            `json:"value_b"`
}

// DiffCaptures compares two capture results.
// If protocol is non-empty, only compare frames from that protocol.
func DiffCaptures(a, b schema.CaptureResult, protocol string) DiffResult {
	result := DiffResult{}

	// Compare frames per protocol
	aProto := protocolMap(a.Protocols)
	bProto := protocolMap(b.Protocols)

	protocols := mergeKeys(aProto, bProto)
	for _, proto := range protocols {
		if protocol != "" && proto != protocol {
			continue
		}

		aFrames := getFrames(aProto, proto)
		bFrames := getFrames(bProto, proto)

		result.FrameCountDelta += len(bFrames) - len(aFrames)

		// Compare common frames
		minLen := len(aFrames)
		if len(bFrames) < minLen {
			minLen = len(bFrames)
		}

		for i := 0; i < minLen; i++ {
			changes := diffFrameData(proto, i, aFrames[i], bFrames[i])
			result.ChangedFrames = append(result.ChangedFrames, changes...)
		}
	}

	// Compare anomalies
	aAnomalySet := anomalySet(a.Anomalies)
	bAnomalySet := anomalySet(b.Anomalies)

	for key, anomaly := range bAnomalySet {
		if _, exists := aAnomalySet[key]; !exists {
			result.NewAnomalies = append(result.NewAnomalies, anomaly)
		}
	}
	for key, anomaly := range aAnomalySet {
		if _, exists := bAnomalySet[key]; !exists {
			result.ResolvedAnomalies = append(result.ResolvedAnomalies, anomaly)
		}
	}

	// Summary
	parts := []string{}
	if result.FrameCountDelta != 0 {
		parts = append(parts, fmt.Sprintf("frame count delta: %+d", result.FrameCountDelta))
	}
	if len(result.ChangedFrames) > 0 {
		parts = append(parts, fmt.Sprintf("%d frames changed", len(result.ChangedFrames)))
	}
	if len(result.NewAnomalies) > 0 {
		parts = append(parts, fmt.Sprintf("%d new anomalies", len(result.NewAnomalies)))
	}
	if len(result.ResolvedAnomalies) > 0 {
		parts = append(parts, fmt.Sprintf("%d resolved anomalies", len(result.ResolvedAnomalies)))
	}
	if len(parts) == 0 {
		result.Summary = "no differences"
	} else {
		result.Summary = fmt.Sprintf("differences: %s", joinStrings(parts, ", "))
	}

	return result
}

func protocolMap(protocols []schema.ProtocolResult) map[string]schema.ProtocolResult {
	m := make(map[string]schema.ProtocolResult)
	for _, p := range protocols {
		m[p.Decoder] = p
	}
	return m
}

func getFrames(m map[string]schema.ProtocolResult, proto string) []schema.Frame {
	if p, ok := m[proto]; ok {
		return p.Frames
	}
	return nil
}

func diffFrameData(proto string, index int, a, b schema.Frame) []FrameChange {
	var changes []FrameChange

	// Compare all fields in both data maps
	allKeys := make(map[string]bool)
	for k := range a.Data {
		allKeys[k] = true
	}
	for k := range b.Data {
		allKeys[k] = true
	}

	for k := range allKeys {
		va := fmt.Sprintf("%v", a.Data[k])
		vb := fmt.Sprintf("%v", b.Data[k])
		if va != vb {
			changes = append(changes, FrameChange{
				Protocol:   proto,
				FrameIndex: index,
				Field:      k,
				ValueA:     a.Data[k],
				ValueB:     b.Data[k],
			})
		}
	}

	return changes
}

func anomalySet(anomalies []schema.Anomaly) map[string]schema.Anomaly {
	m := make(map[string]schema.Anomaly)
	for _, a := range anomalies {
		key := fmt.Sprintf("%s:%s:%s", a.Protocol, a.Type, a.Message)
		m[key] = a
	}
	return m
}

func mergeKeys(a, b map[string]schema.ProtocolResult) []string {
	keys := make(map[string]bool)
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	result := make([]string, 0, len(keys))
	for k := range keys {
		result = append(result, k)
	}
	return result
}

func joinStrings(parts []string, sep string) string {
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += sep
		}
		result += p
	}
	return result
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analysis/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/analysis/diff.go pkg/analysis/diff_test.go
git commit -m "feat: add capture diff comparison"
```

---

### Task 15: Session Manager

**Files:**
- Create: `pkg/session/session.go`
- Create: `pkg/session/session_test.go`

- [ ] **Step 1: Write session tests**

Create `pkg/session/session_test.go`:

```go
package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

func TestCreateAndRetrieveSession(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	sess, err := mgr.NewSession([]string{"test"})
	if err != nil {
		t.Fatalf("new session: %v", err)
	}

	if sess.ID == "" {
		t.Error("session ID is empty")
	}

	retrieved, err := mgr.GetSession(sess.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}

	if retrieved.ID != sess.ID {
		t.Errorf("IDs don't match: %q vs %q", retrieved.ID, sess.ID)
	}
}

func TestSaveAndLoadCapture(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	sess, _ := mgr.NewSession(nil)

	capture := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID:     "cap_001",
			Device: "Mock",
		},
		Protocols: []schema.ProtocolResult{
			{
				Decoder:    "uart",
				Frames:     []schema.Frame{{Index: 0, Data: map[string]any{"value": "0x55"}}},
				FrameCount: 1,
			},
		},
		Statistics: schema.Statistics{TotalFrames: 1},
	}

	err := mgr.SaveCapture(sess.ID, capture)
	if err != nil {
		t.Fatalf("save capture: %v", err)
	}

	loaded, err := mgr.LoadCapture(sess.ID, "cap_001")
	if err != nil {
		t.Fatalf("load capture: %v", err)
	}

	if loaded.Capture.Device != "Mock" {
		t.Errorf("device: got %q, want Mock", loaded.Capture.Device)
	}
	if loaded.Statistics.TotalFrames != 1 {
		t.Errorf("total frames: got %d, want 1", loaded.Statistics.TotalFrames)
	}
}

func TestListSessions(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	mgr.NewSession([]string{"first"})
	mgr.NewSession([]string{"second"})

	sessions, err := mgr.ListSessions(10, "")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}

	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(sessions))
	}
}

func TestAnnotateSession(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	sess, _ := mgr.NewSession(nil)

	err := mgr.Annotate(sess.ID, "found the root cause", []string{"debug", "spi"})
	if err != nil {
		t.Fatalf("annotate: %v", err)
	}

	updated, _ := mgr.GetSession(sess.ID)
	if updated.Notes != "found the root cause" {
		t.Errorf("notes: got %q, want 'found the root cause'", updated.Notes)
	}
	if len(updated.Tags) != 2 {
		t.Errorf("tags: got %d, want 2", len(updated.Tags))
	}
}

func TestSessionDirectory(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	sess, _ := mgr.NewSession(nil)

	// Session directory should exist
	sessDir := filepath.Join(dir, "sessions", sess.ID)
	if _, err := os.Stat(sessDir); os.IsNotExist(err) {
		t.Errorf("session directory does not exist: %s", sessDir)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/session/ -v
```

Expected: FAIL.

- [ ] **Step 3: Implement session manager**

Create `pkg/session/session.go`:

```go
package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// Session represents a debugging session containing multiple captures.
type Session struct {
	ID        string   `json:"id"`
	CreatedAt string   `json:"created_at"`
	Tags      []string `json:"tags"`
	Notes     string   `json:"notes"`
	Captures  []string `json:"captures"` // capture IDs in order
}

// Manager handles session creation, storage, and retrieval.
type Manager struct {
	baseDir string
}

// NewManager creates a session manager storing data in baseDir.
func NewManager(baseDir string) *Manager {
	return &Manager{baseDir: baseDir}
}

// NewSession creates a new session with optional tags.
func (m *Manager) NewSession(tags []string) (*Session, error) {
	id := fmt.Sprintf("sess_%s", time.Now().Format("20060102_150405"))

	sess := &Session{
		ID:        id,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Tags:      tags,
	}

	sessDir := filepath.Join(m.baseDir, "sessions", id)
	if err := os.MkdirAll(sessDir, 0755); err != nil {
		return nil, fmt.Errorf("create session dir: %w", err)
	}

	if err := m.saveSessionMeta(sess); err != nil {
		return nil, err
	}

	return sess, nil
}

// GetSession retrieves a session by ID.
func (m *Manager) GetSession(id string) (*Session, error) {
	metaPath := filepath.Join(m.baseDir, "sessions", id, "session.json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, fmt.Errorf("read session %s: %w", id, err)
	}

	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, fmt.Errorf("parse session %s: %w", id, err)
	}

	return &sess, nil
}

// ListSessions returns sessions ordered by most recent, optionally filtered by tag.
func (m *Manager) ListSessions(limit int, tag string) ([]Session, error) {
	sessionsDir := filepath.Join(m.baseDir, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var sessions []Session
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sess, err := m.GetSession(entry.Name())
		if err != nil {
			continue
		}
		if tag != "" && !containsTag(sess.Tags, tag) {
			continue
		}
		sessions = append(sessions, *sess)
	}

	// Sort by creation time, most recent first
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].CreatedAt > sessions[j].CreatedAt
	})

	if limit > 0 && len(sessions) > limit {
		sessions = sessions[:limit]
	}

	return sessions, nil
}

// SaveCapture saves a capture result to a session.
func (m *Manager) SaveCapture(sessionID string, capture schema.CaptureResult) error {
	sessDir := filepath.Join(m.baseDir, "sessions", sessionID)

	capturePath := filepath.Join(sessDir, capture.Capture.ID+".json")
	data, err := json.MarshalIndent(capture, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal capture: %w", err)
	}
	if err := os.WriteFile(capturePath, data, 0644); err != nil {
		return fmt.Errorf("write capture: %w", err)
	}

	// Update session metadata
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return err
	}
	sess.Captures = append(sess.Captures, capture.Capture.ID)
	return m.saveSessionMeta(sess)
}

// LoadCapture loads a capture result from a session.
func (m *Manager) LoadCapture(sessionID, captureID string) (*schema.CaptureResult, error) {
	capturePath := filepath.Join(m.baseDir, "sessions", sessionID, captureID+".json")
	data, err := os.ReadFile(capturePath)
	if err != nil {
		return nil, fmt.Errorf("read capture %s: %w", captureID, err)
	}

	var capture schema.CaptureResult
	if err := json.Unmarshal(data, &capture); err != nil {
		return nil, fmt.Errorf("parse capture %s: %w", captureID, err)
	}

	return &capture, nil
}

// Annotate adds notes and/or tags to a session.
func (m *Manager) Annotate(sessionID string, notes string, tags []string) error {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return err
	}

	if notes != "" {
		sess.Notes = notes
	}
	if len(tags) > 0 {
		sess.Tags = append(sess.Tags, tags...)
	}

	return m.saveSessionMeta(sess)
}

func (m *Manager) saveSessionMeta(sess *Session) error {
	metaPath := filepath.Join(m.baseDir, "sessions", sess.ID, "session.json")
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	return os.WriteFile(metaPath, data, 0644)
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/session/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/session/
git commit -m "feat: add session manager for capture storage and retrieval"
```

---

### Task 16: Replay Device

**Files:**
- Create: `pkg/hal/replay/replay.go`
- Create: `pkg/hal/replay/replay_test.go`

- [ ] **Step 1: Write replay device test**

Create `pkg/hal/replay/replay_test.go`:

```go
package replay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

func TestReplayDeviceImplementsInterface(t *testing.T) {
	var _ hal.Device = (*Device)(nil)
}

func TestReplayFromFile(t *testing.T) {
	dir := t.TempDir()

	// Create a capture file with sample data
	capture := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID:           "cap_test",
			Device:       "Replayed Device",
			SampleRateHz: 10_000_000,
			SampleCount:  100,
			DurationNs:   10000,
			Channels: []schema.ChannelActivity{
				{ID: 0, Label: "CH0", Active: true},
				{ID: 1, Label: "CH1", Active: false},
			},
		},
	}
	data, _ := json.MarshalIndent(capture, "", "  ")
	capturePath := filepath.Join(dir, "test.json")
	os.WriteFile(capturePath, data, 0644)

	dev, err := Open(capturePath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer dev.Close()

	info := dev.Info()
	if info.Name != "Replayed Device" {
		t.Errorf("name: got %q, want 'Replayed Device'", info.Name)
	}

	channels := dev.Channels()
	if len(channels) != 2 {
		t.Fatalf("channels: got %d, want 2", len(channels))
	}
	if channels[0].Label != "CH0" {
		t.Errorf("ch0 label: got %q, want CH0", channels[0].Label)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/hal/replay/ -v
```

Expected: FAIL.

- [ ] **Step 3: Implement replay device**

Create `pkg/hal/replay/replay.go`:

```go
package replay

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// Device replays captured data from a file. Implements hal.Device.
type Device struct {
	capture  schema.CaptureResult
	channels []hal.ChannelInfo
	started  bool
}

// Open creates a replay device from a capture JSON file.
func Open(path string) (*Device, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read capture file: %w", err)
	}

	var capture schema.CaptureResult
	if err := json.Unmarshal(data, &capture); err != nil {
		return nil, fmt.Errorf("parse capture file: %w", err)
	}

	channels := make([]hal.ChannelInfo, len(capture.Capture.Channels))
	for i, ch := range capture.Capture.Channels {
		channels[i] = hal.ChannelInfo{
			Index:   ch.ID,
			Label:   ch.Label,
			Enabled: ch.Active,
		}
	}

	return &Device{
		capture:  capture,
		channels: channels,
	}, nil
}

func (d *Device) Info() hal.DeviceInfo {
	return hal.DeviceInfo{
		ID:            "replay-" + d.capture.Capture.ID,
		Name:          d.capture.Capture.Device,
		Vendor:        "Replay",
		MaxChannels:   len(d.channels),
		MaxSampleRate: d.capture.Capture.SampleRateHz,
		MemoryDepth:   d.capture.Capture.SampleCount,
		Capabilities:  []string{"replay"},
	}
}

func (d *Device) Configure(config hal.DeviceConfig) error { return nil }

func (d *Device) Channels() []hal.ChannelInfo { return d.channels }

func (d *Device) SetChannels(channels []hal.ChannelConfig) error {
	for _, ch := range channels {
		if ch.Index < len(d.channels) {
			d.channels[ch.Index].Label = ch.Label
			d.channels[ch.Index].Enabled = ch.Enabled
		}
	}
	return nil
}

func (d *Device) SetSampleRate(hz uint64) error { return nil }

func (d *Device) SetTrigger(trigger hal.TriggerConfig) error { return nil }

func (d *Device) Start() error {
	d.started = true
	return nil
}

func (d *Device) Stop() error {
	d.started = false
	return nil
}

func (d *Device) Read() (*hal.SampleBuffer, error) {
	if !d.started {
		return nil, fmt.Errorf("device not started")
	}
	// Replay device returns an empty buffer with the correct metadata.
	// The actual decoded data is in the capture result, not raw samples.
	// For raw sample replay, a separate raw data file would be needed.
	numChannels := len(d.channels)
	if numChannels == 0 {
		numChannels = 1
	}
	bytesPerSample := (numChannels + 7) / 8
	numSamples := d.capture.Capture.SampleCount
	if numSamples == 0 {
		numSamples = 1
	}

	return &hal.SampleBuffer{
		NumChannels: numChannels,
		NumSamples:  numSamples,
		SampleRate:  d.capture.Capture.SampleRateHz,
		Data:        make([]byte, uint64(bytesPerSample)*numSamples),
	}, nil
}

func (d *Device) Close() error {
	d.started = false
	return nil
}

// CaptureResult returns the full capture result for direct access to decoded data.
func (d *Device) CaptureResult() schema.CaptureResult {
	return d.capture
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/hal/replay/ -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add pkg/hal/replay/
git commit -m "feat: add replay device for captured data playback"
```

---

### Task 17: Public Go Library API

**Files:**
- Create: `pkg/analyzer/analyzer.go`
- Create: `pkg/analyzer/analyzer_test.go`

- [ ] **Step 1: Write integration tests**

Create `pkg/analyzer/analyzer_test.go`:

```go
package analyzer

import (
	"testing"
	"time"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestOpenMock(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 4,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
			{Channel: 1, Generator: mock.UARTSignal(115200, []byte{0x48, 0x69})},
		},
	})
	if err != nil {
		t.Fatalf("open mock: %v", err)
	}
	defer a.Close()

	info := a.DeviceInfo()
	if info.MaxChannels != 4 {
		t.Errorf("channels: got %d, want 4", info.MaxChannels)
	}
}

func TestCaptureAndDecode(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 1,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, []byte{0x55})},
		},
	})
	if err != nil {
		t.Fatalf("open mock: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(CaptureConfig{
		Channels: []ChannelConfig{
			{Index: 0, Label: "UART_TX"},
		},
		SampleRate: 1_152_000,
		Duration:   30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	decoded, err := result.Decode("uart", DecodeOpts{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(decoded.Frames) < 1 {
		t.Error("expected at least 1 decoded frame")
	}
}

func TestSurveyChannels(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 3,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	if err != nil {
		t.Fatalf("open mock: %v", err)
	}
	defer a.Close()

	report, err := a.Survey(100 * time.Millisecond)
	if err != nil {
		t.Fatalf("survey: %v", err)
	}

	if len(report) != 3 {
		t.Fatalf("report: got %d channels, want 3", len(report))
	}
	if report[0].EdgeCount == 0 {
		t.Error("ch0 should have edges")
	}
}

func TestListDecoders(t *testing.T) {
	a, _ := OpenMock(MockConfig{NumChannels: 1})
	defer a.Close()

	decoders := a.ListDecoders()
	if len(decoders) < 3 {
		t.Errorf("expected at least 3 decoders, got %d", len(decoders))
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analyzer/ -v
```

Expected: FAIL.

- [ ] **Step 3: Implement public API**

Create `pkg/analyzer/analyzer.go`:

```go
package analyzer

import (
	"fmt"
	"time"

	"github.com/logicanalyzer/logicanalyzer/pkg/decoder"
	"github.com/logicanalyzer/logicanalyzer/pkg/decoder/native"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
	"github.com/logicanalyzer/logicanalyzer/pkg/hal/replay"
	"github.com/logicanalyzer/logicanalyzer/pkg/schema"
)

// Analyzer is the main entry point for the logic analyzer library.
type Analyzer struct {
	device   hal.Device
	pipeline *decoder.Pipeline
	registry *native.Registry
}

// MockConfig configures a mock analyzer.
type MockConfig struct {
	NumChannels int
	Signals     []mock.SignalConfig
}

// CaptureConfig configures a capture.
type CaptureConfig struct {
	Channels   []ChannelConfig
	SampleRate uint64
	Duration   time.Duration
}

// ChannelConfig identifies a channel.
type ChannelConfig struct {
	Index int
	Label string
}

// DecodeOpts configures a decode operation.
type DecodeOpts struct {
	Channels map[string]int
	Options  map[string]any
}

// CaptureResult wraps a sample buffer for decode operations.
type CaptureResult struct {
	Buffer   *hal.SampleBuffer
	pipeline *decoder.Pipeline
}

// OpenMock creates an analyzer with a mock device.
func OpenMock(config MockConfig) (*Analyzer, error) {
	numChannels := config.NumChannels
	if numChannels == 0 {
		numChannels = 16
	}

	dev := mock.New(mock.Config{
		Name:        "Mock Logic Analyzer",
		NumChannels: numChannels,
		SampleRate:  100_000_000,
		NumSamples:  1_000_000,
		Signals:     config.Signals,
	})

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	return &Analyzer{
		device:   dev,
		pipeline: pipeline,
		registry: reg,
	}, nil
}

// OpenReplay creates an analyzer that replays from a capture file.
func OpenReplay(path string) (*Analyzer, error) {
	dev, err := replay.Open(path)
	if err != nil {
		return nil, err
	}

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	return &Analyzer{
		device:   dev,
		pipeline: pipeline,
		registry: reg,
	}, nil
}

// Close releases the device.
func (a *Analyzer) Close() error {
	return a.device.Close()
}

// DeviceInfo returns information about the connected device.
func (a *Analyzer) DeviceInfo() hal.DeviceInfo {
	return a.device.Info()
}

// Survey performs a quick capture and reports channel activity.
func (a *Analyzer) Survey(duration time.Duration) ([]schema.ChannelStats, error) {
	info := a.device.Info()
	sampleRate := info.MaxSampleRate
	if sampleRate == 0 {
		sampleRate = 10_000_000
	}

	numSamples := uint64(duration.Seconds() * float64(sampleRate))
	if numSamples == 0 {
		numSamples = 1000
	}

	// Temporarily configure for survey
	if md, ok := a.device.(*mock.MockDevice); ok {
		_ = md.SetSampleRate(sampleRate)
		md2 := mock.New(mock.Config{
			Name:        info.Name,
			NumChannels: info.MaxChannels,
			SampleRate:  sampleRate,
			NumSamples:  numSamples,
			Signals:     getMockSignals(a.device),
		})
		if err := md2.Start(); err != nil {
			return nil, err
		}
		buf, err := md2.Read()
		if err != nil {
			return nil, err
		}
		md2.Stop()
		return decoder.AnalyzeChannels(buf), nil
	}

	if err := a.device.SetSampleRate(sampleRate); err != nil {
		return nil, err
	}
	if err := a.device.Start(); err != nil {
		return nil, err
	}
	buf, err := a.device.Read()
	if err != nil {
		a.device.Stop()
		return nil, err
	}
	a.device.Stop()

	return decoder.AnalyzeChannels(buf), nil
}

// Capture performs a capture and returns the result.
func (a *Analyzer) Capture(config CaptureConfig) (*CaptureResult, error) {
	sampleRate := config.SampleRate
	if sampleRate == 0 {
		sampleRate = a.device.Info().MaxSampleRate
	}

	numSamples := uint64(config.Duration.Seconds() * float64(sampleRate))
	if numSamples == 0 {
		numSamples = 1000
	}

	// Configure channels
	halChannels := make([]hal.ChannelConfig, len(config.Channels))
	for i, ch := range config.Channels {
		halChannels[i] = hal.ChannelConfig{
			Index:   ch.Index,
			Label:   ch.Label,
			Enabled: true,
		}
	}
	if err := a.device.SetChannels(halChannels); err != nil {
		return nil, fmt.Errorf("set channels: %w", err)
	}

	if err := a.device.SetSampleRate(sampleRate); err != nil {
		return nil, fmt.Errorf("set sample rate: %w", err)
	}

	// For mock device, create a new one with the right sample count
	if _, ok := a.device.(*mock.MockDevice); ok {
		info := a.device.Info()
		md := mock.New(mock.Config{
			Name:        info.Name,
			NumChannels: info.MaxChannels,
			SampleRate:  sampleRate,
			NumSamples:  numSamples,
			Signals:     getMockSignals(a.device),
		})
		if err := md.Start(); err != nil {
			return nil, err
		}
		buf, err := md.Read()
		if err != nil {
			return nil, err
		}
		md.Stop()
		return &CaptureResult{Buffer: buf, pipeline: a.pipeline}, nil
	}

	if err := a.device.Start(); err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}

	buf, err := a.device.Read()
	if err != nil {
		a.device.Stop()
		return nil, fmt.Errorf("read: %w", err)
	}

	a.device.Stop()

	return &CaptureResult{Buffer: buf, pipeline: a.pipeline}, nil
}

// ListDecoders returns info about all available decoders.
func (a *Analyzer) ListDecoders() []decoder.DecoderInfo {
	return a.pipeline.ListDecoders()
}

// Decode runs a protocol decoder on the captured data.
func (cr *CaptureResult) Decode(protocol string, opts DecodeOpts) (*decoder.DecodeResult, error) {
	results, err := cr.pipeline.Decode(cr.Buffer, []decoder.DecodeRequest{
		{
			DecoderID: protocol,
			Channels:  opts.Channels,
			Options:   opts.Options,
		},
	})
	if err != nil {
		return nil, err
	}

	if len(results) == 0 {
		return &decoder.DecodeResult{}, nil
	}

	return &decoder.DecodeResult{
		Frames: results[0].Frames,
	}, nil
}

// getMockSignals extracts signal configs from a mock device.
// This is a helper to preserve signal generators when reconfiguring.
func getMockSignals(dev hal.Device) []mock.SignalConfig {
	// Mock device doesn't expose its signals, so we can't extract them.
	// The caller should pass them through. For now, return nil.
	return nil
}
```

The `getMockSignals` function is a limitation — let me update the mock device to expose its signals and fix the analyzer.

- [ ] **Step 4: Add signal getter to mock device**

Add to the end of `pkg/hal/mock/mock.go`:

```go
// Signals returns the configured signal generators.
func (m *MockDevice) Signals() []SignalConfig {
	return m.config.Signals
}
```

Then update `getMockSignals` in `pkg/analyzer/analyzer.go`:

Replace the `getMockSignals` function body:

```go
func getMockSignals(dev hal.Device) []mock.SignalConfig {
	if md, ok := dev.(*mock.MockDevice); ok {
		return md.Signals()
	}
	return nil
}
```

- [ ] **Step 5: Run tests to verify they pass**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analyzer/ -v
```

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add pkg/analyzer/ pkg/hal/mock/mock.go
git commit -m "feat: add public Go library API (OpenMock, Capture, Decode, Survey)"
```

---

### Task 18: Golden Test Fixture & Full Integration Test

**Files:**
- Create: `testdata/golden/spi_flash_init.json`
- Create: `pkg/analyzer/integration_test.go`

- [ ] **Step 1: Create golden capture fixture**

Create `testdata/golden/spi_flash_init.json`:

```json
{
  "capture": {
    "id": "cap_golden_spi",
    "timestamp": "2026-03-26T12:00:00Z",
    "device": "DSLogic Plus",
    "sample_rate_hz": 10000000,
    "sample_count": 5000,
    "duration_ns": 500000,
    "channels": [
      {"id": 0, "label": "SPI_CLK", "active": true},
      {"id": 1, "label": "SPI_MOSI", "active": true},
      {"id": 2, "label": "SPI_CS", "active": true}
    ]
  },
  "protocols": [
    {
      "decoder": "spi",
      "decoder_tier": "native",
      "channels": {"clk": 0, "mosi": 1, "cs": 2},
      "frames": [
        {
          "index": 0,
          "start_ns": 10000,
          "end_ns": 20000,
          "data": {"mosi": "0x9F"},
          "annotation": "JEDEC Read ID command"
        },
        {
          "index": 1,
          "start_ns": 20000,
          "end_ns": 30000,
          "data": {"mosi": "0x00"},
          "annotation": "Dummy byte"
        }
      ],
      "frame_count": 2,
      "error_count": 0
    }
  ],
  "anomalies": [],
  "statistics": {
    "total_frames": 2,
    "anomaly_count": 0,
    "anomalies_by_severity": {},
    "channel_activity": [
      {"id": 0, "label": "SPI_CLK", "edge_count": 32, "frequency_hz": 1000000},
      {"id": 1, "label": "SPI_MOSI", "edge_count": 18},
      {"id": 2, "label": "SPI_CS", "edge_count": 2}
    ],
    "protocol_summary": {
      "spi": {"transactions": 1, "bytes_transferred": 2, "error_rate": 0}
    }
  },
  "session": {
    "id": "sess_golden",
    "capture_index": 0,
    "tags": ["golden", "spi-flash"],
    "notes": "Known-good SPI flash initialization sequence"
  }
}
```

- [ ] **Step 2: Write integration test**

Create `pkg/analyzer/integration_test.go`:

```go
package analyzer

import (
	"testing"
	"time"

	"github.com/logicanalyzer/logicanalyzer/pkg/hal/mock"
)

func TestEndToEndSPICaptureDecode(t *testing.T) {
	a, err := OpenMock(MockConfig{
		NumChannels: 3,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F, 0x00, 0x00}, 0, 0)},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(CaptureConfig{
		Channels: []ChannelConfig{
			{Index: 0, Label: "CLK"},
			{Index: 1, Label: "MOSI"},
			{Index: 2, Label: "CS"},
		},
		SampleRate: 10_000_000,
		Duration:   100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	decoded, err := result.Decode("spi", DecodeOpts{
		Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
		Options:  map[string]any{"cpol": 0, "cpha": 0},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(decoded.Frames) < 3 {
		t.Fatalf("expected at least 3 SPI frames, got %d", len(decoded.Frames))
	}

	if decoded.Frames[0].Data["mosi"] != "0x9F" {
		t.Errorf("first byte: got %v, want 0x9F", decoded.Frames[0].Data["mosi"])
	}
}

func TestEndToEndUARTCaptureDecode(t *testing.T) {
	message := []byte("Hello")
	a, err := OpenMock(MockConfig{
		NumChannels: 1,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.UARTSignal(115200, message)},
		},
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer a.Close()

	result, err := a.Capture(CaptureConfig{
		Channels:   []ChannelConfig{{Index: 0, Label: "TX"}},
		SampleRate: 1_152_000,
		Duration:   10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	decoded, err := result.Decode("uart", DecodeOpts{
		Channels: map[string]int{"rx": 0},
		Options:  map[string]any{"baud_rate": 115200},
	})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(decoded.Frames) != 5 {
		t.Fatalf("expected 5 UART frames, got %d", len(decoded.Frames))
	}

	expected := []string{"0x48", "0x65", "0x6C", "0x6C", "0x6F"}
	for i, exp := range expected {
		if decoded.Frames[i].Data["value"] != exp {
			t.Errorf("frame %d: got %v, want %s", i, decoded.Frames[i].Data["value"], exp)
		}
	}
}

func TestReplayGoldenCapture(t *testing.T) {
	a, err := OpenReplay("../../testdata/golden/spi_flash_init.json")
	if err != nil {
		t.Fatalf("open replay: %v", err)
	}
	defer a.Close()

	info := a.DeviceInfo()
	if info.Name != "DSLogic Plus" {
		t.Errorf("device name: got %q, want 'DSLogic Plus'", info.Name)
	}
}
```

- [ ] **Step 3: Run tests**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./pkg/analyzer/ -v
```

Expected: PASS

- [ ] **Step 4: Run all tests to verify nothing is broken**

```bash
cd /Users/dev/dev/logicanalyzer-mcp
go test ./... -v
```

Expected: All PASS

- [ ] **Step 5: Commit**

```bash
git add testdata/ pkg/analyzer/integration_test.go
git commit -m "feat: add golden test fixture and end-to-end integration tests"
```
