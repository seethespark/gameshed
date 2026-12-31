"use strict";
const { P, scrap, SHAPES } = require('./stencils.js');
const Scraps = require('../scraps.js');

const rng = Scraps.rng;

// a new layout with every piece jittered and the whole picture tilted, scaled and moved
function perturb(layout, r, amount) {
  const U = (a, b) => a + (b - a) * r();
  const tilt = U(-12, 12) * Math.PI / 180 * amount, k = 1 + U(-0.25, 0.2) * amount;
  const dx = U(-60, 60) * amount, dy = U(-60, 60) * amount;
  const c = Math.cos(tilt), s = Math.sin(tilt);
  return layout.map(it => {
    const x = (it.x + U(-7, 7) * amount - 300) * k, y = (it.y + U(-7, 7) * amount - 300) * k;
    const pts = it.scrap.points.map(p => [p[0] * k, p[1] * k]);
    return {
      scrap: Object.assign({}, it.scrap, { points: pts }),
      x: 300 + c * x - s * y + dx, y: 300 + s * x + c * y + dy,
      angle: it.angle + tilt + U(-6, 6) * Math.PI / 180 * amount, flipped: it.flipped,
    };
  });
}

function nudge(layout, r) {
  const i = Math.floor(r() * layout.length), a = r() * 2 * Math.PI;
  return layout.map((it, j) => (j === i ? Object.assign({}, it, { x: it.x + 4 * Math.cos(a), y: it.y + 4 * Math.sin(a) }) : it));
}

// random heaps: half thrown from dealt sets, half from the test stencils
function heap(n, r) {
  const U = (a, b) => a + (b - a) * r();
  const spread = U(30, 270), cx = U(220, 380), cy = U(220, 380);
  const at = s => ({
    scrap: s, x: Math.max(20, Math.min(580, cx + U(-spread, spread))), y: Math.max(20, Math.min(580, cy + U(-spread, spread))),
    angle: U(0, 2 * Math.PI), flipped: r() < 0.5,
  });
  if (n % 2 === 0) {
    const set = Scraps.deal(1 + Math.floor(r() * 10), r);
    const k = r() < 0.5 ? set.length : 2 + Math.floor(r() * (set.length - 1));
    return set.slice(0, k).map(at);
  }
  const out = [];
  const k = 3 + Math.floor(r() * 8);
  const hues = ['#f2c230', '#e8731c', '#f1ece0', '#8a5a33', '#1d1a18', '#3d6fc4', '#c23a2e', '#2f8c8a', '#9a9da1', '#7b4f9d'];
  for (let i = 0; i < k; i++) {
    const shape = SHAPES[Math.floor(r() * SHAPES.length)];
    const w = shape === 'spot' ? U(18, 40) : U(50, 270);
    out.push(at(scrap(shape, w, shape === 'spot' ? w : w * U(0.15, 0.9), hues[Math.floor(r() * hues.length)])));
  }
  return out;
}

module.exports = { perturb, nudge, heap, rng, P };
