package migrations

import "gameshed/internal/db"

// Tables lists every table, which decides what each database role may do with it. A test holds
// it to the database, so a new table can't be forgotten.
var Tables = []db.Table{
	{Name: "schema_version", Class: db.Internal},
	{Name: "setting", Class: db.Reference, Secrets: []string{"value_encrypted"}},
	{Name: "tier", Class: db.Reference},
	{Name: "account", Class: db.Entity},
	{Name: "sign_in_method", Class: db.Entity, Secrets: []string{"secret_hash", "google_subject"}},
	{Name: "session", Class: db.Ephemeral, Secrets: []string{"token_hash", "passkey_challenge"}},
	{Name: "sign_in_token", Class: db.Ephemeral, Secrets: []string{"token_hash"}},
	{Name: "sign_in_event", Class: db.Record},
	{Name: "attempt_count", Class: db.Ephemeral},
	{Name: "email_sent", Class: db.Record},
	{Name: "guardianship", Class: db.Entity},
	{Name: "player_group", Class: db.Entity},
	{Name: "player_group_membership", Class: db.Entity},
	{Name: "permission", Class: db.Reference},
	{Name: "role", Class: db.Entity},
	{Name: "role_permission", Class: db.Link},
	{Name: "account_role", Class: db.Link},
	{Name: "passkey", Class: db.Entity, Secrets: []string{"credential_id", "public_key"}},
	{Name: "recovery_code", Class: db.Ephemeral, Secrets: []string{"code_hash"}},
	{Name: "game", Class: db.Entity},
	{Name: "gate", Class: db.Entity},
	{Name: "gate_account_exception", Class: db.Link},
	{Name: "gate_group_grant", Class: db.Link},
	{Name: "player_group_invitation", Class: db.Ephemeral, Secrets: []string{"token_hash"}},
	// Usage and errors are deleted for real when their time is up, after the totals are kept (usage.Tidy).
	{Name: "play_visit", Class: db.Record},
	{Name: "game_usage", Class: db.Record},
	{Name: "client_error", Class: db.Record},
}

// Functions are the ones the site's own role may call. Every other is for the owner alone.
var Functions = []string{"scrub_account_log(uuid)"}
