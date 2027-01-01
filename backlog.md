# Backlog

What isn't built yet, in the order I propose. Ids are `GS` and a number, never reused. Sizes: S under a day, M a few days,
L a week or more of agent and review time.

### GS4 Privacy: impact assessment and privacy pages
**Status:** in progress · **Size:** M · **Plan:** stage 1 · **For:** person · **Branch:** `docs/gs4-privacy`

Agent drafts the assessment against the Children's code, a child's privacy page and an adult's one. Nick reviews, decides on the ICO fee, and signs off. **Blocks any public account.** Also to add: rooms (30 days) to the page and to a person's downloaded copy.

### GS38 The production database
**Status:** in progress · **Size:** S · **Plan:** stage 1 · **For:** person

Set up on 30 December 2026: the live site connects, finds every migration applied and collects nothing. **Left:** production-only variables, `gameshed.fun` as the main address, backups (encrypted, 30 days at most), how long a first request takes, and who runs `make production` after a deployment that brings a migration. Until it is run the games are unaffected, but accounts stop.

### GS39 Delete what has had its time
**Status:** built · **Size:** S · **Plan:** stage 2 · **For:** person

Built to `specs/deletion.md`. **To check:** run `gameshed-admin tidy` on your own machine, and look at `/admin/audit`.

### GS41 Run the deleting every day
**Status:** built · **Size:** S · **Plan:** stage 2 · **For:** person

Nick chose his multiplayer server, 31 December. A timer there asks the live site to do it each night (`specs/deletion.md`). **To check:** run `make multiplayer-server`,
which tries it once and says whether it works.

### GS7 Google sign-in
**Status:** built · **Size:** S · **Plan:** stage 2 · **Waiting:** a Google OAuth client · **For:** person

Built to `specs/google-sign-in.md`; never yet run against the real Google. **To check:** make a client (README), then on localhost join, connect, disconnect, add a password, and see that adding a child asks for one.

### GS8 Families and children's logins
**Status:** built · **Size:** L · **Plan:** stage 2 · **For:** person

Built to `specs/families.md`. **To check:** on your own machine with collecting on, make a login for a child, sign in with it on another device, and read the words on every page as a parent and as a nine-year-old.

### GS40 Handing a login over at 13
**Status:** built · **Size:** S · **Plan:** stage 2 · **For:** person

Built to `specs/families.md`. **To check:** hand a child's login to another address of yours, take it over, and look at the family page as each of them.

### GS9 Roles, passkeys and the admin area
**Status:** built · **Size:** L · **Plan:** stage 2 · **For:** person

Built to `specs/admin.md`. **To check:** on your own machine, join, run `go -C website run ./cmd/gameshed-admin make-admin`, add a passkey on a real device, and look round `/admin`.

### GS10 Tiers and gates
**Status:** built · **Size:** M · **Plan:** stage 3 · **For:** person

Built to `spec.md` §6. **To check:** on your own machine, close a game at `/admin/gates`, open it to accounts only, and look at the shelf signed out.

### GS11 Groups
**Status:** built · **Size:** M · **Plan:** stage 3 · **For:** person

Staff groups at `/admin/groups`; families arrived with GS8. **To check:** a member of a staff group plays a closed game and a visitor can't see it.

### GS12 The shared script and play time
**Status:** built · **Size:** M · **Plan:** stage 4 · **For:** person

`/lib/shed.js`, added to pages as they are served; visits, active time and ready time; the switch to turn statistics off; daily, weekly and monthly totals; noting a signed-in player's visit, as cached pages don't reach the server and their session would otherwise run out; deletion after 90 days. Games must still work without it. **To check:** With collecting on, play a game and see the visit at `/admin/usage`; turn statistics off at `/privacy` and see no more.

### GS13 Errors
**Status:** built · **Size:** S · **Plan:** stage 4 · **For:** person

Browser and server errors, grouped by fingerprint, with no personal data. **To check:** `/admin/errors` shows one line for each fault, with no names or typed words.

### GS14 Usage pages for administrators
**Status:** built · **Size:** M · **Plan:** stage 4 · **For:** person

Everything in `spec.md` §7, on one page per game and one overview. **To check:** The figures and chart read well on a phone.

### GS15 Feedback
**Status:** built · **Size:** S · **Plan:** stage 4 · **For:** person

Built to `specs/feedback.md`. **To check:** open `feature.feedback` at `/admin/gates`, send a face in a game and on the shed, and read it at `/admin/feedback`.

### GS16 Votes, and a shelf for any number of games
**Status:** built · **Size:** M · **Plan:** stage 4 · **For:** person

Built to `specs/shelf.md`. The shelf holds any number of games and scrolls from six. **To check:** open `feature.votes` at `/admin/gates`, star a game, and see the count at `/admin/feedback`.

### GS17 Insights API
**Status:** built · **Size:** M · **Plan:** stage 4 · **For:** person

Built to `specs/insights.md`; `docs/insights.md` tells an agent how to use it. It needs collecting on, so it isn't on the live site yet. **To check:** with
collecting on, make a token at `/admin/insights`, try the example in `docs/insights.md`, then revoke it and see it refused.

### GS45 A preview environment, and deploying the multiplayer server
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

`make preview`, its own database roles, and `make multiplayer-server`, after which the server updates itself from `main` and `vercel`. **To check:** run them, then see `https://play-preview.gameshed.fun/healthz` say ok.

### GS46 Tidy the top of the repository
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

The website is in `website/` and its games in `website/games/`. Every `make` command is still run from the top, where the `.env` files stay. Vercel's Root Directory
setting must be `website`. **To check:** `git pull`, then `make dev`.

### GS47 Tune South East Asia once people have played it
**Status:** todo · **Size:** S · **Plan:** stage 6 · **Waiting:** people playing GS31 · **For:** agent.claude.sonnet

A simple test player wins 10 to 34% of wars at Easy and 1 to 10% at Medium, against a fair share of 20%, and Hard is no harder than Medium for it. Rivals
playing each other are even. It is a poor stand-in for a person, so wait for real play before changing numbers. The Inca are also too strong at Hard when
rivals play each other (58%).

### GS48 Bind each encrypted setting to its name
**Status:** todo · **Size:** S · **Plan:** stage 6 · **For:** agent.claude.sonnet

Somebody able to change the database could swap one encrypted setting for another, as nothing ties the value to its name. The cipher can do it since GS44
(`EncryptFor`). Values already saved must still be read, and be bound when next saved.

### GS49 A content security policy for games while collecting is on
**Status:** todo · **Size:** S · **Plan:** stage 6 · **For:** agent.claude.sonnet

While collecting is off, the browser is told to let pages send nothing anywhere. While it is on, game pages have no such rule. They should have one that allows
this site and the multiplayer address and nobody else, so a mistake in a game can't send anything about a child elsewhere.

### GS50 Send email from gameshed.fun again
**Status:** blocked · **Size:** S · **Plan:** stage 1 · **For:** person · **Waiting:** Postmark lifting its temporary restriction

Verify `gameshed.fun` in Postmark, then change the default of `email_from`. A child or parent should see an address that matches the site they signed up to.

### GS51 GitHub deploys the databases and the multiplayer server
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

`make preview` or `make production`, then `make multiplayer-server`, on each merge into `main` or `vercel`. **To check:** run `make github-secrets`, then see the
Deploy action pass for both branches.

### GS37 The "Something's wrong" button
**Status:** built · **Size:** M · **Plan:** stage 4 · **For:** person

Built to `specs/feedback.md`. **To check:** as a child, say something is wrong; look at the parent's email and family page; then deal with it at `/admin/concerns`.

### GS36 Online Safety Act assessments
**Status:** in review · **Size:** M · **Plan:** stage 5 · **For:** person

Drafted in `docs/online-safety/`. Start with its `README.md`. Nick runs Ofcom's checker, reads the pages the agent couldn't (listed in `sources.md`), decides what is marked `[TO DECIDE]`, and signs. **Blocks accounts as well as multiplayer:** family pages already show one person's nickname to another.

### GS42 Names that can't carry a message, and removing somebody from a room
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

From GS36, built to `spec.md` §3. **To check:** as an administrator, reset a nickname, try to change it back, then allow it. Removing a player can be tried once GS22 has the lobby.

### GS43 Terms, and a way to report without an account
**Status:** todo · **Size:** S · **Plan:** stage 5 · **Waiting:** GS36 · **For:** person

Nick chooses the address and who covers when he is away. Then the agent puts the terms on the site from `docs/online-safety/terms-draft.md`, linked from the shed, joining and every room. **Blocks accounts.**

### GS44 Keeping what a serious report needs
**Status:** built · **Size:** S · **Plan:** stage 5 · **For:** person

Built to `specs/evidence.md`: a separate, encrypted copy kept for a year, so ordinary deletion isn't stopped; and **Stop and keep out**, which turns away the same
address or Google account. **To check:** read "Where this differs from the law's wording" against [SI 2026/268](https://www.legislation.gov.uk/uksi/2026/268/made),
which an agent knows only from summaries. Then, on your own machine, raise a concern, keep the evidence, download it and delete it.

### GS18 Multiplayer: move and revise the spec
**Status:** built · **Size:** S · **Plan:** stage 5 · **For:** person

`multiplayer/SPEC.md`. **To check:** read §3 on who gets in, and §11 on how each game plays.

### GS19 Multiplayer: rooms, actions and updates
**Status:** built · **Size:** L · **Plan:** stage 5 · **For:** person

The service, in `multiplayer/`, built to its `SPEC.md`. **To check:** with GS23, once it runs on the VM.

### GS20 Multiplayer: tickets and room records
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

Built to `multiplayer/SPEC.md` §3, in `website/internal/rooms`. Nothing uses it until GS22, and `feature.multiplayer` starts closed. **To check:** with GS23, make a game as a child whose parent hasn't agreed, and ask to join as somebody outside the family.

### GS21 Multiplayer: saving, restarts and limits
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

Built with GS19. Nick installs it from `multiplayer/deploy/README.md`, then runs the load test there: 99% within 5 ms on the real VM.

### GS22 Multiplayer: the browser library
**Status:** built · **Size:** L · **Plan:** stage 5 · **For:** person

Built to `specs/multiplayer-library.md`: the lobby, tickets, reconnecting and packing, with a pretend network for tests. No game uses it until GS23 to GS26. **To check:** with the first of those, play a friend on two phones, and turn one's connection off and on.

### GS23 Tactical Command together
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

Built to `website/games/tacticalcommand/SPEC.md` §16, for two up to the number of powers. **To check:** play a war with a friend on two phones, turning one off and on. Is waiting
bearable? Can you follow the computer's turns? Does it feel fair when the computer covers a friend's turn?

### GS24 Shed Golf together
**Status:** built · **Size:** M · **Plan:** stage 5 · **For:** person

Built to `website/games/shedgolf/SPEC.md` §8, for two to four friends. **To check:** press **Play with friends** on two or more phones. Is everybody putting at once better
than turns? Are 75 seconds after the first ball is in enough for a child? Can you read the name tags?

### GS25 Helium High together
**Status:** built · **Size:** L · **Plan:** stage 5 · **For:** person

Built to `website/games/heliumhigh/SPEC.md` §11: flyers, today's sky, and two friends in one sky. **To check:** with a friend on two phones, press **Play with a friend**.
Is it fun? Does a bump feel fair? Can you always tell which one is you? Does whoever made the game feel their flyer answer late?

### GS26 Duck Face and Moth to a Flame together
**Status:** built · **Size:** L · **Plan:** stage 5 · **For:** person

Built to `website/games/duckface/SPEC.md` §8, a race for two to four, and `website/games/mothtoaflame/SPEC.md` §8, ten houses for two. **To check:** play each on two phones. Is a race you can't see
fun, and are 20 seconds enough after the first duck? Are Moth's houses 4 to 7 and 9 too fiddly? Read item 6 in `docs/online-safety/measures.md`.

### GS27 Tactical Command: saved games and difficulty
**Status:** built · **Size:** M · **Plan:** stage 6 · **For:** person

Carry on where you left off, and three levels that change how well the AI plays, not its rules.

### GS28 Tactical Command: Middle East
**Status:** built · **Size:** L · **Plan:** stage 6 · **For:** person

Its own spec first. One new rule, balanced by simulation as Europe was. **To check:** play a war in the Middle East. Is holding Bubastis worth the trouble?

### GS29 Tactical Command: Central Africa
**Status:** built · **Size:** L · **Plan:** stage 6 · **For:** person

As GS28. **To check:** play a war in Central Africa. Do the rivers change what you do?

### GS30 Tactical Command: Americas
**Status:** built · **Size:** L · **Plan:** stage 6 · **For:** person

Built to `website/games/tacticalcommand/SPEC.md`: Mexica, Maya and Inca, and a harbour on both oceans. **To check:** play one war at Medium. Is it worth fighting for the second ocean?

### GS31 Tactical Command: SE Asia
**Status:** built · **Size:** L · **Plan:** stage 6 · **For:** person

Built to `website/games/tacticalcommand/SPEC.md`: five powers, a monsoon that turns each round, and three capitals to win. **To check:** play one war at Easy. Is the wind
clear, and can you win? A simple test player seldom does (GS47).

### GS32 Helium High: characters
**Status:** built · **Size:** M · **Plan:** stage 6 · **For:** person

Four to choose from, each flying differently, none simply better. Proved with the balance bots.

### GS33 Helium High: wind and new hazards
**Status:** built · **Size:** M · **Plan:** stage 6 · **For:** person

Visible gusts and thermals, then storm clouds, kites and planes.

### GS34 Helium High: the daily run
**Status:** built · **Size:** S · **Plan:** stage 6 · **For:** person

One seed a day, the same sky for everyone. No streaks.

### GS52 Friends
**Status:** todo · **For:** agent

Add an address book of friends to make starting multiplayer session easier. Friends can be added with a link (must be accepted before use). Family members are automatically added as friends. Using the multiplayer links already in existence will add the person as a friend if they accept. 
Add a management page to add or delete friends. Family members who are family managers can't be deleted.

### GS53 Friends invite to game
**Status:** todo · **For:** agent

Allow multiplayer games to be started with existing friends. A message pops up on the friends' screen asking if they want to join. Allow them to accept or reject.
Depends on GS52
