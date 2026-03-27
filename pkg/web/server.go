package web

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

//go:embed static/*
var staticFiles embed.FS

type Server struct {
	sessionMgr *session.Manager
	mux        *http.ServeMux
}

func NewServer(sessionMgr *session.Manager) *Server {
	s := &Server{sessionMgr: sessionMgr}
	s.mux = http.NewServeMux()

	// API routes
	s.mux.HandleFunc("/api/sessions", s.handleSessions)
	s.mux.HandleFunc("/api/sessions/", s.handleSessionDetail)
	s.mux.HandleFunc("/api/captures/", s.handleCapture)

	// Static files
	staticFS, _ := fs.Sub(staticFiles, "static")
	s.mux.Handle("/", http.FileServer(http.FS(staticFS)))

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.sessionMgr.ListSessions(50, "")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"sessions": sessions})
}

func (s *Server) handleSessionDetail(w http.ResponseWriter, r *http.Request) {
	// /api/sessions/{id}
	id := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	sess, err := s.sessionMgr.GetSession(id)
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sess)
}

func (s *Server) handleCapture(w http.ResponseWriter, r *http.Request) {
	// /api/captures/{sessionID}/{captureID}
	path := strings.TrimPrefix(r.URL.Path, "/api/captures/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 {
		http.Error(w, "expected /api/captures/{sessionID}/{captureID}", 400)
		return
	}
	capture, err := s.sessionMgr.LoadCapture(parts[0], parts[1])
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(capture)
}
