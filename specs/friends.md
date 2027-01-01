# Friends, and asking one to play (GS52, GS53)

Nick decided three things on 1 January 2027: a parent agrees to friends in general, not to each one; joining by a game's link makes you
friends; and an invitation reaches only somebody with Game Shed open.

A list of people you have agreed to be friends with, so that starting a game takes two taps instead of sending a link. Like accounts, none of
it exists while `collect_data` is off. It needs `feature.multiplayer` and a gate of its own, `feature.friends`, which starts closed.

## What it is like

- **You send Sam a link to a game.** Sam presses **Join and be friends**, and you let Sam in. You play, and now you are friends.
- **Next day,** you open Shed Golf and press **Play with friends**. Sam, Priya and your brother are listed. You tap two of them, then
  **Ask them**.
- **Sam is on the shelf.** A strip slides in at the top: "Ada wants to play Shed Golf. **Join** / **Not now**". Join goes straight to the lobby.
- **Priya isn't on the site.** You aren't told. After two minutes your lobby says "Nobody else has come yet", with the link to send.

## Pages

| Address | For |
|---|---|
| `/friends` | Your friends, **Make a link**, people who have used your link, and removing somebody |
| `/friends/#add=K7QM2XWP` | Somebody's link: "Be friends with Ada?" **Yes** / **No**. The code stays out of logs, as a room's does |
| `/family` | For a parent: each child's friends, and removing one |
| A game's lobby | Your friends, to ask. Making a link works as it does now |

## Becoming friends

- **Both people say yes, always.** Nobody is ever added by one side.
- **A link** works for one person, for 7 days. You can have five open and cancel any. Whoever opens it says yes, and then you
  see their nickname and say yes too, as with rooms: a link that is passed on doesn't let a stranger in.
- **Joining by a game's link** makes you and whoever made the game friends, at the moment you are let in. Both are told first: the button to
  join says **Join and be friends**, and the lobby says "Letting Sam in makes you friends". Two people who both joined somebody else's game don't
  become friends with each other, as neither chose the other.
- Somebody you removed becomes a friend again if you let them into a game. **Remove and don't ask again** stops that.
- While `feature.friends` is closed, joining a game makes nobody friends, and the words are as they were. Opening it changes nothing that is past.
- **Family** are friends from the start and the list follows the family: no asking, and somebody who leaves the family leaves the list. An adult
  who manages the family can't be removed. Brothers and sisters can be hidden from your list, and shown again.
- **Under 13,** it takes the parent's existing agreement to playing with friends, and no more: a parent doesn't approve each one. Until then
  only family are on the list, as family always are. A parent sees the list at `/family` and can remove anybody from it, and removing there
  always means "don't ask again". If a parent stops friends, the list stays, hidden, and nobody on it can ask or be asked.
- **The words by the parent's switch** say what it allows: playing with friends, and keeping them on a list that lets them ask again.
- **At most 100 friends.** Somebody let into a game beyond that plays, and isn't added.

## Removing and blocking

- Removing is at once, for both, and the other isn't told. Their list is simply shorter.
- **Remove and don't ask again** also stops them asking to be friends, or to join a room you made.
- **Something's wrong** (GS37) is beside every friend and every request.

## Asking a friend to play

- Whoever makes the room asks. Asking is letting in: a friend who presses **Join** gets a seat without being let in again. If the seats
  are full, they are told so.
- **The strip** shows on the shelf and in any game, on a page that is open and in view. It sits at the top, never covers the controls, makes no
  sound and doesn't stop a game. **Join** during a game first asks "Leave this game?"
- It reaches only somebody with Game Shed open. No email and no phone notification.
- An invitation lasts **2 minutes**, or until the room fills or ends.
- **Nobody is told who is online.** "We've asked Sam" is the same whether Sam is there, says no, or is away.
- **Not now** tells the other nothing. Three to the same person in an hour and they can't ask you again that day.
- At most 20 invitations an hour from one person, and one at a time to each friend.
- **Don't ask me to play:** a switch on `/friends`, and for a parent **Don't let friends ask them to play** on `/family`. It stops every
  invitation until it is turned back. With two adults, either one's switch stops them, and the child can't undo it.
- The under-13 rule is checked when asking, when joining and at every ticket, as rooms already do.

**How it arrives.** A signed-in page in view asks `GET /play/invitations` every 15 seconds, only if that person has a friend. It is
simple and needs nothing new. At many players it would use up the free plan: an hour's play is 240 requests. Then the multiplayer
service would carry it instead. The count is watched on `/admin/usage`.

## Data

| Table | Holds | Kept |
|---|---|---|
| `friendship` | Two accounts, when they became friends and how (link or game), when it ended | Until either removes it or is deleted, then 30 days |
| `friend_link` | A hash of its code, whose it is, who used it, when it ends | 7 days after it ends |
| `friend_refusal` | Who won't be asked by whom | Until taken back, or either account is deleted |
| `room_invitation` | Room, who is asked, when, and the answer | With the room |

Each has its line in `manifest.go`. All but `room_invitation` have a shadow log: like rooms and seats, it changes too often and goes
with its room. The pair in `friendship` is kept in one order, so that it can't be there twice.
Family isn't stored here: it is read from the family.

A friend sees your nickname and nothing else: not your age, your family, your other friends, or when you last played. The privacy papers
(GS4) and the online safety papers (GS36) change to say this **before it opens**.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** somebody takes a friend's nickname | Friends are accounts, not names. A request from somebody new is marked "New", whatever they are called |
| **Tampering:** asking on another's behalf, or joining on somebody else's invitation | The server checks both ends against the session, every time |
| **Repudiation:** "I never agreed" | When and how they became friends is in the table, and every change in its shadow log |
| **Information disclosure:** finding out who has an account, is under 13 or is online | No search. Every refusal reads the same, and no answer depends on being online |
| **Denial of service:** pestering by invitations | The limits above, **Not now**, **Don't ask me to play** and **don't ask again** |
| **Elevation:** an adult befriends a child to keep reaching them | A parent must have agreed to friends, sees the list and can remove anybody for good. Each side says yes once. No messages exist, only an invitation to a game |

**What is left.** A child whose parent agreed to friends can add somebody the parent doesn't know, and that person can then ask again. The parent
finds out only by looking. This is Nick's decision, and the risk assessments must say so. Somebody of 12 who said they were 13 has no parent here at all. They get the same limits and the same button.

## Building it

1. **GS52:** the tables, `internal/friends` with its rules as pure functions, `/friends`, links, family, and the parent's side.
2. **GS52:** becoming friends when let into a game, and the words for it in the shared lobby, so that every game gets it at once.
3. **GS53:** invitations, the strip in `shed.js`, and the list in the lobby. Each game needs no change of its own.

## As built (GS52)

- **The button learns by asking.** Somebody who opens a room's link but hasn't asked yet gets "not found" for the room, so the library sends
  `POST /play/rooms/{code}/friends`, which answers only `{"friends": true}` or `false`. It is `true` only when the two would become friends.
  Every other reason, and more than 30 asks an hour, reads as `false` and the words are as before. The maker gets the same mark beside
  each person asking.
- **Links.** The code is kept as a keyed hash (HMAC), with a key derived from the encryption key. Making is limited to 20 an hour; opening
  and saying yes to 30 an hour together, counted before anything is looked up.
- **One set of rules for links and games:** friends open to both, not one family, both allowed to play with friends, neither has said
  "don't ask again" about the other, and neither already has 100. A link between two who are friends already reads as not working.
- **Saying No** when you open a link does nothing: the link stays usable. If the rule fails at the owner's Yes, the link is closed.
- **Don't ask again** can't be undone, except between brother and sister, where it is **Hide** and **Show again**. It never stops family
  playing together.
- **Family** means everybody in the family, those who took their own login over too. Only somebody who doesn't manage it can hide, and only
  another who doesn't. A friend who becomes family shows once, as family; the friendship is kept, and shows again if they leave.
- **Something's wrong** is the ordinary button (`/concern`). It doesn't carry which friend: a concern's context is a room's, and carrying a
  friend would need a change to its tables.
- The words about the list, by the parent's switch and on the child's page, show only while `feature.friends` is open to them.

## As built (GS53)

| Route | Does |
|---|---|
| `GET /play/friends` | The asker's own list for the lobby: a reference, a nickname and whether they are family |
| `POST /play/rooms/{code}/invite` | `{"to": [references]}`. The room's maker asks. Answers `{"asked": true}` |
| `GET /play/invitations` | `watch` (whether to keep asking), and what is waiting: id, nickname, game and seconds left |
| `POST /play/invitations/{id}/join` | Gives a seat, and says where to go: the game's page with `#room=CODE` |
| `POST /play/invitations/{id}/not-now` | Puts it away |
| `POST /friends/pause`, `POST /family/friends/pause` | The switches |

All are 404 unless friends is open to the person. An invitation also needs multiplayer and the game open to both.

- **One answer.** A reference that isn't on the list, or no longer is, is answered like any other, so asking can't tell anybody they were
  removed. The words "We've asked Sam" are made by the page from the names ticked.
- **Said to the asker:** that the room is full, that it isn't their room, and that they have asked too often. Every reference counts towards
  the 20 an hour, delivered or not; a request over the limit delivers nothing. One request names at most 120.
- **One at a time** is for each pair of asker and friend, over all the asker's rooms. Asking again replaces an unanswered one.
- **Too late:** Join on an invitation that has run out says "That invitation has run out."
- A friend who had already asked to join by the link, and is then invited, is seated by **Join**.
- **Leave this game?** is asked on any game's page, as the script can't tell whether a game is going on. The shelf doesn't ask.
- The shelf has the shared script only for somebody signed in with friends open. A visitor's shelf is as before.
- The answer to asking is the same in words, status and body. It isn't the same in time to the microsecond: delivering does more work.

## Success signal

For GS52: friendships made each day by a link and by a game (`friends_made_link`, `friends_made_game`, in the Insights API's events). For GS53: invitations sent and joined, and rooms at least one person joined by invitation (`invitations_sent`, `invitations_joined`,
`rooms_by_invitation`), each by the UK day. All are counts, with nothing about who.
