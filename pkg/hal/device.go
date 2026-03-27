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
	Channel int    `json:"channel,omitempty"`
	Edge    string `json:"edge,omitempty"` // "rising", "falling", "either"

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
// Samples are packed bitwise: each sample is ceil(numChannels/8) bytes,
// with channel N at bit N.
type SampleBuffer struct {
	NumChannels int    `json:"num_channels"`
	NumSamples  uint64 `json:"num_samples"`
	SampleRate  uint64 `json:"sample_rate"`
	Data        []byte `json:"-"` // raw binary, not serialized to JSON
	StartTimeNs uint64 `json:"start_time_ns"`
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
