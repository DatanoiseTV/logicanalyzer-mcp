//go:build cgo && dslogic

package dslogic

/*
#cgo CFLAGS: -I${SRCDIR} -DHAVE_LIBSIGROK4DSL
#include "bridge.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

type DSLogicDevice struct {
	index       int
	info        hal.DeviceInfo
	channels    []hal.ChannelInfo
	sampleRate  uint64
	sampleCount uint64
	started     bool
}

func Init(firmwareDir, userDir string) error {
	cFw := C.CString(firmwareDir)
	defer C.free(unsafe.Pointer(cFw))
	cUd := C.CString(userDir)
	defer C.free(unsafe.Pointer(cUd))

	ret := C.bridge_init(cFw, cUd)
	if ret != 0 {
		return fmt.Errorf("bridge_init failed: %d", ret)
	}
	return nil
}

func Exit() error {
	ret := C.bridge_exit()
	if ret != 0 {
		return fmt.Errorf("bridge_exit failed: %d", ret)
	}
	return nil
}

func ListDevices() ([]hal.DeviceInfo, error) {
	var cList *C.bridge_device_info
	var cCount C.int

	ret := C.bridge_list_devices(&cList, &cCount)
	if ret != 0 {
		return nil, fmt.Errorf("bridge_list_devices failed: %d", ret)
	}
	defer C.bridge_free_device_list(cList)

	count := int(cCount)
	if count == 0 {
		return nil, nil
	}

	devices := make([]hal.DeviceInfo, count)
	slice := unsafe.Slice(cList, count)
	for i := 0; i < count; i++ {
		devices[i] = hal.DeviceInfo{
			ID:            fmt.Sprintf("dslogic-%d", i),
			Name:          C.GoString(&slice[i].name[0]),
			Vendor:        "DreamSourceLab",
			MaxChannels:   16,
			MaxSampleRate: 400_000_000,
			Capabilities:  []string{"trigger", "continuous"},
		}
	}
	return devices, nil
}

func Open(index int) (*DSLogicDevice, error) {
	ret := C.bridge_activate_device(C.int(index))
	if ret != 0 {
		return nil, fmt.Errorf("bridge_activate_device(%d) failed: %d", index, ret)
	}

	var cInfo C.bridge_device_info
	ret = C.bridge_get_active_device_info(&cInfo)
	if ret != 0 {
		return nil, fmt.Errorf("bridge_get_active_device_info failed: %d", ret)
	}

	dev := &DSLogicDevice{
		index: index,
		info: hal.DeviceInfo{
			ID:            fmt.Sprintf("dslogic-%d", index),
			Name:          C.GoString(&cInfo.name[0]),
			Vendor:        "DreamSourceLab",
			MaxChannels:   16,
			MaxSampleRate: 400_000_000,
			MemoryDepth:   256_000_000,
			Capabilities:  []string{"trigger", "continuous"},
		},
	}

	// Initialize default channels
	dev.channels = make([]hal.ChannelInfo, 16)
	for i := 0; i < 16; i++ {
		dev.channels[i] = hal.ChannelInfo{
			Index:   i,
			Label:   fmt.Sprintf("CH%d", i),
			Enabled: i < 4, // enable first 4 by default
		}
	}

	return dev, nil
}

func (d *DSLogicDevice) Info() hal.DeviceInfo {
	return d.info
}

func (d *DSLogicDevice) Configure(config hal.DeviceConfig) error {
	return nil
}

func (d *DSLogicDevice) Channels() []hal.ChannelInfo {
	return d.channels
}

func (d *DSLogicDevice) SetChannels(channels []hal.ChannelConfig) error {
	for _, ch := range channels {
		if ch.Index >= len(d.channels) {
			continue
		}
		d.channels[ch.Index].Label = ch.Label
		d.channels[ch.Index].Enabled = ch.Enabled

		enable := 0
		if ch.Enabled {
			enable = 1
		}
		C.bridge_enable_channel(C.int(ch.Index), C.int(enable))

		if ch.Label != "" {
			cName := C.CString(ch.Label)
			C.bridge_set_channel_name(C.int(ch.Index), cName)
			C.free(unsafe.Pointer(cName))
		}
	}
	return nil
}

func (d *DSLogicDevice) SetSampleRate(hz uint64) error {
	d.sampleRate = hz
	ret := C.bridge_set_sample_rate(C.uint64_t(hz))
	if ret != 0 {
		return fmt.Errorf("set sample rate failed: %d", ret)
	}
	return nil
}

func (d *DSLogicDevice) SetTrigger(trigger hal.TriggerConfig) error {
	// TODO: implement trigger configuration via ds_trigger_* functions
	return nil
}

func (d *DSLogicDevice) Start() error {
	if d.sampleCount > 0 {
		C.bridge_set_sample_count(C.uint64_t(d.sampleCount))
	}
	d.started = true
	return nil
}

func (d *DSLogicDevice) Stop() error {
	if d.started {
		C.bridge_stop_capture()
		d.started = false
	}
	return nil
}

func (d *DSLogicDevice) Read() (*hal.SampleBuffer, error) {
	// Start capture (blocking)
	ret := C.bridge_start_capture()
	if ret != 0 {
		return nil, fmt.Errorf("capture failed: %d", ret)
	}

	// Get sample data
	var cData C.bridge_sample_data
	ret = C.bridge_get_sample_data(&cData)
	if ret != 0 {
		return nil, fmt.Errorf("get sample data failed: %d", ret)
	}
	defer C.bridge_free_sample_data(&cData)

	// Copy data to Go buffer
	length := uint64(cData.length)
	data := make([]byte, length)
	if length > 0 {
		copy(data, unsafe.Slice((*byte)(unsafe.Pointer(cData.data)), length))
	}

	return &hal.SampleBuffer{
		NumChannels: int(cData.num_channels),
		NumSamples:  uint64(cData.sample_count),
		SampleRate:  d.sampleRate,
		Data:        data,
	}, nil
}

func (d *DSLogicDevice) Close() error {
	d.Stop()
	ret := C.bridge_release_device()
	if ret != 0 {
		return fmt.Errorf("release device failed: %d", ret)
	}
	return nil
}
