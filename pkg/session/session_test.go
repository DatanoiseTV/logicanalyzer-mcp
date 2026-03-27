package session

import (
	"os"
	"path/filepath"
	"testing"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

func TestCreateAndRetrieveSession(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)
	sess, err := mgr.NewSession([]string{"test"})
	if err != nil { t.Fatalf("new session: %v", err) }
	if sess.ID == "" { t.Error("session ID is empty") }
	retrieved, err := mgr.GetSession(sess.ID)
	if err != nil { t.Fatalf("get session: %v", err) }
	if retrieved.ID != sess.ID { t.Errorf("IDs: %q vs %q", retrieved.ID, sess.ID) }
}

func TestSaveAndLoadCapture(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)
	sess, _ := mgr.NewSession(nil)
	capture := schema.CaptureResult{
		Capture: schema.CaptureInfo{ID: "cap_001", Device: "Mock"},
		Protocols: []schema.ProtocolResult{{
			Decoder: "uart", Frames: []schema.Frame{{Index: 0, Data: map[string]any{"value": "0x55"}}}, FrameCount: 1,
		}},
		Statistics: schema.Statistics{TotalFrames: 1},
	}
	if err := mgr.SaveCapture(sess.ID, capture); err != nil { t.Fatalf("save: %v", err) }
	loaded, err := mgr.LoadCapture(sess.ID, "cap_001")
	if err != nil { t.Fatalf("load: %v", err) }
	if loaded.Capture.Device != "Mock" { t.Errorf("device: got %q", loaded.Capture.Device) }
	if loaded.Statistics.TotalFrames != 1 { t.Errorf("frames: got %d", loaded.Statistics.TotalFrames) }
}

func TestListSessions(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)
	mgr.NewSession([]string{"first"})
	mgr.NewSession([]string{"second"})
	sessions, err := mgr.ListSessions(10, "")
	if err != nil { t.Fatalf("list: %v", err) }
	if len(sessions) != 2 { t.Fatalf("got %d, want 2", len(sessions)) }
}

func TestAnnotateSession(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)
	sess, _ := mgr.NewSession(nil)
	mgr.Annotate(sess.ID, "found the root cause", []string{"debug", "spi"})
	updated, _ := mgr.GetSession(sess.ID)
	if updated.Notes != "found the root cause" { t.Errorf("notes: %q", updated.Notes) }
	if len(updated.Tags) != 2 { t.Errorf("tags: %d", len(updated.Tags)) }
}

func TestSessionDirectory(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)
	sess, _ := mgr.NewSession(nil)
	sessDir := filepath.Join(dir, "sessions", sess.ID)
	if _, err := os.Stat(sessDir); os.IsNotExist(err) { t.Errorf("dir missing: %s", sessDir) }
}
