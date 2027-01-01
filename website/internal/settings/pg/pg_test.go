package pg_test

import (
	"context"
	"testing"

	"gameshed/internal/actor"
	"gameshed/internal/ids"
	"gameshed/internal/pgtest"
	"gameshed/internal/settings"
	"gameshed/internal/settings/pg"
	"gameshed/internal/settings/storetest"
)

func TestStore(t *testing.T) { storetest.Run(t, pg.New(pgtest.New(t).Pool)) }

func TestReading(t *testing.T) { storetest.RunReading(t, pg.New(pgtest.New(t).Pool)) }

func TestBinding(t *testing.T) { storetest.RunBinding(t, pg.New(pgtest.New(t).Pool)) }

// The log says who changed a setting and when, and never what it was.
func TestChangesAreLoggedWithoutTheValue(t *testing.T) {
	d, ctx, who := pgtest.New(t), context.Background(), ids.New()
	s := pg.New(d.Pool)
	if err := s.InsertSetting(ctx, settings.Row{Key: "alpha", Value: []byte("one")}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(actor.With(ctx, who), "alpha", []byte("two"), "abcd"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM `+d.Schema+`_log.setting_log WHERE op = 'U' AND modified_by = $1`, who.String()).Scan(&n); err != nil || n != 1 {
		t.Errorf("logged %d changes by the actor, %v", n, err)
	}
	var kept bool
	if err := d.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = $1 AND table_name = 'setting_log' AND column_name IN ('value_encrypted', 'value_ending'))`, d.Schema+"_log").Scan(&kept); err != nil || kept {
		t.Errorf("the log keeps the value: %v, %v", kept, err)
	}
}
