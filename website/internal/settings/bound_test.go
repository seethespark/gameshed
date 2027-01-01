package settings_test

import (
	"testing"

	"gameshed/internal/settings"

	"gameshed/internal/settings/mem"
	"gameshed/internal/settings/storetest"
)

func TestReading(t *testing.T) { storetest.RunReading(t, mem.New()) }

func TestBinding(t *testing.T) { storetest.RunBinding(t, mem.New()) }

// Every value that is saved, a new default included, is bound to its name.
func TestSavingBinds(t *testing.T) {
	l, st, _ := live(t)
	if _, err := l.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Set(bg, kFrom, "sam@example.com"); err != nil {
		t.Fatal(err)
	}
	rows, err := st.Settings(bg)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := cipherOf(t).DecryptFor(settings.Bound(r.Key), r.Value); err != nil {
			t.Errorf("%s isn't bound to its name: %v", r.Key, err)
		}
	}
}
