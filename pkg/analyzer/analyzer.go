package analyzer

import (
	"fmt"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/replay"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// MockConfig holds configuration for creating an Analyzer backed by a mock device.
type MockConfig struct {
	NumChannels int
	Signals     []mock.SignalConfig
}

// CaptureConfig holds configuration for a capture operation.
type CaptureConfig struct {
	Channels   []ChannelConfig
	SampleRate uint64
	Duration   time.Duration
}

// ChannelConfig configures a single channel for capture.
type ChannelConfig struct {
	Index int
	Label string
}

// DecodeOpts holds options for decoding captured data.
type DecodeOpts struct {
	Channels map[string]int
	Options  map[string]any
}

// CaptureResult holds the raw sample buffer and a reference to the pipeline for decoding.
type CaptureResult struct {
	Buffer   *hal.SampleBuffer
	pipeline *decoder.Pipeline
}

// Decode runs the specified protocol decoder against the captured buffer.
func (cr *CaptureResult) Decode(protocol string, opts DecodeOpts) (*decoder.DecodeResult, error) {
	req := decoder.DecodeRequest{
		DecoderID: protocol,
		Channels:  opts.Channels,
		Options:   opts.Options,
	}
	results, err := cr.pipeline.Decode(cr.Buffer, []decoder.DecodeRequest{req})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no decode results returned")
	}
	pr := results[0]
	return &decoder.DecodeResult{
		Frames:    pr.Frames,
		Anomalies: []schema.Anomaly{},
	}, nil
}

// Analyzer wraps a HAL device and decoder pipeline for high-level signal analysis.
type Analyzer struct {
	device     hal.Device
	pipeline   *decoder.Pipeline
	mockConfig *MockConfig // stored for Survey/Capture on mock devices
}

// OpenMock creates an Analyzer backed by a mock device with synthetic signals.
func OpenMock(config MockConfig) (*Analyzer, error) {
	sampleRate := uint64(1_000_000)
	numSamples := uint64(1000)
	dev := mock.New(mock.Config{
		Name:        "MockDevice",
		NumChannels: config.NumChannels,
		SampleRate:  sampleRate,
		NumSamples:  numSamples,
		Signals:     config.Signals,
	})

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	return &Analyzer{
		device:     dev,
		pipeline:   pipeline,
		mockConfig: &config,
	}, nil
}

// OpenReplay creates an Analyzer backed by a replay device loaded from a JSON file.
func OpenReplay(path string) (*Analyzer, error) {
	dev, err := replay.Open(path)
	if err != nil {
		return nil, fmt.Errorf("OpenReplay: %w", err)
	}

	reg := native.NewRegistry()
	pipeline := decoder.NewPipeline(reg.All())

	return &Analyzer{
		device:   dev,
		pipeline: pipeline,
	}, nil
}

// Close releases the underlying device resources.
func (a *Analyzer) Close() error {
	return a.device.Close()
}

// DeviceInfo returns metadata about the underlying device.
func (a *Analyzer) DeviceInfo() hal.DeviceInfo {
	return a.device.Info()
}

// Capture acquires samples from the device for the specified duration.
// For mock devices it creates a fresh mock with the correct NumSamples derived
// from duration * sampleRate, copying signals from the original config.
func (a *Analyzer) Capture(config CaptureConfig) (*CaptureResult, error) {
	sampleRate := config.SampleRate
	if sampleRate == 0 {
		sampleRate = 1_000_000
	}

	numSamples := uint64(float64(sampleRate) * config.Duration.Seconds())
	if numSamples == 0 {
		numSamples = 1000
	}

	var dev hal.Device
	if a.mockConfig != nil {
		dev = mock.New(mock.Config{
			Name:        "MockDevice",
			NumChannels: a.mockConfig.NumChannels,
			SampleRate:  sampleRate,
			NumSamples:  numSamples,
			Signals:     a.mockConfig.Signals,
		})
		defer dev.Close()
	} else {
		dev = a.device
		if err := dev.SetSampleRate(sampleRate); err != nil {
			return nil, fmt.Errorf("capture: set sample rate: %w", err)
		}
	}

	// Apply channel configuration.
	halChannels := make([]hal.ChannelConfig, len(config.Channels))
	for i, ch := range config.Channels {
		halChannels[i] = hal.ChannelConfig{
			Index:   ch.Index,
			Label:   ch.Label,
			Enabled: true,
		}
	}
	if err := dev.SetChannels(halChannels); err != nil {
		return nil, fmt.Errorf("capture: set channels: %w", err)
	}

	if err := dev.Start(); err != nil {
		return nil, fmt.Errorf("capture: start: %w", err)
	}

	buf, err := dev.Read()
	if err != nil {
		_ = dev.Stop()
		return nil, fmt.Errorf("capture: read: %w", err)
	}

	if err := dev.Stop(); err != nil {
		return nil, fmt.Errorf("capture: stop: %w", err)
	}

	return &CaptureResult{
		Buffer:   buf,
		pipeline: a.pipeline,
	}, nil
}

// Survey captures a short burst and returns per-channel signal statistics.
// For mock devices it creates a fresh mock with the right NumSamples for the
// requested duration.
func (a *Analyzer) Survey(duration time.Duration) ([]schema.ChannelStats, error) {
	sampleRate := uint64(10_000_000)
	numSamples := uint64(float64(sampleRate) * duration.Seconds())
	if numSamples == 0 {
		numSamples = 1000
	}

	var dev hal.Device
	if a.mockConfig != nil {
		dev = mock.New(mock.Config{
			Name:        "MockDevice",
			NumChannels: a.mockConfig.NumChannels,
			SampleRate:  sampleRate,
			NumSamples:  numSamples,
			Signals:     a.mockConfig.Signals,
		})
		defer dev.Close()
	} else {
		dev = a.device
	}

	if err := dev.Start(); err != nil {
		return nil, fmt.Errorf("survey: start: %w", err)
	}

	buf, err := dev.Read()
	if err != nil {
		_ = dev.Stop()
		return nil, fmt.Errorf("survey: read: %w", err)
	}

	if err := dev.Stop(); err != nil {
		return nil, fmt.Errorf("survey: stop: %w", err)
	}

	return decoder.AnalyzeChannels(buf), nil
}

// ListDecoders returns information about all registered decoders.
func (a *Analyzer) ListDecoders() []decoder.DecoderInfo {
	return a.pipeline.ListDecoders()
}
