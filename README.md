# logicanalyzer-mcp

A logic analyzer tool and MCP server for firmware debugging, reverse engineering, and CI/CD hardware verification. Built in Go with a DSLogic-first hardware abstraction layer.

## What it does

- **Capture** digital signals from a logic analyzer (DSLogic, or mock/replay for testing)
- **Decode** protocols: UART, SPI, I2C (native Go), with 100+ more via libsigrokdecode, and user-defined JS decoders
- **Analyze** timing, detect anomalies, compare captures, search decoded frames
- **Assert** signal correctness in CI/CD pipelines (`logicanalyzer assert`)
- **Debug interactively** via MCP — let an LLM drive the logic analyzer to trace firmware issues

## Install

### From source

```bash
git clone https://github.com/DatanoiseTV/logicanalyzer-mcp.git
cd logicanalyzer-mcp
go build -o logicanalyzer ./cmd/logicanalyzer/
```

The pure Go build works without any C dependencies. It supports:
- Replay and mock devices (no hardware needed)
- Native Go decoders (UART, SPI, I2C)
- All CLI commands, session management, web viewer

For DSLogic hardware support, `make build-full` auto-compiles libsigrok4DSL from the git submodule:

```bash
# Install system dependencies
make install-deps   # runs: brew install cmake pkg-config glib libusb libzip

# Full build (auto-compiles C deps from submodules)
make build-full
```

On Linux:
```bash
sudo apt-get install cmake pkg-config libglib2.0-dev libusb-1.0-0-dev libzip-dev
make build-full
```

### Using Claude Code (MCP server)

#### Via CLI

```bash
claude mcp add logicanalyzer -- /path/to/logicanalyzer mcp
```

Or if installed to your PATH:

```bash
claude mcp add logicanalyzer -- logicanalyzer mcp
```

#### Via config file

Add to your Claude Code MCP settings (`~/.claude/claude_desktop_config.json` or project-level `.claude/settings.json`):

```json
{
  "mcpServers": {
    "logicanalyzer": {
      "command": "/path/to/logicanalyzer",
      "args": ["mcp"]
    }
  }
}
```

Or in `.claude/settings.json` (project-level):

```json
{
  "mcpServers": {
    "logicanalyzer": {
      "command": "logicanalyzer",
      "args": ["mcp"],
      "env": {}
    }
  }
}
```

## CLI Usage

```bash
# List available protocol decoders
logicanalyzer decoder list

# Decode a capture file
logicanalyzer decode capture.json
logicanalyzer decode capture.json --protocol spi --format json

# CI/CD assertions
logicanalyzer assert capture.json \
  --no-anomalies \
  --frame-count "spi >= 10" \
  --field "spi[0].mosi == 0x9F"
# exit 0 = pass, 1 = fail, 2 = error

# Compare two captures
logicanalyzer diff before.json after.json

# Search decoded frames
logicanalyzer search capture.json "mosi == 0x9F"

# Channel survey (detect active signals)
logicanalyzer survey --duration 100ms

# Capture signals
logicanalyzer capture \
  --channels 0,1,2 --labels CLK,MOSI,CS \
  --rate 10MHz --duration 500ms \
  --decode spi --channel-map clk=0,mosi=1,cs=2 \
  --output capture.json

# Session management
logicanalyzer session list
logicanalyzer session show <session-id>
logicanalyzer session tag <session-id> debug,spi

# Decoder details
logicanalyzer decoder info spi

# Start MCP server
logicanalyzer mcp
```

## Go Library

```go
import (
    "github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analyzer"
    "github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

// Open a mock device (for testing)
a, _ := analyzer.OpenMock(analyzer.MockConfig{
    NumChannels: 3,
    Signals: []mock.SignalConfig{
        {Channel: 0, Generator: mock.SPISignal(1_000_000, []byte{0x9F}, 0, 0)},
    },
})
defer a.Close()

// Or replay from a recorded capture
a, _ := analyzer.OpenReplay("golden-capture.json")

// Capture and decode
result, _ := a.Capture(analyzer.CaptureConfig{
    Channels:   []analyzer.ChannelConfig{{Index: 0, Label: "CLK"}, {Index: 1, Label: "MOSI"}, {Index: 2, Label: "CS"}},
    SampleRate: 10_000_000,
    Duration:   100 * time.Millisecond,
})

decoded, _ := result.Decode("spi", analyzer.DecodeOpts{
    Channels: map[string]int{"clk": 0, "mosi": 1, "cs": 2},
})

fmt.Println(decoded.Frames[0].Data["mosi"]) // "0x9F"
```

## Architecture

```
cmd/logicanalyzer/     CLI + MCP server entrypoint
pkg/
  analyzer/            Public Go library API
  capture/             Capture manager (modes, lifecycle)
  decoder/             Edge detection, decoder pipeline, auto-detect
    native/            Native Go decoders (UART, SPI, I2C)
  analysis/            Timing, anomaly detection, diff, search
  session/             File-backed session & capture storage
  schema/              JSON schema types (CaptureResult, Frame, Anomaly, ...)
  hal/                 Hardware abstraction layer
    mock/              Mock device with signal generators
    replay/            Replay from captured files
    dslogic/           DSLogic CGo bridge (Phase 4)
  output/              Output formatters (JSON, table, CSV)
  mcp/                 MCP server (17 tools with LLM-friendly descriptions)
```

## Roadmap

- [x] Phase 1: Core engine (types, HAL, decoders, analysis, sessions, Go API)
- [x] Phase 2: CLI tool and capture manager
- [x] Phase 3: MCP server with LLM-friendly tool descriptions
- [x] Phase 4: JS decoder runtime (goja), DSLogic CGo bridge scaffold
- [x] Phase 5: Web viewer with embedded SPA

## License

MIT
