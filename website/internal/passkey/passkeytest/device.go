// Package passkeytest is a pretend security key: it answers as a real one would, with real
// signatures, so tests go through the real checks.
package passkeytest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
)

// Device holds one passkey.
type Device struct {
	Origin     string // the site the browser says it is on
	RPID       string
	Count      uint32
	Unverified bool // answers without checking who is holding it

	id  []byte
	key *ecdsa.PrivateKey
}

// New is a device for https://<host>.
func New(host string) *Device {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &Device{Origin: "https://" + host, RPID: host, id: id, key: k}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func challenge(options string) string {
	var o struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal([]byte(options), &o); err != nil {
		panic(err)
	}
	return o.Challenge
}

func (d *Device) client(kind, options string) []byte {
	b, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge(options), "origin": d.Origin, "crossOrigin": false})
	return b
}

func (d *Device) data(flags byte) []byte {
	h := sha256.Sum256([]byte(d.RPID))
	flags |= 0x01 // somebody is there
	if !d.Unverified {
		flags |= 0x04 // and it is them
	}
	return binary.BigEndian.AppendUint32(append(h[:], flags), d.Count)
}

func answer(id []byte, response map[string]string) string {
	b, _ := json.Marshal(map[string]any{"id": b64(id), "rawId": b64(id), "type": "public-key", "clientExtensionResults": map[string]any{}, "response": response})
	return string(b)
}

// Make answers a request for a new passkey.
func (d *Device) Make(options string) string {
	pub, _ := d.key.PublicKey.Bytes() // 4, x, y
	auth := append(d.data(0x40), make([]byte, 16)...)
	auth = append(binary.BigEndian.AppendUint16(auth, uint16(len(d.id))), d.id...)
	auth = append(auth, 0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21, 0x58, 0x20) // the public key, in CBOR
	auth = append(append(append(auth, pub[1:33]...), 0x22, 0x58, 0x20), pub[33:]...)
	obj := []byte("\xa3\x63fmt\x64none\x67attStmt\xa0\x68authData\x59")
	obj = append(binary.BigEndian.AppendUint16(obj, uint16(len(auth))), auth...)
	return answer(d.id, map[string]string{"clientDataJSON": b64(d.client("webauthn.create", options)), "attestationObject": b64(obj)})
}

// Use answers a request to sign with the passkey.
func (d *Device) Use(options string) string {
	auth, client := d.data(0), d.client("webauthn.get", options)
	ch := sha256.Sum256(client)
	h := sha256.Sum256(append(append([]byte{}, auth...), ch[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, d.key, h[:])
	if err != nil {
		panic(err)
	}
	return answer(d.id, map[string]string{"clientDataJSON": b64(client), "authenticatorData": b64(auth), "signature": b64(sig)})
}
