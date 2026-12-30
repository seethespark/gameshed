# Helium High: game spec

A one-screen survival game about a round, greedy creature called Puff who stays airborne by eating helium balloons.
Original brief: [PROMPT.md](PROMPT.md). Deliverable: a single `index.html` with no dependencies.

## 1. What makes it fun

**You are always slightly too light or slightly too heavy.** Helium leaks, so you sink. Eat, and you rise. Eat too much, and you rise into the sun. There is no resting state, so every balloon is a small decision rather than a pickup.

Design rules, in priority order. When two conflict, the higher one wins.

1. **Every death is your fault.** Hazards are announced, balloons are reachable, hitboxes favour the player.
2. **The body is the gauge.** Puff swells and rises, wrinkles and sinks. You never need to look away to read your helium.
3. **Weak thrust, strong balloons.** Steering chooses *which* balloon you eat. It cannot keep you up alone.
4. **One more go.** Restart is instant: one key or one tap, with no menus.
5. **Everything squeaks.** Each action gets a sound, a squash and a puff of particles.

### The loop

| Timescale | What the player is doing |
|---|---|
| 1 second | Steer towards a balloon, or away from a bird |
| 5 seconds | Manage helium: am I sinking, floating or overfed? |
| 30 seconds | Read a harder mix of balloons and birds |
| A run | Beat your best distance |

## 2. Additions to the brief

| Addition | Why it earns its place |
|---|---|
| **Burp** (Space / tap) | The brief gives no answer to being overfed except waiting to cook. A burp vents helium for a forward dash, and blasts birds out of the way. It saves you now and costs you lift later. |
| **Overfeeding is a real danger** | At full helium, steering down is slightly weaker than your lift. You must burp, or eat a lead balloon. |
| **Balloon patterns** | Arcs, climbs and dives are more satisfying to fly than random dots. |
| **Mercy balloon** | If you are nearly empty with nothing in reach, the next balloon spawns where you can get it. |
| **Hawks announce themselves** | A marker and a shriek come before each dive, so a hit feels earned. |
| **Jet stream** | Flying further right makes the world move faster: more distance, less reaction time. |
| **Chains** | Eating again within a short window raises the pitch and the points. |

## 3. Rules

**World.** 720 units high; width follows the window. The top 15% is the heat zone and the bottom 60 units are ground.

**Helium** runs from 0 to 1. Puff floats level at about 0.6, sinks below that and rises above it. It leaks constantly, and faster as the run goes on.

**Balloons**

| Type | Look | Effect |
|---|---|---|
| Normal | Bright colours | Lift, helium, 10 points |
| Golden | Gold, sparkling, found high up | Lift, helium, 50 points |
| Ice | Pale blue, frosty | Removes 50 heat and stops heat building for 4 seconds |
| Lead | Dark grey, with a weight | Drops you and removes helium. Bad when low, a lifesaver when cooking |

**Birds.** Gulls fly level from about 150 m. Hawks arrive from about 500 m: a marker warns you, then they swoop at the height you were at. A hit knocks you down, drains helium and gives a moment of invulnerability. A close dodge earns 15 points. Wind and weather are in §9.

**Heat** builds in the top zone, faster the higher you are, and cools slowly outside it. At 100, Puff bursts, whizzes about and falls.

**Score** is one point per metre, plus balloons and near misses. Each flyer's best score is kept in the browser.

**Difficulty** starts gentle and climbs steadily to a plateau at about 3000 m: faster scrolling, faster leak, wider balloon gaps, more birds. Target: a first run of about a minute, and several minutes for a good one.

## 4. Controls

| Action | Keyboard | Touch |
|---|---|---|
| Steer | Arrows or WASD | Drag anywhere on the left half |
| Burp | Space | Tap the right half |
| Start / restart | Space or Enter | Tap, or the button |
| Choose a flyer (start screen) | Left and right, A and D, or 1 to 4 | Tap its picture |
| Pause | P or Esc (also when the tab loses focus) | Pause button |
| Mute | M | Sound button |

## 5. Look and sound

Paper-cut storybook style: soft sky gradient, flat layered shapes, and one saturated family of colours reserved for things you can eat. Parallax layers carry clouds, landmarks (Big Ben, Eiffel Tower, Pyramids, Mount Fuji, Statue of Liberty, Taj Mahal), hills and ground. Landmarks stay pale and low in contrast so they never hide a hazard.

All sound is synthesised with Web Audio. Screen shake is off for people who prefer reduced motion.

## 6. Code

One `<script>` in sections: `CONFIG`, simulation, scenery, actors and effects, audio, input, and the shell. The simulation knows nothing about drawing. It takes input and emits events, so it can be tested without a browser. It runs on a fixed timestep, so feel does not depend on frame rate.

All tunable numbers live in `CONFIG` at the top. `test/flybot.js` proves the balance; CI runs it with `--quick`, and in full when this folder changes.

## 7. Later iterations

1. **World tour:** landmarks in order as stages, each with its own sky, bonus and hazard.
2. **Thermals:** rising air to ride. Gusts are built (§9).
3. **Daily run:** built (§10).
4. **More hazards:** passing planes. Storm clouds and kites are built (§9).
5. **Missions and hats:** small goals ("three near misses in one run") that unlock looks, not power.
6. **Music** that thickens with chain and heat.
7. **Gamepad support.**

## 8. Flyers

Four creatures. Each flies differently and none is simply better.

| Flyer | What differs | Good | Bad |
|---|---|---|---|
| Puff the pufferfish (default) | Nothing: the numbers in `PLAYER` | Steady all-rounder | No special trick |
| Bramble the hedgehog | Smaller, stronger thrust, prickles widen the bird hit, leaks 7.5% faster | Small and nimble | Prickles catch passing birds |
| Clover the cow | Bigger, weaker sideways thrust, leaks 10% slower, wider burp blast | Floats well, mighty burps | Big and slow to steer |
| Mallow the jellyfish | Weak sideways thrust and little drag, one knock per run shrugged off | Shrugs off one knock | Drifts and turns slowly |

The numbers are in `CONFIG.CHARACTERS`. A flyer's `tune` replaces entries in `PLAYER`, plus `LEAK_SCALE`,
`HEAT_SCALE` and `KNOCKS`. The flyer, its numbers and its remaining knocks are all held on the player object,
so a second player can have their own.

**Picker.** On the start screen, with a picture, a name, and one line each for the good and the bad. Choosing
never starts the game, and the start key plays the remembered flyer at once. "Change flyer" on the game-over
screen goes back to it. The choice is stored as `heliumhigh.flyer`. The puffer's best score stays in
`heliumhigh.best`; the others add `.hedgehog`, `.cow` or `.jellyfish`. Blocked storage only means nothing is
remembered.

**Drawing.** Each has the same moods as Puff: taut when full, sagging when empty, flushed and sweating when
hot, chomping, burping, crashed and popped. Mallow's bubble shows that its knock is still to come.

**Balance.** `node test/flybot.js` flies every flyer with bots of three skills, in a wide view (1280) and the
narrowest (720). Each median score must be within 10% of the puffer's over 600 runs. `--quick`, which CI runs, has too few runs to measure that finely and allows 20%. It also checks that the puffer's runs
match `test/puffer-baseline.json`, recorded from the game before there were flyers. A change that is meant to
alter how the puffer plays, such as a new hazard, records that file again with
`node test/flybot.js --record index.html`. A bot is not a person: the balance should also be tried by hand.

## 9. Wind and weather

One thing happens in the sky at a time: a gust, a storm cloud or a kite. None comes in the first 500 m.
Gusts arrive from 600 m, storm clouds from 900 m and kites from 1300 m, so each is met alone the first time.

**Gusts** are bands of wind at one height. Streaks and arrows show which way they blow, and arrows at the
right edge announce them before they arrive. Inside one you are pushed gently along or back.

| Gust | Effect | Why ride it, or not |
|---|---|---|
| Tailwind | The world moves faster and helium leaks much more slowly | Free distance, and you sink less |
| Headwind | The world moves slower | More time to line up a balloon, but fewer metres |

**Storm cloud.** Safe to touch. It drifts in, stops over you, and marks the air beneath it while it charges.
Then lightning strikes straight down that column. Move to one side, or be above the cloud.

**Kite.** A loose kite with a dangling string, tall and thin. A marker shows its height before it appears.
Go over it or under it. A burp does not move it.

A strike or a tangle is a knock like a bird's: you drop and lose some helium, and Mallow's bubble takes it.

**Always a way through.** While a cloud or kite is due, no new birds set off, and it waits for the sky to
clear. So there is never more than one danger in the way. `test/flybot.js` checks this over many runs, and
checks that each cloud and kite can be avoided by every flyer, from any height and helium, at both widths.

## 10. Today's sky

One sky a day, the same for everyone, so friends can compare. It sits quietly beside the ordinary game on the
start screen. As many goes as you like. The ordinary game is unchanged.

**The day** is the date in the UK (`Europe/London`), whatever the device's time zone. It seeds every random
choice. A run keeps the sky it started with, even past midnight.

**What is the same.** Balloons, gulls, gusts, clouds and kites are placed by distance flown, not by time, so
at any distance each is in the same place whoever is flying, and on any screen. Hawks set off at the same
distance. What answers to you still does: a hawk aims at you, a storm cloud stops over you, and a burp
blasts a gull away.

**To make that true**
- The view is always 720 wide. A wider screen has bars at the sides.
- The simulation runs in fixed steps of 1/60 s, so frame rate does not matter.
- Nothing is added or changed to suit the player: no rescue balloon, and no extra ice when hot.
- Gulls are not held back by balloons or by a limit on how many are about.
- Birds are kept off the stretches where a cloud or kite is due, so there is still one danger at a time.

**The best today** is one number, whichever flyer, kept only on the device (`heliumhigh.today`). A best from
an earlier day is deleted when the page next opens. "Copy result" puts one line of text on the clipboard. It
has no link, and nothing is sent anywhere. The button is left out where the browser has no clipboard.

**Deliberately absent:** streaks, countdowns, calendars, reminders, past days, and anything that makes a
missed day matter. Children play here.

**Proved by** `test/flybot.js`: the sky is flown by every flyer, at both ends of the screen and at several
frame rates, and everything that appears must match.

A new version of the game may change the day's sky, so two friends should both have reloaded the page.

## 11. Two in one sky

Two friends, one sky, the same balloons. **The last one up wins the round. The first to two rounds wins the match.**
The ordinary game, today's sky and every flyer on its own play exactly as before.

**What it should feel like.** A scramble. You both see the same balloon and only one of you can have it. Being further
right gets you there first, but gives less warning of birds. A burp at the right moment bumps your friend off
their line. It should be noisy and funny, never nasty: nobody is hurt, nobody is jeered at, and a round is short
enough that losing one hardly matters.

**The sky**
- 720 wide for both, as in today's sky. The scroll speed belongs to the sky: nobody's steering or wind changes it.
- More balloons than when flying alone, but not twice as many. There is never quite enough for two.
- After a while balloons get rarer, and at last stop, so that a round ends.
- A rescue balloon still comes for whoever is running low, until balloons start to get rarer.
- Helium leaks a little more slowly, and burps are cheaper. A hawk or a storm cloud picks one of the two. Everybody can be hit by everything.
- A gust pushes, and saves or wastes helium, only for whoever is in it.
- Each flyer has their own helium, heat and knocks. The two pass through each other.
- The cow and the hedgehog are tuned a little differently here, so that neither wins too often.

**A shove.** A burp does all it does alone, and also pushes a rival who is close (within the burper's blast
range) away from the burper. A burp costs less here than alone, and a shove takes no helium from
the one shoved.
- After a shove you cannot be shoved again for a few seconds, so nobody can be juggled.
- A shove never pushes into a wall, the ground or the heat at the top, if you are already near it. So nobody can
  be held against an edge.

**Out.** You are out when you touch the ground or pop in the sun. The other has won that round: there is nothing
more to play, so nobody sits and watches for long. For three seconds the winner flies on, safe from everything,
while yours floats down under a little parachute. Your screen says who stayed up and that the next round is coming.
It never says "you lost".

**Both at once.** If the second is out within half a second of the first, the round is a draw and is played again.
A match has at most five rounds. If nobody has two by then, whoever has more wins, or it is a draw.

**Rematch.** The end screen says who won and has one button, **Play again**, which both must press. Either may
change flyer first. Nothing is kept but the flyers chosen: no table of wins, which would follow a child about.

**Which is which.** Each seat has a colour and a shape, so colour is never the only sign: one wears a round
badge, the other a diamond. Yours also says **You** and has a ring round it.

**Playing it.** **Play with a friend** shows only where the server has added the multiplayer library
(`multiplayer/SPEC.md`). Opened from disk, or with data collection off, the game is for one. A round starts
with a count of three. There is no pause: if a friend drops or hides the page, the sky stops, and counts three
again when they are back. Leaving, or being put out of the room, ends the match for both.

**Over the network.** One browser, the host, runs the sky. It sends it 20 times a second (at most 512 bytes).
The other, the guest, sends its controls (at most 16 bytes, with a count of burps).
- The guest's own flyer moves at once. When the host's answer differs, the difference is eased in over a few steps.
- The host's friend is drawn about 100 ms behind. Balloons, birds and weather are run forward instead, so that
  they line up with the guest's own flyer. A balloon plainly under your flyer is hidden before the host confirms it.
- The host's own controls wait up to 100 ms, about as long as the guest's take to arrive, so that hosting is no advantage.
- A shove is judged by where the burper saw their friend.
- If the host goes, the other carries on from the last sky received, after a count of three.

**What could go wrong** (STRIDE; the room, its tickets and its limits are the library's).
- *Pretending to be somebody else:* the library says which seat sent a message. The game believes nothing else.
- *Changing the game:* a host who edits their page can cheat, and so can a guest who sends odd controls. Controls
  are held to their range. It is a game between friends, and nothing is kept or ranked.
- *Denying it:* nothing is kept, so there is nothing to argue over.
- *Telling what it shouldn't:* messages hold the sky, the controls and the flyers chosen. The only name shown is
  the nickname the library gives.
- *Stopping the game:* messages of the wrong size or kind are dropped.
- *Gaining more than allowed:* there are no powers to gain. Nothing here is stored or trusted by the server.

**Proved by** `test/duelbot.js`, with bots: rounds last one to three minutes between equals, neither seat and no
flyer has much of an edge, and a much better player nearly always wins. `test/netbot.js` plays two copies over a
pretend network: message sizes, fairness at 80 ms each way, that your own flyer never jumps, and drops, hidden
pages, restarts and a change of host.
