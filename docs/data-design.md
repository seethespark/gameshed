# Game Shed: data design

**Status:** approved by Nick, 29 December 2026. Later changes need a person's approval before their migration (`standards.md` §3).
Since 30 December the lead agent approves them for him (D27 in `PROGRESS.md`).

PostgreSQL 18. Conventions are the standard's: UUIDv7 keys named after their table, `created_at` and `deleted_at` on every
table, `updated_at` set by trigger, a shadow log unless marked exempt, a comment on every column, and logical deletes that
scrub personal data.

The shadow-log migrations are copied from `plinth`. The tables below are Game Shed's own: `plinth`'s accounts insist on an
email address, and its flags know nothing of groups or visitors.

### Accounts and signing in

An account is a player. A sign-in method is one way of proving who they are, and an account can have several.

**`account`**

| Column | Type | Notes |
|---|---|---|
| `account_id` | uuid | Key |
| `is_nickname_locked` | boolean | An administrator reset the nickname, so it stays until they allow another |
| `nickname` | text | 1–24 characters, not unique. *Personal, indirect.* Scrubbed from the log too when the account is deleted, by `scrub_account_log`, the only way the site can change a log |
| `tier_id` | uuid | Their own tier. A group can lift it |
| `is_active` | boolean | False can't sign in |
| `last_used_on` | date | The last day they visited while signed in. Set at most once a day |

**`sign_in_method`**

| Column | Type | Notes |
|---|---|---|
| `sign_in_method_id` | uuid | Key |
| `account_id` | uuid | |
| `kind` | text | `password`, `google` or `child` |
| `email` | text | Lower case. *Personal, direct.* Required for `password` and `google`; **always null for `child`** |
| `email_verified_at` | timestamptz | |
| `username` | text | `child` only. 3–24 lower-case letters, digits and hyphens. *Personal, indirect* |
| `google_subject` | text | `google` only. Google's own identifier; we match on this, not the email |
| `secret_hash` | text | `password` and `child`. Argon2id. Excluded from the log |

The log leaves out the email, username and Google subject as well as the hash. Check constraints hold each kind to its own
columns, and hold a deleted row to none of them. Email (among `password` rows), username and Google subject are each
unique among live rows.

**`session`**: `token_hash` (key, SHA-256), `account_id`, `last_seen_at`, `expires_at`, `passkey_confirmed_at` (admin
pages need this within the last 12 hours), `passkey_challenge` and `passkey_challenge_expires_at` (what a passkey was asked
to sign, used once). *Exempt from
the log* and really deleted on expiry. An ordinary durable table, not `UNLOGGED`: Postgres empties those after a crash, which
would sign everyone out.

**`sign_in_token`**: single-use links to verify an address (48 hours) or reset a password (1 hour): `token_hash` (key),
`sign_in_method_id`, `purpose`, `expires_at`, `used_at`. *Exempt from the log.*

**`passkey`**: `passkey_id`, `account_id`, `credential_id`, `public_key`, `sign_count`, `label`,
`is_backup_eligible`, `is_backed_up`. A deleted one keeps neither key nor credential. **`recovery_code`**:
`recovery_code_id`, `account_id`, `code_hash`, `used_at`. *Exempt from the log*, and really deleted when replaced.

**`sign_in_event`**: append-only record of sign-ins, failures, resets and sign-outs: `sign_in_event_id`, `account_id` (null
if unknown), `kind`, `occurred_at`. No address or browser details, and never the name that was tried.

**`attempt_count`**: rate limits, shared by every server instance: `bucket` (key, a keyed hash of the address or account),
`attempts`, `window_ends_at`. *Exempt from the log*; rows are deleted when their window ends.

### Roles

**`permission`** (`permission_code`, `is_retired`), filled from the code. **`role`** (`role_id`, `name`,
`is_system`). **`role_permission`** and **`account_role`** link them: rows are
really deleted, and the log keeps them. Copied into the database by `gameshed-admin migrate`. A deferred trigger stops the last holder of
`roles.assign` being removed.

### Settings and email

**`setting`**: `setting_key` (key), `value_encrypted`, `value_ending`, `is_secret`. AES-256-GCM. `value_ending` is the last 4
characters, readable, to tell one token from another; null if the value is 10 characters or shorter. Both are excluded from
the log. A small `log_exclusion` table in the log schema lists every column the logs leave out, and why.
`collect_data` is one of these, and is off unless its row can be read and says otherwise.
A value may be **bound** to its setting's name (GS48): it then opens under that name and no other. Both bound values and
the older unbound ones are read. A bound value found under another name is `settings.misplaced`, and then, as with a wrong
key, no settings can be read: a running server keeps the last it read, a fresh one has only the defaults, and nothing is
collected.

Every value saved is bound. One saved before stays unbound until it is saved again or
`gameshed-admin bind-settings` is run (`-production` or `-preview` for the hosted databases). The command binds every
declared setting in one transaction, or none, and prints only a count. `migrate` doesn't run it.

- **Unbound values can still be swapped** until they are bound, and binding keeps whatever a row holds then. Because
  unbound values are still read, somebody who has an old one (from a backup) and can write to the database can still put
  it in any row. Refusing unbound values altogether is a later step, once every database is bound.
- **Rolling back:** the site from just before this change reads both forms. Anything older can't read a bound value, and
  so would read no settings at all. After a setting has been saved or bound, don't roll back further than one step.
- A `gameshed-admin` from an older checkout can't read a bound value either.

**`email_sent`**: `email_sent_id`, `account_id`, `template`, `provider_reference`, `sent_at`. Not the address or contents.

### Children and families

A child signs in with a `sign_in_method` of kind `child`.

**`guardianship`**: which adult looks after which child.

| Column | Type | Notes |
|---|---|---|
| `guardianship_id` | uuid | Key |
| `guardian_account_id`, `child_account_id` | uuid | A child has one or two guardians, enforced by trigger |
| `responsibility_confirmed_at` | timestamptz | When the adult said they hold parental responsibility |
| `may_play_with_friends` | boolean | Default false. With two guardians, both rows must be true |

An account is a child's when it has a live `guardianship` row as the child.:* **`login_handover`**: a child's login waiting to become the young person's own: `token_hash` (key),
`account_id` (the child, unique), `asked_by_account_id`, `email` (*personal, direct*), `created_at`, `expires_at` (7
days). Never a way of signing in. *Exempt from the log*, and really deleted.

### Groups and gates

**`player_group`**: `player_group_id`, `kind` (`family`, `staff`), `name` (what administrators call a staff group; null for
a family, as we don't ask), `tier_id` (null, or the tier it lifts members to).

**`player_group_membership`**: `player_group_membership_id`, `player_group_id`, `account_id`, `role` (`owner`,
`member`, and:* `grown`, somebody who took their child's login over and looks after nobody). One live
row per account and group. An account belongs to at most one family.

**`player_group_invitation`**: `player_group_invitation_id`, `player_group_id`, `invited_by_account_id`, `token_hash`, `expires_at` (7 days),
`accepted_by_account_id`. *Exempt from the log: short-lived.*

**`tier`**: `tier_id`, `name`, `position` (higher includes everything lower), `is_available`.

**`gate`**: one per game and feature, added by the server when it first sees it. A game starts open only if its `game.json` says
it is released. After that only administrators change it.

| Column | Type | Notes |
|---|---|---|
| `gate_id` | uuid | Key |
| `gate_key` | text | `game.<folder>` or `feature.<name>`. Unique |
| `is_open` | boolean | Default false |
| `minimum_tier_id` | uuid | Null: open to all, visitors included |
| `is_stopped` | boolean | Closed to everyone, whatever else is set. Default false |

**`gate_account_exception`**: `gate_id` and `account_id` (key), `is_allowed`. Allows or blocks one account. A link.

**`gate_group_grant`**: `gate_id` and `player_group_id` (key). Opens a gate to a staff group. A link.

One pure function resolves a gate, in the order in `spec.md` §6.

### Games

**`game`**: one row per folder, filled in at start-up.

| Column | Type | Notes |
|---|---|---|
| `game_id` | uuid | Key |
| `folder` | text | Unique. Survives a rename of the title |
| `title` | text | From the page |
| `released_at` | timestamptz | When its gate was first opened. Decides "new" |

**`game_vote`**: one account's star on one game.

| Column | Type | Notes |
|---|---|---|
| `game_vote_id` | uuid | Key |
| `account_id` | uuid | Who. *Personal, indirect* |
| `game_id` | uuid | |
| `created_at`, `updated_at`, `deleted_at` | timestamptz | `deleted_at` is set when the star is taken back |

One row for each account and game, ever: a star given again brings the row back. It is shadow-logged, and the log holds
ids and times only. Deleting an account marks its stars deleted, by a trigger, so they stop counting at once. The site's
role can't really delete them. Nothing records who saw what, and no count is shown to anybody but administrators.

### Feedback

**`game_feedback`**: a face, a comment or both. Not logged: a log would keep
comments after they were due to go.

| Column | Type | Notes |
|---|---|---|
| `game_feedback_id` | uuid | Key |
| `account_id` | uuid | Null once the account is deleted |
| `is_child` | boolean | Whether they were a child then. *Personal, indirect* |
| `game_id` | uuid | Null for the shed itself |
| `score` | smallint | 1–5 or null |
| `comment` | text | 1–4,000 or null. *Personal, direct*: people type anything. A check constraint refuses a child's |
| `page_path`, `build` | text | |
| `given_at` | timestamptz | |
| `scrubbed_at` | timestamptz | When the comment was removed |

A score or comment is required, unless the comment has been removed. A trigger takes the account and the comment off
when an account is deleted.

### Usage

Written constantly and never edited by people, so *exempt from the log*. No extract views yet. Visits and errors keep only
the UK day, in every time column.

**`play_visit`**: one row per page opened, updated by its own running total.

| Column | Type | Notes |
|---|---|---|
| `play_visit_id` | uuid | Random, made in the browser's memory and never stored there |
| `visited_on` | date | The UK day |
| `game_id`, `build` | | |
| `audience` | text | `visitor`, `player` or `child` |
| `account_id` | uuid | For `player` only, so that people coming back can be counted. Always null for `visitor` and `child`, by check constraint |
| `active_seconds` | integer | Only rises. At most 12 hours |
| `ready_milliseconds` | integer | Until the game was ready |
| `had_error` | boolean | |

Deleted for real after 90 days, once rolled up: this departs from logical deletes, because keeping it is the harm.

**`game_usage`**: totals, kept for good: `game_id`, `period` (`day`, `week`, `month`), `period_start`, `audience`, visits,
distinct accounts, accounts also seen in the period before, total and median seconds, median and 95th-percentile ready
time, visits with errors, rooms started and finished. Figures for fewer than 5 are left empty. Weeks and months are worked out from the visits, not from the days.

**`client_error`**: one row per distinct fault, at most 500: `fingerprint`, `game_id` (null for the server), `message` (cut to 300 characters), `position`,
`browser_family`, `build`, `occurrence_count`, `first_seen_at`, `last_seen_at`, `resolved_at`.

### Something's wrong

They keep names after an account is deleted, until then: they are the record of what happened.

**`concern`**

| Column | Type | Notes |
|---|---|---|
| `concern_id` | uuid | Key |
| `raised_by_account_id` | uuid | |
| `raised_by_nickname` | text | As it was. *Personal, indirect* |
| `is_child` | boolean | *Personal, indirect* |
| `kind` | text | `bad_name`, `unknown_person`, `something_else` |
| `raised_at` | timestamptz | |
| `multiplayer_room_id` | uuid | Null from the shed. No foreign key: the room is deleted long before |
| `game_id`, `room_made_at` | | The room's game, and when it was made. Null without a room |
| `parent_told_at`, `admin_told_at` | timestamptz | When an email got away |
| `resolved_at`, `resolved_by_account_id` | | |
| `resolution_note` | text | 1–1,000, and there if resolved. *Personal, direct* |

**`concern_player`**: everybody who had asked to join the room. Goes with its concern.

| Column | Type | Notes |
|---|---|---|
| `concern_player_id` | uuid | Key |
| `concern_id`, `position` | uuid, smallint | Unique together: the order they asked in |
| `account_id` | uuid | Null if already erased |
| `nickname` | text | As it was. *Personal, indirect* |
| `seat`, `is_maker` | smallint, boolean | Seat is null if never let in |
| `asked_at`, `admitted_at`, `left_at` | timestamptz | |

### Multiplayer

**`multiplayer_room`**: `multiplayer_room_id`, `room_code` (unique among live rows), `game_id`, `created_by_account_id`,
`seats`, `expires_at` (put off by each ticket), `finished_at` (when a game was first played to its end), `ended_at` (when everybody
had left). The game itself lives in the multiplayer service, never here.

**`multiplayer_room_seat`**: `multiplayer_room_seat_id` (what others in the room are told, instead of the account),
`multiplayer_room_id`, `account_id`, `nickname` (*personal, indirect*: as it was when they asked, so that a name can't be changed to
pass messages), `seat` (0 is the maker's, and null until let in), `asked_at`, `admitted_at`, `refused_at`,
`left_at`. No ticket is given before the person who made the room lets them in. A seat is never given to a second person.

Neither is logged: a room changes every few minutes while it is played, and is really deleted 30 days after it ends. When an
account is erased, its places stay with no account, so that the others can finish their game.

### Friends (GS52, migration 0015)

`specs/friends.md`. Family are not stored here: they are read from the family. All three are logged, and are really deleted by the daily
job. Deleting an account marks its rows deleted, on both sides.

**`friendship`**: `friendship_id`, `lower_account_id` and `higher_account_id` (the pair in one order, so it can't be there twice),
`became_by` (`link` or `game`). One live row for a pair. Ending it is the logical delete.

**`friend_link`**: `friend_link_id`, `account_id` (whose it is), `code_hash` (a keyed hash, never the code; *secret*, left out of the log),
`expires_at` (7 days), `answered_by_account_id` and `answered_at` (who opened it and said yes), `decided_at` and `accepted` (the owner's answer).

**`friend_refusal`**: `friend_refusal_id`, `account_id`, `refused_account_id`: "don't ask again", and between brother and sister, **Hide**.
One live row for each way round. Showing somebody again deletes it.

### Invitations to play (GS53, migration 0016)

`specs/friends.md`. Not logged, as rooms and seats aren't: a row goes with its room, really deleted.

**`room_invitation`**: `room_invitation_id`, `multiplayer_room_id` (deleted with the room), `account_id` (who is asked; emptied when that
account is erased, as a seat's is), `expires_at` (2 minutes), `answered_at` and `answer` (`joined` or `not_now`, both null or neither),
`created_at`, `updated_at`. No `deleted_at`, as seats have none. At most one unanswered row for a room and person. Who asked isn't a column:
it is the room's maker.

**`account.invitations_paused`** and **`guardianship.invitations_paused`**: booleans, default false. The person's own switch, and a parent's.
Any guardianship with it on pauses the child. Logged with their tables.

## What is kept, and for how long

| Data | Kept |
|---|---|
| Account, nickname, family | Until deleted, then scrubbed within 30 days, including from logs |
| Feedback | Two years, then the comment is scrubbed and the score kept |
| Visit records | 90 days |
| Rooms, and invitations to play in them | 30 days after the room ends |
| Friendships, and "don't ask again" | Until ended or taken back, or an account is deleted, then 30 days |
| Friend links | 7 days after they expire, are answered by their owner or are cancelled |
| Sign-in events | 90 days |
| Accounts whose address was never confirmed | 7 days |
| Unused accounts | One year after `last_used_on`, with a warning by email first. In a family, the latest of anyone's counts for all |
| Sessions | 90 days after the last visit |
| Used or expired links and invitations | 7 days |
| Waiting handovers | 7 days |
| Record of the deleting runs | Two years |
| Record of email sent | 90 days |
| Errors | 90 days after last seen |
| Concerns | Two years after they are resolved |
| Change history (shadow logs) | Two years |
| Backups | 30 days (`seethespark/backups`). After a restore, accounts deleted since must be deleted again |
| Insights API calls, builds, counts of events | Two years |
| Daily, weekly and monthly totals | Kept for good, so trends outlast the visits they came from: nothing personal in them |

### Deleting on time

**`deletion_warning`**: `account_id` (key), `sent_at`. Who has been told their unused account will go. *Exempt from the
log*, and really deleted when they come back or go.

**`tidy_run`**: `tidy_run_id`, `started_at`, `finished_at`, `counts`. How many of what each run deleted, never whose.
*Exempt from the log*. Kept two years.

**`trim_log`** runs with the owner's rights, so the site can delete log rows over two years old and no others
(`specs/deletion.md`).

### Insights API (GS17, migration 0013)

`specs/insights.md`.

**`insights_token`**: leave for one agent to read. Logged, without the hash.

| Column | Type | Notes |
|---|---|---|
| `insights_token_id` | uuid | Key |
| `agent_name` | text | Such as `agent.claude.sonnet`. The check keeps a person's name out |
| `token_hash` | bytea | SHA-256, unique. *Secret*; excluded from the log |
| `made_by_account_id` | uuid | The administrator. *Personal, indirect.* The account row it points at is scrubbed when the account is deleted |
| `made_at`, `expires_at`, `revoked_at` | timestamptz | At most 2,160 hours (90 days). One token that isn't revoked for each agent. Revoking is the logical delete |

**`insights_call`**: `insights_call_id`, `insights_token_id` (null for a token nobody made), `endpoint` (one of six words),
`status`, `called_at`. No address, nothing asked or answered. It is its own history: not logged, really deleted after two
years.

**`deployment`**: `deployment_id`, `build` (the start of a commit, unique), `committed_at`, `first_seen_at` (to the minute).
Nothing about anybody. Not logged; two years.

**`event_count`**: `event_count_id`, `event_name` (`rooms_reconnected`, `friends_made_link`, `friends_made_game`, `invitations_sent`,
`invitations_joined` or `rooms_by_invitation`), `counted_on` (the UK day),
`occurrence_count`. One row for each name and day. No account, room or address, and every time column keeps the day only.
Not logged; two years.

### Evidence and keeping out (GS44, migration 0014)

`specs/evidence.md`.

**`evidence_hold`**: a copy of what a serious report needs. Logged, without the copy or the reference number. Rows are
really deleted: at `expires_at` by the daily job, or sooner by an administrator.

| Column | Type | Notes |
|---|---|---|
| `evidence_hold_id` | uuid | Key. The copy is encrypted to it |
| `concern_id` | uuid | No foreign key: the concern goes after two years |
| `taken_by_account_id` | uuid | The administrator. *Personal, indirect* |
| `taken_at`, `expires_at` | timestamptz | A year apart, or more if extended |
| `reference_number` | text | Letters, digits, dashes, 40 at most. Excluded from the log |
| `copy_encrypted` | bytea | *Personal, sensitive.* JSON, AES-256-GCM with the settings cipher. Excluded from the log |
| `last_action` | text | `taken`, `opened`, `referenced` or `extended`, so the log says who did what |
| `extension_reason` | text | One of three, or null |

**`kept_out_identity`**: who may not come back, saying nothing of who. Logged, without either hash. Kept until lifted.

| Column | Type | Notes |
|---|---|---|
| `identity_hash` | bytea | Key. HMAC-SHA-256 of a sign-in address or Google subject, under a key for this alone. *Personal, indirect* |
| `address_hash` | bytea | The hash of the address it came with, so lifting by address lifts both |
| `created_at`, `updated_at` | timestamptz | The day only |

**Departures to note:** neither is keyed as the standard says (a hash is the second one's key), both are really deleted,
and there is no scrubbing when an account goes, because outlasting the account is the point of both.

## Database roles

Two: an owner that runs migrations, and a runtime role that can't change the schema or write to a log. The server
refuses to start in production with more rights than it needs.
