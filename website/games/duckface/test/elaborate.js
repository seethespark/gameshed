"use strict";
/* node test/elaborate.js [judge.js] : busy ducks (6 to 12 scraps), tiny and enormous ones, and an odd scrap forced in. */
const fs = require('fs');
const path = require('path');
const Judge = require(path.resolve(process.argv[2] || path.join(__dirname, '..', 'judge.js')));
const DUCKS = require('./ducks.js');
const { P, mirror } = require('./stencils.js');
const { perturb, heap, rng } = require('./util.js');

const PASS = 0.75;
const r = rng(4242);
const U = (a, b) => a + (b - a) * r();
const pick = l => l[Math.floor(r() * l.length)];
const COL = ['#f2c230', '#e8731c', '#f1ece0', '#8a5a33', '#1d1a18', '#3d6fc4', '#c23a2e', '#2f8c8a', '#9a9da1', '#7b4f9d', '#e27a9b', '#2f7a46'];

/* accessories, placed from where the body and head are */
const EXTRAS = {
  wing: (b, h) => [P('petal', 125, 58, pick(COL), b.x - 12, b.y, U(-8, 14))],
  tail: (b) => [P('wedge', 70, 55, b.colour, b.x - 142, b.y - 30, U(190, 225))],
  feet: (b) => [P('ribbon', 60, 16, '#e8731c', b.x - 30, b.y + 100, 92), P('ribbon', 60, 16, '#e8731c', b.x + 35, b.y + 100, 86),
    P('wedge', 44, 22, '#e8731c', b.x - 16, b.y + 132), P('wedge', 44, 22, '#e8731c', b.x + 49, b.y + 132)],
  hat: (b, h) => [P('hump', 70, 44, pick(COL), h.x - 6, h.y - 74, U(-14, 10)), P('ribbon', 104, 14, '#1d1a18', h.x - 4, h.y - 54, U(-8, 8))],
  scarf: (b, h) => [P('ribbon', 105, 28, pick(['#c23a2e', '#2f8c8a', '#3d6fc4', '#7b4f9d']), h.x - 14, h.y + 62, U(-12, 12)),
    P('ribbon', 70, 22, '#c23a2e', h.x - 62, h.y + 90, U(100, 130))],
  buttons: (b) => [0, 1, 2].map(i => P('spot', 24, 24, pick(COL), b.x + 10 + i * 34, b.y + U(16, 30))),
  water: (b) => [P('ribbon', 390, 34, '#3d6fc4', b.x + 20, b.y + 80, U(-3, 3)), P('ribbon', 250, 22, '#8fc3df', b.x - 20, b.y + 112, U(-3, 3))],
  ground: (b) => [P('ribbon', 380, 34, pick(['#2f7a46', '#8a5a33', '#7d7f3a']), b.x + 10, b.y + 150, U(-2, 2))],
};

const BASES = ['classic bath duck', 'three pieces only', 'white farm duck with legs', 'mallard', 'sitting duck', 'facing left',
  'blue duck, pink beak', 'red duck, yellow beak', 'grey duck', 'wonky paper quads', 'teardrop body', 'felt wing contrasting'];

function elaborate(least) {
  const name = pick(BASES);
  let base = DUCKS[name];
  if (name === 'facing left') base = mirror(base);
  const big = base.filter(it => ['potato', 'egg', 'hump', 'patch', 'drop'].includes(it.scrap.id));
  const bodyIt = big.reduce((a, b) => (spanOf([b]) > spanOf([a]) ? b : a));
  const beakIt = base.find(it => it !== bodyIt && ['wedge', 'petal'].includes(it.scrap.id) && it.x > bodyIt.x + 90);
  const b = { x: bodyIt.x, y: bodyIt.y, colour: bodyIt.scrap.colour };
  const h = { x: beakIt.x - 90, y: beakIt.y - 12 };
  let layout = base.slice();
  const names = Object.keys(EXTRAS), used = [];
  while (layout.length < least || used.length < 2) {
    let k = pick(names);
    if (used.includes(k) || (k === 'water' && used.some(u => u === 'feet' || u === 'ground')) ||
      ((k === 'feet' || k === 'ground') && used.includes('water'))) continue;
    used.push(k);
    const add = EXTRAS[k](b, h);
    layout = k === 'feet' || k === 'tail' || k === 'ground' ? add.concat(layout) : layout.concat(add);
  }
  return { label: name + ' + ' + used.join(' '), layout: r() < 0.5 ? mirror(layout) : layout };
}

function bounds(l) {
  let a = 1e9, b = 1e9, c = -1e9, d = -1e9;
  for (const it of l) {
    const cs = Math.cos(it.angle), sn = Math.sin(it.angle), f = it.flipped ? -1 : 1;
    for (const p of it.scrap.points) {
      const x = it.x + cs * f * p[0] - sn * p[1], y = it.y + sn * f * p[0] + cs * p[1];
      a = Math.min(a, x); b = Math.min(b, y); c = Math.max(c, x); d = Math.max(d, y);
    }
  }
  return [a, b, c, d];
}
function spanOf(l) {
  const [a, b, c, d] = bounds(l);
  return Math.max(c - a, d - b);
}

// the whole picture drawn so that it measures `span` mat units, centred on the mat
function sized(l, span) {
  const [a, b, c, d] = bounds(l), k = span / Math.max(c - a, d - b);
  return l.map(it => ({
    scrap: Object.assign({}, it.scrap, { points: it.scrap.points.map(p => [p[0] * k, p[1] * k]) }),
    x: 300 + (it.x - (a + c) / 2) * k, y: 300 + (it.y - (b + d) / 2) * k, angle: it.angle, flipped: it.flipped,
  }));
}

// one useless scrap dropped on or beside a finished duck
function oddScrap(l) {
  const [a, b, c, d] = bounds(l), s = spanOf(l) / 400;
  const kind = pick([['ribbon', 220, 22], ['wedge', 60, 50], ['patch', 90, 70], ['petal', 110, 55], ['spot', 36, 36], ['potato', 80, 66]]);
  const it = P(kind[0], kind[1] * s, kind[2] * s, pick(COL), U(a, c), U((b + d) / 2, d + 20 * s), U(-30, 30));
  return r() < 0.5 ? [it].concat(l) : l.concat([it]);
}

const failed = [], shown = [];
function rate(name, n, make, show) {
  let ok = 0, sum = 0;
  for (let i = 0; i < n; i++) {
    const e = make(i), p = Judge.look(e.layout).duck;
    sum += p;
    if (p >= PASS) ok++;
    else if (failed.length < 30) failed.push({ label: p.toFixed(2) + ' ' + e.label, layout: e.layout });
    if (i < (show || 0)) shown.push({ label: p.toFixed(2) + ' ' + e.label, layout: e.layout });
  }
  console.log(name.padEnd(40), (100 * ok / n).toFixed(2) + '% (' + ok + '/' + n + ')', ' mean', (sum / n).toFixed(2));
}

const plain = () => { const n = pick(BASES); return { label: n, layout: DUCKS[n] }; };
const busy = least => () => { const e = elaborate(least); return { label: e.label, layout: perturb(e.layout, r, 0.5) }; };
rate('elaborate, 6 scraps or more', 1000, busy(6), 12);
rate('elaborate, 9 scraps or more', 1000, busy(9), 6);
for (const span of [180, 520]) {
  rate('plain, ' + span + ' across', 500, () => { const e = plain(); return { label: e.label, layout: sized(e.layout, span) }; }, 3);
  rate('elaborate, ' + span + ' across', 500, () => { const e = elaborate(7); return { label: e.label, layout: sized(e.layout, span) }; }, 6);
}
rate('plain + one odd scrap forced in', 1000, () => { const e = plain(); return { label: e.label, layout: oddScrap(e.layout) }; }, 6);
rate('elaborate + one odd scrap', 1000, () => { const e = elaborate(6); return { label: e.label, layout: oddScrap(e.layout) }; }, 6);
let heaps = 0;
for (let i = 0; i < 5000; i++) {
  const l = heap(i, r);
  if (Judge.look(sized(l, i % 2 ? 180 : 520)).duck >= PASS) heaps++;
}
console.log('heaps squeezed to 180 or stretched to 520'.padEnd(40), (heaps / 50).toFixed(2) + '% (' + heaps + '/5000) pass');

const dir = path.join(__dirname, '..', 'scratch');
if (fs.existsSync(dir)) {
  fs.writeFileSync(path.join(dir, 'elab.json'), JSON.stringify(shown));
  fs.writeFileSync(path.join(dir, 'elab_fail.json'), JSON.stringify(failed));
}
