package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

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

// The lock-down follows the gate on every request, and is on when there is no gate.
func TestTheGateDecides(t *testing.T) {
	allowed := false
	for name, o := range map[string]Options{"no gate": {}, "a gate": {Collecting: func(context.Context) bool { return allowed }}} {
		o.Games, o.Privacy = fstest.MapFS{}, []byte("privacy")
		h := New(o)
		for _, allowed = range []bool{false, true, false} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/privacy", nil))
			locked := strings.Contains(rec.Header().Get("Content-Security-Policy"), "connect-src 'none'")
			if want := o.Collecting == nil || !allowed; locked != want || rec.Body.String() != "privacy" {
				t.Errorf("%s, allowed %v: locked down = %v, want %v", name, allowed, locked, want)
			}
		}
	}
}
