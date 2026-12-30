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

**Birds.** Gulls fly level from about 150 m. Hawks arrive from about 500 m: a marker warns you, then they swoop at the height you were at. A hit knocks you down, drains helium and gives a moment of invulnerability. A close dodge earns 15 points.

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

All tunable numbers live in `CONFIG` at the top.

## 7. Later iterations

1. **World tour:** landmarks in order as stages, each with its own sky, bonus and hazard.
2. **Wind:** visible gusts and thermals to ride.
3. **Daily run:** a shared seed, so everyone flies the same course.
4. **More hazards:** storm clouds, kites, passing planes.
5. **Missions and hats:** small goals ("three near misses in one run") that unlock looks, not power.
6. **Music** that thickens with chain and heat.
7. **Gamepad support.**

## 8. Flyers

Four creatures. Each flies differently and none is simply better.

| Flyer | What differs | Good | Bad |
|---|---|---|---|
| Puff the pufferfish (default) | Nothing: the numbers in `PLAYER` | Steady all-rounder | No special trick |
| Bramble the hedgehog | Smaller, stronger thrust, prickles widen the bird hit, leaks 5% faster | Small and nimble | Prickles catch passing birds |
| Clover the cow | Bigger, weaker sideways thrust, leaks 10% slower, wider burp blast | Floats well, mighty burps | Big and slow to steer |
| Mallow the jellyfish | Weak sideways thrust and little drag, one bird hit per run shrugged off | Shrugs off one bird | Drifts and turns slowly |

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
narrowest (720). Each median score must be within 15% of the puffer's. It also checks that the puffer's runs
match `test/puffer-baseline.json`, recorded from the game before there were flyers. A change that is meant to
alter how the puffer plays, such as a new hazard, records that file again with
`node test/flybot.js --record index.html`. A bot is not a person: the balance should also be tried by hand.
