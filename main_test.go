package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	h := newHandler(root)

	tests := []struct {
		path     string
		status   int
		contains string
	}{
		{"/", http.StatusOK, `<a href="/balloons/">Up &amp; Away</a>`},
		{"/balloons/", http.StatusOK, "game"},
		{"/balloons", http.StatusMovedPermanently, ""},
		{"/balloons/.env", http.StatusNotFound, ""},
		{"/balloons/../main.go", http.StatusNotFound, ""},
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
				t.Errorf("body %q does not contain %q", rec.Body.String(), tt.contains)
			}
		})
	}
}
