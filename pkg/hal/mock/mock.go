package mock

import (
	"errors"
	"fmt"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

// SignalConfig pairs a channel index with a signal generator.
type SignalConfig struct {
	Channel   int
	Generator SignalGenerator
}

// Config holds the configuration for a MockDevice.
type Config struct {
	Name        string
	NumChannels int
	SampleRate  uint64
	NumSamples  uint64
	Signals     []SignalConfig
}

// MockDevice implements hal.Device using synthetic signal generators.
type MockDevice struct {
	config   Config
	channels []hal.ChannelInfo
	started  bool
	closed   bool
}

// New creates a MockDevice from the given Config. Channel labels default to
// "CH0", "CH1", etc., with all channels enabled.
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

// Info returns static device metadata.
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

// Configure applies device-level settings (no-op for mock).
func (m *MockDevice) Configure(config hal.DeviceConfig) error {
	return nil
}

// Channels returns the current channel configuration.
func (m *MockDevice) Channels() []hal.ChannelInfo {
	result := make([]hal.ChannelInfo, len(m.channels))
	copy(result, m.channels)
	return result
}

// SetChannels updates the channel labels and enabled flags.
func (m *MockDevice) SetChannels(channels []hal.ChannelConfig) error {
	for _, cfg := range channels {
		if cfg.Index < 0 || cfg.Index >= len(m.channels) {
			return fmt.Errorf("channel index %d out of range", cfg.Index)
		}
		m.channels[cfg.Index].Label = cfg.Label
		m.channels[cfg.Index].Enabled = cfg.Enabled
	}
	return nil
}

// SetSampleRate updates the sample rate used for subsequent captures.
func (m *MockDevice) SetSampleRate(hz uint64) error {
	m.config.SampleRate = hz
	return nil
}

// SetTrigger configures the trigger (no-op for mock).
func (m *MockDevice) SetTrigger(trigger hal.TriggerConfig) error {
	return nil
}

// Start marks the device as capturing. Returns an error if already closed.
func (m *MockDevice) Start() error {
	if m.closed {
		return errors.New("mock: device is closed")
	}
	m.started = true
	return nil
}

// Stop marks the device as no longer capturing.
func (m *MockDevice) Stop() error {
	m.started = false
	return nil
}

// Read generates a SampleBuffer populated by all configured signal generators.
// Returns an error if Start has not been called.
func (m *MockDevice) Read() (*hal.SampleBuffer, error) {
	if !m.started {
		return nil, errors.New("mock: device not started")
	}

	numChannels := m.config.NumChannels
	numSamples := m.config.NumSamples
	bytesPerSample := (numChannels + 7) / 8

	buf := &hal.SampleBuffer{
		NumChannels: numChannels,
		NumSamples:  numSamples,
		SampleRate:  m.config.SampleRate,
		Data:        make([]byte, uint64(bytesPerSample)*numSamples),
		StartTimeNs: uint64(time.Now().UnixNano()),
	}

	for _, sig := range m.config.Signals {
		sig.Generator.Fill(buf, sig.Channel)
	}

	return buf, nil
}

// Close marks the device as closed.
func (m *MockDevice) Close() error {
	m.closed = true
	m.started = false
	return nil
}

// Signals returns the signal configurations for this device.
func (m *MockDevice) Signals() []SignalConfig {
	result := make([]SignalConfig, len(m.config.Signals))
	copy(result, m.config.Signals)
	return result
}
