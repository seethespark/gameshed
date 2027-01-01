# Backlog

What isn't built yet, in the order I propose. Ids are `GS` and a number, never reused. Sizes: S under a day, M a few days,
L a week or more of agent and review time.

### GS4 Privacy: impact assessment and privacy pages
**Status:** in progress · **Size:** M · **Plan:** stage 1 · **For:** person · **Branch:** `docs/gs4-privacy`

Agent drafts the assessment against the Children's code, a child's privacy page and an adult's one. Nick reviews, decides on the ICO fee, and signs off. **Blocks any public account.** Also to add: rooms (30 days) to the page and to a person's downloaded copy.

### GS38 The production database
**Status:** in progress · **Size:** S · **Plan:** stage 1 · **For:** person

Set up on 30 December 2026: the live site connects, finds every migration applied and collects nothing. **Left:** production-only variables, `gameshed.fun` as the main address, backups (encrypted, 30 days at most), how long a first request takes. GitHub applies migrations on each merge.

### GS47 Tune South East Asia once people have played it
**Status:** todo · **Size:** S · **Plan:** stage 6 · **Waiting:** people playing it · **For:** agent.claude.sonnet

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

### GS36 Online Safety Act assessments
**Status:** in review · **Size:** M · **Plan:** stage 5 · **For:** person

Drafted in `docs/online-safety/`. Start with its `README.md`. Nick runs Ofcom's checker, reads the pages the agent couldn't (listed in `sources.md`), decides what is marked `[TO DECIDE]`, and signs. **Blocks accounts as well as multiplayer:** family pages already show one person's nickname to another.

### GS43 Terms, and a way to report without an account
**Status:** todo · **Size:** S · **Plan:** stage 5 · **Waiting:** GS36 · **For:** person

Nick chooses the address and who covers when he is away. Then the agent puts the terms on the site from `docs/online-safety/terms-draft.md`, linked from the shed, joining and every room. **Blocks accounts.**

### GS52 Friends
**Status:** built · **Size:** L · **Plan:** stage 7 · **For:** person

Built to `specs/friends.md`: a list at `/friends`, links, becoming friends by being let into a game, and a parent's view at `/family`. **To check:** on the preview,
open `feature.friends` and `feature.multiplayer` at `/admin/gates`. With two accounts, become friends by a link and by a game, then remove each other. As a parent, look
at a child's list. Do children understand "Join and be friends"? **Before it opens on the live site,** review the levels in both online safety risk assessments (GS36).

### GS53 Friends invite to game
**Status:** built · **Size:** M · **Plan:** stage 7 · **For:** person

Built to `specs/friends.md`: tick friends in a game's lobby and **Ask them**; they see **Join** or **Not now** at the top of whatever page they have open. **To check:** on
the preview with friends open, ask somebody who is on the shelf, and somebody in the middle of a game. Is the strip in the way of a game on a phone? Is two minutes
long enough? Try **Don't ask me to play**, yourself and as a parent.
