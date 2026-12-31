'use strict';
// The game played alone must not change (SPEC.md §9). This replays the rules, deals and judge and
// compares them with golden.json, recorded before playing with friends was added.
// `node golden.js --record` records again, only after a change to the solo game that is meant.
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');
const { Rules } = require('../game.js');
const Scraps = require('../scraps.js');
const Judge = require('../judge.js');
const DUCKS = require('./ducks.js');

const hash = x => crypto.createHash('sha256').update(JSON.stringify(x)).digest('hex').slice(0, 16);
const out = {};
for (let seed = 1; seed <= 12; seed++) {
  let last = [];
  for (let round = 1; round <= 10; round++) {
    const types = Rules.chooseOrder(round, last, Scraps.rng((seed * 100 + round) ^ 0x3c3c));
    last = types;
    out[`deal ${seed}/${round}`] = hash([types, Rules.passFor(round, types), Rules.spec(round), Rules.deal(Scraps, round, types, seed * 7001 + round)]);
  }
}
for (const [name, layout] of Object.entries(DUCKS)) out['judge ' + name] = Judge.look(layout).duck.toFixed(6);
for (const mode of ['clock', 'just']) {
  const s = Rules.create(mode), trace = [];
  for (let i = 0; i < 9000; i++) {
    const needle = Math.abs(Math.sin(i / 97)), event = Rules.step(s, 1 / 60, needle, i % 700 > 100);
    if (event) trace.push([i, event, Rules.award(s, needle, 1, 3), s.score, s.round]);
    if (s.phase === 'passed') Rules.next(s);
    if (s.phase === 'over') break;
  }
  out['play ' + mode] = hash(trace);
}
const file = path.join(__dirname, 'golden.json');
if (process.argv.includes('--record')) fs.writeFileSync(file, JSON.stringify(out, null, 1) + '\n');
const want = JSON.parse(fs.readFileSync(file, 'utf8'));
const changed = Object.keys({ ...want, ...out }).filter(k => want[k] !== out[k]);
if (changed.length) {
  console.log('FAIL the game played alone has changed: ' + changed.slice(0, 8).join(', '));
  process.exit(1);
}
console.log('golden: ' + Object.keys(want).length + ' solo runs unchanged');
