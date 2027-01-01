package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

const (
	quiet = "default-src 'self' 'unsafe-inline' data: blob:; connect-src 'none'; form-action 'none'"
	// base is the policy while collecting, up to where connections are named.
	base = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
		"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'; connect-src 'self'"
)

// member is a page of the members' kind: with a policy of its own, or like /api/player with none.
type member struct{ policy string }

func (m member) Has(r *http.Request) bool { return r.URL.Path == "/member" }
func (m member) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.policy != "" {
		w.Header().Set("Content-Security-Policy", m.policy)
	}
}

func policyOf(h http.Handler, path string, headers ...string) (int, string, http.Header) {
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	all := rec.Result().Header.Values("Content-Security-Policy")
	if len(all) != 1 {
		return rec.Code, "", rec.Result().Header
	}
	return rec.Code, all[0], rec.Result().Header
}

func policySite(collecting *bool, address *string, development bool, members ...Pages) http.Handler {
	return New(Options{
		Games: fstest.MapFS{
			"one/index.html": {Data: []byte("<head></head>")},
			"one/shed.svg":   {Data: []byte("<svg/>")},
		},
		Home: "<p>shed</p>", Privacy: []byte("privacy"), Script: "<script></script>", Members: members,
		Collecting:  func(context.Context) bool { return *collecting },
		Multiplayer: func(context.Context) string { return *address },
		Development: development,
	})
}

func TestThePolicyInEachState(t *testing.T) {
	for _, c := range []struct {
		name, address string
		development   bool
		extra         string
	}{
		{"no address", "", false, ""},
		{"the service", "wss://play.gameshed.fun/v1", false, " wss://play.gameshed.fun"},
		{"a port", "wss://play.gameshed.fun:8443/v1", false, " wss://play.gameshed.fun:8443"},
		{"a developer's", "ws://localhost:8090/v1", true, " ws://localhost:8090"},
		{"a developer's, by number", "ws://127.0.0.1:8090/v1", true, " ws://127.0.0.1:8090"},
		{"a developer's address in production", "ws://localhost:8090/v1", false, ""},
		{"plain ws elsewhere", "ws://play.gameshed.fun/v1", true, ""},
		{"not a web socket", "https://play.gameshed.fun/v1", false, ""},
		{"no scheme", "play.gameshed.fun", false, ""},
		{"rubbish", "wss://%zz", false, ""},
		{"a new line", "wss://a.example\r\nSet-Cookie: x=1", false, ""},
		{"a directive", "wss://a.example; script-src *", false, ""},
		{"a directive with no space", "wss://a.example;sandbox", false, ""},
		{"a second policy", "wss://a.example,default-src", false, ""},
		{"a wildcard", "wss://*", false, ""},
		{"a wildcard below", "wss://*.example", false, ""},
		{"a quote", "wss://'unsafe-eval'", false, ""},
		{"a name", "wss://someone@play.gameshed.fun/v1", false, ""},
		{"a directive in the path", "wss://play.gameshed.fun/;sandbox,x", false, " wss://play.gameshed.fun"},
	} {
		on, address := true, c.address
		h := policySite(&on, &address, c.development, member{})
		for _, path := range []string{"/", "/one/", "/one/shed.svg", "/privacy", "/member", "/nowhere"} {
			if _, got, _ := policyOf(h, path); got != base+c.extra {
				t.Errorf("%s, %s: policy = %q, want %q", c.name, path, got, base+c.extra)
			}
		}
		on = false
		for _, path := range []string{"/", "/one/", "/privacy", "/member"} {
			if _, got, _ := policyOf(h, path); got != quiet {
				t.Errorf("%s, not collecting, %s: policy = %q", c.name, path, got)
			}
		}
	}
}

func TestAPageKeepsItsOwnPolicy(t *testing.T) {
	on, address := true, "wss://play.gameshed.fun/v1"
	h := policySite(&on, &address, false, member{policy: "default-src 'none'"})
	if _, got, _ := policyOf(h, "/member"); got != "default-src 'none'" {
		t.Errorf("policy = %q", got)
	}
}

// A browser that holds a game's page must not be told to go on with the old policy.
func TestThePolicyFollowsTheAddress(t *testing.T) {
	on, address := true, "wss://old.example/v1"
	h := policySite(&on, &address, false, member{}) // members are what add the script, and so the tag
	_, _, first := policyOf(h, "/one/")
	tag := first.Get("ETag")
	if code, got, _ := policyOf(h, "/one/", "If-None-Match", tag); code != http.StatusNotModified || got != base+" wss://old.example" {
		t.Errorf("unchanged: %d, %q", code, got)
	}
	address = "wss://new.example/v1"
	if code, got, _ := policyOf(h, "/one/", "If-None-Match", tag); code != http.StatusOK || got != base+" wss://new.example" {
		t.Errorf("changed: %d, %q", code, got)
	}
}
