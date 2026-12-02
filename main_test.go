package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T, cfg config) *server {
	t.Helper()
	db, err := openDB(filepath.Join(t.TempDir(), "links.db"))
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &server{cfg: cfg, db: db}
}

func TestLoadConfig(t *testing.T) {
	t.Setenv("BASE_URL", "https://s.example.com/")
	t.Setenv("PORT", "9090")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("SECRET", "topsecret")
	t.Setenv("INCLUDE_HOST_IN_PATH", "true")
	t.Setenv("DATA_PATH", "/tmp/data")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.BaseURL != "https://s.example.com/" ||
		cfg.Port != "9090" ||
		cfg.Host != "127.0.0.1" ||
		cfg.Secret != "topsecret" ||
		!cfg.IncludeHostInPath ||
		cfg.DataPath != "/tmp/data" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestFrontPageAndAuth(t *testing.T) {
	srv := newTestServer(t, config{
		BaseURL: "https://link.example.com/",
		Secret:  "s3cr3t",
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var errResp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode error JSON: %v", err)
	}
	if errResp.Msg != "Forbidden to access /" {
		t.Fatalf("unexpected msg: %q", errResp.Msg)
	}

	req = httptest.NewRequest(http.MethodGet, "/?secret=s3cr3t", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	wantForm := `<form  action="https://link.example.com/new" method="GET"><input type="hidden" name="secret" value="s3cr3t" /><input type="text" name="path" placeholder="(optional) path" /><input type="url" name="target" placeholder="target" /><input name="submit" type="submit" value="Create" /></form><ul></ul></body></html>`
	if !strings.Contains(body, wantForm) {
		t.Fatalf("unexpected front page HTML:\n%s", body)
	}
}

func TestShortenAndRedirectFlow(t *testing.T) {
	srv := newTestServer(t, config{
		BaseURL: "https://link.example.com/",
		Secret:  "s3cr3t",
	})

	// Missing target
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/new?secret=s3cr3t", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// Create custom path
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/new?secret=s3cr3t&path=docs&target=https://example.com/a%26b", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var created linkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.Short != "https://link.example.com/docs" || created.Destination != "https://example.com/a&b" {
		t.Fatalf("unexpected create response: %+v", created)
	}

	// Follow redirect
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "https://example.com/a&b" {
		t.Fatalf("unexpected Location header: %q", got)
	}
	wantRedirectBody := `<script type="text/javascript">window.location.href="https://example.com/a&b";</script><a href="https://example.com/a&b">Click here to follow redirect.</a>`
	if rec.Body.String() != wantRedirectBody {
		t.Fatalf("unexpected redirect body: %q", rec.Body.String())
	}

	// Update existing custom path preserves used count
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/new?secret=s3cr3t&path=docs&target=https://example.com/v2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Verify front page lists entry with escaped HTML and used=1
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?secret=s3cr3t", nil))
	if !strings.Contains(rec.Body.String(), "<li>1 (1) docs: https:&#47;&#47;example.com&#47;v2</li>") {
		t.Fatalf("expected updated list item with used=1, got:\n%s", rec.Body.String())
	}

	// Random path generation and deduplication for identical target
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/new?secret=s3cr3t&target=https://example.com/random", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var firstRandom linkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &firstRandom); err != nil {
		t.Fatalf("decode first random response: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/new?secret=s3cr3t&target=https://example.com/random", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var secondRandom linkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &secondRandom); err != nil {
		t.Fatalf("decode second random response: %v", err)
	}
	if firstRandom.Short != secondRandom.Short {
		t.Fatalf("expected same short URL for duplicate target, got %q vs %q", firstRandom.Short, secondRandom.Short)
	}

	// Unknown path returns 404 JSON
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// Dot at index 2 returns 404 text/plain
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/a.txt", nil))
	if rec.Code != http.StatusNotFound || rec.Body.String() != "Not found" {
		t.Fatalf("unexpected dot-path response: %d %q", rec.Code, rec.Body.String())
	}
}

func TestIncludeHostInPath(t *testing.T) {
	srv := newTestServer(t, config{
		BaseURL:           "https://link.example.com/",
		Secret:            "s3cr3t",
		IncludeHostInPath: true,
	})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/new?secret=s3cr3t&path=abc&target=example.org/hello", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp linkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Short != "https://link.example.com/example.org/abc" {
		t.Fatalf("unexpected short URL: %q", resp.Short)
	}
	if resp.Destination != "http://example.org/hello" {
		t.Fatalf("unexpected destination: %q", resp.Destination)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/example.org/abc", nil))
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "http://example.org/hello" {
		t.Fatalf("unexpected Location header: %q", got)
	}
}
