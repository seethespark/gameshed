package password

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	const breached, unlucky = "correct horse battery", "a zero-count padding line"
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		suffix := func(p string) string { s := sha1.Sum([]byte(p)); return strings.ToUpper(hex.EncodeToString(s[:]))[5:] }
		w.Write([]byte(suffix(breached) + ":3\r\n" + suffix(unlucky) + ":0\r\n"))
	}))
	defer srv.Close()
	c := Checker{URL: srv.URL + "/"}
	for p, want := range map[string]error{
		"7 chars":                    ErrTooShort,
		"üñïçödé":                    ErrTooShort, // seven characters, more bytes
		"üñïçödéß":                   nil,         // eight
		"password1":                  ErrKnown,    // short enough now to need the longer list
		"Football":                   ErrKnown,
		"iloveyou":                   ErrKnown,
		"kettle94":                   nil,
		breached:                     ErrKnown,
		unlucky:                      nil,
		"PasswordPassword":           ErrKnown,
		"aaaaaaaaaaaaaaaaaaaa":       ErrKnown,
		"abcabcabcabcabcab":          ErrKnown,
		"123456789987654321":         ErrKnown, // on the built-in list
		"Someone@Example.com":        ErrKnown, // their own address
		"purple kettle on the third": nil,
	} {
		if err := c.Check(context.Background(), p, "someone@example.com"); !errors.Is(err, want) || (want == nil) != (err == nil) {
			t.Errorf("Check(%q) = %v, want %v", p, err, want)
		}
	}
	for _, path := range asked {
		if len(path) != 6 {
			t.Errorf("sent %q: only five characters of the hash may leave", path)
		}
	}
	srv.Close()
	if err := c.Check(context.Background(), breached); err != nil {
		t.Errorf("with the service down = %v, want the built-in list alone", err)
	}
}
