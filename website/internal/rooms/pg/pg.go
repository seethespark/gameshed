// Package pg is the Postgres rooms.Store.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/rooms"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ rooms.Store = (*Store)(nil)

func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, _ pgx.Tx) error { return fn(ctx) })
}

func (s *Store) exec(ctx context.Context, q string, args ...any) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return rooms.ErrNotFound
		}
		return err
	})
}

func (s *Store) Add(ctx context.Context, r rooms.Room) error {
	err := db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		// A code is free again once its room has expired, though nobody has ended it.
		if _, err := tx.Exec(ctx, `UPDATE multiplayer_room SET ended_at = expires_at WHERE room_code = $1 AND ended_at IS NULL AND expires_at <= $2`, r.Code, r.Made); err != nil {
			return err
		}
		if err := s.exec(ctx, `INSERT INTO multiplayer_room (multiplayer_room_id, room_code, game_id, created_by_account_id, seats, expires_at, created_at)
			SELECT $1, $2, game_id, $4, $5, $6, $7 FROM game WHERE folder = $3`, r.ID, r.Code, r.Game, r.Maker, r.Seats, r.Expires, r.Made); err != nil {
			return err
		}
		for _, p := range r.Players {
			if err := s.AddPlayer(ctx, r.ID, p); err != nil {
				return err
			}
		}
		return nil
	})
	if db.Constraint(err) == "multiplayer_room_code_uq" {
		return rooms.ErrCodeTaken
	}
	return err
}

const (
	live   = ` r.ended_at IS NULL AND r.expires_at > $2 `
	fields = past + `WHERE ` + live
	past   = `SELECT r.multiplayer_room_id, r.room_code, g.folder, coalesce(r.created_by_account_id, '00000000-0000-0000-0000-000000000000'), r.seats, r.created_at, r.expires_at, r.finished_at
		FROM multiplayer_room AS r JOIN game AS g USING (game_id) `
)

func scan(x pgx.CollectableRow) (r rooms.Room, err error) {
	return r, x.Scan(&r.ID, &r.Code, &r.Game, &r.Maker, &r.Seats, &r.Made, &r.Expires, &r.Finished)
}

func (s *Store) Room(ctx context.Context, code string, now time.Time) (rooms.Room, error) {
	q, lock := db.Q(ctx, s.pool), ""
	if _, ok := q.(pgx.Tx); ok {
		lock = ` FOR UPDATE OF r`
	}
	rows, _ := q.Query(ctx, fields+`AND r.room_code = $1`+lock, code, now)
	r, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, rooms.ErrNotFound
	} else if err != nil {
		return r, err
	}
	all := []rooms.Room{r}
	err = players(ctx, q, all)
	return all[0], err
}

func (s *Store) Past(ctx context.Context, code string, who ids.UUID) (rooms.Room, error) {
	q := db.Q(ctx, s.pool)
	rows, _ := q.Query(ctx, past+`WHERE r.room_code = $1 AND EXISTS (SELECT 1 FROM multiplayer_room_seat AS p
		WHERE p.multiplayer_room_id = r.multiplayer_room_id AND p.account_id = $2) ORDER BY r.multiplayer_room_id DESC LIMIT 1`, code, who)
	r, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, rooms.ErrNotFound
	} else if err != nil {
		return r, err
	}
	all := []rooms.Room{r}
	err = players(ctx, q, all)
	return all[0], err
}

func (s *Store) Rooms(ctx context.Context, who ids.UUID, now time.Time) ([]rooms.Room, error) {
	q := db.Q(ctx, s.pool)
	rows, _ := q.Query(ctx, fields+`AND EXISTS (SELECT 1 FROM multiplayer_room_seat AS p WHERE p.multiplayer_room_id = r.multiplayer_room_id
		AND p.account_id = $1 AND p.admitted_at IS NOT NULL AND p.left_at IS NULL) ORDER BY r.multiplayer_room_id DESC LIMIT 50`, who, now)
	all, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	return all, players(ctx, q, all)
}

// players fills in who is in each room.
func players(ctx context.Context, q db.Querier, all []rooms.Room) error {
	at, list := map[ids.UUID]*rooms.Room{}, make([]ids.UUID, len(all))
	for i := range all {
		at[all[i].ID], list[i] = &all[i], all[i].ID
	}
	rows, _ := q.Query(ctx, `SELECT p.multiplayer_room_id, p.multiplayer_room_seat_id, coalesce(p.account_id, '00000000-0000-0000-0000-000000000000'), p.nickname,
		       coalesce(p.seat, 0), p.asked_at, p.admitted_at, p.refused_at, p.left_at
		  FROM multiplayer_room_seat AS p
		 WHERE p.multiplayer_room_id = ANY ($1) ORDER BY p.asked_at, p.multiplayer_room_seat_id`, list)
	var room ids.UUID
	var p rooms.Player
	_, err := pgx.ForEachRow(rows, []any{&room, &p.ID, &p.Account, &p.Nickname, &p.Seat, &p.Asked, &p.Admitted, &p.Refused, &p.Left}, func() error {
		at[room].Players = append(at[room].Players, p)
		p = rooms.Player{} // or the next row would write through its pointers
		return nil
	})
	return err
}

func (s *Store) Made(ctx context.Context, who ids.UUID, now time.Time) (n int, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT count(*) FROM multiplayer_room AS r WHERE r.created_by_account_id = $1 AND`+live, who, now).Scan(&n)
	return n, err
}

func seat(p rooms.Player) any {
	if p.Admitted == nil {
		return nil
	}
	return p.Seat
}

func (s *Store) AddPlayer(ctx context.Context, room ids.UUID, p rooms.Player) error {
	return s.exec(ctx, `INSERT INTO multiplayer_room_seat (multiplayer_room_seat_id, multiplayer_room_id, account_id, seat, asked_at, admitted_at, nickname) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		p.ID, room, p.Account, seat(p), p.Asked, p.Admitted, p.Nickname)
}

func (s *Store) SetPlayer(ctx context.Context, p rooms.Player) error {
	return s.exec(ctx, `UPDATE multiplayer_room_seat SET seat = $2, admitted_at = $3, refused_at = $4, left_at = $5 WHERE multiplayer_room_seat_id = $1`,
		p.ID, seat(p), p.Admitted, p.Refused, p.Left)
}

func (s *Store) Extend(ctx context.Context, room ids.UUID, until time.Time) error {
	return s.exec(ctx, `UPDATE multiplayer_room SET expires_at = greatest(expires_at, $2) WHERE multiplayer_room_id = $1`, room, until)
}

func (s *Store) Finish(ctx context.Context, room ids.UUID, at time.Time) error {
	return s.exec(ctx, `UPDATE multiplayer_room SET finished_at = coalesce(finished_at, $2) WHERE multiplayer_room_id = $1`, room, at)
}

func (s *Store) CameBack(ctx context.Context, day time.Time) error {
	return s.exec(ctx, `INSERT INTO event_count AS e (event_name, counted_on) VALUES ('rooms_reconnected', $1)
		ON CONFLICT (event_name, counted_on) DO UPDATE SET occurrence_count = e.occurrence_count + 1`, day)
}

func (s *Store) End(ctx context.Context, room ids.UUID, at time.Time) error {
	return s.exec(ctx, `UPDATE multiplayer_room SET ended_at = coalesce(ended_at, $2) WHERE multiplayer_room_id = $1`, room, at)
}

// LockAsker holds, for the transaction, one person's asking.
func (s *Store) LockAsker(ctx context.Context, who ids.UUID) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('invite ' || $1::text, 0))`, who.String())
		return err
	})
}

func (s *Store) AddInvitation(ctx context.Context, i rooms.Invitation) error {
	return s.exec(ctx, `INSERT INTO room_invitation (room_invitation_id, multiplayer_room_id, account_id, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (multiplayer_room_id, account_id) WHERE answered_at IS NULL
		DO UPDATE SET room_invitation_id = excluded.room_invitation_id, expires_at = excluded.expires_at, created_at = excluded.created_at`,
		i.ID, i.Room, i.To, i.Expires, i.Made)
}

const invitation = `SELECT i.room_invitation_id, i.multiplayer_room_id, r.room_code, coalesce(i.account_id, '00000000-0000-0000-0000-000000000000'),
		i.created_at, i.expires_at, i.answered_at, coalesce(i.answer, '')
	FROM room_invitation AS i JOIN multiplayer_room AS r USING (multiplayer_room_id) `

func (s *Store) invitations(ctx context.Context, where string, args ...any) ([]rooms.Invitation, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, invitation+where+` ORDER BY i.created_at, i.room_invitation_id`, args...)
	return pgx.CollectRows(rows, func(x pgx.CollectableRow) (i rooms.Invitation, err error) {
		return i, x.Scan(&i.ID, &i.Room, &i.Code, &i.To, &i.Made, &i.Expires, &i.Answered, &i.Answer)
	})
}

func (s *Store) Invitation(ctx context.Context, id ids.UUID) (rooms.Invitation, error) {
	all, err := s.invitations(ctx, `WHERE i.room_invitation_id = $1`, id)
	if err == nil && len(all) == 0 {
		err = rooms.ErrNotFound
	}
	if err != nil {
		return rooms.Invitation{}, err
	}
	return all[0], nil
}

func (s *Store) Waiting(ctx context.Context, to ids.UUID, now time.Time) ([]rooms.Invitation, error) {
	return s.invitations(ctx, `WHERE i.account_id = $1 AND i.answered_at IS NULL AND i.expires_at > $2 AND`+live, to, now)
}

func (s *Store) AnswerInvitation(ctx context.Context, id ids.UUID, answer string, at time.Time) error {
	return s.exec(ctx, `UPDATE room_invitation SET answer = $2, answered_at = $3 WHERE room_invitation_id = $1 AND answered_at IS NULL`, id, answer, at)
}

func (s *Store) NotNows(ctx context.Context, to, maker ids.UUID, since time.Time) ([]time.Time, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT i.answered_at FROM room_invitation AS i JOIN multiplayer_room AS r USING (multiplayer_room_id)
		WHERE i.account_id = $1 AND r.created_by_account_id = $2 AND i.answer = 'not_now' AND i.answered_at >= $3 ORDER BY i.answered_at`, to, maker, since)
	return pgx.CollectRows(rows, pgx.RowTo[time.Time])
}

func (s *Store) JoinedByInvitation(ctx context.Context, room ids.UUID) (yes bool, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM room_invitation WHERE multiplayer_room_id = $1 AND answer = 'joined')`, room).Scan(&yes)
	return yes, err
}

func (s *Store) Invitations(ctx context.Context, to ids.UUID) ([]rooms.Invitation, error) {
	return s.invitations(ctx, `WHERE i.account_id = $1`, to)
}

func (s *Store) Tally(ctx context.Context, day time.Time, name string) error {
	return s.exec(ctx, `INSERT INTO event_count AS e (event_name, counted_on) VALUES ($2, $1)
		ON CONFLICT (event_name, counted_on) DO UPDATE SET occurrence_count = e.occurrence_count + 1`, day, name)
}
