package settings_test

import (
	"testing"

	"gameshed/internal/settings/mem"
	"gameshed/internal/settings/storetest"
)

func TestReading(t *testing.T) { storetest.RunReading(t, mem.New()) }

// A rollback to the code before GS48 must read what this code saves: it writes the old form.
func TestSavingIsStillAsBefore(t *testing.T) {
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
		if _, err := cipherOf(t).Decrypt(r.Value); err != nil {
			t.Errorf("%s can't be read the old way: %v", r.Key, err)
		}
	}
}
