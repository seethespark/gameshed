# Progress

The plan, and a log of decisions and departures from the standard or the spec.

## Plan

| Stage | What people get | Items | State |
|---|---|---|---|
| **0 Agree** | This spec and data design approved | GS1 | done, 2026-12-29 |
| **1 Foundations** | Nothing visible: tests, CI, database, proof it runs on Vercel | GS4, GS38 (GS5, GS35 done) | in progress |
| **2 Accounts** | Sign in, family logins, roles | GS6–GS9, GS39–GS41 | done, 2027-01-01. Opens with GS4 |
| **3 Control** | Tiers, groups and gates. Staff can try games in production | GS10, GS11 | done, 2027-01-01 |
| **4 Listening** | Usage, errors, feedback, votes, a shelf for any number of games | GS12–GS17, GS37 | done, 2027-01-01 |
| **5 Together** | The multiplayer service, then each game | GS36, GS43, GS50 (GS18–GS26, GS42, GS44–GS46, GS51 done) | in progress |
| **6 Bigger games** | Theatres, characters, daily runs | GS47, GS54 (GS27–GS34, GS48, GS49 done) | in progress |
| **7 Friends** | An address book, and asking a friend to play | GS52, GS53 | built, 2027-01-01 |

Stages 1 to 3 are in order. Stage 6 needs none of the others except where marked, so it can run alongside. **Accounts
don't open to the public until GS4 is accepted.**

## Decisions

| # | Decision | Why | Who |
|---|---|---|---|
| D1 | Every page is rendered by Go. No SvelteKit. **Departs from the default stack** | `intent.md` says all back-end code is Go, and the site already is. One deployment, not two | Nick, 2026-12-29 |
| D2 | Children get logins of their own, made by a parent | | Nick, 2026-12-29 |
| D3 | Visitors can play free games without an account | | Nick, 2026-12-29 |
| D4 | Work goes through branches and pull requests on GitHub | `standards.md` §5 | Nick, 2026-12-29 |
| D5 | Sign-in, roles, gates and settings live in this repo, built to `features.md`, starting from code copied out of `plinth`. Not WorkOS | WorkOS identifies users by email address, and children have none | Nick, 2026-12-29 (approved) |
| D6 | Child accounts have no email address at all | We don't need one, so we don't ask | Nick, 2026-12-29 (approved) |
| D7 | No tenants. **Departs from "multi-tenant from day one"** | Game Shed is one place for the public. Groups give access; they don't separate data | Nick, 2026-12-29 (approved) |
| D9 | Passwords are at least 15 characters (replaced by D28) | Follows `features.md` | Nick, 2026-12-29 (approved) |
| D10 | Visit records are really deleted after 90 days. **Departs from logical deletes** | Keeping them serves nobody and is a risk to children | Nick, 2026-12-29 (approved) |
| D11 | Signed-out visitors are counted as visits, not people | Counting people would mean tracking them | Nick, 2026-12-29 (approved) |
| D12 | `/insights/v1` ships in stage 4, not with the first release | It needs the data first | Nick, 2026-12-29 (approved) |
| D13 | Don't depend on `plinth`. Its code and design may be copied | It is being discontinued | Nick, 2026-12-29 |
| D14 | `standards.md` is copied into this public repo | | Nick, 2026-12-29 |
| D15 | The site is `gameshed.fun`. The multiplayer service runs on an always-on VM | | Nick, 2026-12-29 |
| D16 | 13 to 17-year-olds can play with friends. Under-13s can with their parent's agreement | | Nick, 2026-12-29 |
| D17 | "Friends" means people sent a link and let in by whoever made the room. No friends list | Gives D16 real meaning without keeping a record of who children know | Nick, 2026-12-29 (approved) |
| D18 | Nothing about anyone is collected unless the `collect_data` setting is on. Missing or unreadable means off | Nick has no ICO registration yet. A setting in the database, as `standards.md` §3 asks; an environment variable was tried first and dropped | Nick, 2026-12-29 |
| D19 | PostgreSQL in local Docker for now. Neon unlikely; production host undecided. **Departs from the default stack** | | Nick, 2026-12-29 |
| D20 | Visits stay linked to accounts of players 13 and over | To see ongoing use. A code that changed daily was proposed and turned down | Nick, 2026-12-29 |
| D21 | A verified email and a declaration are enough of a check on a parent | Little is held, and there is no chat | Nick, 2026-12-29 |
| D22 | From the privacy review: a way to turn statistics off, the "Something's wrong" button, nickname rules, one short-lived Google cookie, reasons beside questions, and limits on how long everything is kept | | Proposed; approved by merging PR 4 |
| D23 | Sessions last 90 days from the last visit. **Departs from the 30 days in `features.md`** | Low-risk site; people shouldn't have to keep signing in | Nick, 2026-12-29 |
| D24 | Accounts nobody uses are deleted after one year, not two | | Nick, 2026-12-29 |
| D25 | Email goes through Postmark, with open and click tracking off | Nick already uses it, and `features.md` names it | Nick, 2026-12-29 |
| D26 | Admin pages ask for the passkey again after 12 hours, though the session lasts 90 days | An administrator can see everyone's details | Nick, 2026-12-29 |
| D27 | The lead agent reviews and merges every pull request, schema and security changes included, and deploys by merging `main` into `vercel`. Turning collecting on, and signing GS4 and GS36, stay with Nick | "This repo should be fast moving" | Nick, 2026-12-30 |
| D28 | Passwords are at least 8 characters, where the standard says 15 | This is a site for fun. Common and leaked passwords are still refused, and guesses limited. Administrators need a passkey as well | Nick, 2026-12-31 |
| D29 | Friends: a parent agrees to friends in general, not to each one. Joining by a game's link makes friends of the joiner and the maker. Invitations reach only somebody with the site open | The lead agent had proposed approval of each friend, and asking both after a game. Simpler to use; a parent sees the list and can remove anybody | Nick, 2027-01-01 |

## Log

- **2026-12-29** Phase 1 finished before the standard was adopted, so it has no item history. Its specs are in each
  game's folder.
- **2026-12-29** D8 (import `plinth`) was withdrawn before approval, replaced by D13. `features.md` still names `plinth` as its
  reference and will need changing in `standards`.
- **2026-12-29** `standards.md` was copied from the 0.1.1 on Nick's machine, which isn't released. GitHub has a different
  0.1.0 with later edits of its own. Refresh this copy once the two are brought together.
- **2026-12-29** Nick approved the spec, the data design and every proposed decision (PR 1). He also lets the lead agent review,
  accept and merge pull requests raised by its lower-cost sub-agents.
- **2026-12-29** GS2 accepted and merged by the lead agent (PR 3), after rerunning lint, the Go tests and the browser tests.
- **2026-12-29** GS3 closed. Password hashing works on Vercel. Its questions about Neon no longer apply; the same ones come back
  when a production database is chosen (GS38).
- **2026-12-29** GS35 merged by Nick (PR 5): the live site collects nothing and says so.
- **2026-12-29** GS5 merged (PR 6), with the last 4 characters of long settings kept readable, as Nick asked.
- **2026-12-29** GS6: confirming an address takes the password as well as the link (`specs/sign-in.md`). `spec.md` didn't say so.
- **2026-12-30** GS6 merged by Nick (PR 7).
- **2026-12-30** GS8: four decisions the spec left open. A parent's password is asked for before anything that gives a child more
  freedom. When a second adult joins, friends stop until both agree. Deleting a parent keeps children another adult looks
  after. A family has no name, as we don't need one. Handing over at 13 became GS40.
- **2026-12-30** GS32 (PR 10) and GS27 (PR 11) built by agents, reviewed and merged by the lead agent.
- **2026-12-30** GS9: changes made on the account pages now carry who made them into the log. Until then they were recorded
  with nobody's name, though `specs/families.md` said otherwise.
- **2026-12-30** Deploying is a pull request from `main` into `vercel`, as the lead agent may not write to branches directly.
- **2026-12-30** GS33 (PR 15) built by an agent, reviewed and merged. Thermals and planes stay on the game's later list.
- **2026-12-30** GS10 and GS11 built together, as staff groups are what the gates' second line needs. Exceptions and grants are
  links with no id of their own, unlike the first data design.
- **2026-12-30** GS7 (PR 14) built by an agent, reviewed and merged. The lead agent chose the stricter rule: anything that gives a child
  more freedom, or deletes one, needs a typed password, never only a Google sign-in, as a child may be at a parent's computer.
- **2026-12-30** GS38: Nick provided the production database. Its variables live in `.env.production`, apart from `.env`, and development
  refuses a database on another machine: in development collecting can be turned on, so pointing it at live data would get round GS4.
- **2026-12-30** GS34 (PR 21) built by an agent, reviewed and merged.
- **2026-12-30** GS18: tickets now carry the seat and nickname, and coming back after a break takes a fresh ticket. That replaced
  reconnect tokens. A connection must renew its ticket every 15 minutes, so stopping an account or a parent's change of mind reaches a
  game in progress.
- **2026-12-30** GS39 and GS40 (PR 24) built by an agent, reviewed and merged. Migration 0007 was written before its data design was
  approved; the lead agent approved both together (D27). Nothing runs the deleting daily yet (GS41).
- **2026-12-30** GS20: rooms and seats aren't in the shadow log, against the standard that every entity table has one. They change every
  few minutes in play and go after 30 days, like sessions. Migration 0009 comes before 0008, which GS12 holds. A seat is never reused,
  because the service would take the newcomer for whoever left. An export of somebody's data doesn't list their rooms yet: added to GS4.
- **2026-12-30** GS36 drafted by an agent (PR 30). Three findings change the plan: the Act probably applies from accounts, not only
  multiplayer; a nickname that changes freely could carry messages (GS42); and people without an account must be able to report (GS43).
- **2026-12-30** GS38: Nick set up the live database. Checked from outside: the server connects with no warning, every game serves, and
  `/join` and `/play/rooms` don't exist, so nothing is collected.
- **2026-12-30** GS42: a room keeps each player's nickname as it was when they asked. That also gives GS37 the names at the time.
- **2026-12-30** GS12, GS13 and GS14 (PR 29) built by an agent, reviewed and merged with their tables. Visits and errors keep only the UK
  day, so a child's visit can't be matched to when they signed in. The usage tables aren't logged and have no extract views. Totals
  hide groups under 5. Browser tests now run one at a time.
- **2026-12-30** GS19 and GS21 (PR 31) built by an agent, reviewed and merged. Building it settled what the spec had left open: nobody is
  welcomed while a room recovers, actions are taken in turn, and a room takes a newer game when nobody else is connected. 100 rooms of
  Helium High here: the service adds 0.26 ms at the 99th percentile and uses 30 MB. The VM is still to be tried.
- **2026-12-30** GS25 part 1 (PR 34) built by an agent, reviewed and merged. 132 recorded solo runs match the game before and after. With
  equal bots a round lasts about 95 s, and neither seat nor any flyer wins more than 55%. Only bots have played it.
- **2026-12-30** Vercel: the environment variables now apply to Production only. Previews had them too, so could reach the live database.
- **2026-12-30** GS15 and GS37 (PR 35) built by an agent, reviewed and merged with their tables. None of the three is in the shadow log,
  which would keep comments past their two years. A concern keeps the names it was about after an account is deleted, until two years
  after it is dealt with.
- **2026-12-30** GS22 (PR 37) built by an agent, reviewed and merged. Somebody joining isn't told whose game it is until they have asked, as
  the server tells a stranger nothing. Reconnections that succeed aren't counted anywhere yet, so half its success signal waits for GS17.
- **2026-12-30** GS28 and GS29 (PR 36) built by an agent, reviewed and merged. Medium is balanced; at Hard, Babylon and Luba run ahead and
  Kongo is very hard to win with. The history is stylised: Egypt, Babylon and Persia were not all free rivals when the canal was dug.
- **2026-12-30** GS28 and GS29 (PR 36) built by an agent, reviewed and merged. Medium is balanced; at Hard, Babylon and Luba run ahead and
  Kongo is very hard to win with. The history is stylised: Egypt, Babylon and Persia were not all free rivals when the canal was dug.
- **2026-12-30** GS45: the preview has its own database roles (`gameshed_app_preview`), because PostgreSQL's roles belong to the whole server.
  With shared ones, a preview could have read live records, and resetting its password would have locked the live site out. `make migrate`
  refuses a database set up for another environment.
- **2026-12-30** GS45: the multiplayer server asks GitHub for changes instead of being told, so it holds no secret and GitHub has no way in.
- **2026-12-30** GS16 (PR 39) built by an agent, reviewed and merged with its table. With stars showing, shelves are taller and scroll from
  three games. The order is read once a minute; if it can't be, the shelf keeps its default order.
- **2026-12-30** GS22 (PR 37) built by an agent, reviewed and merged. Somebody joining isn't told whose game it is until they have asked, as
  the server tells a stranger nothing. Reconnections that succeed are counted from GS17 on.
- **2026-12-30** GS28 and GS29 (PR 36) built by an agent, reviewed and merged. Medium is balanced; at Hard, Babylon and Luba run ahead and
  Kongo is very hard to win with. The history is stylised: Egypt, Babylon and Persia were not all free rivals when the canal was dug.
- **2026-12-30** GS17 (PR 41) built by an agent, reviewed and merged with its tables. It departs from `standards.md` §6: no SLO burn, as there are no
  targets yet; errors come without their messages, as anybody can send one saying anything; and all of it is missing while collecting is off, as
  tokens couldn't be revoked then. On a small site most counts will be held back. It reads Vercel's own `VERCEL_GIT_COMMIT_SHA`, not a setting of ours.
- **2026-12-30** GS25 part 2 (PR 43) built by an agent, reviewed and merged. The maker's own controls wait up to a tenth of a second, so that making the
  game is no advantage: bots flying as guest win 46% at 80 ms each way. The quick check allows 35 to 65%, as 90 rounds vary that much; the full one 42 to 58%.
  Results can't be trusted from an edited page, and nothing is kept or ranked, so that is accepted.
- **2026-12-30** GS24 (PR 42) built by an agent, reviewed and merged. Everybody putts at once, where `spec.md` §10 had said turns: nobody waits. Balls pass
  through each other. Each browser works out only its own ball and sends where it stopped, as browsers' arithmetic can differ in the last digit.
  the server tells a stranger nothing. Reconnections that succeed aren't counted anywhere yet, so half its success signal waits for GS17.
- **2026-12-30** GS28 and GS29 (PR 36) built by an agent, reviewed and merged. Medium is balanced; at Hard, Babylon and Luba run ahead and
  Kongo is very hard to win with. The history is stylised: Egypt, Babylon and Persia were not all free rivals when the canal was dug.
- **2026-12-30** GS45: the preview has its own database roles (`gameshed_app_preview`), because PostgreSQL's roles belong to the whole server.
  With shared ones, a preview could have read live records, and resetting its password would have locked the live site out. `make migrate`
  refuses a database set up for another environment.
- **2026-12-30** GS45: the multiplayer server asks GitHub for changes instead of being told, so it holds no secret and GitHub has no way in.
- **2026-12-31** GS30 and GS31 (PR 44) built by an agent, reviewed and merged. South East Asia is won with any three capitals, as five powers holding out for
  all of them never ended. Two balance targets aren't met: a simple player's wins there don't fall from level to level, and the Inca's barely fall from Medium
  to Hard. The test prints both without failing; GS47 returns to them. Some place names are from general knowledge, not checked against a source.
- **2026-12-31** Vercel refused every build with GS22 in it: `multiplayer/` in `.vercelignore` also left out `website/internal/multiplayer`. The live site kept its
  last good build. `make test` now builds the server from only what Vercel is sent, and nothing is merged or deployed while Vercel's own build is failing.
- **2026-12-31** GS41: the nightly timer asks the site over the web, where the backlog had recommended running `gameshed-admin` on the server. That would have
  put the live database's password on a machine facing the internet; this puts a secret there that can only start a run.
- **2026-12-31** GS23 (PR 47) built by an agent, reviewed and merged. Accepted: a friend who digs into their browser can foresee the dice, or send legal moves for
  the computer's nations, as the room can't prove who is host. Changed at review: a friend not seen since you came back can be covered after 10 minutes, not
  30 seconds, because in a war of days everybody is away between turns.
- **2026-12-31** GS26 (PR 51) built by an agent, reviewed and merged. Duck Face sends only that the judge accepted a duck, and a fixed "Quack", so no player can
  show another a picture; a test reads every message. A doctored browser could claim a duck, accepted among friends let in by name. In Moth the maker's
  browser runs the moth. "Neither can do it alone" means a wide search found no way, not a proof.
- **2026-12-31** GS44 (PR 53) built by an agent, reviewed and merged with its tables. A copy rather than a block on deletion, so nobody is tipped off and deletion
  stays simple. `evidence_hold` and `kept_out_identity` are really deleted, not logically, and the second has a hash for a key: both hold more than should outlast
  its use. The year runs from the copy, not from the report as the law has it, so the page says to extend. Nobody can list who is kept out.
- **2026-12-31** GS46 (PR 55): the website moved into `website/`, its games into `website/games/`, by an agent. 536 addresses answered the same before and after, but
  for five of the games' test files, whose paths changed. A branch made before this must have main merged into it before Vercel can build it.
- **2026-12-31** Vercel builds only `main`, which is preview, and `vercel`, which is live. The free plan's daily limit held up a deployment after a day of building every
  push to every branch. Branches lose their own previews, and a pull request no longer shows Vercel's result: `scripts/vercel-build.sh` stands in for it.
- **2026-12-31** Emails come from `gameshed@seethespark.com`, not `shed@gameshed.fun`, because of a temporary restriction in Postmark. It is the default of the
  setting `email_from`, so an environment where that was set by hand keeps what it was given. GS50 changes it back.
- **2026-12-31** GitHub now deploys the databases and the multiplayer server on each merge, at Nick's request (GS51). This gives up the earlier rule that GitHub held no
  key to the server. In exchange: a key of its own, secrets that only `main` or `vercel` can read, actions named by commit, and parts of secrets hidden in the public logs.
- **2026-12-31** CI took 13 minutes, nearly all of it 71 browser tests in a queue. Eight machines now take a share each, and the game tests run side by side.
  No test was dropped. `website/e2e/seconds.json` evens the shares out; a new file is run without being in it.
- **2027-01-01** Nick accepted every built item, so they leave the backlog: GS39, GS41, GS7, GS8, GS40, GS9, GS10, GS11, GS12, GS13, GS14, GS15, GS16, GS17, GS45, GS46, GS51, GS37, GS42, GS44, GS18, GS19, GS20, GS21, GS22, GS23, GS24, GS25, GS26, GS27, GS28, GS29, GS30, GS31, GS32, GS33, GS34. What was left to do in GS7 (the real Google),
  GS21 (the load test) and GS44 (the law's own text) is in the README's list.
- **2027-01-01** GS52: a room now asks before somebody joins whether it would make them friends, which adds one address to `multiplayer/SPEC.md` §3. "Don't ask again"
  can't be undone outside the family. "Something's wrong" beside a friend doesn't say which friend, as a concern's tables only know rooms.
- **2027-01-01** GS53: a page in view asks the web server every 15 seconds whether a friend wants to play, for anybody with friends or family on their list: 240 requests in
  an hour. If that nears what the host allows, the multiplayer service carries it instead. The strip asks "Leave this game?" on every game's page, as it can't tell whether one is being played.
- **2027-01-01** GS49, accepted by the lead agent as nothing visible changed: while collecting is on, games and the shed may send to this site and the multiplayer service only.
  A game could still open another address in the tab; a policy can't stop that.
- **2027-01-01** GS48 shipped in two steps, reading bound settings before writing them, so that the live site could always be rolled back one step. **Don't roll back past
  pull request 77:** older code can't read a bound setting, and would start with none.
- **2027-01-02** CI ran everything twice for each change, 38 minutes a time by GitHub's count, which would use up a private repository's allowance. Now it runs what a change
  can affect (`scripts/ci-plan.js`), skips code that has passed already, and runs everything at most once a night. `ci` is the one check to wait for.
- **2027-01-02** The repository stays public, at Nick's agreement. Backups of the database will go in a private repository of their own (GS38).
- **2027-01-02** Nightly backups run from the private repository `seethespark/backups` (GS38): dumped as `gameshed_owner`, restored into a throwaway database as proof,
  encrypted and kept 30 days. The first restored 70 tables. Restoring was rehearsed with a login that is no superuser.
