// Package audit reads the change log for administrators. The site can read the log but never write
// to it (docs/data-design.md).
package audit

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
)

// Change is one row written. The values aren't here: only what sort of thing changed, whose, when
// and who by.
type Change struct {
	ID      ids.UUID
	At      time.Time
	Table   string
	Op      string    // I, U or D
	By      *ids.UUID // nil for the system, or a command
	ByName  string    // their nickname now
	Subject *ids.UUID // the account it is about, if it is about one
	Name    string    // their nickname now
}

// Log reads the log of the given tables.
type Log struct {
	Pool   *pgxpool.Pool
	Tables []db.Table
}

// administrative tables are interesting whoever changed them, a command included.
var administrative = map[string]bool{"setting": true, "role": true, "role_permission": true, "account_role": true, "gate": true,
	"gate_account_exception": true, "gate_group_grant": true, "tier": true, "insights_token": true, "evidence_hold": true, "kept_out_identity": true}

// Recent is the newest changes older than before (or all, if it is zero). Unless everything is
// true it leaves out what players do, and shows only what was done by somebody who has ever had a
// role, and changes to roles and settings.
func (l Log) Recent(ctx context.Context, everything bool, before ids.UUID, limit int) ([]Change, error) {
	var parts []string
	held := pgx.Identifier{db.Schema + "_log", "account_role_log"}.Sanitize()
	for _, t := range l.Tables {
		if !t.Logged() {
			continue
		}
		where := "$1"
		if administrative[t.Name] {
			where = "true"
		}
		// Each branch reads only its own newest rows. log_id is a UUIDv7, so it sorts by time.
		parts = append(parts, `(SELECT x.log_id, x.logged_at, '`+t.Name+`' AS what, x.op, x.modified_by, x.subject FROM
			(SELECT log_id, logged_at, op, modified_by, coalesce(to_jsonb(r) ->> 'account_id', to_jsonb(r) ->> 'child_account_id')::uuid AS subject
			   FROM `+pgx.Identifier{db.Schema + "_log", t.Name + "_log"}.Sanitize()+` AS r) AS x
			WHERE ($2::uuid IS NULL OR x.log_id < $2) AND (`+where+` OR x.modified_by IS DISTINCT FROM x.subject AND x.modified_by IN (SELECT account_id FROM `+held+`))
			ORDER BY x.log_id DESC LIMIT $3)`)
	}
	var from any
	if !before.IsZero() {
		from = before
	}
	rows, _ := db.Q(ctx, l.Pool).Query(ctx, `SELECT c.log_id, c.logged_at, c.what, c.op, c.modified_by, coalesce(b.nickname, ''), c.subject, coalesce(s.nickname, '')
		FROM (`+strings.Join(parts, " UNION ALL ")+`) AS c LEFT JOIN account AS b ON b.account_id = c.modified_by LEFT JOIN account AS s ON s.account_id = c.subject
		ORDER BY c.log_id DESC LIMIT $3`, everything, from, limit)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (c Change, err error) {
		return c, r.Scan(&c.ID, &c.At, &c.Table, &c.Op, &c.By, &c.ByName, &c.Subject, &c.Name)
	})
}
