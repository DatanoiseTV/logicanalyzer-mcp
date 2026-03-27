package replay

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Device implements hal.Device for replaying a captured JSON result.
type Device struct {
	capture  schema.CaptureResult
	channels []hal.ChannelInfo
	started  bool
}

// Open reads a CaptureResult JSON file and returns a replay Device.
func Open(path string) (*Device, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("replay: read file: %w", err)
	}

	var capture schema.CaptureResult
	if err := json.Unmarshal(data, &capture); err != nil {
		return nil, fmt.Errorf("replay: parse JSON: %w", err)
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

// Info returns DeviceInfo derived from the capture metadata.
func (d *Device) Info() hal.DeviceInfo {
	c := d.capture.Capture
	return hal.DeviceInfo{
		ID:            c.ID,
		Name:          c.Device,
		MaxChannels:   len(d.channels),
		MaxSampleRate: c.SampleRateHz,
	}
}

// Channels returns the channel list built from the capture.
func (d *Device) Channels() []hal.ChannelInfo {
	result := make([]hal.ChannelInfo, len(d.channels))
	copy(result, d.channels)
	return result
}

// SetChannels updates the internal channel configuration.
func (d *Device) SetChannels(channels []hal.ChannelConfig) error {
	for _, cfg := range channels {
		for i := range d.channels {
			if d.channels[i].Index == cfg.Index {
				d.channels[i].Label = cfg.Label
				d.channels[i].Enabled = cfg.Enabled
				break
			}
		}
	}
	return nil
}

// SetSampleRate is a no-op for replay devices (rate is fixed from the capture).
func (d *Device) SetSampleRate(hz uint64) error {
	return nil
}

// SetTrigger is a no-op for replay devices.
func (d *Device) SetTrigger(trigger hal.TriggerConfig) error {
	return nil
}

// Configure is a no-op for replay devices.
func (d *Device) Configure(config hal.DeviceConfig) error {
	return nil
}

// Start marks the device as started.
func (d *Device) Start() error {
	d.started = true
	return nil
}

// Stop marks the device as stopped.
func (d *Device) Stop() error {
	d.started = false
	return nil
}

// Close stops the device and releases resources.
func (d *Device) Close() error {
	d.started = false
	return nil
}

// Read returns an empty SampleBuffer populated with metadata from the capture.
// Raw sample data is not available from the JSON capture format.
func (d *Device) Read() (*hal.SampleBuffer, error) {
	c := d.capture.Capture
	return &hal.SampleBuffer{
		NumChannels: len(d.channels),
		NumSamples:  c.SampleCount,
		SampleRate:  c.SampleRateHz,
		Data:        nil,
	}, nil
}

// CaptureResult returns the full parsed capture for direct access to decoded data.
func (d *Device) CaptureResult() schema.CaptureResult {
	return d.capture
}
