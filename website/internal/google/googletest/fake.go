// Package googletest is a pretend Google for tests: an authorisation step, a token endpoint and a
// set of keys, with real RS256 signatures. No test talks to Google.
package googletest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"gameshed/internal/google"
)

// The client registered with it.
const (
	ClientID     = "test-client.apps.googleusercontent.com"
	ClientSecret = "test-client-secret"
)

// Fake is the pretend Google. Change its fields before an exchange to make one go wrong.
type Fake struct {
	URL string

	// Claims, if set, has the last word on what an ID token says.
	Claims func(map[string]any)
	// Header does the same for its header.
	Header func(map[string]any)
	// KeyID names the key in use. SignWith signs with another one than is published.
	KeyID    string
	SignWith *rsa.PrivateKey

	Fetches   int // of the keys
	Exchanges int

	mu    sync.Mutex
	key   *rsa.PrivateKey
	codes map[string]grant
}

type grant struct {
	query          url.Values
	subject, email string
}

var (
	once   sync.Once
	shared *rsa.PrivateKey
)

// Key makes one RSA key and hands it out again, as making them is slow.
func Key() *rsa.PrivateKey {
	once.Do(func() { shared, _ = rsa.GenerateKey(rand.Reader, 2048) })
	return shared
}

// New starts one, stopped when the test ends.
func New(t *testing.T) *Fake {
	f := &Fake{KeyID: "key-1", key: Key(), codes: map[string]grant{}}
	s := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(s.Close)
	f.URL = s.URL
	return f
}

// Provider is a relying party pointed at this fake.
func (f *Fake) Provider() *google.Provider {
	return &google.Provider{AuthURL: f.URL + "/auth", TokenURL: f.URL + "/token", KeysURL: f.URL + "/certs"}
}

// Approve is a person agreeing at Google: given the address the browser was sent to, it says what
// Google would send back.
func (f *Fake) Approve(t *testing.T, sentTo, subject, email string) (code, state string) {
	t.Helper()
	u, err := url.Parse(sentTo)
	if err != nil || u.Path != "/auth" {
		t.Fatalf("not sent to Google: %q", sentTo)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	code = "code-" + strconv.Itoa(len(f.codes)+1)
	f.codes[code] = grant{u.Query(), subject, email}
	return code, u.Query().Get("state")
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/certs":
		f.Fetches++
		pub := f.key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": f.KeyID,
			"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	case "/token":
		f.Exchanges++
		g, ok := f.codes[r.PostFormValue("code")]
		delete(f.codes, r.PostFormValue("code")) // a code works once
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !ok || r.PostFormValue("client_id") != ClientID || r.PostFormValue("client_secret") != ClientSecret ||
			r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("redirect_uri") != g.query.Get("redirect_uri") ||
			g.query.Get("code_challenge_method") != "S256" || b64(sum[:]) != g.query.Get("code_challenge") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		claims := map[string]any{
			"iss": "https://accounts.google.com", "aud": ClientID, "azp": ClientID, "sub": g.subject,
			"email": g.email, "email_verified": true, "nonce": g.query.Get("nonce"),
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
			// Real Google sends these only for the profile scope. They are here to prove they go nowhere.
			"name": "Zebedee Realname", "picture": "https://lh3.googleusercontent.com/zebedee",
		}
		if f.Claims != nil {
			f.Claims(claims)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": f.sign(claims), "access_token": "unused"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *Fake) sign(claims map[string]any) string {
	header := map[string]any{"alg": "RS256", "typ": "JWT", "kid": f.KeyID}
	if f.Header != nil {
		f.Header(header)
	}
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	signed := b64(h) + "." + b64(c)
	key := f.key
	if f.SignWith != nil {
		key = f.SignWith
	}
	sum := sha256.Sum256([]byte(signed))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	return signed + "." + b64(sig)
}
