'use strict';
// The game played alone must not change (SPEC.md §9). Every level is played from a fixed list of taps
// and every step of the simulation is compared with golden.json, recorded before playing together
// was added. `node golden.js --record` records again, only after a change to the solo game that is meant.
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');

const html = fs.readFileSync(path.join(__dirname, '..', 'index.html'), 'utf8');
const from = html.indexOf('/* ===== CONFIG'), to = html.indexOf('/* ===== DRAWING');
const { LEVELS, Sim } = new Function('"use strict";' + html.slice(from, to) + 'return { LEVELS, Sim };')();

const out = {};
LEVELS.forEach((level, i) => {
  for (let seed = 1; seed <= 4; seed++) {
    let a = seed * 1664525 + i;
    const roll = n => { a = (a * 1664525 + 1013904223) % 4294967296; return Math.floor(a / 4294967296 * n); };
    const H = Sim.prepare(level), s = Sim.start(H), ids = Sim.tapList(H), h = crypto.createHash('sha256');
    for (let step = 0; step < 2400 && !s.result; step++) {
      if (roll(90) === 0) Sim.tap(H, s, ids[roll(ids.length)]);
      Sim.step(H, s);
      h.update(JSON.stringify(s));
    }
    out[`level ${i + 1} run ${seed}`] = [h.digest('hex').slice(0, 16), s.result || 'flying', s.taps];
  }
  out[`level ${i + 1} data`] = crypto.createHash('sha256').update(JSON.stringify(level)).digest('hex').slice(0, 16);
});
const file = path.join(__dirname, 'golden.json');
if (process.argv.includes('--record')) fs.writeFileSync(file, JSON.stringify(out, null, 1) + '\n');
const want = JSON.parse(fs.readFileSync(file, 'utf8'));
const changed = Object.keys({ ...want, ...out }).filter(k => JSON.stringify(want[k]) !== JSON.stringify(out[k]));
if (changed.length) {
  console.log('FAIL the game played alone has changed: ' + changed.slice(0, 8).join(', '));
  process.exit(1);
}
console.log('golden: ' + Object.keys(want).length + ' solo runs unchanged');
