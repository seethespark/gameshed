# Tactical Command: game spec

A turn-based strategy game on a small map of connected territories. Pick a theatre, pick a nation, and take every enemy capital.
Original brief: [PROMPT.md](PROMPT.md). Deliverable: a single `index.html` with no dependencies.

**Setting:** closer to a board game than to history. Europe is a stylised, alternate 1930s. The other theatres use powers from long ago (§11). Personalities come from doctrine, terrain and supply, not from jokes about national character, religion or peoples. No modern conflicts, no living leaders, no present-day disputes.

## 1. What makes it fun

**Each nation is a different puzzle.** A percentage bonus wins fights, but you don't feel it. So every nation has one rule of its own, with a catch, and it binds the player as well as the AI.

| Nation | Strength | Catch | How it feels |
|---|---|---|---|
| **Britain** | Can withdraw after the first round of an attack. Strong flanking, defence and counter-attacks | 20% less supply | A poker player with a small stack |
| **Germany** | Cheap units, strong attack, and *momentum* that builds along one line of advance | Changing direction loses the momentum, and everyone can see where the spearhead is | A train: fast, powerful, on rails |
| **France** | Forts grow by themselves and are stronger | New units can't act on the turn they arrive | A rising tide |

Design rules, in priority order:

1. **Every fight is an informed bet.** You see the odds and the reasons for them before you commit.
2. **Rules are visible.** Anything that changes a dice roll is named in the forecast and in the log.
3. **The AI plays by the same rules.** No hidden bonuses or cheating.
4. **Follow the story.** You can always tell what the AI just did, and why it might matter.
5. **A game fits in a coffee break:** usually 5 to 18 rounds.

## 2. The map

Europe has 12 territories: three home territories for each nation and three neutral ones with small garrisons. Each has a supply value, and each nation has one capital. Routes are land or sea. Attacking across the sea is harder, which gives Britain its moat and makes landings a decision.

## 3. A turn

**1. Supply.** Each territory you hold pays its supply value, scaled by your nation. Spend it on units, or on forts (up to level 3). Unspent supply carries over. Nobody is paid in round 1, and whoever moves first starts with a little extra, because going first gives away your plans.

**2. Manoeuvre and attack.** Select a territory, then a connected one: friendly to reinforce, hostile to attack. Choose how many units go: one must always stay behind, and no more than 12 can join one attack. Each unit acts once a turn.

**3. End turn.** The other nations take their turns one move at a time, with each move highlighted on the map.

## 4. Combat

Up to three rounds. In each round both sides roll two dice at the same moment:

> **hits = units × modifiers × roll ÷ 18**, rounded to the nearest whole number (at least 1)

Example: 8 German units with +25% attack and a roll of 9 give 8 × 1.25 × 9 ÷ 18 = 5 hits.

If the defenders are wiped out, the surviving attackers move in. If attackers remain after three rounds, they fall back to where they came from. If both sides are wiped out, the defender keeps the ground with one unit.

Modifiers are added together, then applied once:

| Modifier | Who gets it |
|---|---|
| Doctrine | Attack or defence bonus from the nation |
| Flanking | The attacker, when they hold two or more territories next to the target. Britain gets more |
| Counter-attack | Britain, when attacking land that an enemy took since Britain's last turn |
| Momentum | Germany, for each step in a row along one line of advance |
| Sea landing | A penalty for attackers crossing a sea route |
| Fort | The defender, per level. France's forts count for more |
| Escalation | Every attacker, growing slowly late in the game, so wars end |

**Momentum in detail.** Germany's spearhead is the last place it attacked. If the next attack starts from the spearhead, or hits the same target again, momentum rises by one step (up to three). An attack anywhere else drops it to zero and moves the spearhead. A turn without attacking costs one step.

## 5. Winning and losing

You win by holding every enemy capital at once. Losing your own capital costs you its supply, but you fight on until your last territory falls. You lose if you are wiped out, or if a rival holds every capital but its own.

## 6. The AI

One AI plays every nation, steered by each nation's `ai` weights. It scores each legal action and takes the best one until nothing is worth doing. Its opinions vary a little from turn to turn, so no two games open the same way.

- **Britain** holds choke points, waits, and counter-attacks anyone who overextends.
- **Germany** pushes along its spearhead whenever the odds are tolerable, and rarely looks sideways.
- **France** stacks up behind its forts and moves only when it is sure.

The AI treats the player like any other rival, and leans against whoever is winning.

## 7. Look

A dark operations-room map: deep blue-green ground, faint coastlines, routes as clean lines and territories as numbered counters. Colour belongs to the nations. Beside it is one panel with the current phase, the selected territory, the forecast and the battle log. It works with a mouse, by touch and with a keyboard.

## 8. Code

One `<script>` in sections: data, rules, AI, playing with friends (§16), map and interface. All balance numbers, theatres, maps and nations sit in the data section at the top. The rules know nothing about the screen, so they can be tested without a browser, and the player and AI act through the same functions. The number of nations is read from the theatre, never assumed to be three.

### Adding a theatre

Everything that belongs to a theatre is in its one `THEATRES` entry:

- `territories` (the regions, with starting forces) and `routes` (which are neighbours);
- `nations`, in turn order, each with its numbers, its unique rule and its `ai` personality;
- `capitalsToWin`, `patience` and `escalationFrom`, where the theatre differs from the usual;
- `kinds`, what each sort of route does: an attack modifier and its label, how much of a move a leg uses, and a `gate` territory that must be held to use it;
- `backdrop` and `waters`, the map drawing;
- `rule`: its `name`, `text` and `key` for players, `status(state)`, `gateWorth` for the AI, and optional hooks: `income`, `modifiers`, `startTurn`, `open` (which routes are shut), `note` (a line for the forecast), and for the AI `worth` and `strength`. They depend only on the state.

Then add the theatre's id to `PLAYED` in `test/run.js`. The AI reads routes, their modifiers and gates for itself. It needs telling about any other kind of rule.

## 9. Later iterations

1. **Diplomacy:** short truces, with a price for breaking them.
2. **Event cards:** one surprise a round.
3. **Generals:** a named commander who can lead one stack.

## 10. Saved games and difficulty

### Saved games

- The whole game is one plain object, the state: the board, the nations, any battle half fought, the dice seed and the difficulty. There is nothing else, so a loaded game plays on exactly as if it had never stopped.
- `Rules.save(state)` gives JSON text with a version number. `Rules.load(text)` gives the state back, or nothing if the text is damaged or from another version. Neither touches the browser. Playing with friends packs the same state smaller (§16).
- The game is saved in the browser (`localStorage`) after every action, before it is animated. Nothing is sent anywhere. Without storage the game plays as before and forgets.
- The start screen then offers **Carry on**, naming the nation, theatre, round and level, beside a new game. A new game replaces the save at its first action. A finished game clears it. The battle log is not kept.
- Change the shape of the state and you must raise the version number.

### Difficulty

Chosen on the set-up screen and remembered. A level changes how well the AI plays, never its rules, dice or supply.

| Level | What the AI does |
|---|---|
| **Easy** | Often misses a good attack and hardly watches for yours. |
| **Medium** | Takes the best move it can see and guards against threats. This is the AI of §6. |
| **Hard** | Plays out the round ahead before it attacks, several times over, and picks what turns out best. |

Hard never sees the real dice: it imagines others. It decides only from the state, so every browser and every reload gets the same moves.

## 11. The Middle East

Egypt, Babylon and Persia, about the sixth century BC, when a canal joined the Nile to the Red Sea. Ships could go from Egypt round to the Persian Gulf. The map is stylised. 14 territories: three homes each, and Bubastis, Tyre, Carchemish, Tayma and Parthia.

**The rule: only the nation holding Bubastis may sail the canal.** From Bubastis its holder can attack Uruk or Pasargadae, far behind the front, at −10% (*Canal voyage*). Nobody can sail back the other way. While Bubastis is neutral the canal is closed. There are few roads: each pair of powers meets in one or two places.

The AI counts Bubastis as worth more to take and to keep, sails from it, and guards against a rival who can.

| Nation | Strength | Catch |
|---|---|---|
| **Egypt** | +10% defence. Reinforcements travel two steps | −10% attack, units 10% dearer, 5% less supply, less to start with |
| **Babylon** | +15% supply, +5% attack, +10% defence. Stronger forts that grow by themselves | Units 5% dearer, less to start with |
| **Persia** | +20% attack and flanking, +10% defence, cheaper units, two steps, and can withdraw after one round | 15% less supply |

## 12. Central Africa

Kongo, Luba and Lunda, three kingdoms of about the seventeenth century. Territories are named for their lands, provinces and neighbours. The map is stylised: distances and river courses are not to scale. 13 territories: three homes each, and Teke, Matamba, Kuba and Songye.

**The rule: units travel two steps along a river, but an attack across one is 25% weaker.** Blue lines are rivers to travel along. A blue wave marks a road that crosses one. Two steps means two river legs: a road is one step.

The AI moves along rivers, counts the crossing penalty in its own odds, and counts it in an enemy's threat, so it leans on rivers for shelter.

| Nation | Strength | Catch |
|---|---|---|
| **Kongo** | +15% supply, +15% attack, +25% defence, units 5% cheaper | Starts with 5% less supply |
| **Luba** | +35% counter-attack, +25% defence, +10% attack, +5% supply, can withdraw after one round | Units 5% dearer |
| **Lunda** | Units 15% cheaper, +5% attack, +20% defence, momentum (§4) | 15% less supply, and momentum is lost off the line |

## 13. The Americas

The Mexica (the Aztecs), the Maya and the Inca, about 1500. The map is stylised and squeezes two continents onto one board; these three did not all meet in life. 14 territories: two homes each, and eight neutrals. Seven are harbours, on the Pacific or the Caribbean. Each capital is inland: the only way to it is through that power's own harbour. A Hard rival waits longer here before it grows impatient.

**The rule: hold a harbour on both oceans and goods flow.** You then earn more supply each turn and every attack of yours is stronger (*Goods from two oceans*). Each power starts with one harbour, has a neutral one on the other ocean within reach, and can lose either.

The AI wants the ocean it lacks, guards its only harbour on each, goes for a rival's, and counts the bonus in a rival's threat.

| Nation | Strength | Catch |
|---|---|---|
| **Mexica** | *Tribute:* a land taken pays twice its supply at once | Home lands pay less |
| **Maya** | *Great canoes:* two steps, and no penalty for landing from the sea | Many cities: no more than 10 units in one attack |
| **Inca** | *Royal road:* reinforcements march any distance through their lands | New units muster first: they can't act on the turn they arrive |

## 14. South East Asia

Champa, Brunei, Majapahit, Gowa and Ternate, of the fifteenth to seventeenth centuries; they were not all at their height at once. The map is stylised and the harbours are placed for play, not by distance. 15 territories: two homes each, and five neutrals, in a ring: each power's harbour sails to a neutral on either side, and each capital is inland of its harbour. So every power is placed alike.

**The rule: boats sail with the monsoon.** The wind blows east, then west, turning on a fixed count of rounds. A sea route can only be used downwind, to move or to attack. Land routes are not affected.

**Three capitals win**, counting your own, and escalation starts after round 7, so five powers finish in good time.

The AI sails as the wind allows, counts only rivals who can reach it on their own turn, and hurries to stop a rival one capital short.

| Nation | Strength | Catch |
|---|---|---|
| **Champa** | *Brick towers:* forts rise by themselves. Stronger and cheaper soldiers | Narrow valleys: less supply |
| **Brunei** | *Town on the water:* sea landings against it are weaker | Units cost more |
| **Majapahit** | *Great fleet:* 16 units can join one attack. Stronger and cheaper soldiers | Less supply |
| **Gowa** | *Open port:* paid whenever a rival attacks by sea | Less supply, weaker and dearer soldiers |
| **Ternate** | *War canoes:* paddlers can sail against the wind | No more than 8 units in one attack, and units cost more |

## 15. Measured

`node website/games/tacticalcommand/test/run.js` prints these and checks them. At Medium, with the AI on all sides, each nation must win 22% to 45% (12% to 30% with five powers) and under 5% of games may be unfinished at round 60. The fixed simple player must win less often at each harder level, and at least 8% at Hard. It treats a sea route the wind has shut as still a border.

**Not met.** In South East Asia the simple player rarely wins: under 8% at Hard with Majapahit and Ternate, and no steady fall from level to level (it does fall from Easy to Medium). The Inca fall too little from Medium to Hard. The runner prints both as not met.

Win rate of the simple player against AI rivals (1500 games at Easy and Medium, 200 at Hard):

| Theatre | Nation | Easy | Medium | Hard |
|---|---|---|---|---|
| Europe | Britain | 52% | 39% | 26% |
| Europe | Germany | 61% | 34% | 24% |
| Europe | France | 67% | 39% | 22% |
| Middle East | Egypt | 63% | 40% | 29% |
| Middle East | Babylon | 67% | 25% | 19% |
| Middle East | Persia | 64% | 22% | 10% |
| Central Africa | Kongo | 43% | 22% | 15% |
| Central Africa | Luba | 74% | 42% | 19% |
| Central Africa | Lunda | 54% | 43% | 37% |
| Americas | Mexica | 73% | 45% | 16% |
| Americas | Maya | 49% | 38% | 14% |
| Americas | Inca | 39% | 18% | 17% |
| South East Asia | Champa | 34% | 8% | 11% |
| South East Asia | Brunei | 16% | 10% | 19% |
| South East Asia | Majapahit | 22% | 1% | 6% |
| South East Asia | Gowa | 10% | 3% | 14% |
| South East Asia | Ternate | 11% | 4% | 7% |

A game still going at round 60 is not a win. That is 204 of 1500 for Britain at Medium and 224 for Egypt.

Wins with the AI on all sides (1500 games at Easy and Medium, 300 at Hard), nations in the order above:

| Theatre | Level | Wins | Unfinished at round 60 | Average rounds |
|---|---|---|---|---|
| Europe | Easy | 35, 49, 16% | 0% | 10 |
| Europe | Medium | 44, 27, 26% | 3.6% | 13 |
| Europe | Hard | 16, 32, 44% | 7.7% | 18 |
| Middle East | Easy | 40, 37, 24% | 0% | 11 |
| Middle East | Medium | 36, 36, 27% | 1.1% | 11 |
| Middle East | Hard | 27, 57, 12% | 4.3% | 14 |
| Central Africa | Easy | 18, 54, 29% | 0% | 11 |
| Central Africa | Medium | 31, 42, 23% | 4.3% | 12 |
| Central Africa | Hard | 27, 55, 10% | 8.0% | 16 |
| Americas | Easy | 31, 41, 28% | 0.9% | 17 |
| Americas | Medium | 28, 39, 33% | 0.4% | 12 |
| Americas | Hard | 16, 25, 58% | 1.3% | 15 |
| South East Asia | Easy | 30, 9, 38, 5, 13% | 5.0% | 26 |
| South East Asia | Medium | 16, 24, 14, 26, 21% | 0% | 13 |
| South East Asia | Hard | 7, 29, 11, 24, 29% | 0% | 14 |

Balance holds at Medium, which is what it was tuned for. It does not hold at Easy or Hard: the Inca, Lunda and Babylon are the far ends. Easy games in South East Asia run long.

**Impatience at Hard.** Careful rivals can wait for ever. After round 6 (8 in Central Africa, 10 in the Americas and 5 in South East Asia, set by the theatre's `patience`) each further round makes an attack worth more to a Hard AI.

## 16. Playing with friends

Two or more, each on their own screen: as many as the theatre has powers. The computer plays the rest. `specs/multiplayer-library.md` has the lobby and messages.

**The fun is a rival who knows you, and never just sitting there.**

- **Setting up.** The maker picks theatre and difficulty on the start screen. Once everybody is in, all pick a nation on one screen: the first tap gets it, and you can change until the war starts. The maker can change theatre or level there. **Start** waits for everyone who is here to choose; anyone else gets a free nation. If the maker is away for 30 seconds, the host can start. Who moves first is drawn by chance.
- **While others play.** Every move is shown on every screen. Computer turns are brisk: about one move a second, faster if your screen is behind. You can **plan**: pick your land and a neighbour and see the odds as things stand. The plan is waiting when your attack phase comes. **Cheer** is the only thing you can say.
- **Whose turn.** A strip over the map names every nation in turn order, with its badge and **You**, a friend's name or **Computer**, and marks the one playing. Your own lands have a dashed ring.
- **A slow friend.** There is no clock. You can **nudge** them. If they drop out for 30 seconds, or are here but still for 2 minutes, anyone waiting may ask the **computer to play that turn**. If they haven't been seen since you opened the game, that takes 10 minutes: in a war of days, being away between turns is usual. It asks first. The friend can **take it back** at any moment, and the cover ends with the turn.
- **Leaving** asks first. The computer takes the nation for good. To stop for now, close the page.
- **Days.** A war waits 7 days with nobody in it. **Play with friends** lists it. Coming back shows which lands changed hands lately.
- **The end.** The winner is named, nobody is told they lost badly, and if every friend's nation is knocked out the war ends there. **Play again** takes everybody back to choosing, same theatre and nations.

**How browsers agree.** The rules use only whole-number dice and arithmetic that every browser does alike, and no `Math` function that may differ. So each browser applies the same rule actions to its own copy. The **host** alone works out the computer's moves and sends them as actions, so browsers never need to agree about the AI. Each action says which step of the war it is, so a late or repeated one does nothing. Each is checked for turn and legality. The snapshot is the state packed into under 1 KB.

**The dice can be foreseen.** The seed is in every copy of the game, so a friend who digs into their browser could know each roll before attacking. Hiding it would need every player present at every battle, which would end games that last days. These are friends, let in by name, so it is accepted (`multiplayer/SPEC.md` §9).

**STRIDE**, beyond the library's own. Spoofing: the seat comes from the library. A friend's nation moves only for its own seat. **Actions carry no proof of who is host**, so a doctored browser could send computer moves: only for a computer or covered nation, only legal ones, only the next step, never the dice (though it could pick which attack rolls them). It could also cover a turn, start early or say a friend has left without waiting; the friend undoes the first and last by doing anything. Tampering: every action is checked, a bad one ignored. Repudiation: nothing kept. Information: nicknames and the board, seen by the room. Denial of service: a covered or computer turn always ends. Elevation: nicknames are only drawn as text.

**Success signal:** finished rooms (`finished_at`) for this game. A war survives the multiplayer service restarting halfway.
