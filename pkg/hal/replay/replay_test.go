package replay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestReplayDeviceImplementsInterface(t *testing.T) {
	var _ hal.Device = (*Device)(nil)
}

func TestReplayFromFile(t *testing.T) {
	dir := t.TempDir()
	capture := schema.CaptureResult{
		Capture: schema.CaptureInfo{
			ID: "cap_test", Device: "Replayed Device",
			SampleRateHz: 10_000_000, SampleCount: 100, DurationNs: 10000,
			Channels: []schema.ChannelActivity{
				{ID: 0, Label: "CH0", Active: true},
				{ID: 1, Label: "CH1", Active: false},
			},
		},
	}
	data, _ := json.MarshalIndent(capture, "", "  ")
	capturePath := filepath.Join(dir, "test.json")
	os.WriteFile(capturePath, data, 0644)

	dev, err := Open(capturePath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer dev.Close()

	info := dev.Info()
	if info.Name != "Replayed Device" {
		t.Errorf("name: %q", info.Name)
	}
	channels := dev.Channels()
	if len(channels) != 2 {
		t.Fatalf("channels: %d", len(channels))
	}
	if channels[0].Label != "CH0" {
		t.Errorf("label: %q", channels[0].Label)
	}
}
