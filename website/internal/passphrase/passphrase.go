// Package passphrase makes up passphrases a child can read, say and type.
package passphrase

import (
	"crypto/rand"
	_ "embed"
	"math/big"
	"strings"
)

// list is ours: things a child can picture and spell, and nothing a parent would mind.
//
//go:embed words.txt
var list string

var words = strings.Fields(list)

// New returns four words such as otter-lantern-biscuit-moss. With this many words there are nearly
// a hundred billion, which is plenty where guesses are limited (package limit) and hashes slow.
func New() string {
	for {
		var picked []string
		for range 4 {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(words))))
			if err != nil {
				panic("passphrase: no randomness: " + err.Error()) // Go documents that this can't happen
			}
			picked = append(picked, words[n.Int64()])
		}
		if p := strings.Join(picked, "-"); len(p) >= 18 { // comfortably over the shortest password allowed
			return p
		}
	}
}
