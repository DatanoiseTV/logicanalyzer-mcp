package capture

import (
	"fmt"
	"sync"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
)

// asyncCapture tracks the state of an in-flight async capture.
type asyncCapture struct {
	id     string
	result *Result
	mu     sync.Mutex
	done   chan struct{}
}

// Manager orchestrates capture operations on a device.
type Manager struct {
	device   hal.Device
	counter  int
	mu       sync.Mutex
	asyncMap sync.Map // map[string]*asyncCapture
}

// NewManager creates a capture manager for the given device.
func NewManager(device hal.Device) *Manager {
	return &Manager{device: device}
}

// Run executes a single capture and returns the result.
func (m *Manager) Run(cfg Config) (*Result, error) {
	m.mu.Lock()
	m.counter++
	id := fmt.Sprintf("cap_%s_%03d", time.Now().Format("20060102_150405"), m.counter)
	m.mu.Unlock()
	return m.run(id, cfg)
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

// RunAsync starts a capture in a goroutine and returns the capture ID immediately.
func (m *Manager) RunAsync(cfg Config) (string, error) {
	m.mu.Lock()
	m.counter++
	id := fmt.Sprintf("cap_%s_%03d", time.Now().Format("20060102_150405"), m.counter)
	m.mu.Unlock()

	ac := &asyncCapture{
		id:   id,
		done: make(chan struct{}),
		result: &Result{
			ID:     id,
			Status: StatusRunning,
		},
	}
	m.asyncMap.Store(id, ac)

	go func() {
		defer close(ac.done)
		result, _ := m.run(id, cfg)
		ac.mu.Lock()
		ac.result = result
		ac.mu.Unlock()
	}()

	return id, nil
}

// Status returns the current status of an async capture. Returns nil if not found.
func (m *Manager) Status(captureID string) (*Result, error) {
	v, ok := m.asyncMap.Load(captureID)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", captureID)
	}
	ac := v.(*asyncCapture)
	ac.mu.Lock()
	result := ac.result
	ac.mu.Unlock()
	return result, nil
}

// Stop signals an async capture to stop and waits for it to finish.
func (m *Manager) Stop(captureID string) error {
	v, ok := m.asyncMap.Load(captureID)
	if !ok {
		return fmt.Errorf("capture not found: %s", captureID)
	}
	ac := v.(*asyncCapture)
	// Stop the underlying device so the goroutine unblocks.
	m.device.Stop()
	// Wait for goroutine to finish.
	<-ac.done
	return nil
}

// GetResult returns the completed result of an async capture.
func (m *Manager) GetResult(captureID string) (*Result, error) {
	v, ok := m.asyncMap.Load(captureID)
	if !ok {
		return nil, fmt.Errorf("capture not found: %s", captureID)
	}
	ac := v.(*asyncCapture)
	<-ac.done
	ac.mu.Lock()
	result := ac.result
	ac.mu.Unlock()
	return result, nil
}

// run executes a capture with a pre-assigned ID (used by both Run and RunAsync).
func (m *Manager) run(id string, cfg Config) (*Result, error) {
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

// Device returns the underlying device.
func (m *Manager) Device() hal.Device {
	return m.device
}
