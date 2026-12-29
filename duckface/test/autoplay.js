"use strict";
/* node test/autoplay.js [sets] : can every kind of deal be made into a passing duck?
   Puts the pieces into a plain side-on duck by role, then fiddles until the needle is high enough. */
const fs = require('fs');
const path = require('path');
const Judge = require('../judge.js');
const Scraps = require('../scraps.js');

const SETS = Number(process.argv[2] || 60);
const STEPS = 500;
const need = round => (round <= 1 ? 0.7 : round <= 3 ? 0.75 : 0.8);

function box(s) {
  const xs = s.points.map(p => p[0]), ys = s.points.map(p => p[1]);
  return { l: Math.min(...xs), r: Math.max(...xs), t: Math.min(...ys), b: Math.max(...ys) };
}

function templates(set) {
  const by = role => set.find(s => s.role === role);
  const body = by('body'), head = by('head'), beak = by('beak'), eye = by('eye');
  const B = box(body), H = box(head), K = box(beak);
  const out = [];
  for (const flip of [false, true]) {
    for (const hx of [0.55, 0.8]) {
      for (const lift of [0.2, 0.45]) {
        const bx = 265, byy = 375;
        const x = bx + B.r * hx, y = byy + B.t - H.b * (lift * 2 - 0.3);
        out.push([
          { scrap: body, x: bx, y: byy, angle: 0, flipped: flip },
          { scrap: head, x: x, y: y, angle: 0, flipped: false },
          { scrap: beak, x: x + H.r * 0.9 - K.l * 0.75, y: y + H.b * 0.15, angle: 0.1, flipped: false },
          { scrap: eye, x: x + H.r * 0.25, y: y + H.t * 0.3, angle: 0, flipped: false },
        ]);
      }
    }
  }
  return out;
}

function play(set, goal, r) {
  let best = null, score = -1;
  for (const t of templates(set)) {
    const p = Judge.look(t).duck;
    if (p > score) { best = t; score = p; }
  }
  const first = score;
  let steps = 0;
  for (; steps < STEPS && score < goal; steps++) {
    const i = Math.floor(r() * best.length), k = r() < 0.5 ? 1 : 0.35;
    const it = Object.assign({}, best[i]);
    if (r() < 0.06) it.flipped = !it.flipped;
    else {
      it.x += (r() - 0.5) * 60 * k;
      it.y += (r() - 0.5) * 60 * k;
      it.angle += (r() - 0.5) * 0.7 * k;
    }
    const next = best.slice();
    next[i] = it;
    const p = Judge.look(next).duck;
    if (p > score) { best = next; score = p; }
  }
  return { layout: best, score: score, first: first, steps: steps };
}

const results = [];
let ok = 0, straight = 0;
for (let n = 0; n < SETS; n++) {
  const round = 1 + (n % 10);
  const r = Scraps.rng(5000 + n);
  const set = Scraps.deal(round, r);
  const res = play(set, need(round), r);
  if (res.score >= need(round)) ok++;
  if (res.first >= need(round)) straight++;
  results.push({ label: 'r' + round + ' #' + n + ' ' + res.first.toFixed(2) + '>' + res.score.toFixed(2) + (res.score >= need(round) ? '' : ' FAIL'), layout: res.layout });
}
console.log('autoplayer reached the pass mark in ' + ok + '/' + SETS + ' sets (need >= 97%); ' + straight + ' from the plain template alone');
const dump = path.join(__dirname, '..', 'scratch');
if (fs.existsSync(dump)) fs.writeFileSync(path.join(dump, 'auto.json'), JSON.stringify(results));
