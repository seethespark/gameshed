// Package google is signing in with Google, as an OpenID Connect relying party: the authorisation
// code flow with PKCE, state and nonce (specs/google-sign-in.md). It began as plinth's identity
// package, which trusted the channel to Google rather than checking the token's signature. This
// checks both.
//
// It is written on the standard library. There is one provider with fixed addresses and one
// signature algorithm, so what a library would add is a key cache and RS256 checking, which are
// short enough to read here.
package google

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/settings"
)

// The settings it needs. Until both are set, nothing offers Google.
const (
	KeyClientID     = "google_client_id"
	KeyClientSecret = "google_client_secret"
)

// Declarations declares them.
var Declarations = []settings.Declaration{
	{Key: KeyClientID, Scope: settings.ScopeWeb, Kind: settings.KindString, HasConsequence: true},
	{Key: KeyClientSecret, Scope: settings.ScopeWeb, Kind: settings.KindString, Sensitive: true},
}

// FromSettings is the registration with Google, and whether both halves of it are set.
func FromSettings(s settings.Snapshot) (Config, bool) {
	c := Config{ClientID: s.String(KeyClientID), ClientSecret: s.String(KeyClientSecret)}
	return c, c.ClientID != "" && c.ClientSecret != ""
}

// ErrFailed is a sign-in with Google that can't be trusted or finished. The reason is in the
// error for the log, and never names anybody.
var ErrFailed = code.New("google.failed")

// Config is this site's registration with Google.
type Config struct{ ClientID, ClientSecret, RedirectURL string }

// Flow is what one sign-in must remember between leaving for Google and coming back.
type Flow struct{ State, Nonce, Verifier string }

// Identity is what we take from Google: its own identifier for somebody, and an address it has
// verified. Their name and picture are never read.
type Identity struct{ Subject, Email string }

const (
	authURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL = "https://oauth2.googleapis.com/token"
	keysURL  = "https://www.googleapis.com/oauth2/v3/certs"

	skew      = 2 * time.Minute // how far our clock and Google's may differ
	keysFor   = time.Hour
	keysAgain = time.Minute // the soonest an unknown key is fetched for again
)

// Provider is Google. The zero value is the real one; one is shared, as it keeps Google's keys.
type Provider struct {
	// For tests. They aren't settings, so no deployment can be talked into trusting anybody else.
	AuthURL, TokenURL, KeysURL string
	Now                        func() time.Time

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

// Redirects aren't followed: the token request carries the client secret.
var client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func or(s, otherwise string) string {
	if s != "" {
		return s
	}
	return otherwise
}

func (p *Provider) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Begin makes a new sign-in and the address to send the browser to.
func (p *Provider) Begin(c Config) (string, Flow) {
	f := Flow{State: ids.Token(), Nonce: ids.Token(), Verifier: ids.Token()}
	challenge := sha256.Sum256([]byte(f.Verifier))
	q := url.Values{
		"client_id":             {c.ClientID},
		"redirect_uri":          {c.RedirectURL},
		"response_type":         {"code"},
		"scope":                 {"openid email"},
		"state":                 {f.State},
		"nonce":                 {f.Nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"}, // so a shared computer shows whose account is used
	}
	return or(p.AuthURL, authURL) + "?" + q.Encode(), f
}

func failed(why string, args ...any) error {
	return fmt.Errorf("%w: "+why, append([]any{ErrFailed}, args...)...)
}

// Exchange swaps the code Google sent back for who it belongs to, and checks every part of that.
func (p *Provider) Exchange(ctx context.Context, c Config, authCode string, f Flow) (Identity, error) {
	if authCode == "" || f.Verifier == "" || f.Nonce == "" {
		return Identity{}, failed("an incomplete return")
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {authCode}, "code_verifier": {f.Verifier},
		"client_id": {c.ClientID}, "client_secret": {c.ClientSecret}, "redirect_uri": {c.RedirectURL},
	}
	var reply struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(p.TokenURL, tokenURL), strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, failed("%v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, err := do(req, &reply)
	if status != http.StatusOK || err != nil {
		return Identity{}, failed("the token request answered %d %q: %v", status, reply.Error, err)
	}
	return p.verify(ctx, c, reply.IDToken, f.Nonce)
}

func do(req *http.Request, into any) (int, error) {
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, 1<<18)).Decode(into)
}

// segment reads one part of a token.
func segment(s string, into any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

func (p *Provider) verify(ctx context.Context, c Config, token, nonce string) (Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, failed("no token, or a malformed one")
	}
	var head struct {
		Algorithm string `json:"alg"`
		KeyID     string `json:"kid"`
	}
	if err := segment(parts[0], &head); err != nil || head.Algorithm != "RS256" {
		return Identity{}, failed("the token isn't signed with RS256")
	}
	key, err := p.key(ctx, head.KeyID)
	if err != nil {
		return Identity{}, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err != nil || rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		return Identity{}, failed("the signature is wrong")
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Audience string `json:"aud"` // Google sends one; a list is refused by failing to read
		Party    string `json:"azp"`
		Subject  string `json:"sub"`
		Expires  int64  `json:"exp"`
		Issued   int64  `json:"iat"`
		Nonce    string `json:"nonce"`
		Email    string `json:"email"`
		Verified any    `json:"email_verified"` // true, or "true"
	}
	if err := segment(parts[1], &claims); err != nil {
		return Identity{}, failed("the claims can't be read")
	}
	now := p.now()
	switch {
	case claims.Issuer != "https://accounts.google.com" && claims.Issuer != "accounts.google.com":
		return Identity{}, failed("the wrong issuer")
	case claims.Audience != c.ClientID || claims.Party != "" && claims.Party != c.ClientID:
		return Identity{}, failed("a token for another application")
	case !now.Before(time.Unix(claims.Expires, 0).Add(skew)):
		return Identity{}, failed("the token has expired")
	case time.Unix(claims.Issued, 0).After(now.Add(skew)):
		return Identity{}, failed("the token is from the future")
	case subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(nonce)) != 1:
		return Identity{}, failed("a token from another sign-in")
	case claims.Subject == "" || len(claims.Subject) > 255 || claims.Email == "":
		return Identity{}, failed("the token names nobody")
	case claims.Verified != true && claims.Verified != "true":
		return Identity{}, failed("the address isn't verified")
	}
	return Identity{Subject: claims.Subject, Email: claims.Email}, nil
}

// key is one of Google's public keys, from the cache or fetched.
func (p *Provider) key(ctx context.Context, id string) (*rsa.PublicKey, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k, age := p.keys[id], p.now().Sub(p.fetched)
	if k != nil && age < keysFor {
		return k, nil
	}
	if age >= keysAgain {
		keys, err := p.fetch(ctx)
		if err == nil {
			p.keys, p.fetched = keys, p.now()
			k = keys[id]
		} else if k == nil { // an old key we know is better than none
			return nil, failed("fetching the keys: %v", err)
		}
	}
	if k == nil {
		return nil, failed("signed with a key Google hasn't published")
	}
	return k, nil
}

func (p *Provider) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, or(p.KeysURL, keysURL), nil)
	if err != nil {
		return nil, err
	}
	var set struct {
		Keys []struct {
			Type string `json:"kty"`
			ID   string `json:"kid"`
			N    string `json:"n"`
			E    string `json:"e"`
		} `json:"keys"`
	}
	if status, err := do(req, &set); err != nil || status != http.StatusOK {
		return nil, fmt.Errorf("answered %d: %v", status, err)
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if k.Type != "RSA" || err1 != nil || err2 != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
			continue
		}
		out[k.ID] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no usable keys")
	}
	return out, nil
}
