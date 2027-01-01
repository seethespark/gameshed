# Deleting old records on time (GS39)

`docs/data-design.md`, "What is kept, and for how long", is the list. This says how it is done for the tables there are
now. It runs whether or not `collect_data` is on: what is already held must still go.

## What goes, and when

| What | Goes |
|---|---|
| Account whose address was never confirmed | 7 days after joining |
| Unused account | A year after the last day anybody in its household used theirs, and at least 14 days after they were told |
| Session | When it expires, 90 days after the last visit |
| Link to confirm or reset | 7 days after it is used or expires |
| Invitation | 7 days after it expires |
| Friendship, and "don't ask again" | 30 days after it is ended or taken back, or the account is deleted |
| Friend link | 7 days after it expires, is decided or is cancelled |
| Invitation to play (`room_invitation`) | With its room. When the account asked is erased, as a seat: the row stays with no account |
| Waiting handover | When it expires, after 7 days |
| Sign-in event, record of email sent | 90 days |
| Attempt count | When its window ends |
| Change history (the shadow logs) | 2 years |
| Record of these runs | 2 years |
| Play visit | 90 days, after its totals are kept (`specs/usage.md`) |
| Error | 90 days after it last happened |
| Comment in feedback | 2 years, the face staying, or when the account is deleted (`specs/feedback.md`) |
| Concern, and who was there | 2 years after it is resolved |
| Calls to the Insights API, builds that have run, counts of events | 2 years (`specs/insights.md`) |
| Which agents had leave to read | Kept |
| Star on a game | Marked deleted when taken back, or when the account is deleted (`specs/shelf.md`) |
| Copy kept for a serious report | When its year ends, or later if extended (`specs/evidence.md`). Deleting an account doesn't touch it |
| Banned address or Google account, hashed | When an administrator lifts it |
| Totals of play | Kept: they hold nothing about a person |

## A new table

Every table in `website/internal/migrations/manifest.go` says one of two things: `Gone`, the SQL condition under which a row's
time is up (`$1` is now), or `Kept`, why the job needn't touch it. A test fails if a table says neither, or if one holding
an account, address, username or nickname says it holds nothing about a person. So a new table adds one line. Its log, if
it has one, is trimmed without saying anything.

## Unused accounts

- **A household** is a family, or one person. The latest day any of them was here counts for all, children and the grown
  included.
- **Anybody holding a role** keeps their whole household. That covers administrators and the last holder of
  `roles.assign`.
- **The warning** is emailed about 30 days before, to each adult with an address. A child is warned through them. It counts
  only if the email went, so a failed one is tried again the next day.
- **Nothing is deleted without** a warning to everybody at least 14 days old, given since they were last here. So coming back
  and going away again starts again.
- **While accounts are closed** the warning says that signing in isn't possible and there is nothing to do, and no record
  of the email is kept.
- The accounts go as a deletion by their owner does: scrubbed everywhere, logs included. Children first, then the family.

## How it runs

- **One at a time,** held by a database advisory lock. A second caller is told it is busy.
- **In small batches:** 500 rows a statement, 50 households, each household in its own transaction. No new work starts
  after 40 seconds. What is left waits for the next run.
- **Safe to stop and to repeat.** Every part asks again what is due, and a household is checked again, locked, as it goes.
- **One part failing** doesn't stop the others. The run isn't marked finished.
- **By hand:** `gameshed-admin tidy`.
- **By a scheduler:** `GET` or `POST /cron/tidy` with `Authorization: Bearer <secret>`, where the secret is the setting
  `tidy_secret` (32 characters or more). Without it, or while the setting is empty, the address answers as any that
  doesn't exist.
- **Who can see it:** `/admin/audit` shows the last 7 runs and how many of each went, never whose. Permission
  `audit.read`.

**A timer on the multiplayer server calls it each night** after 3 (`multiplayer/deploy/daily.sh`, set up by `make multiplayer-server`),
again and again until the run has finished. It holds the secret, which can start a run and do nothing else, and no database
password. `gameshed-admin -production tidy-secret` makes the secret. Only the live site has a timer: a preview holds nobody's real records.

**If it stops,** `/admin/audit` says so once two days have passed with no finished run.

## The change logs

The site's role can't change a log. `trim_log(table, most)` runs with the owner's rights and deletes only rows of
`<table>_log` older than 2 years by the database's clock. The caller chooses neither the age nor any other condition.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** a stranger starts a run | The secret, compared in constant time. A wrong one looks like no page at all |
| **Tampering:** the site's role, taken over, rewrites history | It still can't write to a log, or delete anything under 2 years old from one |
| **Repudiation:** "you deleted me without warning" | A warning is stored only after the email is handed over, and each run is counted. After deletion nothing says who it was, on purpose |
| **Information disclosure** | The answer, the record and the page hold counts only. Errors go to the server's log, not the caller |
| **Denial of service:** calling it over and over | Only with the secret. One run at a time, with a time limit |
| **Elevation** | The route does one thing and takes no input |

**What is left.** A game opened from a cache doesn't reach the server, so somebody who only ever does that looks unused,
unless collecting is on, when the shared script asks who is playing and that counts.
The warning gives them 14 days or more. A stopped account is warned like any other, though its owner can't sign in to keep
it. An address the warning can't reach is never deleted, and 50 households like that would hold up the others.

## Success signal

A run marked finished every day on `/admin/audit`, and no warning failures.
