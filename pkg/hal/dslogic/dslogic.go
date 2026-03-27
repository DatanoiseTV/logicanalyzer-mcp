//go:build cgo && dslogic

package dslogic

// This package bridges to libsigrok4DSL for DSLogic hardware support.
// It requires: libsigrok4DSL, libusb-1.0, and CGo enabled.
//
// Dependencies are vendored as git submodules in third_party/:
//   - third_party/DSView/libsigrok4DSL  (DreamSourceLab's libsigrok fork)
//   - third_party/libusb                 (USB access)
//   - third_party/libsigrokdecode        (protocol decoders)
//
// Build with: make build-full
// Or manually: CGO_ENABLED=1 go build -tags "dslogic sigrokdecode" ...
//
// The CGo import is commented out until the C libraries are compiled.
// Run `make build-full` which compiles them into build/prefix/ first.

// #cgo pkg-config: libsigrok libusb-1.0
// #include <libsigrok/libsigrok.h>
// import "C" -- uncomment after `make build-full` compiles the C deps

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

// DSLogicDevice implements hal.Device for DreamSourceLab DSLogic hardware.
type DSLogicDevice struct {
	// Will hold C pointers to libsigrok context and device
}

// Open initialises the libsigrok context and opens the first DSLogic device found.
func Open() (*DSLogicDevice, error) {
	return nil, fmt.Errorf("DSLogic support not yet implemented — requires libsigrokdsl")
}

// Info returns identifying information about the device.
func (d *DSLogicDevice) Info() hal.DeviceInfo {
	return hal.DeviceInfo{
		ID:     "dslogic",
		Name:   "DSLogic",
		Vendor: "DreamSourceLab",
	}
}

// Configure applies device-level configuration.
func (d *DSLogicDevice) Configure(config hal.DeviceConfig) error {
	return fmt.Errorf("DSLogic support not yet implemented")
}

// Channels returns the list of available channels.
func (d *DSLogicDevice) Channels() []hal.ChannelInfo {
	return nil
}

// SetChannels configures which channels are active and their labels.
func (d *DSLogicDevice) SetChannels(channels []hal.ChannelConfig) error {
	return fmt.Errorf("DSLogic support not yet implemented")
}

// SetSampleRate configures the acquisition sample rate in Hz.
func (d *DSLogicDevice) SetSampleRate(hz uint64) error {
	return fmt.Errorf("DSLogic support not yet implemented")
}

// SetTrigger configures the hardware trigger.
func (d *DSLogicDevice) SetTrigger(trigger hal.TriggerConfig) error {
	return fmt.Errorf("DSLogic support not yet implemented")
}

// Start begins a capture.
func (d *DSLogicDevice) Start() error {
	return fmt.Errorf("DSLogic support not yet implemented")
}

// Stop halts an in-progress capture.
func (d *DSLogicDevice) Stop() error {
	return fmt.Errorf("DSLogic support not yet implemented")
}

// Read waits for capture completion and returns the sample buffer.
func (d *DSLogicDevice) Read() (*hal.SampleBuffer, error) {
	return nil, fmt.Errorf("DSLogic support not yet implemented")
}

// Close releases the libsigrok context and any open device handles.
func (d *DSLogicDevice) Close() error {
	return fmt.Errorf("DSLogic support not yet implemented")
}
