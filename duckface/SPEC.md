# Duck Face: game spec

You get a handful of scraps, a ticking clock and a judge who has seen a great many ducks.

> "You have random scraps of paper or cloth and have to build something that a simple AI can recognise as a duck. It's against the clock."

Deliverable: a single `index.html` with no dependencies.

## 1. What makes it fun

**The judge talks while you work.** The judge, the Quackometer, says what it sees as you move each piece: "Teapot. Definitely a teapot." Then you nudge the beak and it changes its mind. The fun is in that argument.

Design rules, in priority order:

1. **The judge is honest.** It is a real, tiny neural network looking at the real picture. No hidden rules, no checking which scrap went where.
2. **If your friend would say duck, so does the judge.** This matters more than anything else. A good duck that is refused is the worst thing that can happen.
3. **Rubbish is refused, too.** A random heap must never pass.
4. **Moving scraps feels lovely.** Pick up, spin and drop, with paper that lifts and cloth that flops.
5. **Every duck is worth keeping.** They end up in a gallery, and that is the real reward.

## 2. How it plays

1. Eight to ten scraps land on the table: torn paper, cloth, card, a button or two.
2. The clock starts. Drag scraps onto the mat, turn them, overlap them.
3. The Quackometer's needle swings between "not a duck" and "DUCK", and its best guess appears beside it.
4. Hold the needle in the duck zone for one second and it quacks, stamps your work and takes a photo. The time left is your bonus.
5. The next round is shorter, with odder scraps. From round 3 it also comes with an order.

When the clock runs out, the game ends and your ducks appear in the gallery, each with its score and what the judge thought it was at first.

You needn't use every scrap, unless the order says so. A side-on duck, a swimming duck or just a duck's face will all do.

### Orders

An order is written on a paper slip pinned to the Quackometer. The slip shows how you are getting on, and ticks itself when the order is met. Orders are checked by plain measurement, never by the judge and never by what a scrap was meant to be. The hold ring only fills when the duck is good enough **and** the order is met. If it is a duck but not what was asked for, the Quackometer says so.

| Order | What it asks |
|---|---|
| At least 5 scraps | 5 scraps in rounds 3 to 5, 6 in rounds 6 to 9, then 7. A scrap buried under others does not count: nearly a third of it must show. |
| Exactly three scraps | Three on the mat, no more and no fewer. |
| Use the pinned one | One odd scrap has a drawing pin in it. It must be used, and seen. |
| Tiny: in the ring | Every scrap on the mat inside a pencil ring. These rounds deal small scraps. |
| Enormous: both lines | The picture must reach both chalk lines, left and right or top and bottom. These rounds deal big scraps. |
| Not the crossed one | The biggest scrap is crossed out. A second big one is slipped into the deal. |

Rounds 1 and 2 have no order. Rounds 3 to 7 have one. From round 8 there are two at once, chosen from pairs that can both be met. No order is asked for two rounds running.

## 3. Rounds

| Round | Time | Scraps | Needed |
|---|---|---|---|
| 1 | 90 seconds | Kind: an obvious body, head and beak | 70% |
| 2 | 60 seconds | Mixed | 75% |
| 3 | 50 seconds | Mixed, and the first order | 75% |
| 4 to 6 | 45, 40, 36 seconds | Odd shapes, duller colours, one order | 75% |
| 7 | 33 seconds | Awkward, with one or two useless pieces, one order | 75% |
| 8 onwards | 30, then 2 seconds less each round, down to 15 | Awkward, two orders | 75% |

Every set of scraps holds something usable as a body, a head, a beak and an eye. An automated player must be able to make a passing duck, orders and all, from the kind of sets the game deals.

**Score** for each duck: 100, plus 5 for each second left, plus the judge's certainty above the pass mark, plus 25 for each order met, plus up to 50 for originality.

Originality compares the duck's outline with your earlier ducks in the same game, whatever their size and whichever way they face. The first duck earns none. Nobody has to be original: it is only points.

There is also **Just Ducks**: no clock and no orders, for making something you're proud of.

## 4. The judge

A small convolutional network, trained beforehand and stored in the page, small enough to run many times a second in plain JavaScript.

- **It sees** the mat as a small colour picture.
- **It knows** duck, plus the things a bad duck looks like: teapot, fish, cat, rabbit, boot, snail, flower, boat, face, and "a mess".
- **It was trained** on collages generated from scraps like the game's own, in many poses, colours and degrees of clumsiness, together with near misses, half-built ducks and random heaps.

The page shows its top guess in words, with a comment that depends on how sure it is.

**It must pass these tests before release,** using pictures made in a different way from its training set:

- at least 90% of clear ducks pass
- under 1% of random heaps pass
- under 3% of finished non-ducks pass
- a small nudge to one scrap doesn't make the needle jump about

## 5. Look and sound

A craft table from above: cutting mat, pencil shavings, a mug ring. Scraps have torn or pinked edges, print, stripes, gingham and felt, and cast small shadows. The Quackometer is a home-made machine of cardboard, a dial and googly eyes that look at whatever you're moving.

Sound is made in code: paper rustles, a ticking clock that quickens, unimpressed hums, and one very satisfying quack.

## 6. Controls

| Action | Mouse | Touch | Keyboard |
|---|---|---|---|
| Move | Drag | Drag | Arrow keys (Tab chooses a scrap) |
| Turn | Wheel, or the handle on the chosen scrap | Two fingers, or the handle | Q and E |
| Flip over | Double-click, or the button | Double-tap, or the button | F |
| Bring forward or send back | Buttons | Buttons | ] and [ |
| Put away | Drag off the mat | Drag off the mat | Delete |

## 7. Code

One `<script>` in sections: `CONFIG`, the network's weights, the judge, scraps, rules, drawing, sound and shell. The training program is kept in `training/`, so the judge can be retrained.

## 8. Later

Other things to build: "make me a teapot"; one snip of the scissors per round; two players passing the same scraps back and forth.
