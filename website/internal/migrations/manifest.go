package migrations

import "gameshed/internal/db"

// Tables lists every table, which decides what each database role may do with it. A test holds
// it to the database, so a new table can't be forgotten.
// A new table must also say how long its rows are kept (specs/deletion.md): Gone or Kept.
var Tables = []db.Table{
	{Name: "schema_version", Class: db.Internal, Kept: nothingPersonal},
	{Name: "setting", Class: db.Reference, Secrets: []string{"value_encrypted"}, Kept: nothingPersonal},
	{Name: "tier", Class: db.Reference, Kept: nothingPersonal},
	{Name: "account", Class: db.Entity, Kept: "the job's account rules: never confirmed, and unused"},
	{Name: "sign_in_method", Class: db.Entity, Secrets: []string{"secret_hash", "google_subject"}, Kept: withAccount},
	{Name: "session", Class: db.Ephemeral, Secrets: []string{"token_hash", "passkey_challenge"}, Gone: "expires_at <= $1::timestamptz"},
	{Name: "sign_in_token", Class: db.Ephemeral, Secrets: []string{"token_hash"},
		Gone: "expires_at < $1::timestamptz - interval '7 days' OR used_at < $1::timestamptz - interval '7 days'"},
	{Name: "sign_in_event", Class: db.Record, Gone: "occurred_at < $1::timestamptz - interval '90 days'"},
	{Name: "attempt_count", Class: db.Ephemeral, Gone: "window_ends_at <= $1::timestamptz"},
	{Name: "email_sent", Class: db.Record, Gone: "sent_at < $1::timestamptz - interval '90 days'"},
	{Name: "guardianship", Class: db.Entity, Kept: withAccount},
	{Name: "player_group", Class: db.Entity, Kept: "a family ends with its adults. A staff group's name is an administrator's word"},
	{Name: "player_group_membership", Class: db.Entity, Kept: withAccount},
	{Name: "permission", Class: db.Reference, Kept: nothingPersonal},
	{Name: "role", Class: db.Entity, Kept: nothingPersonal},
	{Name: "role_permission", Class: db.Link, Kept: nothingPersonal},
	{Name: "account_role", Class: db.Link, Kept: withAccount},
	{Name: "passkey", Class: db.Entity, Secrets: []string{"credential_id", "public_key"}, Kept: withAccount},
	{Name: "recovery_code", Class: db.Ephemeral, Secrets: []string{"code_hash"}, Kept: withAccount},
	{Name: "game", Class: db.Entity, Kept: nothingPersonal},
	{Name: "gate", Class: db.Entity, Kept: nothingPersonal},
	{Name: "gate_account_exception", Class: db.Link, Kept: withAccount},
	{Name: "gate_group_grant", Class: db.Link, Kept: nothingPersonal},
	{Name: "player_group_invitation", Class: db.Ephemeral, Secrets: []string{"token_hash"}, Gone: "expires_at < $1::timestamptz - interval '7 days'"},
	{Name: "deletion_warning", Class: db.Ephemeral, Kept: withAccount},
	{Name: "login_handover", Class: db.Ephemeral, Secrets: []string{"token_hash", "email"}, Gone: "expires_at <= $1::timestamptz"},
	{Name: "multiplayer_room", Class: db.Ephemeral, Gone: "least(ended_at, expires_at) < $1::timestamptz - interval '30 days'"},
	{Name: "multiplayer_room_seat", Class: db.Ephemeral, Kept: "goes with its room"},
	{Name: "room_invitation", Class: db.Ephemeral, Kept: "goes with its room"},
	{Name: "tidy_run", Class: db.Record, Gone: "started_at < $1::timestamptz - interval '2 years'"},
	// Usage and errors are deleted for real when their time is up, after the totals are kept.
	{Name: "play_visit", Class: db.Record, Kept: withUsage},
	{Name: "game_usage", Class: db.Record, Kept: nothingPersonal},
	{Name: "client_error", Class: db.Record, Kept: withUsage},
	{Name: "game_feedback", Class: db.Record, Kept: "the job's feedback step removes comments after two years. The face stays"},
	{Name: "concern", Class: db.Record, Gone: "resolved_at < $1::timestamptz - interval '2 years'"},
	{Name: "concern_player", Class: db.Record, Kept: "goes with its concern"},
	{Name: "insights_token", Class: db.Entity, Secrets: []string{"token_hash"}, Kept: "which agents had leave to read, and who gave it. The administrator's account id stays, pointing at a row that is scrubbed when the account is"},
	{Name: "insights_call", Class: db.Record, Gone: "called_at < $1::timestamptz - interval '2 years'"},
	{Name: "deployment", Class: db.Record, Gone: "first_seen_at < $1::timestamptz - interval '2 years'"},
	{Name: "event_count", Class: db.Record, Gone: "counted_on < ($1::timestamptz - interval '2 years')::date"},
	{Name: "game_vote", Class: db.Entity, Kept: withAccount},
	// A copy that outlives the account it is about, for its year and no longer.
	{Name: "evidence_hold", Class: db.Link, Secrets: []string{"copy_encrypted", "reference_number"}, Gone: "expires_at <= $1::timestamptz"},
	{Name: "friendship", Class: db.Link, Gone: "deleted_at < $1::timestamptz - interval '30 days'"},
	{Name: "friend_link", Class: db.Link, Secrets: []string{"code_hash"}, Gone: "least(expires_at, decided_at, deleted_at) < $1::timestamptz - interval '7 days'"},
	{Name: "friend_refusal", Class: db.Link, Gone: "deleted_at < $1::timestamptz - interval '30 days'"},
	{Name: "kept_out_identity", Class: db.Link, Secrets: []string{"identity_hash", "address_hash"}, Kept: "until an administrator lifts it"},
}

const (
	nothingPersonal = "nothing about a person"
	withAccount     = "goes, or is scrubbed, when the account is erased"
	withUsage       = "the job's usage step: totals are kept before anything goes"
)

// Functions are the ones the site's own role may call. Every other is for the owner alone.
var Functions = []string{"scrub_account_log(uuid)", "trim_log(text, integer)"}
