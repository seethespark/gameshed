"use strict";
/* node test/halfbuilt.js : the hand ducks spoilt on purpose. Lower is better except the first row. */
const Judge = require('../judge.js');
const DUCKS = require('./ducks.js');

const side = Object.entries(DUCKS).filter(([n]) => !n.startsWith('front'));
const body = l => l.reduce((a, b) => (area(b) > area(a) ? b : a));
function area(it) {
  const p = it.scrap.points;
  return Math.abs(p.reduce((s, a, i) => s + a[0] * p[(i + 1) % p.length][1] - p[(i + 1) % p.length][0] * a[1], 0)) / 2;
}
const beak = l => l.find(it => ['wedge', 'petal', 'ribbon', 'spot'].includes(it.scrap.id) && it !== body(l) &&
  Math.abs(it.x - 300) > 135 && it.y < 340) || l[2];
const spoil = {
  'as composed': l => l,
  'no beak': l => l.filter(it => it !== beak(l)),
  'body alone': l => [body(l)],
  'body and beak, no head': l => [body(l), beak(l)],
  'beak moved to the far side': l => l.map(it => (it === beak(l) ? Object.assign({}, it, { x: 600 - it.x, y: it.y + 90, flipped: !it.flipped }) : it)),
  'head lying apart, below': l => l.map(it => (it !== body(l) && it.y < 330 ? Object.assign({}, it, { x: it.x - 250, y: it.y + 280 }) : it)),
};
for (const [name, f] of Object.entries(spoil)) {
  let n = 0, sum = 0;
  for (const [, l] of side) {
    const p = Judge.look(f(l)).duck;
    sum += p;
    if (p >= 0.75) n++;
  }
  console.log(name.padEnd(30), 'pass', String(n).padStart(2) + '/' + side.length, ' mean duck', (sum / side.length).toFixed(2));
}
