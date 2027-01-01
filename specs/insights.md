# The Insights API (GS17)

How agents see how the live site is doing, without ever touching its database. `standards.md` §6 decides what it is;
`docs/insights.md` says how to use it; tables are in `docs/data-design.md`.

## The rule

**Nothing that could point to a person crosses it.** Each answer is built from counts, from words on a list, or from values
of a checked shape. Nothing anybody typed is passed on as it was.

## Where and when

`GET /insights/v1/events`, `feedback`, `errors`, `jobs`, `deploys`. JSON. There is nothing that writes.

**All of it, jobs and deploys too, is missing while `collect_data` is off** (not found). Jobs and deploys hold nothing about
anybody, but:

- reading a token and counting the caller's address is receiving something, and the rule is one rule;
- the admin pages are gone while it is off, so a token that still worked couldn't be revoked.

The price: with collecting off nobody can ask whether the daily job ran. `/admin/audit` is gone then too; the host's logs
are what is left.

## Tokens

- Made at `/admin/insights` (permission `insights.read`, and a passkey used in the last 12 hours) for a named agent. The
  name must be an agent's, such as `agent.claude.sonnet`.
- `gsi_` and 256 random bits. Shown once. Only its SHA-256 is kept.
- Works for 90 days, or until revoked. A new one for an agent ends its old one.
- It holds `insights.read` and nothing else: it is no account, and no other address looks at it.
- The page shows when each was last used.

## Calls

- `Authorization: Bearer <token>`, and nowhere else.
- A missing, wrong, ended or revoked token gets the same 401, no sooner than 250 ms after it was asked.
- 600 calls an hour from one address, whatever is sent, and 300 an hour for one token. Then 429.
- Every call is recorded: which token, which of the five (or `other`), the status and the time. Not the query, the answer
  or the address. A call that can't be recorded isn't answered. Refusals are recorded up to 600 an hour from everybody
  together, so that they can't fill the database.

## What is held back

**Fewer than 5** (`MinimumGroup`) is never said. Where it can be told who did something, it is 5 *people*; a player signing
in forty times is one.

**Nothing can be got by subtraction.** Each figure is for one fixed UK day or week, and no total of those figures is ever
answered beside them, nor the same things cut two ways. So the window only chooses which figures you see, and never changes
one. Events and feedback are answered only for days and weeks that are over, or a count seen twice would show one person
arriving. Events older than the records they come from aren't answered, or a day would shrink as rows were deleted.

### `events`

One line for each day each thing happened, and `count` null where held back. A day not listed had none.

| Event | From | Named as a success signal by |
|---|---|---|
| `joined`, `joined_google` (accounts made), `confirmed` | `sign_in_event` | sign-in, Google sign-in |
| `signed_in`, `signed_in_google`, `google_connected`, `google_failed` | `sign_in_event` | Google sign-in |
| `child_added`, `family_joined`, `handover_asked`, `handed_over` | `sign_in_event` | families |
| `kept_out_refused` (a banned address or Google account turned away. No account) | `sign_in_event` | evidence |
| `family_made` | `player_group` | |
| `concern_raised`, `concern_resolved` | `concern`. Counts only: no kind, room or child | feedback |
| `rooms_made`, `rooms_finished` (by the day each happened; 30 days back) | `multiplayer_room` | multiplayer |
| `rooms_reconnected` | `event_count` | multiplayer |
| `invitations_sent`, `invitations_joined`, `rooms_by_invitation` | `event_count` | friends |
| `games_played`: visits for each game, and the median load time | `play_visit` (90 days back) | usage |

`passkey_used` and `passkey_refused` (the admin spec's signal) are **left out**: only administrators have passkeys, so no
figure would ever be five people, and even "fewer than 5" would say which days Nick looked after the site.

**Reconnections.** The service and the web server don't know when a browser has got back into a room, but the browser does.
When the library is welcomed to a room it had been in and then lost, it posts to `/play/rooms/{code}/back`, and the web
server, if that player has a seat, adds one to the day's count (60 an hour each). So it measures **times a page that lost its
connection got back in without being reloaded**. It doesn't count somebody who reloaded or came back another day, it can't
say how many failed, it counts everybody once each time the service restarts, and it is the browser's word. It can't count
people, so 5 here is 5 times. Counting tickets instead would have counted every retry and every ten-minute renewal.

### `feedback`

One group for each week, page (a game, or `shed`) and build, shown only if 5 different people said something in it.
`ratings` and `average` need 5 different people to have given a face. `comments` need 5 different people to have written one,
then at most 20, in alphabetical order.

**Comments are redacted by keeping, not by removing.** A list of names and places could never be whole, so only words on a
list of about 1,600 everyday and game words are kept (`website/internal/insights/words.txt`), and a few marks. Everything else is
`[x]`: names, nicknames, numbers, anything with a digit. Addresses, emails, links, handles and postcodes go whole. A capital
letter in the middle of a sentence goes too, so that "Will" is not let through as a word. A comment with nothing left is
dropped, and each is cut at 300 characters. A child can't write one.

The cost: an agent loses some meaning ("the [x] is broken"). Words are added to the list by a change that is reviewed.

### `errors`

One line for each kind of fault seen 5 times or more: fingerprint, `route` (the game's page, or `server`), where in our code,
build, browser family, count, first and last day. **The message is not answered**: anybody can send one, saying anything,
including words meant to steer an agent. Only its kind is, if it is one of the known names (`TypeError` and the like).
`rarer` is how many kinds were seen fewer than 5 times. Five times is not five people: nothing records who met a fault.

### `jobs`

The daily deletion's runs: started, finished, and how many warning emails didn't go (held back from 1 to 4). `overdue` is
that none has finished in 26 hours. Never the counts of what was deleted: they are about people. **Nothing calls the job
daily yet** (`specs/deletion.md`), so expect `overdue`.

### `deploys`

The build that is running and when its commit was made, and every build that has run here with when a server first started
it. The commit is the host's own word (`VERCEL_GIT_COMMIT_SHA`, which Vercel sets itself) or the one built into the binary.
No setting or variable of ours is needed. A build is noted when a server starts with a database that is ready.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** guessing or stealing a token | 256 random bits, only the hash kept, 90 days, revocable, limited by address. All refusals look and take the same. `gsi_` lets a secret scanner find a leaked one |
| Making a token with a stolen session | Needs the permission and a passkey |
| **Tampering** | Nothing writes. The API's only writes are its own record of calls |
| **Repudiation:** "that agent never read it" | Every call recorded against its token; the site can't change the shadow log of tokens |
| **Information disclosure:** a person picked out of a small group | Held back under 5 people; no totals or second cuts; closed days only |
| A name or address in a comment | Only listed words are kept, and 5 people must have written |
| A name in an error | Messages are never answered; position, build and browser must have their expected shape |
| An id, nickname or room code | None is read into an answer. A test puts marked details in every table and fails if any comes out |
| **Words that steer an agent** | Comments are the one place text from outside gets through, cut to listed words. An agent treats them as data |
| **Denial of service** | Limits, a 90-day window (53 weeks for feedback), capped rows. An unknown caller costs one indexed read and at most a row |
| **Elevation:** a token used for something else | It is not a session. Only `/insights/v1/` reads it |

**What is left.**

- What somebody writes in listed words alone can still describe them ("I am the only girl in my team"). Five writers and no
  dates within the week make it hard to tie to anyone, not impossible.
- "Fewer than 5" still says that something happened: a day with `concern_raised` null had at least one.
- Two different events can be compared (6 joined, 5 confirmed). That gives no name and no held-back figure.
- Somebody deleting their account takes their comment out of a group, which an agent that had read it could notice.
- Visits and errors can't be tied to people, so their 5 is 5 visits or times.

## Success signal

Each agent with a token has a call answered 200 in the week (`/admin/insights`, "Last used"), and the test that nothing
personal comes out stays green.
