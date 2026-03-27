package web

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

func TestSessionsAPI(t *testing.T) {
	dir := t.TempDir()
	mgr := session.NewManager(dir)
	mgr.NewSession([]string{"test"})

	srv := NewServer(mgr)

	req := httptest.NewRequest("GET", "/api/sessions", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status: %d", w.Code)
	}

	var result map[string]any
	json.NewDecoder(w.Body).Decode(&result)
	sessions := result["sessions"].([]any)
	if len(sessions) != 1 {
		t.Fatalf("sessions: got %d, want 1", len(sessions))
	}
}

func TestCaptureAPI(t *testing.T) {
	dir := t.TempDir()
	mgr := session.NewManager(dir)
	sess, _ := mgr.NewSession(nil)
	mgr.SaveCapture(sess.ID, schema.CaptureResult{
		Capture: schema.CaptureInfo{ID: "cap_001", Device: "Test"},
	})

	srv := NewServer(mgr)

	req := httptest.NewRequest("GET", "/api/captures/"+sess.ID+"/cap_001", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status: %d", w.Code)
	}
}

func TestStaticFiles(t *testing.T) {
	dir := t.TempDir()
	mgr := session.NewManager(dir)
	srv := NewServer(mgr)

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status: %d", w.Code)
	}
	if w.Header().Get("Content-Type") == "" {
		t.Error("no content type")
	}
}
