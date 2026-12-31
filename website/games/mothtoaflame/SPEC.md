# Moth to a Flame: game spec

A puzzle game about leading a moth through a dark house. You don't control the moth. You control the lights.
Deliverable: a single `index.html` with no dependencies.

## 1. What makes it fun

**You steer something that can't help itself.** The moth, Flit, flies to the brightest light it can see. Switch on the hall lamp and off it goes. Leave it on too long and Flit circles in, closer and closer, and singes. Every light is both the lure and the danger, so the skill is in switching off at the right moment.

Design rules, in priority order:

1. **Flit is predictable.** You can always tell which light Flit wants, and why. A faint dotted line shows it.
2. **Every failure is funny and quick.** A puff of smoke, a sooty moth, and the level restarts within a second.
3. **One new idea at a time.** Each new object gets a gentle level to itself before it is combined.
4. **Solvable by thought, finished by touch.** Work out the order, then get the timing right.
5. **Dark is beautiful.** The screen starts nearly black, and you paint it with light.

## 2. How it plays

You see a cutaway house at night. Tap a lamp to switch it on or off. Guide Flit out through the open window to the moon.

- **Attraction.** Flit heads for the light that looks brightest from where it is: strength divided by distance squared, counting only lights with a clear line of sight. Walls and closed doors block light.
- **No light in view.** Flit flutters gently where it is and drifts slowly downwards to rest.
- **Heat.** Close to a lit lamp Flit heats up, shown by glowing wingtips and then a wisp of smoke. After about a second and a half (a little less in the later houses) it is singed and you try again. Moving away cools it.
- **The fuse box.** Each house can run only so many lamps at once. One more trips the fuse, and everything goes dark for two seconds. Sometimes that is just what you want.
- **The moon.** The exit window shines faintly. Once Flit can see it and nothing brighter, it leaves by itself.

## 3. Things in the house

| Object | What it does | First seen |
|---|---|---|
| Lamp | On or off. Attracts, and burns up close | Level 1 |
| Wall and doorway | Blocks light, or lets it through | Level 2 |
| Fuse limit | Caps lamps on at once | Level 4 |
| Candle | Tap to light. Burns down in a few seconds and can't be relit | Level 5 |
| Linked switch | Two lamps on one switch: one on, the other off | Level 7 |
| Cobweb | Holds Flit for three seconds. A brighter light pulls it free sooner | Level 9 |
| Door | Tap to open or close. Blocks light and Flit | Level 11 |
| Fireplace | Always lit, always hungry | Level 13 |
| The cat | Asleep. A lamp left on nearby wakes it, and it swats | Level 15 |

## 4. Levels

Eighteen levels, in three houses of six: **the Cottage**, **the Terrace** and **the Old Manor**. Each takes between ten seconds and a minute.

Stars, up to three: one for getting out, one for doing it within a set number of taps, and one for never letting Flit smoke. Stars never lock the next level. Finishing a level opens the next, and after three failures you can skip it.

Every level is proven solvable by an automated solver, which also sets the tap target. No level can be solved by doing nothing, or by one tap after the first two levels.

## 5. Look and sound

Ink-dark blues and a warm lamp gold. Real cast light: each lamp throws a soft pool that walls cut into shadows, so solving the puzzle also reveals the house. Rooms have small storybook details, visible only when lit. Flit is a round, fluffy, slightly foolish moth with big eyes.

Sound is made in code: switch clicks, soft wing flutters, a fizz when hot, a sad *pfft* when singed, and a small music-box phrase at the moon.

## 6. Controls

Tap or click an object to use it. On a keyboard, Tab moves between objects, Space or Enter uses one, R restarts, Esc opens the level list, M mutes.

## 7. Code

One `<script>` in sections: `CONFIG`, `LEVELS`, simulation, drawing, sound and shell. The simulation knows nothing about the screen and runs at a fixed step, so the solver can use it directly. Levels are plain data.

## 8. Playing together

Two, each on their own screen, on the same side. `specs/multiplayer-library.md` has the lobby and messages.

**The fun is that neither of you can do it alone.** Flit crosses the house from your light to your friend's and back, and you work out whose turn comes next without a word of chat.

- **Half the lights each,** as near as the number allows. Ten houses of their own, made for two. Each lamp, candle and door has one owner. The first player's carry a **▲** and the second's a **●**; yours also have a solid ring, and the badge by the title says which you are. Shapes, never colours alone. You can only work your own.
- **Point.** Touch a friend's thing and it rings on their screen: "that one". There are no words to type.
- **Flit waits** until somebody switches something, so there is time to look and plan. After that the house is live.
- **If one is slow,** nothing is lost but the try. Flit drifts down and rests where no light reaches. Left by a lamp, it singes and the room starts again by itself, resting. Nobody is told whose lamp it was.
- **Start again.** Either may press **Restart** at any time, and the other is told. **Next** and the room list work for both.
- **If one goes,** or hides the page, everything holds still and says so. Back again, it counts 3, 2, 1. A friend who leaves for good ends the game, and the other is told kindly.
- **Stars** and locks are for playing alone. Together, all ten rooms are open, and playing together never changes your own progress.

**Who runs the moth: the host**, as in Helium High. The other way, each browser running it over ordered taps, would need a shared clock and rewinding, and browsers can differ in the last digit of a sine, so two moths would drift apart. With one moth there is nothing to agree. The host casts Flit's state 20 times a second; a guest's tap is an ordered action that the host applies when it arrives, and the guest's page carries Flit on between casts. A guest's tap therefore takes a round trip to show, so every house is proven with the friend's taps late. The guest casts "I'm here" 4 times a second. If the host's job moves, the new host carries on from the last state it heard, after the count. The shared record holds the room, the attempt and each player's last counted tap, so a late, repeated or impossible tap does nothing.

**Proof** (`test/duet.js`, with the game's own simulation): every house is won without smoke by two, is won with a friend's taps 0.2 seconds late, cannot be won by either alone even with smoke allowed, and cannot be won if either taps only once. Each has one idea: taking turns, a door, shared switches, candles, a cobweb, one fuse between two, the fire, the cat, a long relay, and all of it. The search is a wide one, not every possible game, so "cannot" means none found.

**STRIDE**, beyond the library's own. Spoofing: the seat comes from the library. Tampering: taps are checked for owner, attempt and count; a doctored host could move Flit as it liked, among friends let in by name, so that is accepted. Repudiation: nothing kept. Information: nicknames and the room, seen only by the two. Denial of service: casts are held to the service's rate. Elevation: nicknames are only ever drawn as text.

**Success signal:** finished rooms (`finished_at`) for this game.

## 9. The game alone

Playing together changes nothing for one player, or for the page opened from disk. `test/golden.js` and `website/e2e/tests/alone-golden.spec.js` hold what it did before.

## 10. Later

A level editor with shareable links; a second moth who follows the first; moonlight that moves through the night.
