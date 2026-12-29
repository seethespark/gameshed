# Game Shed: specification

**Status:** draft for Nick's decision. Phase 1 (the shed, five games, the Go server) is built. This describes Phase 2.
Authoritative once approved. Tables are in [`docs/data-design.md`](docs/data-design.md), the plan and decisions in
[`PROGRESS.md`](PROGRESS.md), the work in [`backlog.md`](backlog.md).

## 1. What Phase 2 is for

Game Shed becomes a place people come back to: they have an account, play with friends and family, and tell us which
games are good. It must stay what it is now: open the door, pick a game, play within seconds.

**Rules that settle arguments, in order**

1. **Playing comes first.** A signed-out visitor can play every free game, with no pop-ups, banners or sign-up walls.
2. **Safe for a nine-year-old by default.** Everyone gets the settings we would choose for a child.
3. **Adding a game stays easy:** a folder with an `index.html`. Accounts, telemetry, gates and multiplayer come free.
4. **Games still open straight from disk,** without a server or an account.

**Not in Phase 2:** payments, a family subscription, chat, public profiles, leaderboards, native apps.

## 2. How it fits together

```
 Browser ──── pages, /api ────▶ Go web server (Vercel) ────▶ Postgres (Neon)
    │                                    │
    │                                    └─ signs multiplayer tickets
    └──────── WebSocket + ticket ──▶ Multiplayer service (Go, one always-on VM)
```

- **Everything on the server is Go,** including the sign-in, account and admin pages, rendered with `html/template`.
- **Sign-in, roles, gates and settings are Game Shed's own code,** in small packages under `internal/`, built to the
  standard's `features.md`. Tested code is copied from [`plinth`](https://github.com/nickwhiteley/plinth) v0.6.0 where it
  fits, with its tests, and is ours from then on. `plinth` is being discontinued, so nothing imports it. Passkeys, which it
  never had, come from the maintained `go-webauthn` library.
- **Not WorkOS.** It identifies every user by email address, and children here have none. It would also hold their data.
- **The multiplayer service** keeps its own Go module and deploys separately. It never touches the database.
- **Addresses:** the site is `gameshed.fun` and the multiplayer service `play.gameshed.fun`. The sign-in cookie belongs to
  the site alone and is never sent to the service.
- **Environment variables:** `APP_ENV`, `DATABASE_URL`, `ENCRYPTION_KEY`, plus `PORT` from the host. All else is a
  setting in the database.

**With no `DATABASE_URL`** the server runs as it does today: every game open, no accounts. `go run .` stays enough to
work on a game.

**If the database is down,** free games must still play. The server uses its last known gates and order; a fresh
instance uses each game's declared default. Sign-in and anything behind a tier or group stay closed.

### What a game is

A folder with `index.html`, and optionally `shed.svg` and `game.json`:

```json
{ "description": "Eat balloons, stay up.", "released": true, "players": { "min": 1, "max": 2 } }
```

With no `game.json`, a game is single-player and **not released**: only groups given access can see it (§6).

### The shared script

The server adds one line to each game's page as it serves it: `/lib/shed.js`. Game files don't change. It measures play
time, load time and errors, and gives games `window.Shed`:

| Call | Gives |
|---|---|
| `Shed.player` | `null`, or `{ nickname }` |
| `Shed.can("name")` | Whether a feature gate is open |
| `Shed.multiplayer` | Creating and joining rooms (§10) |

A game must work when `Shed` is missing.

## 3. People and signing in

| Who | Signs in with | Made by |
|---|---|---|
| **Visitor** | Nothing | |
| **Player, 13 or over** | Email and password, or Google | Themselves |
| **Child, under 13** | A username and passphrase. No email address | Their parent |

- **Sessions last 30 days and slide,** so anyone who plays at least once a month stays signed in.
- **Sign-up** asks for an email, a password and a nickname, and asks plainly whether you are 13 or over. If not, it
  explains how a parent can set you up. No birthday is asked for or stored.
- **Passwords** are at least 15 characters, with no other rules, checked against known breached passwords.
- **Nicknames** are the only name anyone else sees. They needn't be unique, and we say not to use a full name. Everyone
  chooses one; until then they are "New player". The name Google sends is usually a real one, so we never store it.
- **Email** is used for verifying an address and resetting a password. Nothing else, unless someone asks for it.

### Children

A parent is any adult with a verified email who says they are 18 or over and hold parental responsibility.

- **Creating:** the parent picks a nickname and a username. We generate a passphrase of four plain words
  (`otter-lantern-biscuit-moss`), shown once, which the parent can replace at any time.
- **The parent can** rename, reset the passphrase, sign the child out everywhere, allow or stop playing with friends
  outside the family, download what we hold, and delete the account.
- **The child is told** what their parent can see and do.
- **At 13** nothing changes by itself. The parent can hand the account over by adding the young person's email.
- **Deleting the parent's account** deletes their children's accounts too, after saying so.

A child's account has no email address anywhere, not even a made-up one.

### What everyone gets, because some of them are children

The UK's Children's code covers anyone under 18, and applies to online games likely to be used by them. Rather than
guess ages, one set of rules covers everybody:

- No chat, no free text between players, no public profiles, no friend search.
- No streaks, countdowns or messages designed to pull people back.
- No advertising, no third-party scripts, no location, no selling or sharing of data.
- Only one cookie: the one that keeps you signed in. Play statistics store nothing on the device.
- A short privacy page a ten-year-old can follow, and a fuller one for adults.

**Before any account goes live** there must be a data protection impact assessment, both privacy pages and a check of
whether an ICO fee is due (GS4). I can draft them; you decide and sign them off. This is not legal advice.

## 4. Roles

Two to start with. Roles are data, so more can be added without a release:

| Role | Can |
|---|---|
| **Player** | No permissions. What a player may do comes from being signed in, and from gates |
| **Administrator** | Everything below |

Permissions: `accounts.manage`, `roles.assign`, `roles.manage`, `gates.manage`, `groups.manage`, `settings.manage`,
`usage.read`, `feedback.read`, `votes.read`, `errors.read`, `audit.read`, `insights.read`.

- Every route declares its permission. Anything you may not see is "not found", never "forbidden".
- **Administrators must use a passkey** as well as signing in. The admin area doesn't go live without it (GS9).
- The first administrator is made by a command run with deployment credentials.
- Administrators can't sign in as someone else.

## 5. Admin area

One `/admin` section with a page per permission, in the standard's order: Accounts, Roles, Tiers and gates, Groups,
Settings, Usage, Votes, Feedback, Errors, Audit. Plain tables that work on a phone. Every change is logged with who made
it.

## 6. Tiers, groups and gates

**Tiers** are ordered: *Free* and *Family*, with Family switched off for now. Visitors sit below Free.

**Groups** are sets of accounts:

| Kind | For | Joined by |
|---|---|---|
| **Family** | A parent, another adult and their children | Children on creation; adults by invitation |
| **Staff** | Trying games in production before release | Added by an administrator |

A group can carry a tier, which lifts everyone in it. That is what a paid family plan will use later. Nothing sells it
yet.

**Every game and feature has a gate.** The first matching line decides:

1. This account is allowed or blocked by name.
2. One of this account's groups is allowed.
3. The gate is off: closed.
4. The gate has a minimum tier: open at or above it. Visitors count as the lowest tier.
5. Otherwise, open.

Groups come before "off" so that staff can play what nobody else can see. A separate **stop** switch closes a game to
everyone, groups included, for when something is badly wrong.

- An **unreleased** game is off, so nobody sees it except groups allowed in. That is how staff test in production.
- A **released** game above your tier shows on the shelf with a padlock and one line saying why.
- A new game folder starts off, and an administrator turns it on.

**What a gate can protect.** The server refuses to serve a closed game, and refuses a ticket for closed multiplayer. A
feature *inside* a game that has already been sent to the browser is only hidden: someone determined could turn it on.
Anything worth paying for must be a whole game, a separate file or something the server does.

**Caching.** Only games open to visitors may be cached publicly.

## 7. Usage

For administrators only. For each game, by day, week and month:

- **Players:** distinct signed-in accounts, and visits by children and signed-out visitors. We can't count those as people
  without tracking them, so we don't.
- **Time played:** mean and median per visit.
- **Load time:** median and 95th percentile until the game is ready.
- **Errors:** visits that hit one, as a share.
- **Multiplayer:** rooms started and finished.

**Measuring play time.** The clock runs only while the page is visible and there has been input in the last two minutes.
The browser sends a running total every 30 seconds and when the page is hidden, so a lost message costs little.

**Children** are counted as a total and never linked to an account. **Visit records are deleted after 90 days;** daily
totals are kept.

**Errors** record the game, message, position in the file, build and browser family, grouped so that one fault is one
line. Never page contents or anything typed.

## 8. Feedback

A button on the shed page and in each game's menu: five faces, and a text box of up to 4,000 characters. Signed-in
players only; a face or a comment is required; ten an hour. Children see the faces only, so they can't type personal
details to a stranger. Administrators see it newest first, by game, with the average and the trend.

## 9. Votes and the order of the shelf

Each signed-in player can put one star on any game they can play, and take it back. The shelf shows the most starred
first, and equal games newest first. A newly released game goes to the front for its first two weeks, or it would never
be found. Counts are shown to administrators only, though the order itself does hint at them.

The shelf must therefore work for any number of games, in any order, with the slate always kept: GS16.

## 10. Playing together

The room service in `roomservice/SPEC.md` is renamed the **multiplayer service** and moves to `multiplayer/`. Its design
stands, with these changes:

- **Signed-in players only.** The web server records each room, so it knows who made it before issuing a ticket.
- **Friends only.** Rooms are never listed and there is no matching with strangers. You send friends a link, and **the
  person who made the room lets each one in** by nickname, so a link that gets passed on doesn't admit a stranger.
- **Who can play with friends:** anyone 13 or over. A child under 13 can once their parent agrees; until then, only
  with their own family. The rule applies both to rooms they make and to rooms they join.
- **Binary messages, not JSON.** One header byte for type and seat, then variable-length numbers, then the game's own
  bytes. **Budgets, with overhead:** an action at most 32 bytes, controls at most 16, a Helium High sky at most 512
  (2,500 as JSON today). A test fails if a game goes over.
- **Fast:** 99% of messages leave the service within 5 ms of arriving.

### One library for every game

`Shed.multiplayer` holds everything games have in common, so a new game writes only its own rules:

- a lobby: create a room, copy the link, let friends in, start
- joining, reconnecting and the "waiting for…" screen
- actions in the same order for everyone, newest-wins updates, and snapshots
- helpers to pack numbers small
- a fake network for tests, with delay and dropped messages

```js
const room = await Shed.multiplayer.open({ seats: 2 });   // shows the lobby, resolves when everyone is ready
room.onAction((seat, bytes) => game.apply(seat, bytes));  // same order in every browser
room.act(bytes);        // reliable
room.cast(bytes);       // newest wins
room.save(bytes);       // host only
```

**Keeping browsers in step.** Different browsers can give very slightly different answers for functions such as sine, so
"everyone runs the same code" isn't enough by itself. After each action the player who made it sends a short checksum of
the result. If another browser disagrees, it takes the host's snapshot.

### Each game

| Game | Players | How |
|---|---|---|
| **Tactical Command** | 2–3 | Each takes a nation; the AI plays the rest. Can last for days |
| **Shed Golf** | 2–4 | Take turns on the same course and see each other's shots. Fewest wins |
| **Helium High** | 2 | One sky, fighting for balloons. Burps shove. Last one up wins |
| **Duck Face** | 2–4 | Same scraps, same clock. First duck the judge accepts wins the round |
| **Moth to a Flame** | 2 | Together: each controls half the lights |

Tactical Command first, as it is the most forgiving of delay. Helium High's simulation assumes one player and needs
changing before it can start.

## 11. Bigger games

Each gets its own spec before it is built.

- **Tactical Command:** saved games and three difficulty levels, then the four theatres, one at a time, each with one
  rule of its own. Personalities stay based on doctrine, terrain and supply.
- **Helium High:** four characters that fly differently, then wind and new hazards, then a daily run where everyone gets
  the same sky.

## 12. Security

| Threat | Where | Answer |
|---|---|---|
| **Spoofing** | Guessing passwords; a stranger with a child's username | Slow hashing, limits per account and address, same answer and timing for every failure. Passkeys for administrators |
| | Forged tickets | Ed25519 signature, 60-second life, tied to one account and room |
| **Tampering** | Forged requests from other sites | Same-site cookie and origin checks on every change |
| | Fake usage or votes | Totals capped and rate-limited; votes need an account. Usage is a guide, not evidence |
| **Repudiation** | "I didn't change that" | Shadow logs name who made every change; sign-ins are recorded |
| **Information disclosure** | Finding out who has an account | One message for unknown, wrong and inactive |
| | Unreleased games leaking | Closed games are "not found", including their drawings and names |
| | A child's details reaching strangers | Only nicknames are shared, only inside a room |
| **Denial of service** | Flooding sign-up, tickets or rooms | Limits per address and account; the service's own limits |
| **Elevation of privilege** | Reaching admin pages | Every route checks on the server; nobody grants what they don't hold |

## 13. How we'll know it worked

| Part | Signal |
|---|---|
| Accounts | Share of sign-ups that finish; sign-in failures |
| Families | Child logins made per parent, and used in the week after |
| Usage | Every game reports visits daily; its cost is under 50 ms of load time |
| Feedback and votes | Responses per 100 signed-in visits |
| Multiplayer | Rooms that reach a finished game; reconnections that succeed |

## 14. Open questions

None block approval. Nick answered the first four on 29 December 2026; see D13 to D16 in `PROGRESS.md`. Still to come, when
their items start: a Google OAuth client (GS7), an email sender for `gameshed.fun` (GS6) and the VM itself (GS21).
