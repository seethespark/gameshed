// Package pg is the Postgres insights.Store and insights.Source.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/insights"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var (
	_ insights.Store  = (*Store)(nil)
	_ insights.Source = (*Store)(nil)
)

func (s *Store) tx(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	return db.Run(ctx, s.pool, fn)
}

func (s *Store) exec(ctx context.Context, q string, args ...any) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, q, args...)
		return err
	})
}

func (s *Store) Add(ctx context.Context, t insights.Token) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE insights_token SET revoked_at = $2 WHERE agent_name = $1 AND revoked_at IS NULL`, t.Agent, t.Made); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO insights_token (insights_token_id, agent_name, token_hash, made_by_account_id, made_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			t.ID, t.Agent, t.Hash[:], t.MadeBy, t.Made, t.Expires)
		return err
	})
}

const fields = `t.insights_token_id, t.agent_name, t.token_hash, t.made_by_account_id, t.made_at, t.expires_at, t.revoked_at`

func scan(t *insights.Token, hash *[]byte) []any {
	return []any{&t.ID, &t.Agent, hash, &t.MadeBy, &t.Made, &t.Expires, &t.Revoked}
}

func (s *Store) ByHash(ctx context.Context, hash [32]byte) (t insights.Token, err error) {
	var h []byte
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT `+fields+` FROM insights_token AS t WHERE t.token_hash = $1`, hash[:]).Scan(scan(&t, &h)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return insights.Token{}, insights.ErrNotFound
	}
	copy(t.Hash[:], h)
	return t, err
}

func (s *Store) Tokens(ctx context.Context) ([]insights.Token, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT `+fields+`, coalesce(a.nickname, ''),
		  (SELECT max(c.called_at) FROM insights_call AS c WHERE c.insights_token_id = t.insights_token_id AND c.status <> 401)
		FROM insights_token AS t LEFT JOIN account AS a ON a.account_id = t.made_by_account_id
		ORDER BY t.made_at DESC, t.insights_token_id DESC LIMIT 100`)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (t insights.Token, err error) {
		var h []byte
		err = r.Scan(append(scan(&t, &h), &t.MadeByName, &t.LastUsed)...)
		copy(t.Hash[:], h)
		return t, err
	})
}

func (s *Store) Revoke(ctx context.Context, id ids.UUID, at time.Time) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE insights_token SET revoked_at = $2 WHERE insights_token_id = $1 AND revoked_at IS NULL`, id, at)
		if err == nil && tag.RowsAffected() == 0 {
			return insights.ErrNotFound
		}
		return err
	})
}

func (s *Store) Record(ctx context.Context, c insights.Call) error {
	var token *ids.UUID
	if !c.Token.IsZero() {
		token = &c.Token
	}
	return s.exec(ctx, `INSERT INTO insights_call (insights_token_id, endpoint, status, called_at) VALUES ($1, $2, $3, $4)`, token, c.Endpoint, c.Status, c.At)
}

func (s *Store) Deployed(ctx context.Context, d insights.Deploy) error {
	return s.exec(ctx, `INSERT INTO deployment (build, committed_at, first_seen_at) VALUES ($1, $2, $3) ON CONFLICT (build) DO NOTHING`,
		d.Build, d.Committed, d.FirstSeen)
}

func (s *Store) Deploys(ctx context.Context, from, to time.Time, limit int) ([]insights.Deploy, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT build, committed_at, first_seen_at FROM deployment
		WHERE first_seen_at >= $1 AND first_seen_at < $2 ORDER BY first_seen_at DESC, build LIMIT $3`, from, to, limit)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (d insights.Deploy, err error) {
		return d, r.Scan(&d.Build, &d.Committed, &d.FirstSeen)
	})
}

// uk is the UK day a time falls on.
func uk(column string) string { return `(` + column + ` AT TIME ZONE 'Europe/London')::date` }

// events gives each thing that happened as (what, when, who). who is null where nobody is known.
var events = `
	SELECT kind AS event, ` + uk("occurred_at") + ` AS day, account_id AS who FROM sign_in_event
	UNION ALL SELECT 'family_made', ` + uk("created_at") + `, NULL FROM player_group WHERE kind = 'family'
	UNION ALL SELECT 'concern_raised', ` + uk("raised_at") + `, raised_by_account_id FROM concern
	UNION ALL SELECT 'concern_resolved', ` + uk("resolved_at") + `, NULL FROM concern WHERE resolved_at IS NOT NULL
	UNION ALL SELECT 'rooms_made', ` + uk("created_at") + `, created_by_account_id FROM multiplayer_room
	UNION ALL SELECT 'rooms_finished', ` + uk("finished_at") + `, created_by_account_id FROM multiplayer_room WHERE finished_at IS NOT NULL`

func (s *Store) Events(ctx context.Context, from, to time.Time) ([]insights.Count, error) {
	// People: the different accounts, and each time without one counted as another.
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT day, event, count(*), count(DISTINCT who) + count(*) FILTER (WHERE who IS NULL)
		  FROM (`+events+`) AS e WHERE day >= $1 AND day < $2 GROUP BY day, event
		UNION ALL SELECT counted_on, event_name, occurrence_count, occurrence_count FROM event_count WHERE counted_on >= $1 AND counted_on < $2`, from, to)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (c insights.Count, err error) {
		return c, r.Scan(&c.Day, &c.Event, &c.Count, &c.People)
	})
}

func (s *Store) Plays(ctx context.Context, from, to time.Time) ([]insights.Plays, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT p.visited_on, g.folder, count(*),
		  coalesce(array_agg(p.ready_milliseconds) FILTER (WHERE p.ready_milliseconds IS NOT NULL), '{}')
		FROM play_visit AS p JOIN game AS g USING (game_id) WHERE p.visited_on >= $1 AND p.visited_on < $2 GROUP BY 1, 2`, from, to)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p insights.Plays, err error) {
		return p, r.Scan(&p.Day, &p.Game, &p.Visits, &p.Ready)
	})
}

// mostGiven bounds what one call reads.
const mostGiven = 20000

func (s *Store) Feedback(ctx context.Context, from, to time.Time) ([]insights.Given, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT f.given_at, coalesce(g.folder, ''), f.build, coalesce(f.score, 0),
		  CASE WHEN f.is_child THEN '' ELSE coalesce(f.comment, '') END, coalesce(f.account_id, '00000000-0000-0000-0000-000000000000')
		FROM game_feedback AS f LEFT JOIN game AS g USING (game_id)
		WHERE f.given_at >= $1 AND f.given_at < $2 ORDER BY f.given_at DESC LIMIT $3`, from, to, mostGiven)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (f insights.Given, err error) {
		return f, r.Scan(&f.At, &f.Game, &f.Build, &f.Score, &f.Comment, &f.Account)
	})
}

func (s *Store) Faults(ctx context.Context, from, to time.Time) ([]insights.Broken, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT e.fingerprint, coalesce(g.folder, ''), e.message, e.position, e.browser_family, e.build,
		  e.occurrence_count, `+uk("e.first_seen_at")+`, `+uk("e.last_seen_at")+`
		FROM client_error AS e LEFT JOIN game AS g USING (game_id)
		WHERE `+uk("e.last_seen_at")+` >= $1 AND `+uk("e.last_seen_at")+` < $2`, from, to)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (b insights.Broken, err error) {
		return b, r.Scan(&b.Fingerprint, &b.Game, &b.Message, &b.Position, &b.Browser, &b.Build, &b.Count, &b.First, &b.Last)
	})
}
