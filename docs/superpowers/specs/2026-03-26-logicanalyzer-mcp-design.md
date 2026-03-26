# Logic Analyzer MCP Server — Design Specification

## Overview

A Go-based tool that interfaces with DSLogic logic analyzers via USB, providing protocol analysis capabilities through three interfaces: an MCP server (for LLM-driven debugging), a CLI (for shell/CI/CD), and a Go library (for programmatic testing). A read-only web viewer is included for waveform visualization.

The tool is designed for two equally important use cases:
1. **Interactive firmware debugging** — An engineer (or LLM via MCP) progressively investigates signal issues
2. **Automated verification** — CI/CD pipelines assert signal correctness against captured or recorded data

## Architecture

```
┌──────────────────────────────────────────────────────┐
│                    Frontends                         │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌────────┐  │
│  │MCP Server│ │   CLI    │ │Go Library│ │Web View│  │
│  │ (stdio)  │ │          │ │(package) │ │(embed) │  │
│  └────┬─────┘ └────┬─────┘ └────┬─────┘ └───┬────┘  │
│       └─────────────┼───────────┼────────────┘       │
│                     ▼           ▼                    │
│  ┌──────────────────────────────────────────────┐    │
│  │                Core Engine                    │    │
│  │  ┌───────────┐ ┌──────────┐ ┌─────────────┐  │    │
│  │  │ Capture   │ │ Decoder  │ │  Session     │  │    │
│  │  │ Manager   │ │ Pipeline │ │  Manager     │  │    │
│  │  └─────┬─────┘ └────┬─────┘ └──────┬──────┘  │    │
│  │  ┌─────┴─────┐      │              │         │    │
│  │  │ Trigger   │      ▼              │         │    │
│  │  │ Engine    │ ┌────────────┐       │         │    │
│  │  └───────────┘ │ Anomaly   │       │         │    │
│  │                │ Detector  │       │         │    │
│  │                └────────────┘       │         │    │
│  │  ┌──────────────────────────────────┘         │    │
│  │  │ Structured Output (JSON Schema)            │    │
│  │  └────────────────────────────────────────────┘    │
│  └───────────────────────────────────────────────┘    │
│                     │                                 │
│  ┌──────────────────▼───────────────────────────┐     │
│  │       Hardware Abstraction Layer (HAL)        │     │
│  │  ┌────────────┐ ┌──────────┐ ┌────────────┐  │     │
│  │  │  DSLogic   │ │  Mock    │ │  Replay    │  │     │
│  │  │  (CGo/     │ │  Device  │ │  Device    │  │     │
│  │  │  libsigrok)│ │          │ │            │  │     │
│  │  └────────────┘ └──────────┘ └────────────┘  │     │
│  └──────────────────────────────────────────────┘     │
│                                                       │
│  ┌──────────────────────────────────────────────┐     │
│  │         Decoder Plugin System                 │     │
│  │  ┌─────────────┐ ┌────────┐ ┌────────────┐   │     │
│  │  │sigrokdecode │ │Native  │ │JS (goja)   │   │     │
│  │  │(Python)     │ │Go      │ │user scripts│   │     │
│  │  └─────────────┘ └────────┘ └────────────┘   │     │
│  └──────────────────────────────────────────────┘     │
└───────────────────────────────────────────────────────┘
```

### Key Design Decisions

- **Core library + thin frontends**: A single core engine (`pkg/`) implements all logic. MCP, CLI, web, and Go library are thin wrappers that call into it.
- **Hardware Abstraction Layer**: The `Device` interface isolates CGo. Mock and Replay backends enable testing without hardware. CI/CD runs with `CGO_ENABLED=0` using only replay/mock.
- **Three-tier decoder system**: libsigrokdecode for broad coverage, native Go for performance, JS (goja) for rapid prototyping and custom protocols.
- **Anomalies are first-class**: Not buried in logs. Every output format surfaces anomalies prominently — this is what makes the tool useful for automated debugging.

## Hardware Abstraction Layer

### Device Interface

```go
type Device interface {
    Info() DeviceInfo
    Configure(config DeviceConfig) error
    Channels() []ChannelInfo
    SetChannels(channels []ChannelConfig) error
    SetSampleRate(hz uint64) error
    SetTrigger(trigger TriggerConfig) error
    Start() error
    Stop() error
    Read() (SampleBuffer, error)
    Close() error
}

type DeviceInfo struct {
    ID           string   // unique device identifier
    Name         string   // e.g. "DSLogic Plus"
    Vendor       string   // "DreamSourceLab"
    MaxChannels  int      // e.g. 16
    MaxSampleRate uint64  // e.g. 400_000_000
    MemoryDepth  uint64   // in samples
    Capabilities []string // e.g. ["trigger", "continuous"]
}
```

### DSLogic Backend (CGo)

Bridges to `libsigrokdsl` via CGo. Handles:
- USB device enumeration and connection
- Sample rate configuration (respecting device limits)
- Channel enable/disable
- Hardware trigger configuration
- Sample data readout into Go buffers
- Device lifecycle management (open/close/reset)

Build tag: `//go:build cgo && dslogic`

### Mock Backend

Returns configurable synthetic signals (square waves, known protocol sequences). Used in unit tests for decoders and the pipeline.

### Replay Backend

Reads previously captured data from session files. Implements the same `Device` interface so all downstream code works identically. This is the key enabler for CI/CD without hardware.

## Capture Manager

### Capture Modes

| Mode | Behavior | Use case |
|------|----------|----------|
| **Single-shot** | Capture for a fixed duration or sample count. Synchronous for short captures (<5s), async with polling for longer. | Quick protocol checks, CI/CD assertions |
| **Triggered** | Arm trigger, wait for condition, capture pre+post-trigger window. Always async. | Catching intermittent bugs, specific events |
| **Continuous** | Stream indefinitely, deliver decoded frames incrementally. | Long-running monitoring, protocol sniffing |
| **Repeated** | Execute N single-shot captures with configurable delay. | Statistical analysis, CI/CD bulk verification |

### Trigger Engine

**Edge triggers:**
- Rising, falling, or either edge on a specified channel
- Multi-channel edge combinations (AND/OR)

**Pattern triggers:**
- Match a specific bit pattern across selected channels
- Support don't-care bits (e.g., `1X01` matches `1001` and `1101`)

**Protocol-level triggers:**
- Trigger on decoded protocol events: "SPI command 0x9F", "I2C address 0x50 NACK"
- Implemented by running the decoder pipeline on a rolling buffer and matching against conditions

**Compound triggers:**
- AND/OR combinations of the above
- Sequential triggers: "First see condition A, then within N microseconds see condition B"

**Timeout triggers:**
- Trigger when no activity on a channel exceeds a threshold
- Useful for detecting hangs, missed responses, bus lockups

### Capture Configuration

```go
type CaptureConfig struct {
    Channels    []ChannelConfig   // which channels, with labels
    SampleRate  uint64            // Hz; 0 = auto-select based on protocol
    Duration    time.Duration     // 0 = use SampleCount
    SampleCount uint64            // 0 = use Duration
    PreTrigger  float64           // 0.0-1.0, fraction of buffer before trigger
    Trigger     *TriggerConfig    // nil = immediate capture
    Mode        CaptureMode       // SingleShot, Triggered, Continuous, Repeated
    RepeatCount int               // for Repeated mode
    RepeatDelay time.Duration     // for Repeated mode
}

type ChannelConfig struct {
    Index   int
    Label   string // e.g. "SPI_CLK", "UART_TX"
    Enabled bool
}
```

**Auto-suggest sample rate**: When a protocol is specified but sample rate is 0, the capture manager picks a sensible default (e.g., 10x the expected clock frequency for SPI/I2C, 8x baud rate for UART).

## Decoder Pipeline

### Pipeline Stages

```
Raw Samples
    │
    ▼
Edge Detector
    │ → Timestamped edge events
    │ → Channel activity report (edge count, frequency, duty cycle)
    │
    ▼
Protocol Decoder (pluggable, 3 tiers)
    │ → Decoded frames with timestamps
    │ → Protocol-specific annotations
    │
    ▼
Anomaly Detector
    │ → Framing errors, timing violations, protocol violations
    │ → Statistical outliers
    │
    ▼
Structured Output (CaptureResult JSON)
```

### Decoder Interface

All three decoder tiers implement this interface:

```go
type Decoder interface {
    // Identity
    ID() string
    Describe() DecoderInfo

    // Decoding
    Decode(stream EdgeStream, opts DecoderOptions) (*DecodeResult, error)

    // Auto-detection: returns 0.0 (no match) to 1.0 (certain match)
    DetectApplicability(stream EdgeStream) float64
}

type DecoderInfo struct {
    ID              string
    Name            string            // e.g. "SPI"
    Description     string
    RequiredChannels []ChannelRole     // e.g. [{Name: "clk", Description: "Clock signal"}]
    OptionalChannels []ChannelRole
    Options         []DecoderOption   // e.g. bit order, clock polarity
    OutputFields    []FieldInfo       // describes the data shape in frames
    Tier            DecoderTier       // Sigrok, NativeGo, JavaScript
}

type DecoderOption struct {
    ID          string
    Name        string
    Description string
    Type        string      // "int", "string", "enum", "bool"
    Default     interface{}
    EnumValues  []string    // for enum type
}
```

### Tier 1: libsigrokdecode (Python)

Bridges to libsigrokdecode via CGo. Provides access to 100+ existing protocol decoders.

Build tag: `//go:build cgo && sigrokdecode`

Supported protocols (initial set):
- **Serial**: UART/RS232, HDLC
- **SPI bus**: SPI, QSPI
- **I2C bus**: I2C, SMBus
- **1-Wire**: 1-Wire link/network/transport
- **Automotive**: CAN, LIN
- **Debug**: JTAG, SWD, SWO
- **Memory**: SDIO, SD/MMC
- **USB**: USB (LS/FS) PID/packet level
- **Misc**: PWM, timing analysis

### Tier 2: Native Go Decoders

Hand-written Go implementations for protocols where we want full control, maximum performance, or customized anomaly detection.

Initial native decoders:
- **UART** — Most common, good starting point
- **SPI** — Full CPOL/CPHA support, CS tracking
- **I2C** — Address decode, ACK/NACK tracking, clock stretching detection

These can serve as the primary decoders even when sigrokdecode is available, since they integrate tighter with the anomaly detector.

### Tier 3: JavaScript Decoders (goja)

Embedded JS runtime for user-defined decoders. No external dependencies (goja is pure Go).

```javascript
// example: custom-protocol.js
export default {
  id: "my_sensor_protocol",
  name: "My Sensor Protocol",
  requiredChannels: [
    { name: "clk", description: "Clock" },
    { name: "data", description: "Data line" }
  ],

  decode(stream) {
    const frames = [];
    let byte = 0, bitCount = 0;

    for (const edge of stream.risingEdges("clk")) {
      const dataBit = stream.sample("data", edge.timestamp);
      byte = (byte << 1) | dataBit;
      bitCount++;

      if (bitCount === 8) {
        frames.push({
          start: edge.timestamp - 7 * stream.clockPeriod("clk"),
          end: edge.timestamp,
          data: { value: byte },
          annotation: `0x${byte.toString(16).padStart(2, '0')}`
        });
        byte = 0;
        bitCount = 0;
      }
    }
    return frames;
  },

  detectApplicability(stream) {
    // Return confidence 0.0-1.0
    return 0;
  }
};
```

The JS runtime exposes a sandboxed `stream` API with helpers for edge iteration, sampling, timing calculations, and frequency analysis.

### Stacked Decoders

Decoders can consume the output of other decoders. For example:

```
SPI (raw bytes) → SPI Flash Command Decoder (interprets JEDEC commands)
I2C (raw bytes) → EEPROM Decoder (interprets read/write addressing)
UART (raw bytes) → Modbus RTU Decoder (interprets function codes)
```

Stacking is configured by specifying a `source_decoder` in the decoder options. The pipeline handles ordering and data flow.

### Anomaly Detection

The anomaly detector runs alongside decoding and produces structured anomaly records:

**Protocol-level anomalies:**
- Framing errors (UART: wrong stop bit; SPI: incomplete byte)
- Checksum/CRC mismatches
- Protocol violations (I2C: NACK on expected ACK, missing START/STOP)
- Unexpected bus states (SDA/SCL held low, bus lockup)

**Timing anomalies:**
- Setup/hold time violations
- Clock frequency drift beyond tolerance
- Excessive clock stretching (I2C)
- Inter-frame gaps outside specification
- Timeout: expected response not received within deadline

**Statistical anomalies:**
- Transaction duration outliers (>3σ from mean)
- Error rate exceeding threshold
- Pattern breaks in periodic traffic

```go
type Anomaly struct {
    Severity   string         // "error", "warning", "info"
    Protocol   string         // which decoder produced this
    FrameIndex *int           // nil if not tied to a specific frame
    TimestampNs uint64
    Type       string         // machine-readable: "framing_error", "timing_violation", etc.
    Message    string         // human/LLM-readable description
    Context    map[string]any // protocol-specific details
}
```

### Auto-Detection

When no protocol is specified, the pipeline:
1. Runs edge detection on all active channels
2. Identifies clock candidates (channels with regular edges)
3. Runs `DetectApplicability()` on all available decoders
4. Returns ranked results with confidence scores

This enables the LLM to ask "what protocols are on these channels?" and get actionable answers.

## Structured Output — JSON Schema

Every capture produces a `CaptureResult`. This is the canonical data format consumed by all frontends.

```json
{
  "capture": {
    "id": "string — unique capture identifier",
    "timestamp": "string — ISO 8601 timestamp",
    "device": "string — device name",
    "sample_rate_hz": "number — actual sample rate used",
    "sample_count": "number — total samples captured",
    "duration_ns": "number — capture duration in nanoseconds",
    "channels": [
      {
        "id": "number — channel index",
        "label": "string — user-assigned label",
        "active": "boolean — had signal activity"
      }
    ],
    "trigger": {
      "type": "string — trigger type used",
      "condition": "string — human-readable trigger description",
      "fired_at_ns": "number|null — when the trigger fired"
    }
  },
  "protocols": [
    {
      "decoder": "string — decoder ID (e.g. 'spi')",
      "decoder_tier": "string — 'sigrok', 'native', or 'js'",
      "channels": "object — channel role mapping (e.g. {clk: 0, mosi: 1})",
      "options": "object — decoder options used",
      "frames": [
        {
          "index": "number — sequential frame index",
          "start_ns": "number — frame start timestamp",
          "end_ns": "number — frame end timestamp",
          "data": "object — decoder-specific fields",
          "annotation": "string — human-readable summary",
          "anomalies": ["array — anomaly references within this frame"]
        }
      ],
      "frame_count": "number — total frames decoded",
      "error_count": "number — frames with anomalies"
    }
  ],
  "anomalies": [
    {
      "severity": "string — error|warning|info",
      "protocol": "string — decoder that produced this",
      "frame_index": "number|null — related frame",
      "timestamp_ns": "number",
      "type": "string — machine-readable anomaly type",
      "message": "string — human/LLM-readable description",
      "context": "object — anomaly-specific details"
    }
  ],
  "statistics": {
    "total_frames": "number",
    "anomaly_count": "number",
    "anomalies_by_severity": {
      "error": "number",
      "warning": "number",
      "info": "number"
    },
    "channel_activity": [
      {
        "id": "number — channel index",
        "label": "string",
        "edge_count": "number",
        "frequency_hz": "number|null — estimated if regular",
        "duty_cycle": "number|null — 0.0-1.0 if applicable"
      }
    ],
    "protocol_summary": {
      "<decoder_id>": {
        "transactions": "number",
        "bytes_transferred": "number",
        "error_rate": "number — 0.0-1.0"
      }
    },
    "timing": {
      "capture_start_ns": "number",
      "capture_end_ns": "number",
      "trigger_offset_ns": "number|null"
    }
  },
  "session": {
    "id": "string — session identifier",
    "capture_index": "number — position within session",
    "tags": ["array of strings"],
    "notes": "string"
  }
}
```

### Output Formats

| Format | Use case | Produced by |
|--------|----------|-------------|
| JSON (CaptureResult) | MCP responses, Go library, programmatic consumption | All frontends |
| Table (human-readable) | CLI terminal output | CLI only |
| CSV | Spreadsheets, external tools | CLI only |
| Sigrok (.sr) | Compatibility with PulseView, other sigrok tools | Session manager |

## MCP Server — Tool Definitions

The MCP server communicates via stdio using the MCP protocol. Each tool has a detailed description that guides LLM clients on when and how to use it.

### Discovery & Setup Tools

#### `device_list`

**Description for MCP clients:**
> List all connected logic analyzer devices and their capabilities. Use this as your first step to verify hardware is connected and determine available channels, maximum sample rate, and supported features. Returns an empty list if no devices are found — in that case, ask the user to check the USB connection.

**Parameters:** None

**Returns:** Array of `DeviceInfo` objects.

---

#### `device_configure`

**Description for MCP clients:**
> Configure a connected device for capture. Set channel labels (e.g., "SPI_CLK", "UART_TX") and voltage thresholds. You should call this before starting a capture if the user has told you what signals are connected to which channels. If you don't know the channel mapping, use `channel_survey` first to detect activity.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `device_id` | string | No | Device identifier from `device_list`. Defaults to first connected device. |
| `channels` | array | Yes | Array of `{index: int, label: string, enabled: bool}`. Label the channels with signal names when known. |
| `voltage_threshold` | number | No | Logic level threshold in volts. Default: 1.65 (3.3V CMOS). |

**Returns:** Updated device configuration.

---

#### `channel_survey`

**Description for MCP clients:**
> Perform a quick capture across all channels and report which channels have signal activity, estimated frequencies, and likely signal types. **This should be your first analysis step when you don't know what signals are connected or where.** It helps you identify clock lines (regular frequency), data lines (irregular edges), and idle channels. Use the results to configure channels and choose the right protocol decoder. The survey captures for 100ms by default — increase `duration` if the protocol is slow.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `device_id` | string | No | Device identifier. Defaults to first connected device. |
| `duration_ms` | number | No | Survey duration in milliseconds. Default: 100. Increase for slow protocols (e.g., 1-Wire). |

**Returns:**
```json
{
  "channels": [
    {
      "index": 0,
      "edge_count": 5000,
      "frequency_hz": 1000000,
      "duty_cycle": 0.5,
      "assessment": "Regular 1.0 MHz signal — likely a clock line"
    }
  ],
  "suggestions": [
    "Channels 0-2 look like SPI (ch0=clock, ch1=data, ch2=chip-select pattern)",
    "Channel 5 shows 115200 baud-like timing — possible UART"
  ]
}
```

### Capture Tools

#### `capture_start`

**Description for MCP clients:**
> Start a logic analyzer capture with specified parameters. For short captures (under 5 seconds), this returns the complete result directly. For longer captures, triggered captures, or continuous mode, it returns a capture ID — use `capture_status` to poll for completion and `capture_get` to retrieve results.
>
> **Channel setup:** Specify which channels to capture and label them with signal names. If you haven't run `channel_survey` yet and don't know the channel mapping, consider running it first.
>
> **Sample rate:** If you know the protocol, you can omit this — the tool will auto-select a rate (typically 10x the protocol clock). For manual control, set it explicitly. Higher rates give better resolution but reduce maximum capture duration.
>
> **Triggers:** Use triggers to capture specific events. Without a trigger, capture begins immediately. See trigger configuration for options including edge, pattern, protocol-level, compound, and timeout triggers.
>
> **Decoding:** Optionally specify `decode_protocols` to automatically decode after capture. Use `["auto"]` to auto-detect protocols.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `device_id` | string | No | Device identifier. Defaults to first device. |
| `channels` | array | Yes | `[{index, label, enabled}]` — which channels to capture. |
| `sample_rate_hz` | number | No | Sample rate in Hz. 0 or omit for auto-select based on protocol. |
| `duration_ms` | number | No | Capture duration in milliseconds. Required for single-shot mode. |
| `sample_count` | number | No | Alternative to duration — capture exactly N samples. |
| `mode` | string | No | `"single"` (default), `"triggered"`, `"continuous"`, or `"repeated"`. |
| `trigger` | object | No | Trigger configuration. See Trigger Schema below. |
| `pre_trigger_percent` | number | No | Percentage of buffer to keep before trigger point. Default: 25. |
| `decode_protocols` | array | No | Protocol IDs to decode after capture (e.g. `["spi", "uart"]`). Use `["auto"]` for auto-detection. |
| `decode_options` | object | No | Per-decoder options: `{"spi": {"cpol": 0, "cpha": 0}}`. |
| `repeat_count` | number | No | For `"repeated"` mode: how many captures to take. |
| `repeat_delay_ms` | number | No | For `"repeated"` mode: delay between captures. |
| `tags` | array | No | Tags to attach to this capture for later retrieval. |

**Trigger Schema:**
```json
{
  "type": "edge|pattern|protocol|compound|timeout",
  "edge": {"channel": 0, "direction": "rising|falling|either"},
  "pattern": {"channels": [0,1,2], "pattern": "1X0"},
  "protocol": {"decoder": "spi", "condition": "mosi == 0x9F"},
  "compound": {"operator": "and|or|sequence", "conditions": [...], "timeout_us": 100},
  "timeout": {"channel": 0, "idle_ms": 10}
}
```

**Returns:** `CaptureResult` (for short single-shot) or `{capture_id, status: "running"}`.

---

#### `capture_status`

**Description for MCP clients:**
> Check the status of a running capture. Use this after starting a triggered or continuous capture to know when data is ready. For triggered captures, the status will indicate whether the trigger has fired. Returns `"running"`, `"triggered"` (trigger fired, still capturing post-trigger), `"complete"`, or `"error"`.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | The capture ID returned by `capture_start`. |

**Returns:** `{capture_id, status, progress_percent, trigger_fired, elapsed_ms}`

---

#### `capture_stop`

**Description for MCP clients:**
> Stop a running continuous or triggered capture and finalize the data. The captured data up to this point is preserved and can be retrieved with `capture_get`. Use this when you have enough data or want to end monitoring.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | The capture ID to stop. |

**Returns:** `{capture_id, status: "complete", sample_count}`

---

#### `capture_get`

**Description for MCP clients:**
> Retrieve the full results of a completed capture, including decoded protocol frames, anomalies, and statistics. This returns the complete `CaptureResult` JSON. For large captures, you can use `summary_only` to get just the statistics and anomaly list without all individual frames — useful for getting an overview before drilling in.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | The capture ID to retrieve. |
| `summary_only` | boolean | No | If true, omit individual frames and return only statistics and anomalies. Default: false. |

**Returns:** `CaptureResult` JSON.

### Analysis Tools

#### `decode`

**Description for MCP clients:**
> Run protocol decoder(s) on an existing capture. Use this when you want to try a different decoder or decoder settings on already-captured data — you don't need to re-capture. Pass `protocols: ["auto"]` to auto-detect protocols (the system will try all available decoders and rank them by confidence). You can also stack decoders (e.g., decode SPI first, then interpret the SPI payload as flash commands).

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | Capture to decode. |
| `protocols` | array | Yes | Decoder IDs, or `["auto"]` for auto-detection. |
| `channel_mapping` | object | No | Override channel-to-role mapping: `{"clk": 0, "mosi": 1}`. |
| `options` | object | No | Decoder-specific options: `{"cpol": 0, "cpha": 0, "bit_order": "msb"}`. |
| `stack` | array | No | Stacked decoders: `[{"decoder": "spi_flash", "source": "spi"}]`. |

**Returns:** Decoded protocol results (frames, anomalies, statistics).

---

#### `analyze_timing`

**Description for MCP clients:**
> Measure timing relationships between events across channels. Use this to answer questions like "how long between CS going low and the first clock edge?" or "what's the response latency after a command?" Specify events as channel + edge type, and the tool measures the time between them across all occurrences in the capture, returning min/max/mean/median/stddev statistics.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | Capture to analyze. |
| `from_event` | object | Yes | Start event: `{channel, edge: "rising|falling|either"}` or `{protocol, condition}`. |
| `to_event` | object | Yes | End event: same format as `from_event`. |
| `max_interval_us` | number | No | Ignore pairs separated by more than this. Prevents false matches. |

**Returns:**
```json
{
  "measurement_count": 42,
  "min_ns": 120,
  "max_ns": 890,
  "mean_ns": 340,
  "median_ns": 310,
  "stddev_ns": 95,
  "histogram": [...],
  "outliers": [{"index": 17, "value_ns": 890, "timestamp_ns": 45230000}]
}
```

---

#### `analyze_anomalies`

**Description for MCP clients:**
> Get a focused anomaly report for a capture. This extracts and summarizes all protocol errors, timing violations, and statistical outliers detected during decoding. If you've already decoded a capture, use this to quickly see what's wrong. Anomalies are grouped by type and severity. **Start here when debugging** — look at anomalies first, then drill into specific frames.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | Capture to analyze. Must have been decoded first. |
| `severity` | string | No | Filter: `"error"`, `"warning"`, or `"info"`. Default: all. |
| `protocol` | string | No | Filter to specific protocol. |

**Returns:** Grouped anomaly report with summary statistics.

---

#### `compare_captures`

**Description for MCP clients:**
> Compare two captures and highlight differences. Essential for debugging regressions — capture a known-good trace and compare against the failing one. The comparison works at the protocol level (not raw samples), so it shows meaningful differences like "frame 5 sent 0x03 instead of 0x9F" or "transaction count decreased from 12 to 8" or "new timing violation appeared." Use this when the user says "it used to work" — capture the working state and the broken state, then compare.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id_a` | string | Yes | First capture (typically the "known-good" or "before"). |
| `capture_id_b` | string | Yes | Second capture (typically the "current" or "after"). |
| `protocol` | string | No | Compare only this protocol's frames. |

**Returns:** Diff report with added/removed/changed frames, timing shifts, and new anomalies.

---

#### `search_frames`

**Description for MCP clients:**
> Search decoded frames within a capture using query expressions. Use this to find specific protocol events — for example, "find all SPI writes to address 0x40" or "find all I2C NACKs." The query language supports field matching, comparison operators, and basic logic. This is more efficient than retrieving all frames and scanning manually, especially for large captures.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | Capture to search. |
| `protocol` | string | No | Limit search to this protocol's frames. |
| `query` | string | Yes | Query expression: `"mosi == 0x9F"`, `"address == 0x50 && ack == false"`, `"duration_ns > 1000"`. |
| `limit` | number | No | Max results. Default: 50. |

**Returns:** Matching frames with context.

### Session Tools

#### `session_list`

**Description for MCP clients:**
> List all capture sessions, ordered by most recent. Each session groups related captures from a debugging session. Use this to find previous captures, especially when comparing against known-good baselines or reviewing a debug history.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `limit` | number | No | Max sessions to return. Default: 20. |
| `tag` | string | No | Filter by tag. |

**Returns:** Array of session summaries.

---

#### `session_get`

**Description for MCP clients:**
> Retrieve a session with all its captures and metadata. Shows the full debug history — every capture taken, what was decoded, what anomalies were found, and any notes. Use this to understand the context of a debugging session or to find a specific capture within it.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `session_id` | string | Yes | Session to retrieve. |

**Returns:** Full session with capture list and metadata.

---

#### `session_annotate`

**Description for MCP clients:**
> Add notes or tags to a session or specific capture. Use this to record findings during a debug session — for example, "root cause: CS timing violation causing flash to miss commands" or tag a capture as "known-good-baseline." This context is preserved for future sessions and comparisons.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `session_id` | string | Yes | Session to annotate. |
| `capture_id` | string | No | Specific capture within the session. Omit to annotate the session itself. |
| `notes` | string | No | Free-text notes. |
| `tags` | array | No | Tags to add. |

**Returns:** Updated session/capture metadata.

---

#### `capture_replay`

**Description for MCP clients:**
> Re-decode a stored capture with different decoder settings. Use this when you want to try different decode parameters (e.g., different baud rate, different clock polarity) without re-capturing. The original capture data is preserved; only the decoding is re-run.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `capture_id` | string | Yes | Capture to re-decode. |
| `protocols` | array | Yes | Decoder IDs or `["auto"]`. |
| `options` | object | No | Decoder-specific options. |

**Returns:** New `CaptureResult` with the re-decoded data.

### Decoder Management Tools

#### `decoder_list`

**Description for MCP clients:**
> List all available protocol decoders across all tiers (sigrok, native Go, JavaScript). Shows decoder ID, name, tier, and supported protocols. Use this to know what protocols the tool can decode before starting a capture.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `tier` | string | No | Filter by tier: `"sigrok"`, `"native"`, `"js"`. Default: all. |

**Returns:** Array of decoder summaries.

---

#### `decoder_info`

**Description for MCP clients:**
> Get detailed information about a specific decoder — required channels, optional channels, configurable options, and output field descriptions. Use this before calling `decode` or `capture_start` with `decode_protocols` to understand what channel mapping and options the decoder needs.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `decoder_id` | string | Yes | Decoder to describe. |

**Returns:** Full `DecoderInfo` with channel roles, options, and output schema.

---

#### `decoder_install`

**Description for MCP clients:**
> Load a JavaScript protocol decoder from a file path or inline source code. Use this to add custom decoders for proprietary or uncommon protocols. The decoder must export the standard decoder interface (id, name, requiredChannels, decode function). Once installed, the decoder appears in `decoder_list` and can be used like any built-in decoder.

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `file_path` | string | No | Path to a `.js` decoder file. |
| `source` | string | No | Inline JavaScript source. Provide either `file_path` or `source`. |

**Returns:** Installed decoder info.

### High-Level Debug Tools

#### `investigate`

**Description for MCP clients:**
> Run an automated investigation of the connected signals. This is a high-level convenience tool that performs: (1) channel survey to detect activity, (2) auto-detection of protocols, (3) capture with appropriate settings, (4) full decode, and (5) anomaly analysis. **Use this as your starting point when the user asks for help debugging and you don't yet know what's going on.** It returns a comprehensive diagnostic report. You can then drill into specific areas using the lower-level tools.
>
> Think of this as "look at what's on the wire and tell me what you see."

**Parameters:**
| Name | Type | Required | Description |
|------|------|----------|-------------|
| `device_id` | string | No | Device identifier. Defaults to first device. |
| `duration_ms` | number | No | Investigation capture duration. Default: 500. |
| `focus_channels` | array | No | If you already know which channels to look at, specify them. Otherwise all channels are surveyed. |
| `expected_protocols` | array | No | If the user has told you what protocols to expect, list them here. Otherwise auto-detection is used. |

**Returns:** Full diagnostic report including channel survey, detected protocols, decoded frames, anomalies, and suggested next steps.

## CLI Interface

The CLI binary is `logicanalyzer`. It shares all functionality with the MCP server via the core library.

### Commands

```
logicanalyzer devices                    # List connected devices
logicanalyzer survey [--duration 100ms]  # Channel activity survey

logicanalyzer capture [flags]            # Capture signals
  --channels 0,1,2                       # Channels to capture
  --labels CLK,MOSI,CS                   # Channel labels
  --rate 10MHz                           # Sample rate (or "auto")
  --duration 500ms                       # Capture duration
  --trigger "CH2:falling"                # Trigger condition
  --trigger-pattern "CH0,CH1,CH2:1X0"    # Pattern trigger
  --trigger-protocol "spi:mosi==0x9F"    # Protocol-level trigger
  --pre-trigger 25%                      # Pre-trigger buffer
  --decode spi                           # Auto-decode after capture
  --decode-opt cpol=0,cpha=0             # Decoder options
  --output capture.json                  # Save to file
  --format json|table|csv               # Output format (default: table for tty, json for pipe)

logicanalyzer decode <file> [flags]      # Decode a capture file
  --protocol spi                         # Protocol to decode
  --auto-detect                          # Try all decoders
  --channel-map clk=0,mosi=1,cs=2       # Channel mapping

logicanalyzer assert <file> [flags]      # CI/CD assertion tool
  --no-anomalies                         # Fail if any anomalies
  --no-errors                            # Fail only on error-severity anomalies
  --frame-count "spi >= 10"              # Assert frame count
  --timing "cs_to_clk < 100ns"           # Assert timing
  --field "spi[0].mosi == 0x9F"          # Assert specific field values
  --custom <script.js>                   # Run custom JS assertion
  # Exit code: 0 = pass, 1 = assertion failed, 2 = capture/decode error

logicanalyzer diff <file1> <file2>       # Compare two captures
logicanalyzer search <file> <query>      # Search decoded frames

logicanalyzer session list               # List sessions
logicanalyzer session show <id>          # Show session details
logicanalyzer session tag <id> <tags>    # Tag a session/capture
logicanalyzer session export <id> <dir>  # Export session files

logicanalyzer decoder list               # List available decoders
logicanalyzer decoder info <id>          # Decoder details
logicanalyzer decoder load <file.js>     # Load JS decoder

logicanalyzer serve [--port 8080]        # Start web viewer
logicanalyzer mcp                        # Start MCP server (stdio)
```

### CI/CD Integration

The `assert` command is designed for CI pipelines:

```yaml
# GitHub Actions example
- name: Verify SPI flash initialization
  run: |
    logicanalyzer capture \
      --channels 0,1,2,3 --labels CLK,MOSI,MISO,CS \
      --rate 10MHz --duration 2s \
      --trigger "CH3:falling" \
      --decode spi \
      --output flash-init.json

    logicanalyzer assert flash-init.json \
      --no-errors \
      --frame-count "spi >= 4" \
      --field "spi[0].mosi == 0x9F" \
      --timing "cs_to_clk < 50ns"
```

For CI without hardware, use recorded captures:

```yaml
- name: Verify decoder against golden capture
  run: |
    logicanalyzer decode test/golden/spi-flash-init.json \
      --protocol spi --output decoded.json
    logicanalyzer assert decoded.json --no-anomalies
```

## Go Library API

```go
import "github.com/logicanalyzer/logicanalyzer/pkg/analyzer"

// Open real hardware
dev, err := analyzer.Open()

// Or open a replay device (no hardware needed, works in CI)
dev, err := analyzer.OpenReplay("testdata/golden-capture.json")

// Or a mock device with synthetic signals
dev, err := analyzer.OpenMock(analyzer.MockConfig{
    Channels: 4,
    Signals: []analyzer.MockSignal{
        {Channel: 0, Type: "clock", FrequencyHz: 1_000_000},
        {Channel: 1, Type: "spi_mosi", Data: []byte{0x9F, 0x00, 0x00}},
    },
})

defer dev.Close()

// Capture
result, err := dev.Capture(analyzer.CaptureConfig{
    Channels:   []analyzer.ChannelConfig{{Index: 0, Label: "CLK"}, ...},
    SampleRate: 10_000_000,
    Duration:   500 * time.Millisecond,
    Trigger:    analyzer.FallingEdge(2),
})

// Decode
decoded, err := result.Decode("spi", analyzer.DecoderOpts{
    Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
})

// Inspect
fmt.Println(decoded.Frames[0].Data["mosi"])  // "0x9F"
fmt.Println(len(result.Anomalies))            // 0

// Assertions (for testing)
result.AssertNoAnomalies(t)
result.AssertFrameCount(t, "spi", 10, analyzer.AtLeast)
result.AssertField(t, "spi", 0, "mosi", "0x9F")
result.AssertTiming(t, analyzer.TimingAssertion{
    From: analyzer.EdgeEvent{Channel: 2, Edge: analyzer.Falling},
    To:   analyzer.EdgeEvent{Channel: 0, Edge: analyzer.Rising},
    Max:  100 * time.Nanosecond,
})

// Session management
sess := dev.Session()
sess.Tag("flash-init", "golden")
sess.Save("captures/flash-init.json")
```

## Web Viewer (Phase 1 — Read-only)

A lightweight SPA bundled into the Go binary via `//go:embed`.

**Served by:** `logicanalyzer serve --port 8080`

**Features:**
- Waveform display: Canvas-based zoomable/pannable timeline for all captured channels
- Protocol overlay: Decoded frame annotations drawn on waveforms
- Anomaly markers: Visual indicators (color-coded by severity) on the timeline
- Session browser: Sidebar listing all sessions and captures
- Capture details: Metadata panel (device, sample rate, duration, trigger info)
- Statistics panel: Channel activity, protocol summary, anomaly counts
- Search: Find frames by query within the viewer

**Architecture for future expansion:**
- WebSocket endpoint defined but initially only used for live data push when viewer is open during a capture
- UI component structure supports adding controls (start/stop/configure) in a later phase
- Event bus for future LLM annotation overlay ("the AI highlighted this anomaly")

**Tech stack:**
- Vanilla JS + HTML Canvas (no framework dependency)
- CSS for layout and theming
- Bundled via `//go:embed web/*`
- REST API endpoints for data: `GET /api/sessions`, `GET /api/captures/:id`, etc.

## Session & Storage

### Session Management

Sessions group related captures from a debugging effort.

```
~/.logicanalyzer/
├── sessions/
│   ├── sess_20260326_143000/
│   │   ├── session.json        # Session metadata
│   │   ├── cap_001.json        # Capture result (full JSON)
│   │   ├── cap_001.raw         # Raw sample data (binary)
│   │   ├── cap_002.json
│   │   └── cap_002.raw
│   └── sess_20260326_150000/
│       └── ...
├── decoders/                   # User-installed JS decoders
│   └── my-protocol.js
└── config.json                 # Global configuration
```

- Sessions auto-create on first capture if none is active
- Raw sample data stored separately from decoded results (allows re-decoding)
- Session metadata includes timestamps, tags, notes, device info
- Configurable storage location and retention policy

## Project Structure

```
logicanalyzer-mcp/
├── cmd/
│   ├── logicanalyzer/           # Main binary: CLI + MCP + web server
│   │   └── main.go
│   └── logicanalyzer-mcp/       # MCP-only binary (minimal, no CLI deps)
│       └── main.go
├── pkg/
│   ├── hal/                     # Hardware Abstraction Layer
│   │   ├── device.go            # Device interface definition
│   │   ├── dslogic/             # DSLogic CGo bridge
│   │   │   ├── dslogic.go       # Go wrapper
│   │   │   └── bridge.c         # C bridge code
│   │   ├── mock/                # Mock device for testing
│   │   │   └── mock.go
│   │   └── replay/              # Replay from captured files
│   │       └── replay.go
│   ├── capture/                 # Capture manager & trigger engine
│   │   ├── manager.go
│   │   ├── trigger.go
│   │   └── config.go
│   ├── decoder/                 # Decoder pipeline
│   │   ├── pipeline.go          # Decoder chaining, auto-detect
│   │   ├── interface.go         # Decoder interface definition
│   │   ├── edge.go              # Edge detector
│   │   ├── sigrok/              # libsigrokdecode bridge
│   │   │   └── sigrok.go
│   │   ├── native/              # Native Go decoders
│   │   │   ├── uart/
│   │   │   │   └── uart.go
│   │   │   ├── spi/
│   │   │   │   └── spi.go
│   │   │   ├── i2c/
│   │   │   │   └── i2c.go
│   │   │   └── registry.go
│   │   └── js/                  # JavaScript decoder runtime
│   │       ├── runtime.go
│   │       └── api.go           # Stream API exposed to JS
│   ├── analysis/                # Analysis tools
│   │   ├── timing.go            # Timing analysis
│   │   ├── anomaly.go           # Anomaly detector
│   │   ├── diff.go              # Capture comparison
│   │   └── search.go            # Frame search/query
│   ├── session/                 # Session & storage management
│   │   ├── session.go
│   │   └── storage.go
│   ├── schema/                  # JSON schema & output types
│   │   ├── types.go             # CaptureResult, Frame, Anomaly, etc.
│   │   └── schema.go            # JSON Schema generation
│   ├── mcp/                     # MCP server
│   │   ├── server.go            # MCP protocol handler
│   │   └── tools/               # Tool implementations
│   │       ├── device.go        # device_list, device_configure, channel_survey
│   │       ├── capture.go       # capture_start, capture_status, capture_stop, capture_get
│   │       ├── analysis.go      # decode, analyze_timing, analyze_anomalies, compare, search
│   │       ├── session.go       # session_list, session_get, session_annotate, capture_replay
│   │       ├── decoder.go       # decoder_list, decoder_info, decoder_install
│   │       └── investigate.go   # investigate (high-level debug)
│   └── analyzer/                # Public Go library API
│       ├── analyzer.go          # Open, OpenReplay, OpenMock
│       ├── capture.go           # Capture methods
│       ├── decode.go            # Decode methods
│       └── assert.go            # Test assertion helpers
├── web/                         # Embedded web viewer
│   ├── index.html
│   ├── app.js
│   ├── waveform.js              # Canvas waveform renderer
│   ├── style.css
│   └── api.js                   # REST client
├── decoders/                    # Example JS decoder scripts
│   └── example-custom.js
├── testdata/                    # Test fixtures
│   └── golden/                  # Golden capture files for tests
├── docs/
│   └── superpowers/specs/
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

## Build & Dependencies

### CGo Dependencies

| Library | Purpose | Required |
|---------|---------|----------|
| `libsigrokdsl` | DSLogic hardware control | For hardware captures |
| `libsigrokdecode` | Python protocol decoders (100+) | For sigrok decoder tier |
| `libusb-1.0` | USB communication (transitive) | For hardware captures |
| Python 3.x | Runtime for sigrokdecode | For sigrok decoder tier |

### Pure Go Dependencies

| Package | Purpose |
|---------|---------|
| `github.com/dop251/goja` | JavaScript engine for user decoders |
| Standard library | HTTP server, JSON, embed, testing |

MCP protocol implementation will be hand-rolled (the protocol is simple JSON-RPC over stdio) to minimize dependencies.

### Build Modes

```makefile
# Full build — hardware + all decoders
build:
	CGO_ENABLED=1 go build -tags "dslogic sigrokdecode" ./cmd/logicanalyzer

# MCP-only build
build-mcp:
	CGO_ENABLED=1 go build -tags "dslogic sigrokdecode" ./cmd/logicanalyzer-mcp

# Pure Go build — replay/mock only, native+JS decoders
build-portable:
	CGO_ENABLED=0 go build ./cmd/logicanalyzer

# Run tests (no hardware needed)
test:
	CGO_ENABLED=0 go test ./...

# Run integration tests (needs hardware)
test-integration:
	CGO_ENABLED=1 go test -tags "dslogic integration" ./...
```

The `CGO_ENABLED=0` build is fully functional for:
- Replaying and re-decoding captured data
- Running CI/CD assertions against recorded captures
- Using native Go and JS decoders
- Serving the web viewer

It only lacks live hardware capture and sigrokdecode decoders.

## Constraints & Limitations

- **DSLogic-specific initially**: The HAL interface supports future devices, but only DSLogic is implemented in v1.
- **libsigrokdsl fork**: We depend on DreamSourceLab's fork, which may diverge from upstream sigrok. Pin to a known-good version.
- **Python dependency for sigrokdecode**: The sigrok decoder tier requires an embedded Python runtime. This is optional — the tool works without it using native Go and JS decoders.
- **USB permissions**: Linux requires udev rules for non-root access to DSLogic. macOS generally works out of the box. The tool should detect and report permission issues clearly.
- **Sample rate vs. memory trade-off**: Higher sample rates reduce maximum capture duration. The tool should warn when requested configuration exceeds device memory.
- **Protocol-level triggers**: These require real-time decoding of a rolling buffer, which may not be feasible at very high sample rates. Fall back to edge/pattern triggers with post-capture filtering in those cases.
