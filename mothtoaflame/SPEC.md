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

## 8. Later

A level editor with shareable links; a second moth who follows the first; moonlight that moves through the night.
