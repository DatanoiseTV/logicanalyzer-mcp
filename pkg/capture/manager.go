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
