package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCollectingIsOffUnlessExactlyOn(t *testing.T) {
	for setting, want := range map[string]bool{
		"on": true, "": false, "off": false, "ON": false, "true": false, "1": false, " on": false, "yes": false,
	} {
		if got := collecting(setting); got != want {
			t.Errorf("collecting(%q) = %v, want %v", setting, got, want)
		}
	}
}

func TestCollectNothing(t *testing.T) {
	reached := false
	greedy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "42"})
		if r.URL.Path == "/status" {
			w.WriteHeader(http.StatusTeapot)
		}
		w.Write([]byte("hello"))
	})
	h := collectNothing(greedy)

	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		reached = false
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/", strings.NewReader("name=Sam")))
		if rec.Code != http.StatusMethodNotAllowed || reached {
			t.Errorf("%s: status %d, reached the handler: %v", method, rec.Code, reached)
		}
	}
	for _, path := range []string{"/", "/status"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if c := rec.Result().Header.Values("Set-Cookie"); len(c) != 0 {
			t.Errorf("GET %s set a cookie: %v", path, c)
		}
		if csp := rec.Result().Header.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'none'") {
			t.Errorf("GET %s policy = %q", path, csp)
		}
	}
}

func TestPrivacyPage(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(os.DirFS(t.TempDir()), cacheLocal).ServeHTTP(rec, httptest.NewRequest("GET", "/privacy", nil))
	for _, want := range []string{"We collect nothing about you", "Nick Whiteley", "RG25 3EF"} {
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("status %d, missing %q", rec.Code, want)
		}
	}
}
