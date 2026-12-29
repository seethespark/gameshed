# Backlog

What isn't built yet, in the order I propose. Ids are `GS` and a number, never reused. Sizes: S under a day, M a few days,
L a week or more of agent and review time.

### GS4 Privacy: impact assessment and privacy pages
**Status:** in progress · **Size:** M · **Plan:** stage 1 · **For:** person · **Branch:** `docs/gs4-privacy`

Agent drafts the assessment against the Children's code, a child's privacy page and an adult's one. Nick reviews, decides on the ICO fee, and signs off. **Blocks any public account.**

### GS5 Server structure and database
**Status:** todo · **Size:** L · **Plan:** stage 1 · **For:** agent.claude.opus

`make db` starts PostgreSQL 18 in Docker. The `collect_data` setting and the command that turns it on, tested missing, unreadable and with no database: all mean off. Split `main.go` into packages, with decisions as pure functions apart from I/O. Migrations, shadow logs, database roles, encrypted settings, error codes and UUIDv7 ids, all copied from `plinth` with their tests; a message catalogue; and test suites run against both memory and Postgres. `go run .` with no database must behave exactly as today. **Needs the data design approved.**

### GS35 Collect nothing unless told to
**Status:** in review · **Size:** S · **Plan:** stage 1 · **For:** person · **Branch:** `feat/gs35-collect-nothing`

Collecting is off, with the server and the browser both enforcing it, and the live privacy page. GS5 adds the setting that can turn it on.

### GS38 Choose where the production database runs
**Status:** todo · **Size:** S · **Plan:** stage 1 · **For:** person

Needed before accounts go live, not before they are built. The always-on VM is one choice, with backups to arrange. Then measure how long the first request takes, and settle who runs migrations.

### GS6 Sign up and sign in with email
**Status:** todo · **Size:** L · **Plan:** stage 2 · **Waiting:** GS5 · **For:** agent.claude.opus

Accounts, sessions and password sign-in, starting from `plinth`'s `identity` and `account` (raising its 8-character minimum to 15): sign up, verify, sign in, reset, change password, sign out, delete account. Breached-password check, rate limits, origin checks, nickname rules, email sending from `gameshed.fun`. Email goes through Postmark, starting from `plinth`'s `email`, with tracking off. **Needs from Nick, before it goes live:** a Postmark server for Game Shed, `gameshed.fun` verified as a sending domain, and its data processing agreement signed. Drawn as part of the shed, not as a bolted-on form.

### GS7 Google sign-in
**Status:** todo · **Size:** S · **Plan:** stage 2 · **Waiting:** GS6 · **For:** agent.claude.sonnet

Copied from `plinth`: PKCE, state and nonce, matched on Google's subject, with safe linking to an existing account. The button is hidden until the credentials are set. **Needs from Nick:** a Google OAuth client.

### GS8 Families and children's logins
**Status:** todo · **Size:** L · **Plan:** stage 2 · **Waiting:** GS6 · **For:** agent.claude.opus

The `child` sign-in method, guardianship, the parent's page and the generated passphrase (`spec.md` §3).

### GS9 Roles, passkeys and the admin area
**Status:** todo · **Size:** L · **Plan:** stage 2 · **Waiting:** GS6 · **For:** agent.claude.opus

Roles, starting from `plinth`'s `rbac`, with an allow and deny test for every route; the bootstrap command; passkeys required for administrators, and again after 12 hours; the `/admin` frame with Accounts, Roles, Settings and Audit.

### GS10 Tiers and gates
**Status:** todo · **Size:** M · **Plan:** stage 3 · **Waiting:** GS9 · **For:** agent.claude.opus

The gate function (`spec.md` §6) with a table-driven test of every line; closed games are not found; padlocks; `game.json`; safe caching; the admin page.

### GS11 Groups
**Status:** todo · **Size:** M · **Plan:** stage 3 · **Waiting:** GS10, GS8 · **For:** agent.claude.sonnet

Family and staff groups, invitations, a group's tier, opening a gate to a group. **Success:** a staff member plays an unreleased game in production and nobody else can see it.

### GS12 The shared script and play time
**Status:** todo · **Size:** M · **Plan:** stage 4 · **Waiting:** GS5 · **For:** agent.claude.sonnet

`/lib/shed.js`, added to pages as they are served; visits, active time and ready time; the switch to turn statistics off; daily, weekly and monthly totals; deletion after 90 days. Games must still work without it.

### GS13 Errors
**Status:** todo · **Size:** S · **Plan:** stage 4 · **Waiting:** GS12 · **For:** agent.claude.sonnet

Browser and server errors, grouped by fingerprint, with no personal data.

### GS14 Usage pages for administrators
**Status:** todo · **Size:** M · **Plan:** stage 4 · **Waiting:** GS9, GS12 · **For:** agent.claude.sonnet

Everything in `spec.md` §7, on one page per game and one overview.

### GS15 Feedback
**Status:** todo · **Size:** S · **Plan:** stage 4 · **Waiting:** GS9 · **For:** agent.claude.sonnet

Five faces and a comment; faces only for children; the admin page.

### GS16 Votes, and a shelf for any number of games
**Status:** todo · **Size:** M · **Plan:** stage 4 · **Waiting:** GS6 · **For:** agent.claude.sonnet

Stars and ordering, and the shed's inside redrawn so that 1 to 30 games fit in any order with the slate always there.

### GS17 Insights API
**Status:** todo · **Size:** M · **Plan:** stage 4 · **Waiting:** GS13, GS15 · **For:** agent.claude.opus

`standards.md` §6. Groups under five are suppressed and every call is audited.

### GS37 The "Something's wrong" button
**Status:** todo · **Size:** S · **Plan:** stage 4 · **Waiting:** GS8, GS9 · **For:** agent.claude.sonnet

Fixed choices and no typing, telling the administrator and a child's parent. Must be in place before GS23.

### GS36 Online Safety Act assessments
**Status:** todo · **Size:** M · **Plan:** stage 5 · **Waiting:** GS18 · **For:** person

Agent drafts the illegal content risk assessment and children's access assessment from Ofcom's own guidance; Nick uses Ofcom's checking tool, reviews and signs. **Blocks multiplayer going live.**

### GS18 Multiplayer: move and revise the spec
**Status:** todo · **Size:** S · **Plan:** stage 5 · **For:** agent.claude.opus

`roomservice/` becomes `multiplayer/`. Bring its spec into line with `spec.md` §10: accounts, family rooms and the binary format, byte by byte.

### GS19 Multiplayer: rooms, actions and updates
**Status:** todo · **Size:** L · **Plan:** stage 5 · **Waiting:** GS18 · **For:** agent.claude.opus

The service in memory, tested with the race detector.

### GS20 Multiplayer: tickets and room records
**Status:** todo · **Size:** M · **Plan:** stage 5 · **Waiting:** GS19, GS8 · **For:** agent.claude.opus

Both servers, sharing test vectors. The room's maker lets each friend in, and the rules for under-13s are enforced here.

### GS21 Multiplayer: saving, restarts and limits
**Status:** todo · **Size:** L · **Plan:** stage 5 · **Waiting:** GS19 · **For:** agent.claude.opus

Planned and crash restarts, every limit, a load test, and deployment. Runs at `play.gameshed.fun`. **Needs from Nick:** the VM.

### GS22 Multiplayer: the browser library
**Status:** todo · **Size:** L · **Plan:** stage 5 · **Waiting:** GS20 · **For:** agent.claude.opus

`Shed.multiplayer`: lobby, reconnecting, packing, checksums, and the fake network for tests.

### GS23 Tactical Command together
**Status:** todo · **Size:** M · **Plan:** stage 5 · **Waiting:** GS22 · **For:** agent.claude.sonnet

Two or three players; the AI takes the rest. **Success:** a game survives the service restarting halfway.

### GS24 Shed Golf together
**Status:** todo · **Size:** M · **Plan:** stage 5 · **Waiting:** GS22 · **For:** agent.claude.sonnet

Two to four, taking turns.

### GS25 Helium High together
**Status:** todo · **Size:** L · **Plan:** stage 5 · **Waiting:** GS22 · **For:** agent.claude.opus

First make the simulation handle several players, with no change to the solo game. Then the shared sky.

### GS26 Duck Face and Moth to a Flame together
**Status:** todo · **Size:** L · **Plan:** stage 5 · **Waiting:** GS22 · **For:** agent.claude.sonnet

Racing to a duck; sharing the lights. Moth needs levels designed for two.

### GS27 Tactical Command: saved games and difficulty
**Status:** todo · **Size:** M · **Plan:** stage 6 · **For:** agent.claude.sonnet

Carry on where you left off, and three levels that change how well the AI plays, not its rules.

### GS28 Tactical Command: Middle East
**Status:** todo · **Size:** L · **Plan:** stage 6 · **Waiting:** GS27 · **For:** agent.claude.opus

Its own spec first. One new rule, balanced by simulation as Europe was.

### GS29 Tactical Command: Central Africa
**Status:** todo · **Size:** L · **Plan:** stage 6 · **Waiting:** GS28 · **For:** agent.claude.opus

As GS28.

### GS30 Tactical Command: Americas
**Status:** todo · **Size:** L · **Plan:** stage 6 · **Waiting:** GS28 · **For:** agent.claude.opus

As GS28.

### GS31 Tactical Command: SE Asia
**Status:** todo · **Size:** L · **Plan:** stage 6 · **Waiting:** GS28 · **For:** agent.claude.opus

As GS28, with five powers.

### GS32 Helium High: characters
**Status:** todo · **Size:** M · **Plan:** stage 6 · **For:** agent.claude.sonnet

Four to choose from, each flying differently, none simply better. Proved with the balance bots.

### GS33 Helium High: wind and new hazards
**Status:** todo · **Size:** M · **Plan:** stage 6 · **For:** agent.claude.sonnet

Visible gusts and thermals, then storm clouds, kites and planes.

### GS34 Helium High: the daily run
**Status:** todo · **Size:** S · **Plan:** stage 6 · **For:** agent.claude.sonnet

One seed a day, the same sky for everyone. No streaks.
