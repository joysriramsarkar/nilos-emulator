package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joysriramsarkar/nilos-emulator/internal/config"
	"github.com/joysriramsarkar/nilos-emulator/internal/sandbox"
)

func withWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := workspace
	workspace = sandbox.NewGuard(dir)
	t.Cleanup(func() { workspace = old })
	return dir
}

func TestNilangExecuteRequiresPostAndWorkspace(t *testing.T) {
	dir := withWorkspace(t)

	rec := httptest.NewRecorder()
	handleNilangExecute(rec, httptest.NewRequest(http.MethodGet, "/api/nilang/execute", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET execute: expected 405, got %d", rec.Code)
	}

	outside := filepath.Join(dir, "..", "outside.nil")
	body := `{"filePath":` + `"` + strings.ReplaceAll(outside, `\`, `\\`) + `"}`
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/nilang/execute", strings.NewReader(body))
	handleNilangExecute(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outside-workspace execute: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestNilangHIRRequiresPostAndWorkspace(t *testing.T) {
	dir := withWorkspace(t)

	rec := httptest.NewRecorder()
	handleNilangHIR(rec, httptest.NewRequest(http.MethodGet, "/api/nilang/hir?path=x.nil", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET hir: expected 405, got %d", rec.Code)
	}

	outside := filepath.Join(dir, "..", "outside.nil")
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/nilang/hir?path="+outside, nil)
	handleNilangHIR(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("outside-workspace hir: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestLegacySecurityTokenAndOrigin(t *testing.T) {
	oldCfg := cfg
	cfg = config.Config{AuthToken: "secret-token"}
	t.Cleanup(func() { cfg = oldCfg })

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := legacySecurity(next)

	// Cross-origin mutation rejected even with a token.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/nilang/execute", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("X-Nilemu-Token", "secret-token")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin mutation: expected 403, got %d", rec.Code)
	}

	// Missing token rejected.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/nilang/execute", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token: expected 401, got %d", rec.Code)
	}

	// Loopback origin + token passes; plain GET needs no token.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/nilang/execute", nil)
	req.Header.Set("Origin", "http://127.0.0.1:8085")
	req.Header.Set("X-Nilemu-Token", "secret-token")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid mutation: expected 200, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/studio.html", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: expected 200, got %d", rec.Code)
	}
}
