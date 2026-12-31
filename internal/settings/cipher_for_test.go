package settings_test

import (
	"bytes"
	"testing"

	"gameshed/internal/settings"
)

func TestAValueBoundToItsPlace(t *testing.T) {
	c, err := settings.NewCipher(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := c.EncryptFor("row one", "something private")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.DecryptFor("row one", stored); err != nil || got != "something private" {
		t.Errorf("DecryptFor = %q, %v", got, err)
	}
	for _, place := range []string{"row two", ""} {
		if _, err := c.DecryptFor(place, stored); err == nil {
			t.Errorf("decrypted for %q", place)
		}
	}
	if _, err := c.Decrypt(stored); err == nil {
		t.Error("decrypted with no place")
	}
}
