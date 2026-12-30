package site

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
		"main.go":              "package site",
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
	home, err := os.ReadFile("../../home.html")
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Games: os.DirFS(root), Home: string(home), Icons: os.DirFS("../.."), Privacy: []byte("nothing"), Cache: CacheDay})

	tests := []struct {
		path     string
		status   int
		contains string
	}{
		{"/", http.StatusOK, `<img src="/balloons/shed.svg"`},
		{"/", http.StatusOK, `<span class="name"><b>Up &amp; Away</b></span>`},
		{"/", http.StatusOK, `<a href="/plain/"><span class="name"><b>Plain</b></span></a>`},
		{"/balloons/shed.svg", http.StatusOK, "<svg/>"},
		{"/balloons/", http.StatusOK, "game"},
		{"/balloons", http.StatusMovedPermanently, ""},
		{"/balloons/.env", http.StatusNotFound, ""},
		{"/balloons/../main.go", http.StatusNotFound, ""},
		{"/favicon.svg", http.StatusOK, "<svg"},
		{"/favicon.ico", http.StatusOK, "PNG"},
		{"/privacy", http.StatusOK, "nothing"},
		{"/main.go", http.StatusNotFound, "There's nothing here."},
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

func TestTheShelfLayoutSuitsTheNumberOfGames(t *testing.T) {
	for _, c := range []struct {
		games int
		stars bool
		want  string
	}{{0, false, ""}, {2, false, ""}, {3, false, "rows"}, {4, false, "rows"}, {5, false, "rows five"}, {6, false, "rows many"}, {30, false, "rows many"},
		{2, true, "starry"}, {3, true, "rows many starry"}, {5, true, "rows many starry"}} {
		if got := (shed{Games: make([]shelved, c.games), Stars: c.stars}).Layout(); got != c.want {
			t.Errorf("Layout of %d games, stars %v = %q, want %q", c.games, c.stars, got, c.want)
		}
	}
}
