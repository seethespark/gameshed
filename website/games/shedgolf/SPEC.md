# Shed Golf: game spec

Nine holes of crazy golf on the shed floor, built from whatever was lying around.
Deliverable: a single `index.html` with no dependencies.

## 1. What makes it fun

**There is always a cheeky way through.** Every hole has a safe route that takes a few shots and a risky one that might go in first time. You see the risky one straight away, and you will try it.

Design rules, in priority order:

1. **The ball does what you expect.** Honest bounces and rolls. Skill beats luck.
2. **Every hole has one big idea** you could describe in a sentence.
3. **Every hole can be done in one.** Somebody should be able to brag.
4. **Never wait.** A shot settles within about eight seconds, and the next one can be lined up at once.
5. **It is a shed.** Everything on the course is junk with a second life.

## 2. How it plays

Seen from above. Pull back from the ball and let go, like a catapult. A dotted line shows direction and the first bounce, and the band's thickness and colour show power. Fewest shots wins. After ten shots you pick up and move on.

The ball rolls, slows, bounces and drops. It drops into the cup only if it isn't going too fast; otherwise it lips round the rim and carries on.

## 3. The holes

| # | Name | Par | The big idea |
|---|---|---|---|
| 1 | Welcome Mat | 2 | A gentle start: one bank off a plank |
| 2 | Pot Luck | 2 | A cluster of flowerpots that work like pinball bumpers |
| 3 | The Cat Nap | 3 | A cat sleeps across the short route. Nudge it and it only grumbles. Hit it hard and it wakes and bats the ball away |
| 4 | Watering Can | 3 | In at the rose, out of the spout, right beside the cup |
| 5 | Sawdust | 3 | Deep sawdust slows everything, with a narrow clean path round it |
| 6 | The Rake | 3 | Roll over the head and the handle swings, sweeping the ball along |
| 7 | Train Set | 3 | A toy train circles the cup. Time it, or ride on the truck |
| 8 | Plank Bridge | 4 | A sloping plank over a spilt-paint puddle. Fall in and it costs a shot |
| 9 | The Big Tidy | 4 | A chain reaction: marbles, a see-saw ruler and a flowerpot that tips the ball towards the cup |

Moving things always follow the same cycle, so they can be learned.

## 4. Scoring

A card shows shots against par for each hole, with the proper names: hole in one, birdie, par, bogey. The best round and the best score on each hole are kept in the browser. After a round you can replay any single hole for practice.

## 5. Look and sound

Matches the Game Shed: bold dark-brown wobbly outlines, flat colours and one shadow tone. A worn plank floor in warm lamplight, with each course edged by old timber and set out on its own offcut of carpet, felt or lino, so every hole has its own colour. The ball is a scuffed golf ball. Small life around the edges: a snail, a moth round the lamp, a mouse who watches and flinches.

Sound is made in code: the click of the putter, wood knocks, clay pot clinks, a purr or a yowl, the train's chuff, and the rattle of the ball in the cup.

## 6. Controls

| Action | Mouse or touch | Keyboard |
|---|---|---|
| Aim and power | Drag back from anywhere on the course | Left and Right to aim, Up and Down for power; hold Shift for fine control |
| Shoot | Let go | Space or Enter |
| Cancel a shot | Drag back to the start | Esc |
| Restart hole | Button | R |
| Mute | Button | M |

## 7. Code

One `<script>` in sections: `CONFIG`, `HOLES`, physics, drawing, sound and shell. The physics knows nothing about the screen, runs at a fixed step and is fully repeatable: the same shot from the same state always gives the same result. That allows automated testing, and playing with friends (§8).

An automated player proves that every hole can be finished within par and holed in one, and that no shot can escape the course, stick, or roll for ever.

## 8. Playing with friends

Two to four, each on their own screen. `specs/multiplayer-library.md` has the lobby, seats and messages.

**The fun is that nobody waits.** At one screen you sit through everybody else's turn. Here all putt at once on the same hole, so you watch a friend's ball go into the paint while yours is still rolling. Each ball has its friend's name over it.

- **All at once, no turns.** Putt whenever your ball has stopped.
- **Balls pass through each other.** Knocking is funny, but it would spoil a good shot by luck, and by whose message arrived first.
- **Each ball has its own shed.** Your cat, train, rake and marbles answer only to you, so nobody can wake the cat on you. A friend's ball may seem to bounce off thin air when their train is a little ahead of yours.
- **Once you're in,** watch, and press **Cheer**. There are no other words to send, so nothing unkind can be said.
- **Nobody waits long.** Ten shots, as alone. Once the first ball is in, the others have 75 seconds. A hole ends after four minutes whatever happens. If only players who are away are left, 20 seconds. A ball picked up by the clock scores one more than the shots taken, at least par plus 2 and at most 10. A ball already rolling is let finish.
- **Scores.** A card after each hole shows everybody, in seat order, and the next hole starts by itself after 8 seconds. After the ninth, the fewest shots wins and a tie is shared. Each player's best hole is named. Nobody is called last.
- **Rematch.** **Play again** starts another round for everybody. The first press does it.
- **Leaving** asks first. The others carry on. Restarting a hole and practice are for playing alone. Friends' rounds don't change your best scores.

**Telling balls apart.** Each seat has a shape and a colour: circle, square, triangle, star. It is on the ball, on its name and on the score card. Yours says **You** and has the ring.

**How browsers agree.** `Math.sin` and friends may differ in the last digit between browsers, and replacing them would change the game played alone. So browsers don't have to agree about physics. Each browser simulates only its own ball and **sends where it came to rest**, which is what counts. A putt is sent too, so that friends can watch it roll; if their picture ends somewhere else, the ball slides to the true place. Every message is an action, checked against the shared record, and ignored if it is late, repeated or impossible. A friend with a doctored browser could lie about their own ball. These are friends, let in by name, so that is accepted.

**STRIDE**, beyond the library's own. Spoofing: the seat comes from the library, never from the game's bytes. Tampering: every action is checked and ignored if wrong; only the clock's and the host's actions (time up, next hole, a player gone) can be sent early by a doctored browser, and any action from a player undoes "gone". Repudiation: nothing kept. Information: nicknames, balls and scores, seen only by the room. Denial of service: a hole and a round end by themselves. Elevation: nicknames are only ever drawn as text.

**Success signal:** finished rooms (`finished_at`) for this game.

## 9. Later

A course editor; a back nine in the garden.
