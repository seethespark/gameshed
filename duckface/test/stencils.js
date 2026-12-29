"use strict";
/* Hand-drawn outlines for the tests. Deliberately nothing to do with training/gen.py or scraps.js.
   Each is drawn in a box from -50 to 50 and stretched to the size asked for; points face right. */
const RAW = {
  potato: [[-50,4],[-45,-25],[-28,-43],[-2,-50],[25,-45],[44,-28],[50,-2],[43,28],[22,45],[-6,50],[-32,42],[-47,26]],
  egg: [[-50,0],[-42,-30],[-20,-47],[8,-50],[34,-38],[50,-10],[48,18],[30,41],[2,50],[-26,45],[-44,28]],
  hump: [[-50,50],[-47,8],[-33,-25],[-10,-47],[15,-50],[36,-30],[48,5],[50,50],[18,47],[-16,50]],
  bowl: [[-50,-50],[-15,-46],[20,-50],[50,-48],[45,-8],[30,28],[5,50],[-20,46],[-40,20],[-49,-18]],
  wedge: [[-50,-50],[-22,-34],[10,-17],[50,2],[14,18],[-20,34],[-48,50],[-46,16],[-52,-18]],
  ribbon: [[-50,-46],[-15,-50],[20,-42],[50,-48],[47,4],[50,46],[18,50],[-18,44],[-50,50],[-46,2]],
  petal: [[-50,0],[-30,-33],[-4,-50],[24,-40],[50,0],[26,38],[-2,50],[-28,36]],
  patch: [[-46,-44],[2,-50],[50,-38],[44,6],[48,48],[-4,42],[-50,50],[-42,4]],
  drop: [[-50,2],[-30,-16],[-8,-38],[14,-50],[37,-40],[50,-14],[48,20],[32,44],[8,50],[-16,30]],
  spot: [[50,0],[46,19],[35,35],[19,46],[0,50],[-19,46],[-35,35],[-46,19],[-50,0],[-46,-19],[-35,-35],[-19,-46],[0,-50],[19,-46],[35,-35],[46,-19]],
};

function scrap(shape, w, h, colour, extra) {
  const pts = [];
  const raw = RAW[shape];
  // a slightly ragged edge: two extra points per side, wobbled by a fixed pattern
  raw.forEach((a, i) => {
    const b = raw[(i + 1) % raw.length];
    for (let k = 0; k < 3; k++) {
      const t = k / 3, wob = k ? Math.sin(i * 7.3 + k * 2.1) * 1.3 : 0;
      pts.push([(a[0] + (b[0] - a[0]) * t + wob) * w / 100, (a[1] + (b[1] - a[1]) * t - wob) * h / 100]);
    }
  });
  return Object.assign({ id: shape, kind: 'paper', pattern: 'plain', colour: colour, colour2: colour, points: pts }, extra || {});
}

/* one placed scrap: shape, w, h, colour, x, y, degrees, flipped */
function P(shape, w, h, colour, x, y, deg, flip) {
  return { scrap: scrap(shape, w, h, colour), x: x, y: y, angle: (deg || 0) * Math.PI / 180, flipped: !!flip };
}

function mirror(layout) {
  return layout.map(it => ({ scrap: it.scrap, x: 600 - it.x, y: it.y, angle: -it.angle, flipped: !it.flipped }));
}

module.exports = { P, scrap, mirror, SHAPES: Object.keys(RAW) };
