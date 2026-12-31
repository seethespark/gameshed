'use strict';
/*
 * The game played alone must not change (GS24). Fixed rounds on every hole, recorded from the game
 * before playing together was added, compared to the last digit.
 *
 *   node test/golden.js            compare
 *   node test/golden.js --record   record again, only after a deliberate change to the physics
 */
const fs = require('fs');
const path = require('path');
const { loadCore } = require('./golfbot.js');

const G = loadCore(process.env.GOLF_FILE || path.join(__dirname, '..', 'index.html'));
const file = path.join(__dirname, 'golden.json');

function play() {
  return G.HOLES.map((h, hole) => {
    const rounds = [];
    for (let seed = 1; seed <= 3; seed++) {
      let a = seed * 7919 + hole;
      const roll = () => { a = (a * 1103515245 + 12345) % 2147483648; return a / 2147483648; };
      const s = G.makeState(hole);
      const shots = [];
      while (!s.holed && s.strokes < G.CONFIG.maxShots && shots.length < 10) {
        // towards the cup, roughly, so that the gadgets near it are reached
        const to = Math.atan2(h.cup[1] - s.ball.y, h.cup[0] - s.ball.x);
        const seconds = G.playShot(s, to + (roll() - 0.5) * 2.4, 0.2 + roll() * 0.7);
        // and wait a moment, while the things that move go on moving
        for (let i = Math.floor(roll() * 480); i > 0; i--) G.step(s, null);
        shots.push([seconds, JSON.stringify(s)]);
      }
      rounds.push(shots);
    }
    return rounds;
  });
}

const now = JSON.stringify(play(), null, 0).replace(/\],\[/g, '],\n[') + '\n';
if (process.argv.includes('--record')) {
  fs.writeFileSync(file, now);
  console.log('recorded ' + now.length + ' bytes');
} else if (fs.readFileSync(file, 'utf8') !== now) {
  console.error('golden rounds differ: the game played alone has changed');
  process.exit(1);
} else console.log('golden rounds: all the same');
