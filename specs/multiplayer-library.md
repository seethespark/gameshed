# The browser library for playing together (GS22)

`Shed.multiplayer` is everything games have in common, so that a game writes only its own rules. `spec.md` §10 says why and who may
play. `multiplayer/SPEC.md` has the web routes (§3) and the messages (§4 to §7). This says what a game sees.

## Where it is

`internal/multiplayer/lib/multiplayer.js`, one file with no dependencies, served at `/lib/multiplayer.js`. The server adds it after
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

`open` shows the lobby and resolves when everybody is in their seat and connected, after the first `load`. Handlers other than `players`
may be called before it resolves only in this order: `load`, then `action`.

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
guess to be put right.

## The lobby

A dialog over the game, in the shed's style, that works with a keyboard, a screen reader and a phone at 320 px. Words live in one
table in the file: plain British English for a nine-year-old.

- **Start:** how many players if there is a choice, **Make a game**, and any game of this kind you can go back to, by the friends in it.
- **Waiting:** the link with **Copy** (and **Share** where the phone offers it), the seats filling up, and each friend who asks, by
  nickname, with **Let in** and **No**. "Only let in people you know."
- **Joining from a link:** "Ask to join Sam's game", then waiting to be let in.
- **Signed out:** a link to sign in. The room stays in the address, to come back to.
- **Refused, full, gone, family only:** the server's own words, and a way out.
- The lobby asks the server for news every 2 seconds while it is open and visible, and never otherwise.

During a game a small line says who is away. "Lost the connection. Trying again…" shows after a second without one.

## Packing numbers

`Shed.pack` keeps messages small. A writer: `u8 u16 u32 varint bits(value, n) fixed(value, scale, bytes) text`, then `done()`. A
reader has the same names, and throws a `RangeError` past the end. `fixed` is a signed number times `scale`, rounded and clamped.
`Shed.checksum(bytes)` is FNV-1a, 32 bits.

A game must treat what it reads as untrusted: a friend's browser can send anything.

## The pretend network

`internal/multiplayer/lib/pretend.js` is for tests and never deployed. `pretend({ players, seed, delay: [20, 80], lose: 0.1 })` gives
rooms with the same methods, joined by a pretend service in one page or in Node, on a clock the test moves with `tick(ms)`. It can
drop and return a player, change the host, restart the service, and hand a player a wrong game. The same seed always plays out the same.

It speaks through the real library, by standing in for `WebSocket`, `fetch` and the clock, so tests cover the library too.

## Security (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** pretending to be another player | Seats come from signed tickets. The library believes the service's `from`, never the game's bytes |
| **Tampering:** a friend sends nonsense | Malformed messages from the service close the connection. A handler that throws is reported and skipped, never fatal |
| **Repudiation** | Rooms are recorded by the web server |
| **Information disclosure:** the code reaching a log | It is after the `#`, and is taken out of the address once you are in. Tickets are never logged or stored |
| **Denial of service:** a tab hammering the servers | Growing, varied waits. Stops for good when told to |
| **Elevation:** nicknames as markup | Only ever set as text |

**Success signal:** `finished_at` on a room, and reconnections that succeed.
