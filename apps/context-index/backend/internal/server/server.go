package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"contextindex/backend/internal/app"
	"contextindex/backend/internal/config"
)

type Backend interface {
	Ping(context.Context) error
	IngestRepo(context.Context, string, string) (app.IngestResponse, error)
	Impact(context.Context, int64, string, string, string) (app.ImpactResponse, error)
	SearchReleaseNotes(context.Context, string, string) (app.SearchResponse, error)
}

type Server struct {
	cfg     config.Config
	log     *slog.Logger
	backend Backend
	mux     *http.ServeMux
}

func New(cfg config.Config, logger *slog.Logger, backend Backend) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		cfg:     cfg,
		log:     logger,
		backend: backend,
		mux:     http.NewServeMux(),
	}

	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.healthz)
	s.mux.HandleFunc("GET /api/v1/version", s.version)
	s.mux.HandleFunc("GET /api/v1/session", s.session)
	s.mux.HandleFunc("POST /api/v1/repos", s.ingestRepo)
	s.mux.HandleFunc("GET /api/v1/impact", s.impact)
	s.mux.HandleFunc("GET /api/v1/search", s.search)
	s.mux.HandleFunc("GET /", s.frontend)
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	status := http.StatusOK
	dbState := "connected"

	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProbeTimeout)
	defer cancel()

	if s.backend == nil {
		status = http.StatusServiceUnavailable
		dbState = "unconfigured"
	} else if err := s.backend.Ping(ctx); err != nil {
		status = http.StatusServiceUnavailable
		dbState = "disconnected"
		s.log.Warn("health probe failed", "error", err)
	}

	payload := map[string]string{
		"status": "ok",
		"db":     dbState,
	}
	if status != http.StatusOK {
		payload["status"] = "degraded"
	}

	writeJSON(w, status, payload)
	s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", status, "duration_ms", time.Since(start).Milliseconds())
}

func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service": "context-index",
		"build":   "dev",
	})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	session := sessionFromRequest(r, s.cfg.BFFSharedSecret, s.cfg.RequireAuth)
	session.Required = s.cfg.RequireAuth
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) ingestRepo(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, "backend is not configured")
		return
	}
	if !s.requireAuth(w, r) {
		return
	}

	var req app.IngestRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.GitURL == "" {
		writeError(w, http.StatusBadRequest, "git_url is required")
		return
	}

	start := time.Now()
	result, err := s.backend.IngestRepo(r.Context(), req.GitURL, req.GitRef)
	if err != nil {
		s.log.Warn("ingest repo failed", "error", err, "git_url", req.GitURL, "git_ref", req.GitRef)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, result)
	s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", http.StatusCreated, "duration_ms", time.Since(start).Milliseconds())
}

func (s *Server) impact(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, "backend is not configured")
		return
	}
	if !s.requireAuth(w, r) {
		return
	}

	snapshotID, err := strconv.ParseInt(r.URL.Query().Get("repo_snapshot_id"), 10, 64)
	if err != nil || snapshotID <= 0 {
		writeError(w, http.StatusBadRequest, "repo_snapshot_id is required")
		return
	}
	dep := r.URL.Query().Get("dep")
	if dep == "" {
		writeError(w, http.StatusBadRequest, "dep is required")
		return
	}
	target := r.URL.Query().Get("to")
	if target == "" {
		writeError(w, http.StatusBadRequest, "to is required")
		return
	}
	from := r.URL.Query().Get("from")

	start := time.Now()
	result, err := s.backend.Impact(r.Context(), snapshotID, dep, from, target)
	if err != nil {
		s.log.Warn("impact query failed", "error", err, "snapshot_id", snapshotID, "dep", dep)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
	s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", http.StatusOK, "duration_ms", time.Since(start).Milliseconds())
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, "backend is not configured")
		return
	}
	if !s.requireAuth(w, r) {
		return
	}

	dep := r.URL.Query().Get("dep")
	if dep == "" {
		writeError(w, http.StatusBadRequest, "dep is required")
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	start := time.Now()
	result, err := s.backend.SearchReleaseNotes(r.Context(), dep, query)
	if err != nil {
		s.log.Warn("search release notes failed", "error", err, "dep", dep)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
	s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", http.StatusOK, "duration_ms", time.Since(start).Milliseconds())
}

func (s *Server) frontend(w http.ResponseWriter, r *http.Request) {
	staticDir := s.cfg.StaticDir
	if staticDir == "" {
		http.NotFound(w, r)
		return
	}

	requested := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if requested != "" {
		candidate := filepath.Join(staticDir, requested)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			http.ServeFile(w, r, candidate)
			return
		}
	}

	indexPath := filepath.Join(staticDir, "index.html")
	if _, err := os.Stat(indexPath); err == nil {
		http.ServeFile(w, r, indexPath)
		return
	}

	http.NotFound(w, r)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return fmt.Errorf("invalid json body: %w", err)
	}
	if dec.More() {
		return errors.New("request body must contain exactly one JSON object")
	}
	return nil
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func sessionFromRequest(r *http.Request, bffSecret string, requireAuth bool) app.SessionResponse {
	email := strings.TrimSpace(r.Header.Get("X-Context-Index-User-Email"))
	subject := strings.TrimSpace(r.Header.Get("X-Context-Index-User-Subject"))
	authType := strings.TrimSpace(r.Header.Get("X-Context-Index-Auth-Type"))
	bffToken := strings.TrimSpace(r.Header.Get("X-Context-Index-Bff-Token"))
	authenticated := false

	if bffSecret != "" && bffToken == bffSecret {
		authenticated = true
		authType = "bff"
		subject = "pages-bff"
	} else if !requireAuth && (email != "" || subject != "" || authType != "") {
		authenticated = true
		if authType == "" {
			authType = "user"
		}
	}

	return app.SessionResponse{
		Authenticated: authenticated,
		AuthType:      authType,
		Email:         email,
		Subject:       subject,
	}
}

func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) bool {
	if !s.cfg.RequireAuth {
		return true
	}

	session := sessionFromRequest(r, s.cfg.BFFSharedSecret, true)
	if session.Authenticated {
		return true
	}

	writeError(w, http.StatusUnauthorized, "authentication required")
	return false
}
