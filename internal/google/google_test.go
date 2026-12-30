package google_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"gameshed/internal/google"
	"gameshed/internal/google/googletest"
	"gameshed/internal/settings"
)

var cfg = google.Config{ClientID: googletest.ClientID, ClientSecret: googletest.ClientSecret, RedirectURL: "https://gameshed.fun/google/callback"}

func flow(t *testing.T, p *google.Provider, f *googletest.Fake) (google.Identity, error) {
	t.Helper()
	to, fl := p.Begin(cfg)
	code, _ := f.Approve(t, to, "108", "Sam@Example.com")
	return p.Exchange(context.Background(), cfg, code, fl)
}

func TestBegin(t *testing.T) {
	p := googletest.New(t).Provider()
	to, fl := p.Begin(cfg)
	u, err := url.Parse(to)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(fl.Verifier))
	for k, want := range map[string]string{
		"client_id": googletest.ClientID, "redirect_uri": cfg.RedirectURL, "response_type": "code", "scope": "openid email",
		"state": fl.State, "nonce": fl.Nonce, "code_challenge_method": "S256", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]),
		"prompt": "select_account",
	} {
		if got := u.Query().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if strings.Contains(to, fl.Verifier) || strings.Contains(to, googletest.ClientSecret) {
		t.Error("a secret is in the address")
	}
	_, other := p.Begin(cfg)
	if other.State == fl.State || other.Nonce == fl.Nonce || other.Verifier == fl.Verifier {
		t.Error("a secret was used twice")
	}
	if len(fl.State) < 43 || len(fl.Nonce) < 43 || len(fl.Verifier) < 43 {
		t.Error("too short to be a secret")
	}
}

func TestNothingUntilBothSettingsAreSet(t *testing.T) {
	r := settings.NewRegistry().Declare(google.Declarations...)
	for _, c := range []struct {
		id, secret string
		want       bool
	}{{"", "", false}, {"id", "", false}, {"", "secret", false}, {"id", "secret", true}} {
		got, ok := google.FromSettings(r.Snapshot([]settings.State{{Key: google.KeyClientID, Value: c.id}, {Key: google.KeyClientSecret, Value: c.secret}}))
		if ok != c.want || ok && (got.ClientID != c.id || got.ClientSecret != c.secret) {
			t.Errorf("%q, %q: %+v, %v", c.id, c.secret, got, ok)
		}
	}
	if d, _ := r.Lookup(google.KeyClientSecret); !d.Sensitive {
		t.Error("the secret can be read back")
	}
}

func TestGoogleByDefault(t *testing.T) {
	to, _ := (&google.Provider{}).Begin(cfg)
	if !strings.HasPrefix(to, "https://accounts.google.com/o/oauth2/v2/auth?") {
		t.Errorf("sent to %q", to)
	}
}

func TestExchange(t *testing.T) {
	f := googletest.New(t)
	p := f.Provider()
	id, err := flow(t, p, f)
	if err != nil || id != (google.Identity{Subject: "108", Email: "Sam@Example.com"}) {
		t.Fatalf("Exchange = %+v, %v", id, err)
	}
	for name, v := range map[string]any{"the short issuer": "accounts.google.com"} {
		f.Claims = func(c map[string]any) { c["iss"] = v }
		if _, err := flow(t, p, f); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.Claims = func(c map[string]any) { c["email_verified"] = "true" }
	if _, err := flow(t, p, f); err != nil {
		t.Errorf("email_verified as a string: %v", err)
	}
	f.Claims = nil
	if f.Fetches != 1 {
		t.Errorf("the keys were fetched %d times", f.Fetches)
	}
}

func TestExchangeRefuses(t *testing.T) {
	stranger, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	claim := func(k string, v any) func(*googletest.Fake) {
		return func(f *googletest.Fake) {
			f.Claims = func(c map[string]any) {
				if v == nil {
					delete(c, k)
				} else {
					c[k] = v
				}
			}
		}
	}
	header := func(k string, v any) func(*googletest.Fake) {
		return func(f *googletest.Fake) { f.Header = func(h map[string]any) { h[k] = v } }
	}
	for name, break_ := range map[string]func(*googletest.Fake){
		"signed by somebody else":  func(f *googletest.Fake) { f.SignWith = stranger },
		"no algorithm":             header("alg", "none"),
		"a symmetric algorithm":    header("alg", "HS256"),
		"a key nobody published":   header("kid", "key-9"),
		"another issuer":           claim("iss", "https://accounts.evil.example"),
		"another application":      claim("aud", "somebody-else"),
		"several audiences":        claim("aud", []string{googletest.ClientID, "somebody-else"}),
		"another authorised party": claim("azp", "somebody-else"),
		"expired":                  claim("exp", time.Now().Add(-time.Hour).Unix()),
		"no expiry":                claim("exp", nil),
		"made in the future":       claim("iat", time.Now().Add(time.Hour).Unix()),
		"another sign-in":          claim("nonce", "from an earlier flow"),
		"no nonce":                 claim("nonce", nil),
		"no subject":               claim("sub", ""),
		"a huge subject":           claim("sub", strings.Repeat("1", 256)),
		"no email":                 claim("email", ""),
		"unverified":               claim("email_verified", false),
		"unverified as a string":   claim("email_verified", "false"),
		"verified unsaid":          claim("email_verified", nil),
	} {
		t.Run(name, func(t *testing.T) {
			f := googletest.New(t)
			break_(f)
			id, err := flow(t, f.Provider(), f)
			if !errors.Is(err, google.ErrFailed) || id != (google.Identity{}) {
				t.Errorf("Exchange = %+v, %v", id, err)
			}
			if err != nil && (strings.Contains(err.Error(), "Zebedee") || strings.Contains(err.Error(), "Sam@")) {
				t.Errorf("the error says who: %v", err)
			}
		})
	}
}

func TestExchangeRefusesARefusedCodeAndAWrongVerifier(t *testing.T) {
	f := googletest.New(t)
	p, ctx := f.Provider(), context.Background()
	to, fl := p.Begin(cfg)
	code, _ := f.Approve(t, to, "108", "sam@example.com")
	wrong := fl
	wrong.Verifier = "not the verifier this flow started with, at all"
	if _, err := p.Exchange(ctx, cfg, code, wrong); !errors.Is(err, google.ErrFailed) {
		t.Errorf("a wrong verifier: %v", err)
	}
	if _, err := p.Exchange(ctx, cfg, code, fl); !errors.Is(err, google.ErrFailed) {
		t.Errorf("a spent code: %v", err)
	}
	for _, c := range []struct {
		code string
		fl   google.Flow
	}{{"", fl}, {"c", google.Flow{Nonce: "n"}}, {"c", google.Flow{Verifier: "v"}}} {
		n := f.Exchanges
		if _, err := p.Exchange(ctx, cfg, c.code, c.fl); !errors.Is(err, google.ErrFailed) || f.Exchanges != n {
			t.Errorf("an incomplete return: %v", err)
		}
	}
}

// Google changes its keys. An unknown one is fetched, but nobody can make us fetch over and over.
func TestKeys(t *testing.T) {
	f := googletest.New(t)
	p, now := f.Provider(), time.Now()
	p.Now = func() time.Time { return now }
	try := func(want error) {
		t.Helper()
		if _, err := flow(t, p, f); !errors.Is(err, want) {
			t.Errorf("flow: %v, want %v", err, want)
		}
	}
	try(nil)
	try(nil)
	if f.Fetches != 1 {
		t.Fatalf("fetched %d times", f.Fetches)
	}
	f.KeyID = "key-2"
	now = now.Add(2 * time.Minute)
	try(nil)
	if f.Fetches != 2 {
		t.Errorf("a new key: fetched %d times", f.Fetches)
	}
	f.Header = func(h map[string]any) { h["kid"] = "nobody" }
	try(google.ErrFailed)
	try(google.ErrFailed)
	if f.Fetches != 2 {
		t.Errorf("unknown keys within a minute: fetched %d times", f.Fetches)
	}
	f.Header = nil
	now = now.Add(2 * time.Hour)
	f.Claims = func(c map[string]any) { c["iat"], c["exp"] = now.Unix(), now.Add(time.Hour).Unix() }
	try(nil)
	if f.Fetches != 3 {
		t.Errorf("after an hour: fetched %d times", f.Fetches)
	}
}
