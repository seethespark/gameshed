package ticket

import (
	"bytes"
	"crypto/ed25519"
	"testing"
	"time"
)

// Test 12: no bytes break the checker, and nothing unsigned gets through.
func FuzzVerify(f *testing.F) {
	key := ed25519.NewKeyFromSeed([]byte(testSeed))
	good, err := Sign(key, Claims{Seats: 2, Keep: 60, Expires: now, Game: "g", Nickname: "n"})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(good)
	f.Add(good[:len(good)-1])
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := Verify(key.Public().(ed25519.PublicKey), b, time.Unix(now, 0))
		if err != nil {
			return
		}
		if again, err := Sign(key, c); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted something this key did not sign")
		}
	})
}

// The signed part is read on its own, so that the fuzzer can get past the signature.
func FuzzParse(f *testing.F) {
	f.Add(Append(nil, Claims{Seats: 2, Game: "g", Nickname: "n"}))
	f.Fuzz(func(t *testing.T, body []byte) {
		if c, ok := parse(body); ok && !bytes.Equal(Append(nil, c), body) {
			t.Fatal("read other than written")
		}
	})
}

func TestPublicKeySpellings(t *testing.T) {
	const want = "9d325e5595bcd5d78335017b9a03a721541fdfccac1350bfbfb2627900099322"
	for _, s := range []string{want, "nTJeVZW81deDNQF7mgOnIVQf38ysE1C_v7JieQAJkyI", "nTJeVZW81deDNQF7mgOnIVQf38ysE1C/v7JieQAJkyI=", " nTJeVZW81deDNQF7mgOnIVQf38ysE1C_v7JieQAJkyI\n"} {
		if key, err := ParsePublicKey(s); err != nil || len(key) != 32 || key[0] != 0x9d {
			t.Error(s, err)
		}
	}
	for _, s := range []string{"", "abc", want + "00"} {
		if _, err := ParsePublicKey(s); err == nil {
			t.Error(s, "was accepted")
		}
	}
}

// A length byte of 255 once crashed the reader.
func TestALengthOf255(t *testing.T) {
	body := append(Append(nil, Claims{Seats: 2})[:fixed], 255)
	if _, ok := parse(append(body, make([]byte, 300)...)); ok {
		t.Error("accepted")
	}
}
