# Multiplayer service: spec

A small, always-on Go service that lets several players share one game. It keeps rooms in memory, passes messages between
players and survives restarts. It knows nothing about any game's rules, and nothing about who anybody is beyond a seat and a
nickname.

It lives in this repo but is built, tested and deployed on its own, at `play.gameshed.fun`. `spec.md` §10 has the rules about who may
play with whom. **It doesn't open to anyone until GS36 is signed.**

## 1. Goals

1. **Fast.** 99% of messages leave within 5 milliseconds of arriving. Distance to the VM should be the only delay that matters.
2. **Small messages.** Bytes, not text. §4 has the budgets.
3. **Game-agnostic.** A new game needs no change here.
4. **Survives restarts.** A 20-second restart is a pause, not a lost game.
5. **Small.** One binary, one VM, no database.

**Not goals:** matchmaking, chat, spectators, more than one VM, and preventing cheating. Players are friends with a link.

## 2. How it fits together

```
          1. make a room, or ask to join      2. once let in, a ticket
 Browser ─────────────────────────▶ Web server ─────────────────────▶ Browser

          3. WebSocket + ticket
 Browser ◀════════════════════════▶ Multiplayer service ◀═══════════▶ Other browser
```

The web server decides everything about people: who is signed in, who may play with friends, who was let in, and which seat is
whose. It writes that on a signed ticket. The service checks the signature and never talks to the web server, so either can
restart without the other.

| Word | Meaning |
|---|---|
| **Room** | One game in progress |
| **Seat** | A player's place, 0 to 7. Whoever made the room has seat 0 |
| **Host** | The one seat whose browser is trusted to save the game, and to run the world in real-time games |
| **Action** | A message everyone must see, in the same order. Numbered by the service |
| **Cast** | A message where only the newest matters. Never stored, and may be skipped |
| **Snapshot** | The whole game, as of a given action |

## 3. Rooms and tickets

### On the web server

All need a signed-in player, `collect_data` on, and the game's gate and `feature.multiplayer` open.

| Route | Does |
|---|---|
| `POST /play/rooms` | Makes a room for a game and gives its maker seat 0. Answers with the code and a ticket |
| `POST /play/rooms/{code}/ask` | Asks to join. The maker sees the nickname |
| `POST /play/rooms/{code}/friends` | Whether being let in would make you and the maker friends: yes or no, never why (`specs/friends.md`) |
| `GET /play/friends` | The maker's friends, to ask (`specs/friends.md`) |
| `POST /play/rooms/{code}/invite` | The maker asks friends to play. The answer is the same whatever becomes of it |
| `GET /play/invitations`, `POST /play/invitations/{id}/join`, `/not-now` | Being asked. **Join** seats the friend without the maker letting them in again |
| `GET /play/rooms/{code}` | The lobby: who is in, and who is asking if you made the room. The page asks every 2 seconds while a lobby is open |
| `POST /play/rooms/{code}/let-in`, `/refuse` | The maker decides. A refused player can't ask again |
| `POST /play/rooms/{code}/remove` | The maker puts somebody out for good, by seat. Their page also tells the service (§4) |
| `POST /play/rooms/{code}/leave` | Gives up a seat, or stops waiting. The last to go ends the room |
| `POST /play/rooms/{code}/finished` | A game was played to its end. How we know this works |
| `POST /play/rooms/{code}/back` | A browser that lost this room is in it again. Counted by the day, with nothing about who (`specs/insights.md`) |
| `GET /play/rooms` | The games you have a seat in, so that you can go back to one. `?game=` picks one kind |
| `POST /play/rooms/{code}/ticket` | A ticket, for somebody let in. Also how a browser comes back after a break |

- **The rule for under-13s** (`spec.md` §10) is checked when making a room, asking, letting in and at every ticket, in both
  directions. Somebody who may only play with family is told so without being told who is in the room.
- **At a ticket** the rule looks only at the person asking. When a parent changes their mind, it is their child who leaves the game, not
  the child's friends.
- Requests and answers are JSON. An error has a `code` for the page and a `message` for the player. Nobody is told an account's id.
- `game.json` says how many can play and `keep_hours`.
- A room that doesn't exist, has ended or isn't yours to see is "not found".
- **The link** is the game's own page with the code on the end: `/tacticalcommand/#room=K7QM2XWP`. After the `#`, so that it stays out
  of logs. Codes are 8 characters from 32 with no lookalikes (no `0`, `O`, `1` or `I`): 40 bits.
- The web server keeps `expires_at` ahead of the service: each ticket moves it to `keep` from now.

### The ticket

Signed with Ed25519. The private key is a setting on the web server. The service holds only the public key, so it can't issue
tickets if it is ever broken into. All numbers are big-endian.

| Bytes | Field | |
|---|---|---|
| 1 | version | 1 |
| 16 | room | The room's id. Not the code, so knowing one never gives the other |
| 1 | seat | 0 to 7 |
| 1 | seats | 2 to 8 |
| 4 | keep | Seconds an empty room lasts, at most 7 days |
| 4 | expires | Unix time, 60 seconds away. A ticket gets you through the door |
| 1 + n | game | Folder name, at most 40 bytes |
| 1 + n | nickname | UTF-8, at most 96 bytes |
| 64 | signature | Over everything before it, with `gameshed ticket\0` in front |

`seats` is at least 2 and `seat` is below it. `game` uses only `a-z`, `0-9`, `-` and `_`. `game` and `nickname` are at least 1 byte.
A ticket is good up to and including the second in `expires`, and nothing may follow the signature.

The public key is written as 32 bytes in base64url without padding (base64 and hex are read too).

`testdata/tickets.json` holds sample tickets that both servers test against. Its key pair is public on purpose and must never be
used anywhere real.

A valid ticket for a room the service doesn't know makes it. A ticket for a seat already connected replaces that connection, which
covers a phone moving from wifi to mobile data. A ticket whose `game` or `seats` differ from the room's is a `bad_ticket`, and so
is a `renew` for another room or seat. The nickname and `keep` of the newest ticket are the ones used. A seat that has left can't
come back: its tickets get `left`.

**Renewing.** The library asks the web server for a fresh ticket every 10 minutes and sends it on. A connection with none for 15
is closed with `renew`. So stopping an account, a parent changing their mind, or closing the gate reaches a game in progress within
15 minutes, though the two servers never talk.

## 4. Messages

One WebSocket at `wss://play.gameshed.fun/v1`, with binary messages. The first byte is the type in its high 4 bits and a seat in its
low 4. `n` is an unsigned varint (as Go's `binary.Uvarint`), written in its shortest form. `d` is the game's own bytes, to the end of the message.

The service is strict. A message is `malformed`, and the connection closed, if it is cut short, has bytes left over, has a longer
varint than it needs, has other than 0 in the low bits where the table says 0, casts to a seat from 8 to 14, or isn't binary. So
is anything but `hello` first (a type nobody knows is ignored even then), and a second `hello`.

### From the browser

| Type | Low bits | Then | Meaning |
|---|---|---|---|
| 1 hello | 0 | build (8 bytes), have `n`, ticket | Must be first. `have` is the last action this browser holds, plus 1, or 0 |
| 2 act | 0 | id `n`, `d` | An action, for everyone |
| 3 cast | to, or 15 for everyone else | `d` | The newest state or controls |
| 4 save | 0 | epoch `n`, seq `n`, `d` | A snapshot covering every action up to `seq`. Host only |
| 5 restore | 0 | seq `n`, `d` | Answers `want` |
| 6 leave | 0 | | Gives up the seat for good |
| 7 check | 0 | seq `n`, 4 bytes | The host's checksum after an action |
| 8 resync | 0 | | "My game has gone wrong": please send a fresh `welcome` |
| 9 renew | 0 | ticket | A fresh ticket for the same seat |
| 10 remove | the seat | | Puts that player out for good. Seat 0 only |

**Removing.** The room's maker, seat 0, can put anyone else out, whoever the host is; another seat gets `error` `not_host`. The
removed player gets `bye` `left` (no retry), and the seat counts as left for good, exactly as if they had sent `leave`: everybody gets
`players`, the host moves if need be, and their later tickets get `left`. It works while the room is recovering. Removing seat 0, a
seat already left, or one the service has never seen is ignored, so the web server must also stop issuing tickets to them.

### From the service

| Type | Low bits | Then | Meaning |
|---|---|---|---|
| 1 welcome | your seat | host (1 byte), epoch `n`, id `n`, seq `n`, players, length `n` + snapshot, then each action since as from (1 byte), length `n`, `d` | You're in. `id` is the last one accepted from you. `seq` is what the snapshot covers |
| 2 act | from | seq `n`, id `n`, `d` | An action, numbered. Also sent to whoever sent it |
| 3 cast | from | `d` | |
| 4 players | 0 | count (1 byte), then each as seat (1 byte), state (1 byte), length (1 byte) + nickname | State is 0 away, 1 here, 2 left |
| 5 host | host | epoch `n` | The host has changed |
| 6 want | 0 | seq `n` | Please send a snapshot this new or newer |
| 7 check | from | seq `n`, 4 bytes | |
| 8 bye | 0 | reason (1 byte), retry (1 byte) | About to close. `retry` (0 or 1) says whether to try again |
| 9 error | 0 | reason (1 byte) | Something was refused, and the connection stays |

Players in `welcome` are laid out as in `players`: the count, then each. A type nobody knows is ignored, so the service can be
updated first. The actions in a `welcome` are numbered from the snapshot's `seq` + 1.

`hello`'s `have` is the last action held **plus 1**: a browser holding the game as of action 7 sends 8, one holding the game
before any action sends 1, and one holding nothing sends 0.

**Bye or error.** `not_host`, `stale`, `slow_down`, `log_full` and `recovering` come as `error`. The other reasons come as `bye`,
except that a refused `renew` is an `error` (`bad_ticket` or `expired_ticket`) and the old ticket carries on. `retry` is 1 for
`expired_ticket`, `busy`, `renew` and `restarting`, and 0 for the rest. **A connection that closes without a `bye`** (a lost
network, a full queue) should be retried.

Actions, errors and everything else except casts arrive in the order the service made them. A player is sent nothing about a room
before their `welcome`, except `error` and `want` while it is recovering.

### Budgets

| Message | At most, with these headers |
|---|---|
| An action | 32 bytes |
| Controls | 16 bytes |
| A Helium High sky, 20 times a second | 512 bytes |
| A Tactical Command snapshot | 1 KB |

Each game's own tests fail if it goes over. A WebSocket adds 2 to 8 bytes.

### Actions: reliable and ordered

The room gives each action the next number and sends it to everyone, its sender included. A game applies an action only when it comes
back with a number, so every browser applies the same actions in the same order.

`id` starts at 1 and rises by one. A browser that lost its connection repeats what hasn't come back, and the service ignores any `id`
it has already accepted from that seat.

So that a refused action can't be overtaken by the next one, the service takes them **in turn**. The first new `id` a connection
sends may be any number above the last accepted (a crash can lose some). After that each must be the one following the last
accepted on that connection; a higher one is ignored without a word. After `error` with `slow_down`, `log_full` or `recovering`,
the browser waits and sends everything that hasn't come back again, in order: after about a second for `slow_down`, after its next
`save` for `log_full` (only the host can save, so others wait a second), and after the `welcome` for `recovering`. On `welcome`, a
browser drops what it was waiting for up to `id` and sends the rest; if it is waiting for nothing, its next is `id` + 1.

The service can't tell whether an action is legal. Each browser checks against the game's rules and ignores illegal ones. As they all
hold the same state, they all ignore the same ones.

### Casts: newest wins

Each player has one waiting slot per sender. A newer cast replaces one not yet sent, so a slow connection falls behind smoothly
instead of building a queue. Anything that must not be missed, such as a button press, is an action, or a counter inside the cast.

### Snapshots and staying in step

The host sends `save` after changes that matter. The service keeps the latest and drops the actions it covers. It accepts one only from
the current host, with the current `epoch`, and with a `seq` between the last snapshot's and the room's latest (both included).
Another seat gets `not_host`; the wrong `epoch` or `seq` gets `stale`. Before the first `save`, `seq` is 0 and the snapshot is empty.

Different browsers can disagree about functions such as sine. So the host sends `check` after actions, and a browser whose own checksum
differs sends `resync`: the service gets a snapshot from the host with `want` and sends that browser a new `welcome`. The host
answers with `restore`, at the `seq` asked for or later. If the host is away, is the one asking, or doesn't answer within 5 seconds,
the `welcome` is made from what the service already holds. `check` is passed on to everyone else, whoever sends it.

### Versions

`build` identifies the game's code. A room keeps its first player's, and refuses a different one with `wrong_build`: reload the page.
Otherwise a deployment in mid-game could leave two browsers applying different rules. When **nobody else is connected**, the room
takes the newcomer's build instead. Without that, a week-long game would be stuck for good after any deployment. So if one player
is told to reload and still is refused, the others need to leave the page or reload too.

## 5. Host changes

`epoch` counts host changes, so a late message from an old host is recognised and refused.

- If the host leaves, the lowest connected seat becomes host at once.
- If the host drops, the service waits **10 seconds** and then does the same. The old host keeps its seat but not its role.
- After a service restart, that wait starts once at least one player is back.
- If nobody is connected, the role stays where it was.
- The host is at first whoever connects first, with `epoch` 0. That is seat 0 unless a friend beats its maker to it.
- The 10 seconds run while the host is away and somebody else is connected. They start again if that stops being so.

A game must be able to carry on from whatever its browser last received. For real-time games, casts must hold the whole world and not
just changes.

## 6. Surviving restarts

### Saving

- A room is written when it has changed since its last write, at most every **5 seconds**.
- Each write goes to a temporary file, is flushed to disk, then renamed over the old one. One file a room, with a checksum.
- It holds the game, build, snapshot, actions since, seats and nicknames, host, epoch, last `id` per seat, whether it is
  recovering, and the **time left** before expiry. Storing time left, not a deadline, means downtime doesn't count against a room.
- An empty room is written again every 10 minutes, so that its time left doesn't go stale.

### Planned restart

On `SIGTERM` the service stops accepting connections, sends `bye` with retry, writes every room, writes a `clean` marker and
exits. Target: under 5 seconds. If any room can't be written, there is no marker.

### Starting up

1. Load every room file. Move any that can't be read to `bad/`, log it and carry on.
2. If the `clean` marker is there, the files are complete. Remove it and open for connections.
3. If it isn't, the service crashed, and rooms may be up to 5 seconds behind. Mark them as **recovering**.

### Recovering after a crash

A browser may hold a newer game than the disk. In a recovering room:

1. Each returning player's `hello` says how far it had got.
2. Once every seat is back, or 10 seconds after the first, the service picks the highest.
3. If that is newer than the disk, it sends that player `want`, and uses the snapshot it gets back.
4. Everyone is sent a fresh `welcome` and play continues.

If the chosen player doesn't answer within 5 seconds, the next highest is asked, and finally the disk copy is used. New actions are
refused with `recovering` until this ends. `restore` is accepted only in answer to `want`, so it can't rewrite a healthy game.

A `welcome` sent early would replace the newer game a browser holds, so **none is sent until recovery ends**. A `hello` to a
recovering room is answered with `error` `recovering`, and the chosen player gets `want` before any `welcome`: the browser must
answer it from the game it already has, with `seq` at least the one asked for. Casts, checks and resyncs are ignored meanwhile.

Recovery can't bring back what no browser confirmed. An action the disk hadn't got, seen by some players but not yet by its sender,
may be accepted a second time when the sender repeats it. Each game's legality check is what catches that.

### In the browser

Get a new ticket and retry after 0.5, 1, 2 and 4 seconds, then every 5, each varied by up to 25% so that players don't all return at
the same instant. After 2 minutes, stop and offer a button. Whether to pause meanwhile is each game's choice: Helium High must,
Tactical Command needn't.

## 7. Inside the service

- **Registry:** a map from room id to room, behind a lock held only for the lookup.
- **Room:** one goroutine owns all of a room's state and reads from one inbox. No locks inside a room, and actions are ordered by
  arrival. What it does is a pure function of its state, the message and the time, kept apart from the sockets and the disk.
- **Connection:** one goroutine reads and one writes. A room never waits for a connection. If a player's queue fills up, that player is
  disconnected and catches up by coming back.
- **Store:** writes files in the background. A room hands it a finished copy, so disk speed never delays play.

`multiplayer/` is its own Go module, so the two servers build separately. One dependency: `github.com/coder/websocket`. The browser's
side is `/lib/multiplayer.js`, served by the web server to games that ask for it.

| Variable | Default | |
|---|---|---|
| `MULTIPLAYER_ADDR` | `localhost:8090` | Address to listen on |
| `MULTIPLAYER_TICKET_KEY` | required | Ed25519 public key |
| `MULTIPLAYER_ORIGINS` | required | Sites allowed to connect, separated by commas, such as `https://gameshed.fun,https://www.gameshed.fun` |
| `MULTIPLAYER_DATA` | `./data` | Folder for room files |

These are the environment, not settings in the database, because the service has no database. On the web server the service's address
and the private key are settings like any other. `gameshed-admin multiplayer-keys` makes the pair and shows the public half. Without
both, games offer no multiplayer.

The web server only takes folders in `website/games` for games, so nothing here is ever served.

## 8. Limits

| Limit | Value | When exceeded |
|---|---|---|
| Time to send `hello` | 5 seconds | Disconnected |
| Message | 1 KB | Disconnected |
| `save` and `restore` | 32 KB | Disconnected |
| Actions | 10 a second, bursts of 20 | Refused with `slow_down` |
| Casts | 30 a second, bursts of 30 | Extra ones dropped |
| `save`, `restore`, `check` and `renew` together | 20 a second, bursts of 40 | Extra ones dropped |
| `resync` | 1 every 2 seconds | Extra ones dropped |
| Actions since last snapshot | 256, or 32 KB | Refused with `log_full` until the host saves |
| Messages queued for one player | 64, or 256 KB | That player is disconnected |
| Rooms | 1,000 | New ones refused with `busy` |
| Connections in all | 10,000 | Refused |
| Connections, and refused tickets, from one address | 20, and 20 a minute | Refused |

On the web server: 10 rooms an hour and 5 at once for each player, and 30 asks an hour. An IPv6 address counts as its /64.

The limits by address are applied before the WebSocket opens, as HTTP 429, so a browser sees only a failed connection.

**Expiry.** A room with nobody connected goes after its `keep`. One whose players have all left goes at once.
**Dead connections.** A ping every 15 seconds, and the connection is closed after two missed replies.

| Reason | | Reason | | Reason | |
|---|---|---|---|---|---|
| 1 | `bad_ticket` | 5 | `not_host` | 9 | `too_big` |
| 2 | `expired_ticket` | 6 | `stale` | 10 | `busy` |
| 3 | `wrong_build` | 7 | `slow_down` | 11 | `renew` |
| 4 | `recovering` | 8 | `log_full` | 12 | `replaced` |
| 13 | `restarting` | 14 | `left` | 15 | `malformed` |

## 9. Security

| Threat | Answer |
|---|---|
| **Joining uninvited** | A signed ticket for one seat of one room, issued only once the maker has let that player in |
| **A stolen ticket** | Works for 60 seconds, and its owner's next connection takes the seat back. It is sent inside the encrypted socket, never in an address |
| **Playing as somebody else** | The seat and nickname come from the ticket. A message can't choose who it is from |
| **A child meeting a stranger** | The web server refuses the ticket. The service can't add anybody by itself |
| **The VM is broken into** | It holds nicknames, games and a public key. No accounts, addresses or way to make tickets |
| **Flooding** | §8. Limits by address use the one Caddy passes on, trusted only because nothing else can reach the port |
| **Another site opening a socket** | Refused unless its `Origin` is ours |
| **Hostile game data** | Every game treats another player's bytes as untrusted: checked, bounded, and names put on the page as text |
| **A dishonest host or player** | Can still cheat. In Tactical Command either could work out the next dice roll. They are friends, and there are no prizes |

**Privacy:** nicknames and game data only, gone when the room is. Logs hold room ids and seats, never tickets, nicknames, addresses or
game data.

## 10. Running it

- One small VM, London like the web server. A `systemd` service that restarts on failure and has 10 seconds to stop.
- Caddy in front for certificates. The service listens only on `localhost`.
- `GET /healthz` is 200 once rooms are loaded. `GET /stats` gives rooms, connections, messages a second, delay and last save. Caddy
  doesn't forward it.
- **Bandwidth:** an hour of two-player Helium High is about 40 MB. Tactical Command is negligible.

`multiplayer/deploy/` holds the `systemd` unit, the Caddy file and the steps.

## 11. How the games use it

### Tactical Command

`website/games/tacticalcommand/SPEC.md` §16.

- A player's choices are actions, in the form its rules already use. The snapshot is the game's state, packed small.
- The host alone works out the computer's moves and sends them as actions, so browsers need not agree about the AI.
- If a player leaves for good, the host sends an action that hands their nation to the AI. It has to be an action, so that every browser
  switches at the same point.
- The host saves as the war changes. `keep` is 7 days, so a game can stretch over a week.
- It doesn't pause when someone drops. It waits when it's their turn, unless somebody asks the computer to play that turn.

### Helium High

- The host runs the sky and casts the whole world 20 times a second. The guest casts its controls 30 times a second, with a counter for
  burps so none is lost.
- The guest moves its own flyer at once and corrects gently towards the host's version. Everything else is drawn about 100 milliseconds
  behind, so it moves smoothly. The host decides who ate a contested balloon.
- It pauses if either drops or hides the tab, then resumes with a 3-second countdown. The host saves every 5 seconds. `keep` is 1 hour.
- The view is 720 wide for both, as in today's sky. Still to do first: a list of players, a shared scroll speed, retuned balloon supply,
  and burps that shove a rival.

Shed Golf, Duck Face and Moth to a Flame are in `spec.md` §10, and each designs its own actions in its own spec.

## 12. How we'll know it works

Tests, run with Go's race detector, over real sockets:

1. Two players act at once, and both receive the same order.
2. A player drops mid-game, returns, and has exactly the same state as the other.
3. An action repeated after a break is applied once.
4. A slow player loses casts but no actions, and never slows the other.
5. The host drops: the role moves once, and the old host's saves are refused.
6. Planned restart: every room returns with nothing lost.
7. Killed without warning: the newest browser's state wins, and the disk copy is used if nobody answers.
8. A damaged room file is set aside and the rest load.
9. Bad, expired, altered and wrong-room tickets are refused, against samples shared with the web server.
10. Every limit in §8 does what the table says.
11. A connection that isn't renewed is closed.
12. Any bytes at all, in any order, never crash it (fuzzing).

**Load target, on the real VM:** 100 Helium High rooms at once, with 99% of messages passed on within 5 milliseconds.

**The real proof:** two people finish a game of Tactical Command while the service is restarted halfway through.
