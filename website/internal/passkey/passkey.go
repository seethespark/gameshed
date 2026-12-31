// Package passkey is the second proof administrators give before any admin page opens
// (spec.md §4): something they have, unlocked by a finger, a face or a PIN.
//
// Adding one takes either a passkey used lately in the same browser, or a recovery code. So a
// stolen password, or a browser left signed in, isn't enough to add one's own.
package passkey

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

const (
	// ConfirmFor is how long admin pages stay open after a passkey is used.
	ConfirmFor = 12 * time.Hour
	// answerIn is how long somebody has to touch their device.
	answerIn = 5 * time.Minute
	codes    = 8
	maxKeys  = 10
)

var (
	// ErrRefused is an answer that isn't right: the wrong device, too late, or already used.
	ErrRefused = code.New("passkey.refused")
	// ErrCode is a recovery code that is wrong or already used.
	ErrCode = code.New("passkey.code")
	// ErrLabel is a passkey with no name, or a very long one.
	ErrLabel = code.New("passkey.label")
	// ErrLast is removing somebody's only passkey.
	ErrLast = code.New("passkey.last")
	// ErrTooMany is adding more than anyone needs.
	ErrTooMany = code.New("passkey.too_many")
	// ErrTaken is a passkey that has already been added.
	ErrTaken = code.New("passkey.taken")
	// ErrNotFound is a passkey, session or question that isn't there.
	ErrNotFound = code.New("passkey.not_found")
)

// Passkey is one of somebody's passkeys.
type Passkey struct {
	ID             ids.UUID
	Account        ids.UUID
	Label          string
	CredentialID   []byte
	PublicKey      []byte
	SignCount      uint32
	BackupEligible bool
	BackedUp       bool
	CreatedAt      time.Time
}

// Store keeps passkeys and recovery codes, and what each session has been asked and has proved.
type Store interface {
	InTx(ctx context.Context, fn func(context.Context) error) error

	List(ctx context.Context, account ids.UUID) ([]Passkey, error) // oldest first
	// Add is ErrTaken if the credential is already somebody's.
	Add(ctx context.Context, p Passkey) error
	SetUsed(ctx context.Context, id ids.UUID, count uint32, backedUp bool) error
	Remove(ctx context.Context, account, id ids.UUID) error

	// SetChallenge replaces what a session was last asked to sign.
	SetChallenge(ctx context.Context, session, challenge [32]byte, expires time.Time) error
	// TakeChallenge returns it once, and is ErrNotFound after that or when it is too late.
	TakeChallenge(ctx context.Context, session [32]byte, now time.Time) ([32]byte, error)
	SetConfirmed(ctx context.Context, session [32]byte, at time.Time) error
	// Confirmed is when a session last proved itself, or the zero time.
	Confirmed(ctx context.Context, session [32]byte) (time.Time, error)

	// SetCodes replaces somebody's recovery codes.
	SetCodes(ctx context.Context, account ids.UUID, hashes [][32]byte) error
	// UseCode spends one, or is ErrNotFound.
	UseCode(ctx context.Context, account ids.UUID, hash [32]byte, at time.Time) error
	CodesLeft(ctx context.Context, account ids.UUID) (int, error)

	Record(ctx context.Context, kind string, account ids.UUID, at time.Time) error
}

// Service adds and checks passkeys.
type Service struct {
	Store Store
	// Address is the site's own, from the settings. A passkey only answers to the site it was made for.
	Address func(context.Context) (string, error)
	Now     func() time.Time
	// Tell emails the owner that what gets them in has changed. Optional.
	Tell func(ctx context.Context, account ids.UUID, template string)
}

// The emails Tell is given.
const (
	MailAdded     = "passkey_added"
	MailCodesMade = "codes_made"
)

func (s *Service) tell(ctx context.Context, account ids.UUID, template string) {
	if s.Tell != nil {
		s.Tell(ctx, account, template)
	}
}

type user struct {
	id   ids.UUID
	name string
	keys []Passkey
}

func (u user) WebAuthnID() []byte          { return u.id[:] }
func (u user) WebAuthnName() string        { return u.name }
func (u user) WebAuthnDisplayName() string { return u.name }
func (u user) WebAuthnCredentials() (out []webauthn.Credential) {
	for _, k := range u.keys {
		out = append(out, webauthn.Credential{ID: k.CredentialID, PublicKey: k.PublicKey,
			Flags:         webauthn.CredentialFlags{UserPresent: true, UserVerified: true, BackupEligible: k.BackupEligible, BackupState: k.BackedUp},
			Authenticator: webauthn.Authenticator{SignCount: k.SignCount}})
	}
	return out
}

func (s *Service) party(ctx context.Context) (*webauthn.WebAuthn, error) {
	address, err := s.Address(ctx)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	return webauthn.New(&webauthn.Config{RPID: u.Hostname(), RPDisplayName: "Game Shed", RPOrigins: []string{address},
		AttestationPreference: protocol.PreferNoAttestation, // we don't ask who made the device
		AuthenticatorSelection: protocol.AuthenticatorSelection{ResidentKey: protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationRequired}})
}

func (s *Service) user(ctx context.Context, account ids.UUID, name string) (user, error) {
	keys, err := s.Store.List(ctx, account)
	return user{account, name, keys}, err
}

// ask remembers what was asked, so an answer counts once and only in this browser.
func (s *Service) ask(ctx context.Context, session string, d *webauthn.SessionData, options any) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(d.Challenge)
	if err != nil || len(raw) != 32 {
		return "", errors.New("passkey: a challenge of an unexpected size")
	}
	if err := s.Store.SetChallenge(ctx, ids.HashToken(session), [32]byte(raw), s.Now().Add(answerIn)); err != nil {
		return "", err
	}
	b, err := json.Marshal(options)
	return string(b), err
}

func (s *Service) asked(ctx context.Context, session string, u user) (webauthn.SessionData, error) {
	c, err := s.Store.TakeChallenge(ctx, ids.HashToken(session), s.Now())
	if errors.Is(err, ErrNotFound) {
		return webauthn.SessionData{}, ErrRefused
	} else if err != nil {
		return webauthn.SessionData{}, err
	}
	d := webauthn.SessionData{Challenge: base64.RawURLEncoding.EncodeToString(c[:]), UserID: u.id[:], UserVerification: protocol.VerificationRequired,
		CredParams: webauthn.CredentialParametersDefault()}
	for _, k := range u.keys {
		d.AllowedCredentialIDs = append(d.AllowedCredentialIDs, k.CredentialID)
	}
	return d, nil
}

// Confirmed reports whether a session has used a passkey lately enough for the admin pages.
func (s *Service) Confirmed(ctx context.Context, session string) (bool, error) {
	at, err := s.Store.Confirmed(ctx, ids.HashToken(session))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil && s.Now().Sub(at) < ConfirmFor, err
}

// List is somebody's passkeys.
func (s *Service) List(ctx context.Context, account ids.UUID) ([]Passkey, error) {
	return s.Store.List(ctx, account)
}

// CodesLeft is how many recovery codes somebody has.
func (s *Service) CodesLeft(ctx context.Context, account ids.UUID) (int, error) {
	return s.Store.CodesLeft(ctx, account)
}

// AskToConfirm is what the browser needs to use one of somebody's passkeys.
func (s *Service) AskToConfirm(ctx context.Context, session string, account ids.UUID) (options string, err error) {
	u, err := s.user(ctx, account, "")
	if err != nil {
		return "", err
	}
	if len(u.keys) == 0 {
		return "", ErrNotFound
	}
	w, err := s.party(ctx)
	if err != nil {
		return "", err
	}
	o, d, err := w.BeginLogin(u, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", err
	}
	return s.ask(ctx, session, d, o.Response)
}

// Confirm checks the answer and opens the admin pages to this session.
func (s *Service) Confirm(ctx context.Context, session string, account ids.UUID, answer string) error {
	u, err := s.user(ctx, account, "")
	if err != nil {
		return err
	}
	d, err := s.asked(ctx, session, u)
	if err != nil {
		return err
	}
	w, err := s.party(ctx)
	if err != nil {
		return err
	}
	refused := func() error {
		_ = s.Store.Record(ctx, "passkey_refused", account, s.Now())
		return ErrRefused
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(answer))
	if err != nil {
		return refused()
	}
	c, err := w.ValidateLogin(u, d, parsed)
	if err != nil || c.Authenticator.CloneWarning { // a count going backwards means a copied key
		return refused()
	}
	for _, k := range u.keys {
		if string(k.CredentialID) == string(c.ID) {
			return s.Store.InTx(ctx, func(ctx context.Context) error {
				if err := s.Store.SetUsed(ctx, k.ID, c.Authenticator.SignCount, c.Flags.BackupState); err != nil {
					return err
				}
				if err := s.Store.SetConfirmed(ctx, ids.HashToken(session), s.Now()); err != nil {
					return err
				}
				return s.Store.Record(ctx, "passkey_used", account, s.Now())
			})
		}
	}
	return refused()
}

// AskToAdd is what the browser needs to make a passkey.
func (s *Service) AskToAdd(ctx context.Context, session string, account ids.UUID, name string) (options string, err error) {
	u, err := s.user(ctx, account, name)
	if err != nil {
		return "", err
	}
	w, err := s.party(ctx)
	if err != nil {
		return "", err
	}
	var have []protocol.CredentialDescriptor
	for _, c := range u.WebAuthnCredentials() {
		have = append(have, c.Descriptor())
	}
	o, d, err := w.BeginRegistration(u, webauthn.WithExclusions(have))
	if err != nil {
		return "", err
	}
	return s.ask(ctx, session, d, o.Response)
}

// Add checks a new passkey and keeps it. Without a passkey used lately, it takes a recovery code.
// When it is the first, new recovery codes come back, which can't be seen again.
func (s *Service) Add(ctx context.Context, session string, account ids.UUID, label, recovery, answer string) (newCodes []string, err error) {
	if label = strings.TrimSpace(label); label == "" || len([]rune(label)) > 60 {
		return nil, ErrLabel
	}
	u, err := s.user(ctx, account, "")
	if err != nil {
		return nil, err
	}
	if len(u.keys) >= maxKeys {
		return nil, ErrTooMany
	}
	confirmed, err := s.Confirmed(ctx, session)
	if err != nil {
		return nil, err
	}
	d, err := s.asked(ctx, session, u)
	if err != nil {
		return nil, err
	}
	w, err := s.party(ctx)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(answer))
	if err != nil {
		return nil, ErrRefused
	}
	c, err := w.CreateCredential(u, d, parsed)
	if err != nil {
		return nil, ErrRefused
	}
	now := s.Now()
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if !confirmed {
			if err := s.Store.UseCode(ctx, account, hashCode(recovery), now); errors.Is(err, ErrNotFound) {
				return ErrCode
			} else if err != nil {
				return err
			}
		}
		if err := s.Store.Add(ctx, Passkey{ID: ids.NewAt(now, rand.Reader), Account: account, Label: label, CredentialID: c.ID, PublicKey: c.PublicKey,
			SignCount: c.Authenticator.SignCount, BackupEligible: c.Flags.BackupEligible, BackedUp: c.Flags.BackupState}); err != nil {
			return err
		}
		if err := s.Store.SetConfirmed(ctx, ids.HashToken(session), now); err != nil { // making it took the same proof
			return err
		}
		if len(u.keys) == 0 {
			if newCodes, err = s.setCodes(ctx, account, codes); err != nil {
				return err
			}
		}
		return s.Store.Record(ctx, "passkey_added", account, now)
	})
	if errors.Is(err, ErrCode) { // outside, so it is kept
		_ = s.Store.Record(ctx, "recovery_code_wrong", account, now)
	}
	if err != nil {
		return nil, err
	}
	s.tell(ctx, account, MailAdded)
	return newCodes, nil
}

// Remove takes away a passkey, but never the only one.
func (s *Service) Remove(ctx context.Context, account, id ids.UUID) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.Remove(ctx, account, id); err != nil {
			return err
		}
		if left, err := s.Store.List(ctx, account); err != nil {
			return err
		} else if len(left) == 0 {
			return ErrLast
		}
		return s.Store.Record(ctx, "passkey_removed", account, s.Now())
	})
}

// NewCodes replaces somebody's recovery codes.
func (s *Service) NewCodes(ctx context.Context, account ids.UUID) ([]string, error) {
	var out []string
	err := s.Store.InTx(ctx, func(ctx context.Context) (err error) {
		if out, err = s.setCodes(ctx, account, codes); err != nil {
			return err
		}
		return s.Store.Record(ctx, "recovery_codes_made", account, s.Now())
	})
	if err == nil {
		s.tell(ctx, account, MailCodesMade)
	}
	return out, err
}

// FirstCode is one code, for whoever has just been made an administrator to add their first passkey
// with. It is for somebody with no passkey: anyone else keeps the codes they have, and gets "".
func (s *Service) FirstCode(ctx context.Context, account ids.UUID) (string, error) {
	var out string
	err := s.Store.InTx(ctx, func(ctx context.Context) error {
		have, err := s.Store.List(ctx, account)
		if err != nil || len(have) > 0 {
			return err
		}
		one, err := s.setCodes(ctx, account, 1)
		if err != nil {
			return err
		}
		out = one[0]
		return s.Store.Record(ctx, "recovery_codes_made", account, s.Now())
	})
	if err == nil && out != "" {
		s.tell(ctx, account, MailCodesMade)
	}
	return out, err
}

// RescueCode is one code for anybody, in place of those they have. Only for gameshed-admin, whose user
// can already do anything: it is the way back in for an administrator who has lost everything.
func (s *Service) RescueCode(ctx context.Context, account ids.UUID) (string, error) {
	var out []string
	err := s.Store.InTx(ctx, func(ctx context.Context) (err error) {
		if out, err = s.setCodes(ctx, account, 1); err != nil {
			return err
		}
		return s.Store.Record(ctx, "recovery_codes_made", account, s.Now())
	})
	if err != nil {
		return "", err
	}
	s.tell(ctx, account, MailCodesMade)
	return out[0], nil
}

func (s *Service) setCodes(ctx context.Context, account ids.UUID, n int) ([]string, error) {
	var out []string
	var hashes [][32]byte
	for range n {
		b := make([]byte, 10)
		_, _ = rand.Read(b)
		c := strings.ToLower(base32.StdEncoding.EncodeToString(b))
		c = c[:4] + "-" + c[4:8] + "-" + c[8:12] + "-" + c[12:]
		out, hashes = append(out, c), append(hashes, hashCode(c))
	}
	return out, s.Store.SetCodes(ctx, account, hashes)
}

func hashCode(c string) [32]byte {
	c = strings.ToLower(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, strings.TrimSpace(c)))
	return ids.HashToken("recovery code " + c)
}
