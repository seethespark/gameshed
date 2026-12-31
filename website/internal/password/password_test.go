package password

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"gameshed/internal/code"
)

func TestHashAndVerify(t *testing.T) {
	const pw = "correct horse battery staple"
	hash, err := Hash(pw)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Errorf("hash is not in PHC format: %s", hash)
	}
	if strings.Contains(hash, pw) {
		t.Error("hash contains the plaintext password")
	}

	ok, err := Verify(pw, hash)
	if err != nil || !ok {
		t.Errorf("Verify(correct) = %v, %v; want true, nil", ok, err)
	}
	ok, err = Verify("correct horse battery stapl", hash)
	if err != nil || ok {
		t.Errorf("Verify(wrong) = %v, %v; want false, nil", ok, err)
	}
}

func TestHashIsSaltedPerCall(t *testing.T) {
	a, _ := Hash("a very long password")
	b, _ := Hash("a very long password")
	if a == b {
		t.Error("identical passwords produced identical hashes; salt is not random")
	}
}

func TestHashRejectsShortPassword(t *testing.T) {
	_, err := Hash(strings.Repeat("a", MinLength-1))
	var ce *code.Error
	if !errors.Is(err, ErrTooShort) || !errors.As(err, &ce) || ce.Params["min"] != "8" {
		t.Errorf("error = %v, want ErrTooShort carrying min 8", err)
	}
	if _, err := Hash(strings.Repeat("a", MinLength)); err != nil {
		t.Errorf("password of exactly the minimum length was rejected: %v", err)
	}
}

// The value, not just the rule. The words on the page and the list of common passwords go with it, so
// a change here has to be deliberate.
func TestMinLengthIsEight(t *testing.T) {
	if MinLength != 8 {
		t.Errorf("MinLength = %d; if that is intended, change members.new_password.why and make common.txt again", MinLength)
	}
	short := 0
	for p := range commonSet() {
		if len([]rune(p)) == MinLength {
			short++
		}
	}
	if short < 1000 {
		t.Errorf("common.txt has %d passwords of the shortest length allowed, so it was made for a longer one", short)
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	for _, bad := range []string{
		"", "not-a-hash", "$argon2id$", "$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=99$m=65536,t=3,p=4$c2FsdA$aGFzaA",
		"$argon2id$v=19$bogus$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=4$!!!$aGFzaA",
	} {
		if _, err := Verify("whatever", bad); err == nil {
			t.Errorf("Verify(%q) returned no error", bad)
		}
	}
}

// Argon2id reserves 64 MiB per operation and an unauthenticated login causes
// one whether or not the address exists, so without a bound N simultaneous
// requests reserve 64N MiB — the cost parameters that make a stored password
// expensive to attack making the endpoint that verifies it cheap to exhaust.
func TestConcurrentHashingIsBounded(t *testing.T) {
	hashes.peak.Store(0)

	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Hash("a-long-enough-password"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if peak := hashes.peak.Load(); peak > MaxConcurrentHashes {
		t.Errorf("peak concurrent hashes = %d, want at most %d", peak, MaxConcurrentHashes)
	}
	// The half that gives the test teeth. Comparing the peak only against the
	// constant is self-referential — raise the constant and the assertion
	// relaxes with it, so it holds for any bound at all, including none. With
	// 32 callers and a working gate the slots are saturated, so the peak must
	// *reach* the bound as well as not exceed it. That fails if the gate is
	// removed (the peak stays 0), if it never binds, and if the bound is
	// raised past what the callers here can fill.
	if peak := hashes.peak.Load(); peak < MaxConcurrentHashes {
		t.Errorf("peak concurrent hashes = %d with 32 callers, want %d; "+
			"the bound never bound", peak, MaxConcurrentHashes)
	}
}

// Read back off a stored hash, so this checks what is really written.
func TestHashCostIsTheProductionFactor(t *testing.T) {
	encoded, err := Hash("a sufficiently long password")
	if err != nil {
		t.Fatal(err)
	}
	got, _, _, err := decodeHash(encoded)
	if err != nil || got.memoryKiB != 64*1024 || got.iterations != 3 || got.parallelism != 1 {
		t.Errorf("stored hash at %+v, %v; want 64 MiB, 3 passes and 1 thread", got, err)
	}
}

// A corrupt stored hash is ErrInvalidHash, never a panic, and never a hash that verifies anything.
// argon2.IDKey panics on t < 1, p < 1, m < 8p and a zero key length, and tries to allocate whatever
// m says, so every parameter is checked before it is used.
func TestVerifyRefusesCorruptParameters(t *testing.T) {
	const salt, digest = "c2FsdHNhbHRzYWx0c2FsdA", "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U"
	for name, h := range map[string]string{
		"no passes":        "$argon2id$v=19$m=65536,t=0,p=1$" + salt + "$" + digest,
		"no threads":       "$argon2id$v=19$m=65536,t=3,p=0$" + salt + "$" + digest,
		"too little mem":   "$argon2id$v=19$m=7,t=3,p=1$" + salt + "$" + digest,
		"mem below 8p":     "$argon2id$v=19$m=16,t=3,p=4$" + salt + "$" + digest,
		"absurd memory":    "$argon2id$v=19$m=4294967295,t=3,p=1$" + salt + "$" + digest,
		"absurd passes":    "$argon2id$v=19$m=65536,t=4294967295,p=1$" + salt + "$" + digest,
		"an empty digest":  "$argon2id$v=19$m=65536,t=3,p=1$" + salt + "$",
		"an empty salt":    "$argon2id$v=19$m=65536,t=3,p=1$$" + digest,
		"a short digest":   "$argon2id$v=19$m=65536,t=3,p=1$" + salt + "$a2V5",
		"a short salt":     "$argon2id$v=19$m=65536,t=3,p=1$c2FsdA$" + digest,
		"trailing params":  "$argon2id$v=19$m=65536,t=3,p=1,x=2$" + salt + "$" + digest,
		"a padded version": "$argon2id$v=19x$m=65536,t=3,p=1$" + salt + "$" + digest,
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panicked: %v", name, r)
				}
			}()
			ok, err := Verify("whatever", h)
			if ok || !errors.Is(err, ErrInvalidHash) {
				t.Errorf("%s: Verify = %v, %v; want false, ErrInvalidHash", name, ok, err)
			}
		}()
	}
	if live := hashes.live.Load(); live != 0 {
		t.Errorf("%d gate slots held after refusing corrupt hashes", live)
	}
}

// Every error the hashing path returns is a code, including the one crypto/rand practically never
// produces.
func TestASaltFailureIsACode(t *testing.T) {
	defer func(r func([]byte) (int, error)) { randRead = r }(randRead)
	randRead = func([]byte) (int, error) { return 0, errors.New("the entropy source is gone") }
	_, err := Hash("a sufficiently long password")
	var ce *code.Error
	if !errors.As(err, &ce) || !errors.Is(err, ErrHashUnavailable) {
		t.Fatalf("a salt failure = %v, want ErrHashUnavailable", err)
	}
	if live := hashes.live.Load(); live != 0 {
		t.Errorf("a failed hash held a gate slot")
	}
}
