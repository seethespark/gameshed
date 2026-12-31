package passkey_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/passkey"
	"gameshed/internal/passkey/mem"
	"gameshed/internal/passkey/passkeytest"
)

const host = "gameshed.fun"

type world struct {
	*passkey.Service
	t     *testing.T
	ctx   context.Context
	store *mem.Store
	now   time.Time
	who   ids.UUID
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, ctx: context.Background(), store: mem.New(), now: time.Now(), who: ids.New()}
	w.Service = &passkey.Service{Store: w.store, Now: func() time.Time { return w.now },
		Address: func(context.Context) (string, error) { return "https://" + host, nil }}
	return w
}

func (w *world) is(what string, err, want error) {
	w.t.Helper()
	if !errors.Is(err, want) {
		w.t.Errorf("%s = %v, want %v", what, err, want)
	}
}

func (w *world) add(session, code string, d *passkeytest.Device) ([]string, error) {
	w.t.Helper()
	o, err := w.AskToAdd(w.ctx, session, w.who, "Sam")
	w.is("AskToAdd", err, nil)
	return w.Add(w.ctx, session, w.who, "Phone", code, d.Make(o))
}

func (w *world) use(session string, d *passkeytest.Device) error {
	w.t.Helper()
	o, err := w.AskToConfirm(w.ctx, session, w.who)
	w.is("AskToConfirm", err, nil)
	return w.Confirm(w.ctx, session, w.who, d.Use(o))
}

func (w *world) open(session string) bool {
	w.t.Helper()
	ok, err := w.Confirmed(w.ctx, session)
	w.is("Confirmed", err, nil)
	return ok
}

// first is somebody with one passkey, added with their first code.
func (w *world) first() (*passkeytest.Device, []string) {
	w.t.Helper()
	code, err := w.FirstCode(w.ctx, w.who)
	w.is("FirstCode", err, nil)
	d := passkeytest.New(host)
	codes, err := w.add("home", code, d)
	w.is("Add", err, nil)
	return d, codes
}

func TestFirstPasskey(t *testing.T) {
	w := newWorld(t)
	_, err := w.AskToConfirm(w.ctx, "home", w.who)
	w.is("AskToConfirm with none", err, passkey.ErrNotFound)
	code, _ := w.FirstCode(w.ctx, w.who)
	d := passkeytest.New(host)
	for what, c := range map[string]string{"no code": "", "a wrong code": "aaaa-bbbb-cccc-dddd"} {
		_, err := w.add("home", c, d)
		w.is(what, err, passkey.ErrCode)
	}
	if w.open("home") {
		t.Error("a refused passkey opened the admin pages")
	}
	codes, err := w.add("home", " "+code[:4]+" "+code[5:]+" ", d) // however it was typed
	w.is("Add", err, nil)
	if len(codes) != 8 || slices.Contains(codes, code) {
		t.Errorf("new codes = %v", codes)
	}
	if !w.open("home") || w.open("elsewhere") {
		t.Error("adding a passkey opens the admin pages in that browser alone")
	}
	_, err = w.add("elsewhere", code, passkeytest.New(host))
	w.is("the first code again", err, passkey.ErrCode)
	if c, err := w.FirstCode(w.ctx, w.who); c != "" || err != nil {
		t.Errorf("FirstCode for somebody with a passkey = %q, %v", c, err)
	}
	if n, _ := w.CodesLeft(w.ctx, w.who); n != 8 {
		t.Errorf("%d codes left", n)
	}
}

func TestConfirming(t *testing.T) {
	w := newWorld(t)
	d, _ := w.first()
	d.Count = 5
	w.is("Confirm", w.use("work", d), nil)
	if !w.open("work") {
		t.Error("a passkey didn't open the admin pages")
	}
	w.now = w.now.Add(passkey.ConfirmFor)
	if w.open("work") {
		t.Error("still open after 12 hours")
	}

	stranger := passkeytest.New(host)
	w.is("somebody else's device", w.use("work", stranger), passkey.ErrRefused)
	d.Count = 6
	d.Unverified = true
	w.is("a device that didn't check who held it", w.use("work", d), passkey.ErrRefused)
	d.Unverified, d.Origin = false, "https://gameshed.example"
	w.is("an answer given to another site", w.use("work", d), passkey.ErrRefused)
	d.Origin = "https://" + host
	d.Count = 2
	w.is("a count going backwards", w.use("work", d), passkey.ErrRefused)
	d.Count = 7

	o, _ := w.AskToConfirm(w.ctx, "work", w.who)
	answer := d.Use(o)
	w.is("an answer in another browser", w.Confirm(w.ctx, "elsewhere", w.who, answer), passkey.ErrRefused)
	w.is("the answer", w.Confirm(w.ctx, "work", w.who, answer), nil)
	w.is("the answer again", w.Confirm(w.ctx, "work", w.who, answer), passkey.ErrRefused)
	d.Count = 8
	o, _ = w.AskToConfirm(w.ctx, "work", w.who)
	w.now = w.now.Add(6 * time.Minute)
	w.is("a late answer", w.Confirm(w.ctx, "work", w.who, d.Use(o)), passkey.ErrRefused)
	w.is("nonsense", w.Confirm(w.ctx, "work", w.who, "{}"), passkey.ErrRefused)
	if e := w.store.Events(); !slices.Contains(e, "passkey_used") || !slices.Contains(e, "passkey_refused") {
		t.Errorf("events = %v", e)
	}
}

func TestMorePasskeys(t *testing.T) {
	w := newWorld(t)
	d, codes := w.first()
	second := passkeytest.New(host)
	more, err := w.add("home", "", second) // this browser has just proved itself
	w.is("a second", err, nil)
	if more != nil {
		t.Error("a second passkey replaced the recovery codes")
	}
	w.now = w.now.Add(passkey.ConfirmFor)
	_, err = w.add("home", "", passkeytest.New(host))
	w.is("a third, long after", err, passkey.ErrCode)
	_, err = w.add("home", codes[3], passkeytest.New(host))
	w.is("a third with a recovery code", err, nil)
	_, err = w.add("home", codes[3], passkeytest.New(host))
	w.is("which confirmed this browser", err, nil)
	_, err = w.add("away", codes[3], passkeytest.New(host))
	w.is("the same code elsewhere", err, passkey.ErrCode)
	_, err = w.add("home", "", d)
	w.is("one already added", err, passkey.ErrTaken)

	keys, _ := w.List(w.ctx, w.who)
	w.is("Remove somebody else's", w.Remove(w.ctx, ids.New(), keys[0].ID), passkey.ErrNotFound)
	for _, k := range keys[1:] {
		w.is("Remove", w.Remove(w.ctx, w.who, k.ID), nil)
	}
	w.is("Remove the last", w.Remove(w.ctx, w.who, keys[0].ID), passkey.ErrLast)
	if keys, _ := w.List(w.ctx, w.who); len(keys) != 1 {
		t.Errorf("%d passkeys left", len(keys))
	}
	fresh, err := w.NewCodes(w.ctx, w.who)
	w.is("NewCodes", err, nil)
	_, err = w.add("away", codes[4], passkeytest.New(host))
	w.is("an old code", err, passkey.ErrCode)
	_, err = w.add("away", fresh[0], passkeytest.New(host))
	w.is("a new code", err, nil)
}

// The owner hears of a new passkey, and of new codes, but not of a try that failed.
func TestTheOwnerIsTold(t *testing.T) {
	w := newWorld(t)
	var told []string
	w.Tell = func(_ context.Context, _ ids.UUID, template string) { told = append(told, template) }
	if _, err := w.add("s", "wrong-code", passkeytest.New("https://gameshed.fun")); err == nil {
		t.Fatal("a wrong code was taken")
	}
	_, _ = w.first()
	if _, err := w.NewCodes(w.ctx, w.who); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RescueCode(w.ctx, w.who); err != nil {
		t.Fatal(err)
	}
	if c, err := w.FirstCode(w.ctx, w.who); err != nil || c != "" {
		t.Fatalf("FirstCode for somebody with a passkey = %q, %v", c, err)
	}
	want := []string{passkey.MailCodesMade, passkey.MailAdded, passkey.MailCodesMade, passkey.MailCodesMade}
	if !slices.Equal(told, want) {
		t.Errorf("told %v, want %v", told, want)
	}
}
