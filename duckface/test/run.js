"use strict";
/* node test/run.js [judge.js] : the four numbers from the spec, on pictures not made by the trainer. */
const path = require('path');
const fs = require('fs');
const Judge = require(path.resolve(process.argv[2] || path.join(__dirname, '..', 'judge.js')));
const DUCKS = require('./ducks.js');
const OTHERS = require('./others.js');
const procedural = require('./procedural.js');
const { mirror } = require('./stencils.js');
const { perturb, nudge, heap, rng } = require('./util.js');

const PASS = 0.75;
const duck = l => Judge.look(l).duck;
const pct = (a, b) => (100 * a / b).toFixed(2) + '% (' + a + '/' + b + ')';
const r = rng(20261229);
const report = {};
const missed = [];
// SPEC.md section 4: the judge must meet these before release
function target(name, ok) { if (!ok) missed.push(name.trim()); }
const keep = { ducks: [], heaps: [], others: [] };

function rate(name, list) {
  let n = 0;
  const failed = [];
  for (const e of list) {
    const p = duck(e.layout);
    if (p >= PASS) n++;
    else failed.push({ label: e.label + ' ' + p.toFixed(2), layout: e.layout });
  }
  console.log(name.padEnd(44), pct(n, list.length));
  return { n, failed };
}

const hand = Object.entries(DUCKS).map(([label, layout]) => ({ label, layout }));
const mirrored = hand.map(e => ({ label: e.label + ' (mirror)', layout: mirror(e.layout) }));
const shaken = [];
for (let i = 0; i < 20; i++) for (const e of hand) shaken.push({ label: e.label, layout: perturb(e.layout, r, 1) });
const proc = [];
for (let i = 0; i < 1000; i++) proc.push({ label: 'procedural ' + i, layout: procedural(r) });

console.log('Clear ducks passing at ' + PASS + ' (need >= 90%)');
report.hand = rate('  hand-composed', hand);
report.mirrored = rate('  hand-composed, mirrored', mirrored);
report.shaken = rate('  hand-composed, shaken 20 ways', shaken);
report.proc = rate('  second procedural style', proc);
for (const [k, list] of [['hand', hand], ['mirrored', mirrored], ['shaken', shaken], ['proc', proc]])
  target('clear ducks (' + k + ') passing', report[k].n >= 0.9 * list.length);

const heaps = [];
for (let i = 0; i < 5000; i++) heaps.push({ label: 'heap ' + i, layout: heap(i, r) });
console.log('Random heaps passing (need < 1%)');
report.heaps = rate('  5000 heaps (half from dealt sets)', heaps);
target('random heaps passing', report.heaps.n < 0.01 * heaps.length);

const finished = [];
for (const [k, list] of Object.entries(OTHERS)) {
  list.forEach((l, i) => {
    finished.push({ label: k + i, layout: l }, { label: k + i + 'm', layout: mirror(l) });
    for (let j = 0; j < 20; j++) finished.push({ label: k + i + ' shaken', layout: perturb(l, r, 1) });
  });
}
console.log('Finished non-ducks passing (need < 3%)');
report.others = rate('  9 kinds, composed and shaken', finished);
target('finished non-ducks passing', report.others.n < 0.03 * finished.length);
let named = 0;
for (const e of finished) if (e.label.startsWith(Judge.look(e.layout).top)) named++;
console.log('  (named correctly: ' + pct(named, finished.length) + ')');

console.log('A 4 unit nudge to one scrap moves the needle under 0.1 (need >= 95%)');
for (const [name, list] of [['  clear ducks', hand.concat(shaken)], ['  heaps', heaps.slice(0, 1500)], ['  other things', finished],
  ['  clumsy ducks (shaken 3x as hard)', hand.concat(hand, hand, hand, hand).map(e => ({ label: e.label, layout: perturb(e.layout, r, 3) }))]]) {
  let n = 0, t = 0;
  for (const e of list) {
    const a = duck(e.layout);
    for (let k = 0; k < 3; k++) {
      if (Math.abs(duck(nudge(e.layout, r)) - a) < 0.1) n++;
      t++;
    }
  }
  console.log(name.padEnd(44), pct(n, t));
  // clumsy ducks sit near the pass mark on purpose, so they are reported and not failed
  if (!name.includes('clumsy')) target('steady under a nudge: ' + name, n >= 0.95 * t);
}

let sym = 0;
for (const e of shaken.concat(heaps.slice(0, 500))) sym = Math.max(sym, 0) + Math.abs(duck(e.layout) - duck(mirror(e.layout)));
console.log('Mirror: mean change in duck probability'.padEnd(44), (sym / (shaken.length + 500)).toFixed(4));

const t0 = process.hrtime.bigint();
for (let i = 0; i < 500; i++) Judge.look(hand[i % hand.length].layout);
console.log('look() mean ms'.padEnd(44), (Number(process.hrtime.bigint() - t0) / 5e8).toFixed(2));
const t1 = process.hrtime.bigint();
for (let i = 0; i < 500; i++) Judge.rasterise(heaps[i].layout);
console.log('  of which rasterise (heaps)'.padEnd(44), (Number(process.hrtime.bigint() - t1) / 5e8).toFixed(2));

const dump = path.join(__dirname, '..', 'scratch');
if (fs.existsSync(dump)) {
  fs.writeFileSync(path.join(dump, 'fail_ducks.json'), JSON.stringify(report.hand.failed.concat(report.shaken.failed.slice(0, 30), report.proc.failed.slice(0, 24))));
  fs.writeFileSync(path.join(dump, 'fail_bad.json'), JSON.stringify(report.heaps.failed.length < 5000 ? heaps.filter(e => duck(e.layout) >= PASS).concat(finished.filter(e => duck(e.layout) >= PASS)).slice(0, 60) : []));
}

if (missed.length) {
  console.log('FAIL targets missed: ' + missed.join('; '));
  process.exitCode = 1;
} else console.log('all targets met');
