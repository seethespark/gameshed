package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"main.go":              "package main",
		".git/config":          "secret",
		"balloons/index.html":  "<title>Up &amp; Away</title>game",
		"balloons/.env":        "secret",
		"balloons/shed.svg":    "<svg/>",
		"plain/index.html":     "<title>Plain</title>",
		"unfinished/PROMPT.md": "idea",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newHandler(os.DirFS(root), cacheLocal)

	tests := []struct {
		path     string
		status   int
		contains string
	}{
		{"/", http.StatusOK, `<img src="/balloons/shed.svg"`},
		{"/", http.StatusOK, `<span>Up &amp; Away</span>`},
		{"/", http.StatusOK, `<a href="/plain/">Plain</a>`},
		{"/balloons/shed.svg", http.StatusOK, "<svg/>"},
		{"/balloons/", http.StatusOK, "game"},
		{"/balloons", http.StatusMovedPermanently, ""},
		{"/balloons/.env", http.StatusNotFound, ""},
		{"/balloons/../main.go", http.StatusNotFound, ""},
		{"/favicon.svg", http.StatusOK, "<svg"},
		{"/favicon.ico", http.StatusOK, "PNG"},
		{"/main.go", http.StatusNotFound, ""},
		{"/.git/config", http.StatusNotFound, ""},
		{"/unfinished/PROMPT.md", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if !strings.Contains(rec.Body.String(), tt.contains) {
				t.Errorf("body (%d bytes) does not contain %q", rec.Body.Len(), tt.contains)
			}
		})
	}
}

// A page missing from the binary would only show up once deployed.
func TestBuiltInGamesMatchDisk(t *testing.T) {
	onDisk, err := findGames(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	embedded, err := findGames(builtIn)
	if err != nil {
		t.Fatal(err)
	}
	if len(onDisk) == 0 || !slices.Equal(onDisk, embedded) {
		t.Errorf("built-in games = %v, on disk = %v", embedded, onDisk)
	}
}
