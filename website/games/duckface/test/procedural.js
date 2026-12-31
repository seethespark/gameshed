"use strict";
/* A second duck maker, in its own style: stencils, proportions measured from the body. */
const { P, mirror } = require('./stencils.js');

const COLOURS = ['#f2c230', '#f7d95c', '#f1ece0', '#8a5a33', '#b88a55', '#3d6fc4', '#9a9da1', '#c23a2e', '#2f8c8a', '#e8731c', '#e27a9b', '#2f7a46'];

function duck(r) {
  const U = (a, b) => a + (b - a) * r();
  const pick = l => l[Math.floor(r() * l.length)];
  const bw = U(200, 290), bh = bw * U(0.52, 0.68);
  const hd = bw * U(0.42, 0.55);
  const c = pick(COLOURS);
  const bill = pick(['#e8731c', '#f09226', '#e8731c', '#f2c230', '#c23a2e'].filter(x => x !== c));
  const bx = 270, by = 380;
  const hx = bx + bw * U(0.28, 0.42), hy = by - bh / 2 - hd * U(0.1, 0.32);
  const L = hd * U(0.55, 0.75);
  const layout = [
    P(pick(['potato', 'egg', 'hump', 'egg']), bw, bh, c, bx, by, U(-8, 4)),
    P(pick(['egg', 'potato', 'spot']), hd, hd * U(0.9, 1), c, hx, hy, U(-8, 8)),
    P(pick(['wedge', 'wedge', 'petal']), L, L * U(0.45, 0.65), bill, hx + hd * 0.46 + L * 0.38, hy + hd * U(0, 0.15), U(-5, 15)),
    P('spot', hd * 0.19, hd * 0.19, c === '#f1ece0' || r() < 0.8 ? '#1d1a18' : '#f1ece0', hx + hd * U(0.08, 0.2), hy - hd * U(0.08, 0.18)),
  ];
  if (r() < 0.3) layout.push(P('wedge', bw * 0.28, bw * 0.19, c, bx - bw * 0.5, by - bh * 0.22, U(195, 225)));
  if (r() < 0.25) layout.push(P('petal', bw * 0.5, bh * 0.42, pick(COLOURS), bx - bw * 0.05, by, U(-5, 15)));
  return r() < 0.5 ? mirror(layout) : layout;
}

module.exports = duck;
