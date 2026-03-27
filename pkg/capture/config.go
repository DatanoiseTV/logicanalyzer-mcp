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
