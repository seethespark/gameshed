# Game Shed: data design

**Status:** draft. A person must approve this before the first migration is written (`standards.md` §3).

PostgreSQL 18, and `plinth` v0.6.0 or later: from its migration 0009, sessions survive the database going to sleep.
`plinth`'s tables are used as they are and never altered. Game Shed adds the tables below in the same
schema, with `plinth`'s conventions: UUIDv7 keys, `created_at` and `deleted_at` on every table, `updated_at` set by
trigger, a shadow log unless marked exempt, a comment on every column, and logical deletes that scrub personal data.

Keys follow the standard and are named after their table. (`plinth`'s own tables use `id`.)

## From `plinth`

| Tables | For |
|---|---|
| `local_identity`, `identity_token`, `session` | Email, password and Google sign-in |
| `account`, `account_profile` | Every player. `display_name` holds the nickname |
| `tier`, `feature_flag`, `account_flag` | Tiers, gates, and allowing or blocking one account |
| `system_role`, `system_permission` and their links | Roles |
| `app_setting`, `communication_log` | Settings; email sent |

## Added by Game Shed

### Children and families

**`child_sign_in`**: a child's username and passphrase. A second identity provider beside `plinth`'s, issuer `child`.

| Column | Type | Notes |
|---|---|---|
| `child_sign_in_id` | uuid | Key |
| `username` | text | Lower case, 3–24 letters, digits and hyphens. Unique among live rows. *Personal, indirect* |
| `passphrase_hash` | text | Argon2id. Excluded from the log |

**`guardianship`**: which adult looks after which child.

| Column | Type | Notes |
|---|---|---|
| `guardianship_id` | uuid | Key |
| `guardian_account_id`, `child_account_id` | uuid | A child has one or two guardians, enforced by trigger |
| `responsibility_confirmed_at` | timestamptz | When the adult said they hold parental responsibility |
| `may_play_outside_family` | boolean | Default false |

An account is a child's when it has a live `guardianship` row as the child.

**`sign_in_event`**: append-only record of sign-ins, failures, resets and sign-outs: `sign_in_event_id`, `account_id` (null
if unknown), `kind`, `occurred_at`. No address or browser details, and never the username that was tried. `plinth`
specifies an `auth_event` table but hasn't built it; this goes when it does.

### Groups and gates

**`player_group`**: `player_group_id`, `kind` (`family`, `staff`), `name` (*personal, indirect*), `tier_id` (null, or the
tier it lifts members to).

**`player_group_membership`**: `player_group_membership_id`, `player_group_id`, `account_id`, `role` (`owner`,
`member`). One live row per account and group. An account belongs to at most one family.

**`player_group_invitation`**: `player_group_invitation_id`, `player_group_id`, `token_hash`, `expires_at` (7 days),
`accepted_by_account_id`. *Exempt from the log: short-lived.*

**`gate_stop`**: `gate_stop_id`, `flag_key`, `reason`. While a live row exists the gate is closed to everyone.

**`gate_group_grant`**: `gate_group_grant_id`, `flag_key`, `player_group_id`. Opens a gate to a group.

Games and features are `feature_flag` rows named `game.<folder>` and `feature.<name>`, so tiers, per-account exceptions
and logging come from `plinth`. `plinth`'s flags don't know about groups or visitors, so Game Shed resolves gates itself
in the order in `spec.md` §6, as one pure function.

### Games

**`game`**: one row per folder, filled in at start-up.

| Column | Type | Notes |
|---|---|---|
| `game_id` | uuid | Key |
| `folder` | text | Unique. Survives a rename of the title |
| `title` | text | From the page |
| `released_at` | timestamptz | When its gate was first opened. Decides "new" |

**`game_vote`**: `game_vote_id`, `game_id`, `account_id`. One live row per account and game.

**`game_feedback`**: `game_feedback_id`, `account_id`, `game_id` (null for the shed itself), `score` (1–5 or null),
`comment` (≤ 4,000, *personal, direct*: people type anything), `page_path`, `build`. A score or comment is required.

### Usage

Written constantly and never edited by people, so *exempt from the log*, with extract views instead.

**`play_visit`**: one row per page opened, updated by its own running total.

| Column | Type | Notes |
|---|---|---|
| `play_visit_id` | uuid | Made in the browser's memory and never stored there |
| `game_id`, `build` | | |
| `audience` | text | `visitor`, `player` or `child` |
| `account_id` | uuid | For `player` only. Always null for `visitor` and `child`, by check constraint |
| `active_seconds` | integer | Only rises. At most 12 hours |
| `ready_milliseconds` | integer | Until the game was ready |
| `had_error` | boolean | |

Deleted for real after 90 days, once rolled up: this departs from logical deletes, because keeping it is the harm.

**`game_usage_daily`**: `game_id`, `usage_day`, `audience`, visits, distinct accounts, total and median seconds, median and
95th-percentile ready time, visits with errors, rooms started and finished.

**`client_error`**: one row per distinct fault: `fingerprint`, `game_id`, `message` (cut to 300 characters), `position`,
`browser_family`, `build`, `occurrence_count`, `first_seen_at`, `last_seen_at`, `resolved_at`.

### Multiplayer

**`multiplayer_room`**: `multiplayer_room_id`, `room_code` (unique among live rows), `game_id`, `created_by_account_id`,
`seats`, `is_family_only`, `expires_at`, `finished_at`. The game itself lives in the multiplayer service, never here.

**`multiplayer_room_seat`**: `multiplayer_room_seat_id`, `multiplayer_room_id`, `account_id`. Who was given a ticket.

## What is kept, and for how long

| Data | Kept |
|---|---|
| Account, nickname, family | Until deleted, then scrubbed within 30 days, including from logs |
| Feedback | Two years, then the comment is scrubbed and the score kept |
| Visit records | 90 days |
| Rooms | 30 days after they end |
| Sign-in events | 90 days |
| Daily totals | Kept: nothing personal in them |

## Database roles

As `plinth`: an owner that runs migrations, and a runtime role that can't change the schema or write to a log. The server
refuses to start in production with more rights than it needs.
