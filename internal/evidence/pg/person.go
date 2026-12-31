package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/db"
	"gameshed/internal/evidence"
	"gameshed/internal/ids"
)

// Person reads what is held about one account between two times. It never reads a password hash,
// a token, a passkey or a Google subject. A child's games aren't kept against their account, so
// there are none to read.
func (s *Store) Person(ctx context.Context, id ids.UUID, from, to time.Time) (evidence.Person, error) {
	q := db.Q(ctx, s.pool)
	p := evidence.Person{Account: evidence.ID{UUID: id}}
	err := q.QueryRow(ctx, `SELECT nickname, created_at, deleted_at IS NOT NULL FROM account WHERE account_id = $1`, id).Scan(&p.NicknameNow, &p.Joined, &p.Deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	} else if err != nil {
		return p, err
	}

	rows, _ := q.Query(ctx, `SELECT kind, coalesce(email, ''), coalesce(username, '') FROM sign_in_method
		WHERE account_id = $1 AND deleted_at IS NULL ORDER BY sign_in_method_id`, id)
	if p.SignInWith, err = pgx.CollectRows(rows, pgx.RowToStructByPos[evidence.Login]); err != nil {
		return p, err
	}
	rows, _ = q.Query(ctx, `SELECT kind, occurred_at FROM sign_in_event
		WHERE account_id = $1 AND occurred_at BETWEEN $2 AND $3 ORDER BY occurred_at, sign_in_event_id`, id, from, to)
	if p.SignIns, err = pgx.CollectRows(rows, pgx.RowToStructByPos[evidence.Event]); err != nil {
		return p, err
	}
	rows, _ = q.Query(ctx, `SELECT g.folder, to_char(v.visited_on, 'YYYY-MM-DD'), v.active_seconds FROM play_visit AS v JOIN game AS g USING (game_id)
		WHERE v.account_id = $1 AND v.visited_on BETWEEN ($2::timestamptz AT TIME ZONE 'Europe/London')::date AND ($3::timestamptz AT TIME ZONE 'Europe/London')::date
		ORDER BY v.visited_on, g.folder`, id, from, to)
	if p.Visits, err = pgx.CollectRows(rows, pgx.RowToStructByPos[evidence.Visit]); err != nil {
		return p, err
	}
	rows, _ = q.Query(ctx, `SELECT template, sent_at FROM email_sent WHERE account_id = $1 AND sent_at BETWEEN $2 AND $3 ORDER BY sent_at, email_sent_id`, id, from, to)
	if p.Emails, err = pgx.CollectRows(rows, pgx.RowToStructByPos[evidence.Email]); err != nil {
		return p, err
	}

	rows, _ = q.Query(ctx, `SELECT r.multiplayer_room_id, g.folder, r.created_at, r.ended_at, s.nickname, s.asked_at, s.admitted_at, s.refused_at, s.left_at
		FROM multiplayer_room_seat AS s JOIN multiplayer_room AS r USING (multiplayer_room_id) JOIN game AS g USING (game_id)
		WHERE s.account_id = $1 AND r.created_at <= $3 AND coalesce(r.ended_at, r.expires_at) >= $2 ORDER BY r.created_at, r.multiplayer_room_id`, id, from, to)
	p.Rooms, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x evidence.Room, err error) {
		return x, r.Scan(&x.ID, &x.Game, &x.Made, &x.Ended, &x.Name, &x.Asked, &x.Admitted, &x.Refused, &x.Left)
	})
	if err != nil {
		return p, err
	}
	for i := range p.Rooms {
		rows, _ = q.Query(ctx, `SELECT coalesce(account_id, `+none+`), nickname FROM multiplayer_room_seat
			WHERE multiplayer_room_id = $1 AND account_id IS DISTINCT FROM $2 ORDER BY asked_at, multiplayer_room_seat_id`, p.Rooms[i].ID, id)
		if p.Rooms[i].Others, err = pgx.CollectRows(rows, pgx.RowToStructByPos[evidence.Other]); err != nil {
			return p, err
		}
	}
	return p, nil
}
