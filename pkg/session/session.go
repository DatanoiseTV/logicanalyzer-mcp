package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// counter ensures unique IDs when sessions are created within the same nanosecond.
var idCounter uint64

// Session holds metadata about a capture session.
type Session struct {
	ID        string   `json:"id"`
	CreatedAt string   `json:"created_at"`
	Tags      []string `json:"tags"`
	Notes     string   `json:"notes"`
	Captures  []string `json:"captures"`
}

// Manager manages sessions stored on disk under baseDir/sessions/<id>/.
type Manager struct {
	baseDir string
}

// NewManager returns a Manager rooted at baseDir.
func NewManager(baseDir string) *Manager {
	return &Manager{baseDir: baseDir}
}

func (m *Manager) sessionsDir() string {
	return filepath.Join(m.baseDir, "sessions")
}

func (m *Manager) sessionDir(id string) string {
	return filepath.Join(m.sessionsDir(), id)
}

func (m *Manager) sessionFile(id string) string {
	return filepath.Join(m.sessionDir(id), "session.json")
}

// NewSession creates a new session with an optional set of initial tags.
func (m *Manager) NewSession(tags []string) (*Session, error) {
	now := time.Now()
	n := atomic.AddUint64(&idCounter, 1)
	id := fmt.Sprintf("sess_%s_%d", now.Format("20060102_150405"), n)

	if tags == nil {
		tags = []string{}
	}

	sess := &Session{
		ID:        id,
		CreatedAt: now.Format(time.RFC3339),
		Tags:      tags,
		Notes:     "",
		Captures:  []string{},
	}

	dir := m.sessionDir(id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create session dir: %w", err)
	}

	if err := writeJSON(m.sessionFile(id), sess); err != nil {
		return nil, fmt.Errorf("write session: %w", err)
	}

	return sess, nil
}

// GetSession reads and returns a session by ID.
func (m *Manager) GetSession(id string) (*Session, error) {
	var sess Session
	if err := readJSON(m.sessionFile(id), &sess); err != nil {
		return nil, fmt.Errorf("get session %q: %w", id, err)
	}
	return &sess, nil
}

// ListSessions returns up to limit sessions, optionally filtered by tag, sorted most-recent first.
func (m *Manager) ListSessions(limit int, tag string) ([]*Session, error) {
	base := m.sessionsDir()
	entries, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read sessions dir: %w", err)
	}

	var sessions []*Session
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sess, err := m.GetSession(entry.Name())
		if err != nil {
			continue
		}
		if tag != "" && !hasTag(sess.Tags, tag) {
			continue
		}
		sessions = append(sessions, sess)
	}

	// Sort most-recent first by CreatedAt (RFC3339 strings sort lexicographically).
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].CreatedAt > sessions[j].CreatedAt
	})

	if limit > 0 && len(sessions) > limit {
		sessions = sessions[:limit]
	}

	return sessions, nil
}

// SaveCapture writes a CaptureResult to the session directory and records the capture ID.
func (m *Manager) SaveCapture(sessionID string, capture schema.CaptureResult) error {
	dir := m.sessionDir(sessionID)
	captureFile := filepath.Join(dir, capture.Capture.ID+".json")
	if err := writeJSON(captureFile, capture); err != nil {
		return fmt.Errorf("write capture: %w", err)
	}

	sess, err := m.GetSession(sessionID)
	if err != nil {
		return err
	}
	if !contains(sess.Captures, capture.Capture.ID) {
		sess.Captures = append(sess.Captures, capture.Capture.ID)
	}
	if err := writeJSON(m.sessionFile(sessionID), sess); err != nil {
		return fmt.Errorf("update session: %w", err)
	}
	return nil
}

// LoadCapture reads a CaptureResult by session and capture ID.
func (m *Manager) LoadCapture(sessionID, captureID string) (*schema.CaptureResult, error) {
	captureFile := filepath.Join(m.sessionDir(sessionID), captureID+".json")
	var capture schema.CaptureResult
	if err := readJSON(captureFile, &capture); err != nil {
		return nil, fmt.Errorf("load capture %q: %w", captureID, err)
	}
	return &capture, nil
}

// Annotate updates the notes and tags of a session.
func (m *Manager) Annotate(sessionID, notes string, tags []string) error {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return err
	}
	sess.Notes = notes
	if tags != nil {
		sess.Tags = tags
	}
	if err := writeJSON(m.sessionFile(sessionID), sess); err != nil {
		return fmt.Errorf("annotate session: %w", err)
	}
	return nil
}

// --- helpers ---

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
