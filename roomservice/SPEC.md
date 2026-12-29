# Room service: spec

**Status:** draft for review. No code yet.

A small, always-on Go service that lets several players share one game. It keeps rooms in memory, passes messages between players and survives restarts. It knows nothing about any game's rules.

It lives in this repo but is built, tested and deployed on its own. The Gameshed web server stays on Vercel and holds no state.

## 1. Goals

1. **Fast.** A message from one player reaches the others with no added delay you could notice. Distance to the VM should be the only cost that matters.
2. **Game-agnostic.** A new game needs no change here.
3. **Survives restarts.** A 20-second restart is a pause, not a lost game.
4. **Small.** One binary, one VM, no database.

**Not goals for version 1:** accounts, matchmaking, chat, spectators, running on more than one VM, and preventing cheating. Players are friends with a link.

## 2. How it fits together

```
            1. create or join                        2. ticket
 Browser ───────────────────────▶ Gameshed (Vercel) ───────────▶ Browser

            3. WebSocket + ticket
 Browser ◀══════════════════════▶ Room service (VM) ◀══════════▶ Other browser
```

Vercel and the VM never talk to each other. Vercel signs a ticket, the browser carries it, and the VM checks the signature. Live play goes straight to the VM.

### Words used here

| Word | Meaning |
|---|---|
| **Room** | One game in progress, found by its room code |
| **Seat** | A player's place in a room, numbered from 0. The creator has seat 0 |
| **Host** | The one seat whose browser is trusted to save the game, and to run the world in real-time games |
| **Action** | A message everyone must see, in the same order. Numbered by the service |
| **Cast** | A message where only the newest matters. Never stored, and may be skipped |
| **Snapshot** | The whole game, as of a given action number |

## 3. Joining

### Tickets

The web server gains two endpoints:

| Endpoint | Does |
|---|---|
| `POST /api/rooms` | Makes a room code and returns a ticket to create the room |
| `POST /api/rooms/{code}/tickets` | Returns a ticket to join that room |

Because Vercel holds no state, it can't know whether a room exists or is full. The room service decides that when the player arrives.

A ticket is `base64url(claims) + "." + base64url(signature)`, signed with Ed25519:

```json
{
  "v": 1,
  "room": "K7QM2XWP",
  "game": "tacticalcommand",
  "player": "p_9f2c61d0a4be7713",
  "create": true,
  "seats": 2,
  "keep": 604800,
  "exp": 1798300060
}
```

- `seats` (2 to 8) and `keep` (seconds to keep an empty room) matter only when `create` is true.
- `exp` is 60 seconds away. A ticket gets you through the door; it doesn't keep you there.
- Vercel holds the private key. The VM holds only the public key, so a compromised VM can't issue tickets.
- Room codes are 8 characters from a 32-letter alphabet with no lookalikes (no `0`, `O`, `1` or `I`), made with a secure random source. That is 40 bits, which is enough given the limits in section 8.

The invite link is the game's own page with the code on the end: `/tacticalcommand/?room=K7QM2XWP`.

### Reconnect tokens

On joining, each player receives a random 128-bit reconnect token for their seat. It works for as long as the room exists. The service stores only its hash, and saves it with the room, so it still works after a restart.

A new connection for a seat replaces the old one. That covers a phone moving from wifi to mobile data before the old connection has timed out.

## 4. Messages

One WebSocket at `wss://<host>/v1/connect`, carrying JSON text messages. `t` is the type and `d` is the game's own data, which the service stores and forwards without looking inside.

### From the browser

| Type | Fields | Meaning |
|---|---|---|
| `hello` | `build`, `name`, and either `ticket` or `room` + `resume` + `have` | Must be first. The ticket goes here rather than in the URL, so it stays out of logs |
| `act` | `id`, `d` | An action, for everyone |
| `cast` | `d`, `to` | The newest state or controls. `to` is a seat number, or absent for everyone else |
| `save` | `epoch`, `seq`, `d` | A snapshot covering every action up to `seq`. Host only |
| `restore` | `seq`, `d` | Answers `want` (section 6) |
| `leave` | | Gives up the seat for good |

### From the service

| Type | Fields | Meaning |
|---|---|---|
| `welcome` | `seat`, `resume`, `host`, `epoch`, `players`, `snap`, `log` | You're in. `snap` is the last snapshot and `log` is every action since |
| `act` | `seq`, `from`, `id`, `d` | An action, now numbered. Also sent back to whoever sent it |
| `cast` | `from`, `d` | Another player's newest state or controls |
| `players` | `players` | Someone joined, dropped or left. Lists seat, name and whether connected |
| `host` | `host`, `epoch` | The host has changed |
| `want` | `seq` | Please send a snapshot this new or newer |
| `bye` | `reason`, `retry` | The connection is about to close. `retry` says whether to try again |
| `error` | `code`, `text` | Something was refused |

### Actions: reliable and ordered

The room gives each action the next number and sends it to everyone, including its sender. A game applies an action only when it comes back with a number. Every browser therefore applies the same actions in the same order.

`id` is chosen by the sender and must rise by one each time. If a connection drops before an action comes back, the sender repeats it on reconnecting, and the service ignores any `id` it has already accepted from that seat.

The service can't tell whether an action is legal. Each browser checks against the game's rules and ignores illegal ones. As they all hold the same state, they all ignore the same ones.

### Casts: newest wins

Each player has one waiting slot per sender. If a newer cast arrives before the last was sent, it replaces it. A slow connection therefore falls behind smoothly instead of building a queue.

Anything that must not be missed, such as a button press, should be an action, or a counter inside the cast.

### Snapshots

The host sends `save` after changes that matter. The service keeps the latest and drops the actions it covers. Someone joining gets the snapshot plus the actions since, and is up to date.

The service accepts a save only from the current host, with the current `epoch`, and with a `seq` between the last snapshot's and the room's latest.

### Example: a move in Tactical Command

```
A → {"t":"act","id":14,"d":{"type":"attack","from":"london","to":"lowcountries","count":6}}
A ← {"t":"act","seq":31,"from":0,"id":14,"d":{…}}
B ← {"t":"act","seq":31,"from":0,"id":14,"d":{…}}
A → {"t":"save","epoch":1,"seq":31,"d":{…whole game…}}
```

### Versions

`build` identifies the game's code, for example a hash of its page. A room records its creator's build, and a player with a different one is refused with `wrong_build` and asked to refresh. Otherwise a deployment in mid-game could leave two browsers applying different rules.

## 5. Host changes

`epoch` counts host changes, so a late message from an old host can be recognised and refused.

- If the host sends `leave`, the lowest connected seat becomes host at once.
- If the host drops, the service waits **10 seconds** and then does the same. The old host keeps its seat but not its role.
- After a service restart, that wait starts only once at least one player is back.
- If nobody is connected, the role stays where it was.

A game must be able to carry on from whatever its browser last received. For real-time games, that means casts must contain the whole world and not just changes.

## 6. Surviving restarts

This borrows the save-and-load idea from go-cache, with one file per room instead of one for everything, so a damaged file costs one room.

### Saving

- A room is written when it has changed since its last write, at most every **5 seconds**.
- Each write goes to a temporary file, is flushed to disk, then renamed over the old one.
- A room file holds the snapshot, actions since, seats, names, token hashes, host, epoch, build, last accepted `id` per seat, and the **time left** before expiry. Storing time left, not a deadline, means downtime doesn't count against a room.

### Planned restart

On `SIGTERM` the service stops accepting connections, sends `bye` with `retry: true`, writes every changed room, writes a `clean` marker and exits. Target: under 5 seconds.

### Starting up

1. Load every room file. Move any that can't be read to `bad/`, log it and carry on.
2. If the `clean` marker is there, the files are complete. Remove it and open for connections.
3. If it isn't, the service crashed, and rooms may be up to 5 seconds behind. Mark them as **recovering**.

### Recovering after a crash

A browser may hold newer state than the disk. In a recovering room:

1. Each returning player's `hello` says how far it had got, in `have`.
2. Once every seat is back, or 10 seconds after the first, the service picks the highest `have`.
3. If that is newer than the disk, it sends that player `want`, and uses the snapshot it gets back.
4. Everyone is sent a fresh `welcome` and play continues.

If the chosen player doesn't answer within 5 seconds, the next highest is asked, and finally the disk copy is used. New actions are refused with `recovering` until this ends. `restore` is accepted only in answer to `want`, so it can't be used to rewrite a healthy game.

### In the browser

Retry after 0.5, 1, 2 and 4 seconds, then every 5, each varied by up to 25% so that players don't all return at the same instant. After 2 minutes, stop and offer a button.

The service reports who is connected. Whether to pause is each game's choice: Helium High must, Tactical Command needn't.

## 7. Inside the service

- **Registry:** a map from room code to room, behind a read-write lock held only for the lookup.
- **Room:** one goroutine owns all of a room's state and reads from one inbox. No locks inside a room, and actions are ordered by arrival.
- **Connection:** one goroutine reads and one writes. A room never waits for a connection. If a player's queue of actions fills up, that player is disconnected and catches up by reconnecting.
- **Store:** writes room files in the background. A room hands it a finished copy, so disk speed never delays play.

```
roomservice/
  SPEC.md
  go.mod            its own module, so the two servers build separately
  main.go           config, startup, shutdown
  ticket.go         checking tickets
  registry.go       finding, creating and expiring rooms
  room.go           seats, ordering, host, recovery
  conn.go           WebSocket reading and writing
  store.go          room files
  protocol.go       message types
  client/room.js    small browser client, copied into each game
  testdata/         sample tickets, tested by both servers
```

One dependency: `github.com/coder/websocket`.

### Settings

From the environment:

| Name | Default | |
|---|---|---|
| `ROOMS_ADDR` | `localhost:8090` | Address to listen on |
| `ROOMS_TICKET_KEY` | required | Ed25519 public key |
| `ROOMS_ORIGINS` | required | Sites allowed to connect |
| `ROOMS_DATA` | `./data` | Folder for room files |

### Fitting into this repo

- The folder must **not** contain an `index.html`. The web server treats any folder with one as a game, and its build would fail trying to include a file from another module.
- `roomservice/` goes in `.vercelignore`.
- `roomservice/data/` goes in `.gitignore`.
- The web server needs `ROOMS_URL` and `ROOMS_SIGNING_KEY`. Without them, games simply don't offer two-player.

## 8. Limits

Real states are small: Tactical Command peaks at about 2 KB and Helium High at about 2.5 KB with one player, both as plain JSON.

| Limit | Value | When exceeded |
|---|---|---|
| Time to send `hello` | 5 seconds | Disconnected |
| Message size | 16 KB | Disconnected |
| `save` and `restore` size | 64 KB | Disconnected |
| Actions | 10 a second, bursts of 20 | Refused with `slow_down` |
| Casts | 30 a second | Extra ones dropped |
| Actions since last snapshot | 256, or 128 KB | Refused with `log_full` until the host saves |
| Actions queued for one player | 64 | That player is disconnected |
| Rooms | 500 | New rooms refused with `busy` |
| Rooms created per IP address | 10 an hour | Refused with `slow_down` |
| Failed joins per IP address | 20 a minute | Refused with `slow_down` |
| Connections per IP address | 20 | Refused |
| Player name | 20 characters | Cut short |

At these limits a full service holds roughly 100 MB of game data at the very worst, and about 1–2 MB in normal use.

**Expiry.** A room with nobody connected is deleted after its `keep` time: 1 hour by default and 7 days at most. A room whose players have all sent `leave` is deleted at once.

**Dead connections.** The service pings every 15 seconds and closes a connection after two missed replies.

### Error codes

`bad_ticket`, `expired_ticket`, `no_room`, `room_full`, `room_exists`, `wrong_build`, `wrong_game`, `not_host`, `stale_epoch`, `recovering`, `slow_down`, `log_full`, `too_big`, `busy`.

## 9. Security

- **Encryption:** Gameshed is served over HTTPS, so browsers will only connect to it with `wss://`. Caddy sits in front, handles certificates and forwards to the service, which listens only on `localhost`.
- **Client addresses:** the per-IP limits use the address Caddy passes on, trusted only because nothing else can reach the port.
- **Origins:** connections from other sites are refused.
- **Trust between players:** none is enforced beyond seats. A player can only speak as their own seat, and only the host can save. A dishonest host can still cheat, and in Tactical Command either player could work out the next dice roll, because the dice seed is part of the shared state.
- **Untrusted data:** games must treat everything from another player as untrusted. Names go on the page as text, never as HTML.
- **Privacy:** the service stores a chosen name and random ids. Logs carry room codes and seats, never tickets, tokens or game data.

## 10. Running it

- One small VM near the players. London matches the web server's region.
- A `systemd` service that restarts on failure and allows 10 seconds to stop.
- `GET /healthz` returns 200 once rooms are loaded.
- `GET /stats` returns rooms, connections, messages a second and last save time. Caddy doesn't forward it, so it's only visible on the VM.
- **Bandwidth:** an hour of two-player Helium High sends about 180 MB from the host and the same to the guest. Tactical Command is negligible. Check the VM's allowance before inviting a crowd.

## 11. How the games use it

### Tactical Command

- Each player's choices are sent as actions, in the form the game's rules already use.
- Any nation without a player stays with the AI. Its choices depend only on the shared state, so every browser works them out identically and nothing needs sending.
- If a player leaves for good, the host sends an action that hands their nation to the AI. It has to be an action, so that every browser makes the switch at the same point in the game.
- The host saves after each turn. `keep` is 7 days, so a game can stretch over a week.
- The game doesn't pause when someone drops. It waits when it's their turn.

### Helium High

- The host runs the sky and casts the whole world 20 times a second.
- The guest casts its controls 30 times a second, with a counter for burps so none is lost.
- The guest moves its own creature at once and corrects gently towards the host's version. Everything else is drawn about 100 milliseconds behind, so it moves smoothly.
- The host decides who ate a contested balloon.
- The game pauses if either player drops or hides the tab, then resumes with a 3-second countdown.
- The host saves every 5 seconds. `keep` is 1 hour.

Helium High's simulation assumes one player, so it needs its own piece of work first: a list of players, a fixed sky width, a shared scroll speed, retuned balloon supply, and burps that shove a rival.

## 12. How we'll know it works

Automated tests, run with Go's race detector:

1. Two players send actions at once, and both receive the same order.
2. A player drops mid-game, returns, and has exactly the same state as the other.
3. An action repeated after a reconnect is applied once.
4. A slow player loses casts but no actions, and never slows the other.
5. The host drops: the role moves once, and the old host's saves are refused.
6. Planned restart: every room returns with nothing lost.
7. Killed without warning: the newest browser's state wins, and the disk copy is used if nobody answers.
8. A damaged room file is set aside and the rest load.
9. Bad, expired and altered tickets are refused, as is a ticket for another game.
10. Every limit in section 8 does what the table says.

**Load target, on the real VM:** 100 Helium High rooms at once, with 99% of messages passed on within 5 milliseconds of arriving.

**The real proof:** two people finish a game of Tactical Command while the service is restarted halfway through.

## 13. Build order

1. Rooms, seats, actions, casts and snapshots, in memory only.
2. Tickets, on both servers.
3. Saving, planned restarts and crash recovery.
4. Limits and load test.
5. Two-player Tactical Command.
6. Two-player Helium High.

## 14. Decisions for you

Each has a default, which I'll use unless you say otherwise.

| Question | Default |
|---|---|
| How long should an unfinished Tactical Command game wait? | 7 days |
| How many players at most? | The service allows 8. Both games start with 2 |
| What happens when a Tactical Command player leaves for good? | The AI takes over their nation |
| Where will the service run, and at what address? | Yours to choose. Nothing in the design depends on the provider |
