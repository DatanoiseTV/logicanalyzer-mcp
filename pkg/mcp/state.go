package mcp

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/capture"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

// State holds shared state for all tool handlers.
type State struct {
	Device     hal.Device
	Pipeline   *decoder.Pipeline
	CaptureMgr *capture.Manager
	SessionMgr *session.Manager
	Registry   *native.Registry

	mu       sync.Mutex
	captures map[string]*schema.CaptureResult // in-memory capture store
	buffers  map[string]*hal.SampleBuffer     // raw sample data
}

// NewState creates server state with a mock device.
func NewState() *State {
	homeDir, _ := os.UserHomeDir()
	baseDir := filepath.Join(homeDir, ".logicanalyzer")

	reg := native.NewRegistry()
	dev := mock.New(mock.Config{
		Name:        "Mock Logic Analyzer",
		NumChannels: 16,
		SampleRate:  100_000_000,
		NumSamples:  1_000_000,
	})
	pipeline := decoder.NewPipeline(reg.All())

	return &State{
		Device:     dev,
		Pipeline:   pipeline,
		CaptureMgr: capture.NewManager(dev),
		SessionMgr: session.NewManager(baseDir),
		Registry:   reg,
		captures:   make(map[string]*schema.CaptureResult),
		buffers:    make(map[string]*hal.SampleBuffer),
	}
}

// StoreCapture saves a capture result in memory.
func (s *State) StoreCapture(id string, result *schema.CaptureResult, buf *hal.SampleBuffer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captures[id] = result
	if buf != nil {
		s.buffers[id] = buf
	}
}

// GetCapture retrieves a capture by ID.
func (s *State) GetCapture(id string) (*schema.CaptureResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.captures[id]
	return r, ok
}

// GetBuffer retrieves raw sample data by capture ID.
func (s *State) GetBuffer(id string) (*hal.SampleBuffer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buffers[id]
	return b, ok
}
