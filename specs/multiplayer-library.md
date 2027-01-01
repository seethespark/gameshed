# The browser library for playing together (GS22)

`Shed.multiplayer` is everything games have in common, so that a game writes only its own rules. `spec.md` §10 says why and who may
play. `multiplayer/SPEC.md` has the web routes (§3) and the messages (§4 to §7). This says what a game sees.

## Where it is

`website/internal/multiplayer/lib/multiplayer.js`, one file with no dependencies, served at `/lib/multiplayer.js`. The server adds it after
`/lib/shed.js`, only to games whose `game.json` allows two or more players. A game opened from disk has no `Shed`, and plays as ever.

## What a game writes

```js
addEventListener('load', async () => {
  if (!await window.Shed?.multiplayer?.available()) return;    // show no button at all
  button.hidden = false;                                       // "Play with friends"
  if (location.hash.startsWith('#room=')) play();
});

async function play() {
  const room = await Shed.multiplayer.open({
    seats: [2, 3],          // fewest and most
    build: 'tc-7',          // changes whenever the rules or the messages do
    load(bytes) {},         // replace the whole game with this one; null means start a new one
    action(seat, bytes) {}, // something everyone applies, in the same order everywhere
    cast(seat, bytes) {},   // the newest state or controls from a player
    snapshot() {},          // the whole game, as bytes. Only actions given to action() so far are in it
    checksum() {},          // optional: a 32-bit number that is the same wherever the game is the same
    players(list) {},       // [{ seat, nickname, state: 'here' | 'away' | 'left' }]. Called on every change
    host(isHost) {},        // whether this browser is the host. Called on every change
    connected(yes) {},      // this browser's own connection
    over(reason) {},        // the room is finished with: 'left', 'gone', 'refused', 'reload'
  });
  if (!room) return;        // they closed the window
}
```

`open` shows the lobby and resolves when everybody is in their seat and connected, after the first `load`. A game gone back to
opens once every seat has been sat in, without waiting for friends who are away. Handlers other than `players` may be called before it
resolves only in this order: `load`, then `action`. **`host()`, `connected()` and `cast()` are never called before it resolves,** and
`host()` and `connected()` are called only on changes after that: read `room.isHost` when `open` resolves.

| On the room | |
|---|---|
| `seat`, `seats`, `players`, `isHost` | As they are now |
| `act(bytes)` | Reliable. It happens when it comes back through `action`, this player's own included |
| `cast(bytes, to)` | Newest wins, and may be lost. `to` is a seat, or left out for everyone else |
| `save()` | Host only, and ignored from anybody else: sends `snapshot()`. Call it after a turn or every few seconds |
| `finished()` | The game was won or lost. Counts once |
| `leave()` | Gives up the seat for good |

The library does the rest without the game knowing: tickets and renewing, reconnecting, numbering actions, resending those that
haven't come back, answering `want`, `resync`, and saving when the log fills up. After each action the host sends `checksum()`;
a browser that disagrees asks for the host's game, and gets `load`.

**A game must not change its state except in `load`, `action` and `cast`.** Anything it draws early, such as its own flyer, is a
guess to be put right. A real-time game is the one exception: its host runs the world in a loop of its own and casts it.

**Check that every action is legal, and ignore one that isn't.** The service can't, and after it has crashed the same action can
arrive a second time. Every browser holds the same game, so every browser ignores the same ones.

Two more rules that are easy to miss:

- **`load(null)` must make the same new game everywhere.** If a new game has anything random in it, the host sends the set-up, such
  as a seed, as the first action.
- **`checksum()` covers only what actions change.** Casts arrive at different times in different browsers, so anything they change
  must be left out, or browsers will keep asking to be put right.

## The lobby

A dialog over the game, in the shed's style, that works with a keyboard, a screen reader and a phone at 320 px. Words live in one
table in the file: plain British English for a nine-year-old.

- **Start:** how many players if there is a choice, **Make a game**, and any game of this kind you can go back to, by the friends in it.
- **Waiting:** the link with **Copy** (and **Share** where the phone offers it), the seats filling up, and each friend who asks, by
  nickname, with **Let in** and **No**. "Only let in people you know."
- **Ask a friend** (`specs/friends.md`): under the link, for the maker while a seat is empty, their friends with tick boxes in a list that
  scrolls, and **Ask them**. Then "We’ve asked Sam and Priya." Nothing at all if the list is empty or friends is closed. Two minutes after
  asking with nobody come, "Nobody else has come yet", with the link still there. In the pretend network, `friends` is the list, `invite`
  overrides the answer, `closed` lists features that are off, and `net.asked` records what was asked.
- **Joining from a link:** **Ask to join**, then "Waiting for Sam to let you in…". Somebody not yet let in or asking is told nothing about a
  room, so the first screen can't name whose it is.
- **Friends** (`specs/friends.md`): where being let in would make the two friends, the join button says **Join and be friends**, with a line
  saying so, and the maker sees "Letting Sam in makes you friends." beside the request. Otherwise the words are as above. The library learns it
  from `POST /play/rooms/{code}/friends` before asking, and from each entry under `asking`. It is told yes or no, never why.
- **Signed out:** a link to sign in. The room stays in the address, to come back to.
- **Refused, full, gone, family only:** the server's own words, and a way out.
- The lobby asks the server for news every 2 seconds while it is open and visible, and never otherwise.

During a game a small line says who is away. "Lost the connection. Trying again…" shows after a second without one.

## Putting somebody out

The room's maker, in seat 0, can put somebody out, from the waiting screen and during a game. During a game a small **Players**
button by the line opens a list of nicknames, and the maker has **Remove** beside each other one. It asks once to confirm. It sends
`POST /play/rooms/{code}/remove` with `{"seat": n}`, then the message `remove` (type 10, the low 4 bits the seat, no body). The
service ignores a seat it has never seen, so it is said again after a reconnection, and if that seat then connects, until the players
list shows them gone. The one put out gets `bye` `left`, is shown "You’ve left this game."
and the game hears `over('left')`. To everybody else their state is simply `'left'`. **Something's wrong** (`specs/feedback.md`) is in the list,
and on the waiting screens: it calls `Shed.concern({ room: code })`.

If a game ends for any other reason than `leave()`, the library says why, with an **OK** button, and the game hears `over`.

A seat somebody left is never filled again, so a waiting room doesn't wait for it. If everybody else has left, it says so.

**Nicknames stay the same for the life of a room.**

## Packing numbers

`Shed.pack` keeps messages small. `Shed.pack.writer()` has `u8 u16 u32 varint bits(value, n) fixed(value, scale, bytes) text`, which
chain, and `done()`, which gives a `Uint8Array`. `Shed.pack.reader(bytes)` has `u8() u16() u32() varint() bits(n) fixed(scale, bytes)
text()`, which throw a `RangeError` past the end, and `done()`, which throws one if bytes are left over. Numbers are big-endian.
`fixed` is a signed number times `scale`, rounded and clamped. A field of whole bytes starts on a new byte after `bits`.
`Shed.checksum(bytes)` is FNV-1a, 32 bits.

An action or a cast may be up to 1 KB and a snapshot up to 32 KB. A game must treat what it reads as untrusted: a friend's browser can
send anything.

## The pretend network

`website/internal/multiplayer/lib/pretend.js` is for tests and never deployed. It speaks through the real library, by standing in for
`WebSocket`, `fetch` and the clock, so tests cover the library too. In Node it is `require`d; in a page it follows `multiplayer.js`
as `window.pretend`.

```js
const net = pretend({ players: 2, seed: 1, delay: [20, 80], lose: 0.1 });
window.Shed = net.player(0).shed;   // or give each copy of the game its own net.player(i).shed
// … the game's own play() calls Shed.multiplayer.open, unchanged, once for each player …
const rooms = await net.open();     // ticks, and lets promises settle, until everybody has a room
rooms[0].act(bytes);
net.tick(1000);                     // synchronous from here on
```

`net.open(i => handlers)` calls `open` for every player itself. The lobby's buttons are pressed for you.

| On `net` | |
|---|---|
| `player(i)` | `shed`, `room` (once open), `nickname`, `line` (what the small line would say) |
| `tick(ms)`, `time` | Moves the clock. It throws the first thing that went wrong, including a handler that threw |
| `drop(i)`, `back(i)` | The player's network goes and comes back |
| `changeHost(i?)` | The host's job moves |
| `restart({ crash, down })` | The service restarts, or is killed and has only what it wrote to disk |
| `remove(i)` | The maker puts player `i` out |
| `wrong(i, bytes?)` | Loads a wrong game behind the library's back, for `checksum()` to catch. In the host's hands it becomes everyone's |
| `service`, `largest` | What the service holds, and the largest `act`, `cast` and `save` message seen, in bytes with headers |
| `hide(i)`, `show(i)`, `close()` | The page is hidden and shown; stop everything |

The same seed always plays out the same. `lose` is the chance that a cast or a web request is lost. A reliable message is never lost
on its own, as a `WebSocket` can't do that: now and then (`lose / 20`) the whole connection breaks instead.

**It fails a game that changes its `snapshot()` outside `load`, `action` and `cast`,** the easiest mistake to make. A game that
casts is let be from its first cast, and `checkState: false` turns the check off.

## Security (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** pretending to be another player | Seats come from signed tickets. The library believes the service's `from`, never the game's bytes |
| **Tampering:** a friend sends nonsense | Malformed messages from the service close the connection. A handler that throws is reported and skipped, never fatal |
| **Repudiation** | Rooms are recorded by the web server |
| **Information disclosure:** the code reaching a log | It is after the `#`, and is taken out of the address once you are in. Tickets are never logged or stored |
| **Denial of service:** a tab hammering the servers | Growing, varied waits. Stops for good when told to |
| **Elevation:** nicknames as markup | Only ever set as text |
| **Elevation:** a guest putting others out | Only seat 0 is offered it, and the web server and service each check for themselves |

**Success signal:** `finished_at` on a room, and reconnections that succeed. When a browser that had been in a room, and lost
it, is welcomed back, the library posts to `/play/rooms/{code}/back`, and the web server adds one to the day's count
(`specs/insights.md`). Nothing says who.
