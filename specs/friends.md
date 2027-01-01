# Friends, and asking one to play (GS52, GS53)

**Draft, for Nick to decide.** Each question marked **[DECIDE]** has the answer this draft assumes. Nothing is built yet.

A list of people you have agreed to be friends with, so that starting a game takes two taps instead of sending a link. Like accounts, none of
it exists while `collect_data` is off. It needs `feature.multiplayer` and a gate of its own, `feature.friends`, which starts closed.

## What it is like

- **You finish a game with Sam.** The screen asks "Be friends with Sam?" Sam is asked the same. You both say yes, and that's it.
- **Next day,** you open Shed Golf and press **Play with friends**. Sam, Priya and your brother are listed. You tap two of them, then
  **Ask them**.
- **Sam is on the shelf.** A strip slides in at the top: "Ada wants to play Shed Golf. **Join** / **Not now**". Join goes straight to the lobby.
- **Priya isn't on the site.** You aren't told. After two minutes your lobby says "Nobody else has come yet", with the link to send.

## Pages

| Address | For |
|---|---|
| `/friends` | Your friends, **Make a link**, requests waiting for you, and removing somebody |
| `/friends/#add=K7QM2XWP` | Somebody's link: "Be friends with Ada?" **Yes** / **No**. The code stays out of logs, as a room's does |
| `/family` | For a parent: each child's friends, those waiting for approval, and removing one |
| A game's lobby | Your friends, to ask. Making a link works as it does now |

## Becoming friends

- **Both people say yes, always.** Nobody is ever added by one side.
- **A link** works for one person, for 7 days. You can have five open and cancel any. Whoever opens it says yes, and then you
  see their nickname and say yes too, as with rooms: a link that is passed on doesn't let a stranger in.
- **After a game** played through a room's link, everybody in it is asked about each of the others. Nobody is told that somebody said no.
  **[DECIDE 2]** The item says that using a room's link makes you friends. This draft asks both people afterwards, because letting somebody into
  one game isn't agreeing to hear from them again.
- **Family** are friends from the start and the list follows the family: no asking, and somebody who leaves the family leaves the list. An adult
  who manages the family can't be removed. Brothers and sisters can be hidden from your list, and shown again.
- **Under 13,** it takes the parent's existing agreement to friends. **[DECIDE 1]** And a parent approves each new friend by nickname, from an
  email or `/family`, before it counts. With two parents, either approves and either can remove. If a parent stops friends altogether, the list
  stays but nobody on it can ask or be asked.
- **At most 100 friends.**

## Removing and blocking

- Removing is at once, for both, and the other isn't told. Their list is simply shorter.
- **Remove and don't ask again** also stops them asking to be friends, or to join a room you made.
- **Something's wrong** (GS37) is beside every friend and every request.

## Asking a friend to play

- Whoever makes the room asks. Asking is letting in: a friend who presses **Join** gets a seat without being let in again. If the seats
  are full, they are told so.
- **The strip** shows on the shelf and in any game, on a page that is open and in view. It sits at the top, never covers the controls, makes no
  sound and doesn't stop a game. **Join** during a game first asks "Leave this game?"
- **[DECIDE 3]** It reaches only somebody with Game Shed open. No email and no phone notification.
- An invitation lasts **2 minutes**, or until the room fills or ends.
- **Nobody is told who is online.** "We've asked Sam" is the same whether Sam is there, says no, or is away.
- **Not now** tells the other nothing. Three to the same person in an hour and they can't ask you again that day.
- At most 20 invitations an hour from one person, and one at a time to each friend.
- **Not today:** a switch on `/friends`, and for a parent on `/family`, that stops every invitation until it is turned back.
- The under-13 rule is checked when asking, when joining and at every ticket, as rooms already do.

**How it arrives.** A signed-in page in view asks `GET /play/invitations` every 15 seconds, only if that person has a friend. It is
simple and needs nothing new. At many players it would use up the free plan: an hour's play is 240 requests. Then the multiplayer
service would carry it instead. The count is watched on `/admin/usage`.

## Data

| Table | Holds | Kept |
|---|---|---|
| `friendship` | Two accounts, when each agreed, which parent approved, when it ended | Until either removes it or is deleted, then 30 days |
| `friend_link` | A hash of its code, whose it is, who used it, when it ends | 7 days after it ends |
| `friend_refusal` | Who won't be asked by whom | Until taken back, or either account is deleted |
| `room_invitation` | Room, who is asked, when, and the answer | With the room |

Each has its shadow log and its line in `manifest.go`. The pair in `friendship` is kept in one order, so that it can't be there twice.
Family isn't stored here: it is read from the family.

A friend sees your nickname and nothing else: not your age, your family, your other friends, or when you last played. The privacy papers
(GS4) and the online safety papers (GS36) change to say this **before it opens**.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** somebody takes a friend's nickname | Friends are accounts, not names. A request from somebody new is marked "New", whatever they are called |
| **Tampering:** asking on another's behalf, or joining on somebody else's invitation | The server checks both ends against the session, every time |
| **Repudiation:** "I never agreed" | Both answers, and a parent's, are in the shadow log |
| **Information disclosure:** finding out who has an account, is under 13 or is online | No search. Every refusal reads the same, and no answer depends on being online |
| **Denial of service:** pestering by invitations | The limits above, **Not now**, **Not today** and **don't ask again** |
| **Elevation:** an adult befriends a child to keep reaching them | A parent approves each friend and sees the list. No messages exist, only an invitation to a game |

**What is left.** Somebody of 12 who said they were 13 has no parent to approve. They get the same limits and the same button.

## Building it

1. **GS52:** the tables, `internal/friends` with its rules as pure functions, `/friends`, links, family, and the parent's side.
2. **GS52:** the question after a game, in the shared library, so that every game gets it at once.
3. **GS53:** invitations, the strip in `shed.js`, and the list in the lobby. Each game needs no change of its own.

## Success signal

Rooms started by asking a friend rather than by a link, each week, and how many invitations are joined. Both are counts, with nothing about who.
