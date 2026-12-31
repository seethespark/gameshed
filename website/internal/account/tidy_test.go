package account_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/ids"
	outbound "gameshed/internal/mail"
	"gameshed/internal/pgtest"
)

const day = 24 * time.Hour

// onBoth runs a test against both stores. Postgres is skipped without a database.
func onBoth(t *testing.T, test func(t *testing.T, w *world)) {
	t.Run("mem", func(t *testing.T) { test(t, newWorld(t)) })
	t.Run("postgres", func(t *testing.T) {
		d := pgtest.New(t)
		test(t, newWorldOn(t, accounts.New(d.Pool), func(id ids.UUID) {
			role := ids.New()
			for _, q := range []string{
				`INSERT INTO role (role_id, name) VALUES ($1, 'Keeper')`,
				`INSERT INTO account_role (account_id, role_id) VALUES ($2, $1)`,
			} {
				args := []any{role, id}
				if q[len(q)-len("'Keeper')"):] == "'Keeper')" {
					args = args[:1]
				}
				if _, err := d.Pool.Exec(context.Background(), q, args...); err != nil {
					t.Fatal(err)
				}
			}
		}))
	})
}

func never() bool { return false }

func (w *world) gone(a account.Account) bool {
	w.t.Helper()
	_, err := w.store.Account(w.ctx, a.ID)
	if err != nil && !errors.Is(err, account.ErrNotFound) {
		w.t.Fatal(err)
	}
	return err != nil
}

// tidy runs the account rules as the daily job does, and returns how many were warned and deleted.
func (w *world) tidy() (warned, deleted int) {
	w.t.Helper()
	deleted, err := w.DeleteUnused(w.ctx, 50, never)
	w.is("DeleteUnused", err, nil)
	warned, _, err = w.WarnUnused(w.ctx, account.MailUnused, 50, never)
	w.is("WarnUnused", err, nil)
	return warned, deleted
}

func (w *world) later(days int) { w.now = w.now.Add(time.Duration(days) * day) }

func TestUnconfirmedAccountsGoAfterSevenDays(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		sam, _ := w.joined()
		w.is("Join", w.Join(w.ctx, "typo@example.com", good, "Typo"), nil)
		w.later(6)
		if n, err := w.DeleteUnconfirmed(w.ctx, 50, never); err != nil || n != 0 {
			t.Errorf("after 6 days: %d, %v", n, err)
		}
		w.later(2)
		if n, err := w.DeleteUnconfirmed(w.ctx, 50, func() bool { return true }); err != nil || n != 0 {
			t.Errorf("told to stop: %d, %v", n, err)
		}
		if n, err := w.DeleteUnconfirmed(w.ctx, 50, never); err != nil || n != 1 {
			t.Errorf("after 8 days: %d, %v", n, err)
		}
		if n, _ := w.DeleteUnconfirmed(w.ctx, 50, never); n != 0 {
			t.Errorf("a second run deleted %d", n)
		}
		if w.gone(sam) {
			t.Error("a confirmed account went")
		}
		_, err := w.store.MethodByEmail(w.ctx, "typo@example.com")
		w.is("the unconfirmed address", err, account.ErrNotFound)
	})
}

func TestAnUnusedAccountIsWarnedAndThenDeleted(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		sam, _ := w.joined()
		w.later(330)
		if warned, deleted := w.tidy(); warned+deleted != 0 {
			t.Errorf("after 330 days: warned %d, deleted %d", warned, deleted)
		}
		w.later(6) // 336
		if warned, deleted := w.tidy(); warned != 1 || deleted != 0 {
			t.Fatalf("after 336 days: warned %d, deleted %d", warned, deleted)
		}
		if m, _ := w.post.last(t); m.template != account.MailUnused || m.to != addr || m.link != "/sign-in" {
			t.Errorf("the warning = %+v", m)
		}
		sent := len(*w.post)
		if warned, _ := w.tidy(); warned != 0 || len(*w.post) != sent {
			t.Error("warned twice")
		}
		w.later(28) // 364: warned 28 days ago, not yet a year
		if _, deleted := w.tidy(); deleted != 0 || w.gone(sam) {
			t.Fatal("deleted before a year")
		}
		w.later(2) // 366
		if _, deleted := w.tidy(); deleted != 1 || !w.gone(sam) {
			t.Errorf("after a year: deleted %d", deleted)
		}
		if _, deleted := w.tidy(); deleted != 0 {
			t.Error("deleted twice")
		}
	})
}

// However late the job starts, nobody goes without 14 days' notice.
func TestNobodyIsDeletedWithoutTwoWeeksNotice(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		sam, _ := w.joined()
		w.later(800)
		if warned, deleted := w.tidy(); warned != 1 || deleted != 0 || w.gone(sam) {
			t.Fatalf("first run, long overdue: warned %d, deleted %d", warned, deleted)
		}
		w.later(13)
		if _, deleted := w.tidy(); deleted != 0 {
			t.Fatal("deleted 13 days after the warning")
		}
		w.later(2)
		if _, deleted := w.tidy(); deleted != 1 {
			t.Errorf("15 days after: %d", deleted)
		}
	})
}

type brokenPost struct{}

func (brokenPost) Send(context.Context, string, string, ids.UUID, string) error {
	return outbound.ErrNotSent
}

func TestAWarningThatDoesNotGoDoesNotCount(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		sam, _ := w.joined()
		w.later(340)
		good := w.Mail
		w.Mail = brokenPost{}
		warned, failed, err := w.WarnUnused(w.ctx, account.MailUnused, 50, never)
		if err != nil || warned != 0 || failed != 1 {
			t.Fatalf("WarnUnused = %d, %d, %v", warned, failed, err)
		}
		w.later(40)
		if n, _ := w.DeleteUnused(w.ctx, 50, never); n != 0 || w.gone(sam) {
			t.Fatal("deleted without a warning")
		}
		w.Mail = good
		if warned, _ := w.tidy(); warned != 1 {
			t.Error("not tried again")
		}
	})
}

func TestComingBackStartsAgain(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		sam, _ := w.joined()
		w.later(340)
		w.tidy()
		w.later(5)
		ses, err := w.SignIn(w.ctx, addr, good)
		w.is("SignIn", err, nil)
		w.later(340) // away again, with a warning from last time
		if warned, deleted := w.tidy(); deleted != 0 || warned != 1 {
			t.Errorf("warned %d, deleted %d: an old warning must not count", warned, deleted)
		}
		w.later(30)
		if _, deleted := w.tidy(); deleted != 1 || !w.gone(sam) {
			t.Error("and then it goes")
		}
		_, err = w.Who(w.ctx, ses)
		w.is("their session", err, account.ErrSignedOut)
	})
}

func TestAFamilyGoesTogether(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum := w.person("mum@example.com")
		dad := w.person("dad@example.com")
		newt, pass, _ := w.kid(mum, "newt")
		link, err := w.Invite(w.ctx, mum.ID, good)
		w.is("Invite", err, nil)
		w.is("Accept", w.Accept(w.ctx, dad.ID, secret(link), true), nil)

		w.later(300)
		_, err = w.SignIn(w.ctx, "newt", pass) // only the child
		w.is("the child signs in", err, nil)
		w.later(100)
		if warned, deleted := w.tidy(); warned+deleted != 0 {
			t.Fatalf("a child who plays keeps the family: warned %d, deleted %d", warned, deleted)
		}
		w.later(240)
		sent := len(*w.post)
		if warned, _ := w.tidy(); warned != 2 || len(*w.post) != sent+2 {
			t.Fatalf("warned %d: both adults, and no child has an address", warned)
		}
		w.later(31)
		if _, deleted := w.tidy(); deleted != 3 || !w.gone(mum) || !w.gone(dad) || !w.gone(newt) {
			t.Errorf("deleted %d of the family", deleted)
		}
		_, err = w.Family(w.ctx, mum.ID)
		w.is("the family", err, account.ErrNotFound)
	})
}

func TestSomebodyWithARoleIsNeverDeletedForBeingUnused(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum := w.person("mum@example.com")
		newt, _, _ := w.kid(mum, "newt")
		w.hold(mum.ID)
		w.later(900)
		if warned, deleted := w.tidy(); warned+deleted != 0 {
			t.Errorf("warned %d, deleted %d", warned, deleted)
		}
		// Even if a warning was already there when they were given the role.
		for _, a := range []account.Account{mum, newt} {
			w.is("Warn", w.store.Warn(w.ctx, a.ID, w.now.Add(-20*day)), nil)
		}
		if _, deleted := w.tidy(); deleted != 0 || w.gone(mum) || w.gone(newt) {
			t.Error("an administrator's family went")
		}
	})
}

// Somebody came back, or was given a role, between being picked and being deleted.
func TestAHouseholdIsCheckedAgainAsItIsDeleted(t *testing.T) {
	now := time.Now()
	warned := now.Add(-20 * day)
	due := func() account.Household {
		return account.Household{LastUsed: now.Add(-400 * day), Members: []account.Resident{{Warned: &warned}, {Warned: &warned, Child: true}}}
	}
	if !due().Due(now) {
		t.Fatal("this household is due")
	}
	recently := now.Add(-13 * day)
	for name, change := range map[string]func(*account.Household){
		"used":                       func(h *account.Household) { h.LastUsed = now.Add(-364 * day) },
		"a role":                     func(h *account.Household) { h.Members[0].Exempt = true },
		"not everybody told":         func(h *account.Household) { h.Members[1].Warned = nil },
		"told before they last came": func(h *account.Household) { before := now.Add(-500 * day); h.Members[0].Warned = &before },
		"told too recently":          func(h *account.Household) { h.Members[1].Warned = &recently },
		"nobody left in it":          func(h *account.Household) { h.Members = nil },
	} {
		h := due()
		change(&h)
		if h.Due(now) {
			t.Errorf("%s: still due", name)
		}
	}
}
