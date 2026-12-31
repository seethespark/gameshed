package tidy_test

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gameshed/internal/settings"
	"gameshed/internal/site"
	"gameshed/internal/tidy"
)

type job struct {
	runs int
	err  error
}

func (j *job) Run(context.Context) (tidy.Run, error) {
	j.runs++
	return tidy.Run{Counts: map[string]int{"session": 2}}, j.err
}

const secret = "a long secret of thirty-two bytes"

func ask(h http.Handler, method, path, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// To anybody without the secret, the address is like any other that doesn't exist. And it works
// while collecting is off, which this site always is.
func TestOnlyTheSecretStartsARun(t *testing.T) {
	j, set := &job{}, secret
	h := site.New(site.Options{Games: fstest.MapFS{}, Home: "home", Privacy: []byte("nothing"),
		Always: []site.Pages{&tidy.Route{Job: j, Secret: func(context.Context) string { return set }}}})
	for _, method := range []string{"GET", "POST", "HEAD", "DELETE"} {
		for _, auth := range []string{"", secret, "Bearer ", "Bearer wrong", "Bearer " + secret + "x", "bearer " + secret} {
			got, none := ask(h, method, tidy.Path, auth), ask(h, method, "/no/such/thing", auth)
			if got.Code != none.Code || got.Body.String() != none.Body.String() || !maps.EqualFunc(got.Header(), none.Header(), slices.Equal) {
				t.Errorf("%s with %q: %d %q, unlike nothing: %d %q", method, auth, got.Code, got.Body, none.Code, none.Body)
			}
		}
	}
	for _, method := range []string{"HEAD", "DELETE", "PUT"} {
		ask(h, method, tidy.Path, "Bearer "+secret)
	}
	set = ""
	ask(h, "GET", tidy.Path, "Bearer ")
	if j.runs != 0 {
		t.Fatalf("ran %d times for nobody", j.runs)
	}
	set = secret
	for _, method := range []string{"GET", "POST"} {
		w := ask(h, method, tidy.Path, "Bearer "+secret)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"session":2`) || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", method, w.Code, w.Body)
		}
	}
	if j.runs != 2 {
		t.Errorf("ran %d times", j.runs)
	}
	for err, want := range map[error]int{tidy.ErrBusy: 409, errors.New("database: the password is hunter2"): 500} {
		j.err = err
		if w := ask(h, "GET", tidy.Path, "Bearer "+secret); w.Code != want || strings.Contains(w.Body.String(), "hunter2") {
			t.Errorf("%v: %d %s", err, w.Code, w.Body)
		}
	}
}

func TestAShortSecretIsRefused(t *testing.T) {
	if err := settings.ParseValue(tidy.Declaration, "short"); !errors.Is(err, tidy.ErrSecretShort) {
		t.Errorf("short: %v", err)
	}
	for _, v := range []string{"", secret} {
		if err := settings.ParseValue(tidy.Declaration, v); err != nil {
			t.Errorf("%q: %v", v, err)
		}
	}
}
