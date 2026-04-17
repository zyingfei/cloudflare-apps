package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"upgradescope/backend/internal/app"
	"upgradescope/backend/internal/config"
)

type fakeBackend struct {
	ping func(context.Context) error
}

func (f fakeBackend) Ping(ctx context.Context) error {
	if f.ping == nil {
		return nil
	}
	return f.ping(ctx)
}

func (f fakeBackend) IngestRepo(context.Context, string, string) (app.IngestResponse, error) {
	return app.IngestResponse{}, nil
}

func (f fakeBackend) Impact(context.Context, int64, string, string, string) (app.ImpactResponse, error) {
	return app.ImpactResponse{}, nil
}

func (f fakeBackend) SearchReleaseNotes(context.Context, string, string) (app.SearchResponse, error) {
	return app.SearchResponse{}, nil
}

func TestHealthzReturnsConnectedWhenProbePasses(t *testing.T) {
	cfg := config.Config{ProbeTimeout: time.Second}
	srv := New(cfg, nil, fakeBackend{ping: func(context.Context) error { return nil }})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
	if payload["db"] != "connected" {
		t.Fatalf("db = %q, want %q", payload["db"], "connected")
	}
}

func TestHealthzReturnsDegradedWhenProbeFails(t *testing.T) {
	cfg := config.Config{ProbeTimeout: time.Second}
	srv := New(cfg, nil, fakeBackend{ping: func(context.Context) error { return errors.New("no db") }})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestFrontendServesStaticAssetsAndSPAEntry(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<!doctype html><html><body>hello</body></html>")
	writeFile(t, filepath.Join(dir, "assets", "app.js"), "console.log('ok');")

	cfg := config.Config{StaticDir: dir}
	srv := New(cfg, nil, fakeBackend{})

	t.Run("root", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()

		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), "hello") {
			t.Fatalf("body = %q, want index html", rec.Body.String())
		}
	})

	t.Run("asset", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
		rec := httptest.NewRecorder()

		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), "console.log('ok')") {
			t.Fatalf("body = %q, want asset contents", rec.Body.String())
		}
	})

	t.Run("spa fallback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
		rec := httptest.NewRecorder()

		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), "hello") {
			t.Fatalf("body = %q, want index html fallback", rec.Body.String())
		}
	})
}

func TestSessionReturnsForwardedIdentity(t *testing.T) {
	cfg := config.Config{}
	srv := New(cfg, nil, fakeBackend{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	req.Header.Set("X-Upgrade-Scope-User-Email", "dev@example.com")
	req.Header.Set("X-Upgrade-Scope-User-Subject", "user-123")
	req.Header.Set("X-Upgrade-Scope-Auth-Type", "user")
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache-control = %q, want %q", got, "no-store")
	}

	var payload app.SessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
	if !payload.Authenticated {
		t.Fatalf("authenticated = false, want true")
	}
	if payload.Email != "dev@example.com" {
		t.Fatalf("email = %q, want %q", payload.Email, "dev@example.com")
	}
	if payload.Subject != "user-123" {
		t.Fatalf("subject = %q, want %q", payload.Subject, "user-123")
	}
	if payload.AuthType != "user" {
		t.Fatalf("auth_type = %q, want %q", payload.AuthType, "user")
	}
}

func TestSessionReturnsBffAuth(t *testing.T) {
	cfg := config.Config{RequireAuth: true, BFFSharedSecret: "shared-secret"}
	srv := New(cfg, nil, fakeBackend{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	req.Header.Set("X-Upgrade-Scope-Bff-Token", "shared-secret")
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload app.SessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
	if !payload.Authenticated {
		t.Fatalf("authenticated = false, want true")
	}
	if payload.AuthType != "bff" {
		t.Fatalf("auth_type = %q, want %q", payload.AuthType, "bff")
	}
}

func TestSessionDoesNotTrustUserHeadersWhenAuthRequired(t *testing.T) {
	cfg := config.Config{RequireAuth: true}
	srv := New(cfg, nil, fakeBackend{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	req.Header.Set("X-Upgrade-Scope-User-Email", "spoofed@example.com")
	req.Header.Set("X-Upgrade-Scope-User-Subject", "spoofed-user")
	req.Header.Set("X-Upgrade-Scope-Auth-Type", "user")
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload app.SessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
	if payload.Authenticated {
		t.Fatalf("authenticated = true, want false")
	}
}

func TestSessionMarksAuthRequired(t *testing.T) {
	cfg := config.Config{RequireAuth: true}
	srv := New(cfg, nil, fakeBackend{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var payload app.SessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
	if !payload.Required {
		t.Fatalf("required = false, want true")
	}
}

func TestProtectedEndpointsRejectWhenAuthRequired(t *testing.T) {
	cfg := config.Config{RequireAuth: true}
	srv := New(cfg, nil, fakeBackend{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/repos", strings.NewReader(`{"git_url":"https://github.com/t3-oss/create-t3-app"}`))
	req.Header.Set("content-type", "application/json")
	req.Header.Set("X-Upgrade-Scope-User-Email", "spoofed@example.com")
	req.Header.Set("X-Upgrade-Scope-User-Subject", "spoofed-user")
	req.Header.Set("X-Upgrade-Scope-Auth-Type", "user")
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
