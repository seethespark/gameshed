// Package pg is the Postgres friends.Store.
package pg

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/friends"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ friends.Store = (*Store)(nil)

func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, _ pgx.Tx) error { return fn(ctx) })
}

func (s *Store) Attempt(ctx context.Context, fn func(context.Context) error) error {
	return db.Try(ctx, s.pool, func(ctx context.Context, _ pgx.Tx) error { return fn(ctx) })
}

// Lock takes a lock on each, always in one order. The accounts' rows are held too, so that one
// can't be deleted while a friendship with it is being made.
func (s *Store) Lock(ctx context.Context, accounts ...ids.UUID) error {
	all := slices.Clone(accounts)
	slices.SortFunc(all, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		for _, id := range all {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('friends ' || $1::text, 0))`, id.String()); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `SELECT 1 FROM account WHERE account_id = ANY ($1) ORDER BY account_id FOR SHARE`, all)
		return err
	})
}

// exec is a write that must change something.
func (s *Store) exec(ctx context.Context, q string, args ...any) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return friends.ErrNotFound
		}
		return err
	})
}

// add is a write that may find what it adds is there.
func (s *Store) add(ctx context.Context, q string, args ...any) error {
	err := db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q+` ON CONFLICT DO NOTHING`, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return friends.ErrTaken
		}
		return err
	})
	return err
}

const friendship = `SELECT friendship_id, lower_account_id, higher_account_id, became_by, created_at, deleted_at FROM friendship `

func scanFriendship(x pgx.CollectableRow) (f friends.Friendship, err error) {
	return f, x.Scan(&f.ID, &f.Lower, &f.Higher, &f.By, &f.Made, &f.Ended)
}

func (s *Store) friendships(ctx context.Context, where string, args ...any) ([]friends.Friendship, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, friendship+where+` ORDER BY created_at, friendship_id`, args...)
	return pgx.CollectRows(rows, scanFriendship)
}

func one[T any](all []T, err error) (T, error) {
	var none T
	if err != nil {
		return none, err
	} else if len(all) == 0 {
		return none, friends.ErrNotFound
	}
	return all[0], nil
}

const ofEither = `(lower_account_id = $1 OR higher_account_id = $1)`

func (s *Store) Of(ctx context.Context, who ids.UUID) ([]friends.Friendship, error) {
	return s.friendships(ctx, `WHERE deleted_at IS NULL AND `+ofEither, who)
}

func (s *Store) Friendship(ctx context.Context, id ids.UUID) (friends.Friendship, error) {
	return one(s.friendships(ctx, `WHERE deleted_at IS NULL AND friendship_id = $1`, id))
}

func (s *Store) Between(ctx context.Context, a, b ids.UUID) (friends.Friendship, error) {
	p := friends.Pair(a, b, "", time.Time{})
	return one(s.friendships(ctx, `WHERE deleted_at IS NULL AND lower_account_id = $1 AND higher_account_id = $2`, p.Lower, p.Higher))
}

func (s *Store) Add(ctx context.Context, f friends.Friendship) error {
	return s.add(ctx, `INSERT INTO friendship (friendship_id, lower_account_id, higher_account_id, became_by, created_at) VALUES ($1, $2, $3, $4, $5)`,
		f.ID, f.Lower, f.Higher, f.By, f.Made)
}

func (s *Store) End(ctx context.Context, id ids.UUID, at time.Time) error {
	return s.exec(ctx, `UPDATE friendship SET deleted_at = $2 WHERE friendship_id = $1 AND deleted_at IS NULL`, id, at)
}

func (s *Store) AddLink(ctx context.Context, l friends.Link) error {
	return s.add(ctx, `INSERT INTO friend_link (friend_link_id, account_id, code_hash, expires_at, created_at) VALUES ($1, $2, $3, $4, $5)`,
		l.ID, l.Account, l.Hash[:], l.Expires, l.Made)
}

const (
	link = `SELECT friend_link_id, account_id, code_hash, created_at, expires_at, coalesce(answered_by_account_id, '00000000-0000-0000-0000-000000000000'),
		answered_at, decided_at, accepted, deleted_at FROM friend_link `
	live = `WHERE deleted_at IS NULL AND decided_at IS NULL AND expires_at > $2 `
)

func scanLink(x pgx.CollectableRow) (l friends.Link, err error) {
	var hash []byte
	err = x.Scan(&l.ID, &l.Account, &hash, &l.Made, &l.Expires, &l.AnsweredBy, &l.AnsweredAt, &l.DecidedAt, &l.Accepted, &l.Ended)
	copy(l.Hash[:], hash)
	return l, err
}

func (s *Store) links(ctx context.Context, where string, args ...any) ([]friends.Link, error) {
	q, lock := db.Q(ctx, s.pool), ""
	if _, ok := q.(pgx.Tx); ok {
		lock = ` FOR UPDATE` // so that two answers can't cross
	}
	rows, _ := q.Query(ctx, link+where+` ORDER BY created_at, friend_link_id`+lock, args...)
	return pgx.CollectRows(rows, scanLink)
}

func (s *Store) Link(ctx context.Context, id ids.UUID, now time.Time) (friends.Link, error) {
	return one(s.links(ctx, live+`AND friend_link_id = $1`, id, now))
}

func (s *Store) LinkByCode(ctx context.Context, hash [32]byte, now time.Time) (friends.Link, error) {
	return one(s.links(ctx, live+`AND code_hash = $1`, hash[:], now))
}

func (s *Store) Links(ctx context.Context, who ids.UUID, now time.Time) ([]friends.Link, error) {
	return s.links(ctx, live+`AND account_id = $1`, who, now)
}

const open = ` AND deleted_at IS NULL AND decided_at IS NULL`

func (s *Store) Answer(ctx context.Context, id, by ids.UUID, at time.Time) error {
	return s.exec(ctx, `UPDATE friend_link SET answered_by_account_id = $2, answered_at = $3 WHERE friend_link_id = $1 AND answered_at IS NULL`+open, id, by, at)
}

func (s *Store) Decide(ctx context.Context, id ids.UUID, accepted bool, at time.Time) error {
	return s.exec(ctx, `UPDATE friend_link SET accepted = $2, decided_at = $3 WHERE friend_link_id = $1 AND answered_at IS NOT NULL`+open, id, accepted, at)
}

func (s *Store) EndLink(ctx context.Context, id ids.UUID, at time.Time) error {
	return s.exec(ctx, `UPDATE friend_link SET deleted_at = $2 WHERE friend_link_id = $1`+open, id, at)
}

func (s *Store) Refuses(ctx context.Context, who, other ids.UUID) (yes bool, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM friend_refusal
		WHERE account_id = $1 AND refused_account_id = $2 AND deleted_at IS NULL)`, who, other).Scan(&yes)
	return yes, err
}

func (s *Store) refusals(ctx context.Context, where string, args ...any) ([]friends.Refusal, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT friend_refusal_id, account_id, refused_account_id, created_at, deleted_at FROM friend_refusal `+
		where+` ORDER BY created_at, friend_refusal_id`, args...)
	return pgx.CollectRows(rows, func(x pgx.CollectableRow) (r friends.Refusal, err error) {
		return r, x.Scan(&r.ID, &r.Account, &r.Refused, &r.Made, &r.Ended)
	})
}

func (s *Store) Refusals(ctx context.Context, who ids.UUID) ([]friends.Refusal, error) {
	return s.refusals(ctx, `WHERE account_id = $1 AND deleted_at IS NULL`, who)
}

func (s *Store) Refuse(ctx context.Context, r friends.Refusal) error {
	err := s.add(ctx, `INSERT INTO friend_refusal (friend_refusal_id, account_id, refused_account_id, created_at) VALUES ($1, $2, $3, $4)`,
		r.ID, r.Account, r.Refused, r.Made)
	if errors.Is(err, friends.ErrTaken) {
		return nil
	}
	return err
}

func (s *Store) Unrefuse(ctx context.Context, who, other ids.UUID, at time.Time) error {
	err := s.exec(ctx, `UPDATE friend_refusal SET deleted_at = $3 WHERE account_id = $1 AND refused_account_id = $2 AND deleted_at IS NULL`, who, other, at)
	if errors.Is(err, friends.ErrNotFound) {
		return nil
	}
	return err
}

func (s *Store) Made(ctx context.Context, day time.Time, by string) error {
	return s.exec(ctx, `INSERT INTO event_count AS e (event_name, counted_on) VALUES ('friends_made_' || $2::text, $1)
		ON CONFLICT (event_name, counted_on) DO UPDATE SET occurrence_count = e.occurrence_count + 1`, day, by)
}

func (s *Store) History(ctx context.Context, who ids.UUID) (h friends.History, err error) {
	if h.Friendships, err = s.friendships(ctx, `WHERE `+ofEither, who); err != nil {
		return h, err
	}
	if h.Links, err = s.links(ctx, `WHERE account_id = $1`, who); err != nil {
		return h, err
	}
	if h.Used, err = s.links(ctx, `WHERE answered_by_account_id = $1`, who); err != nil {
		return h, err
	}
	h.Refusals, err = s.refusals(ctx, `WHERE account_id = $1`, who)
	return h, err
}
