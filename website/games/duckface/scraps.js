"use strict";
/* What lands on the table. Scraps.deal(round, rng) returns 8 to 10 torn, cut or curved pieces,
   always holding something usable as a body, a head, a beak and an eye. */
const Scraps = (function () {
  // sizes are in mat units; the mat is 600 across
  const SIZE = {
    body: [215, 290],   // raising makes ducks bigger and the mat more crowded
    head: [108, 145],
    beak: [58, 96],
    eye: [20, 32],
    extra: [60, 190],   // wings, tails, offcuts
  };
  const COUNT = [8, 10];   // scraps per deal

  const BRIGHT = ['#f2c230', '#f6d44c', '#e8731c', '#f0922b', '#c8402f', '#e06a8a', '#3b72c2', '#2f8f8b',
    '#3d8a4a', '#7a52a0', '#f2eee2', '#8a5a33', '#b98b57', '#6fb4d8', '#93b845'];
  const DULL = ['#b59a5a', '#9c7a52', '#8d8f8a', '#a8584a', '#6d7f9a', '#7d8a55', '#c9bfa3', '#80607a',
    '#5f8079', '#a97f6c', '#d8d2c0', '#5a4a3c', '#b9873a', '#45546e'];
  const DUCKY = ['#f2c230', '#f6d44c', '#f0b429', '#f2eee2', '#8a5a33', '#b98b57', '#e8a21c'];
  const BILLS = ['#e8731c', '#f0861f', '#dd5f18', '#f2a81d'];
  const DARK = ['#221d1a', '#2a2f3d', '#3a241b', '#14181a'];

  function rng(seed) {
    let a = seed >>> 0;
    return function () {
      a = (a + 0x6d2b79f5) >>> 0;
      let t = Math.imul(a ^ (a >>> 15), 1 | a);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function rgb(hex) {
    return [1, 3, 5].map(i => parseInt(hex.substr(i, 2), 16));
  }

  function hex(c) {
    return '#' + c.map(v => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, '0')).join('');
  }

  // how different two scraps look once their patterns are averaged
  function mean(s) {
    const a = rgb(s.colour), b = s.pattern === 'plain' ? a : rgb(s.colour2);
    return a.map((v, i) => (v + b[i]) / 2);
  }

  function apart(a, b) {
    const x = mean(a), y = mean(b);
    return Math.abs(x[0] - y[0]) + Math.abs(x[1] - y[1]) + Math.abs(x[2] - y[2]);
  }

  /* outlines: about w by h, pointing toward +x where they have a point */
  function outline(kind, w, h, r) {
    const U = (a, b) => a + (b - a) * r();
    const v = [];
    const ring = (n, fn) => {
      for (let i = 0; i < n; i++) v.push(fn(i / n * 2 * Math.PI, i));
    };
    if (kind === 'oval') {
      ring(22, a => [Math.cos(a) * w / 2, Math.sin(a) * h / 2]);
    } else if (kind === 'blob') {
      const p = U(0, 6), q = U(0, 6), m = U(0.03, 0.1), n = U(0.02, 0.09);
      ring(22, a => {
        const k = 1 + m * Math.cos(2 * a + p) + n * Math.cos(3 * a + q);
        return [Math.cos(a) * k * w / 2, Math.sin(a) * k * h / 2];
      });
    } else if (kind === 'moon' || kind === 'bowl') {
      for (let i = 0; i < 16; i++) {
        const a = Math.PI + i / 15 * Math.PI;
        const y = Math.sin(a) * h + h / 2;
        v.push([Math.cos(a) * w / 2, kind === 'moon' ? y : -y]);
      }
    } else if (kind === 'tri') {
      v.push([w / 2, U(-0.18, 0.18) * h], [-w / 2, -h / 2], [-w / 2 + U(-0.08, 0.08) * w, h / 2]);
    } else if (kind === 'quad') {
      [[-0.5, -0.5], [0.5, -0.5], [0.5, 0.5], [-0.5, 0.5]].forEach(p => v.push([(p[0] + U(-0.12, 0.12)) * w, (p[1] + U(-0.12, 0.12)) * h]));
    } else if (kind === 'strip') {
      v.push([-w / 2, -h / 2], [w / 2, -h / 2 * U(0.75, 1.15)], [w / 2, h / 2 * U(0.75, 1.15)], [-w / 2, h / 2]);
    } else if (kind === 'leaf') {
      for (let i = 0; i <= 11; i++) {
        const t = -1 + 2 * i / 11;
        v.push([t * w / 2, -(1 - t * t) * h / 2]);
      }
      for (let i = 10; i >= 1; i--) {
        const t = -1 + 2 * i / 11;
        v.push([t * w / 2, (1 - t * t) * h / 2]);
      }
    } else if (kind === 'drop') {
      const e = U(0.35, 0.8);
      ring(22, a => [Math.cos(a) * w / 2, Math.sin(a) * h / 2 * Math.pow(Math.abs(Math.sin(a / 2)), e)]);
    } else {   // disc: a button
      ring(16, a => [Math.cos(a) * w / 2, Math.sin(a) * h / 2]);
    }
    return v;
  }

  // torn paper wobbles, felt and cloth are cut, buttons stay round
  function ragged(v, amount, r) {
    if (!amount) return v;
    const out = [];
    const steps = Math.max(1, Math.floor(40 / v.length));
    let lox = 1e9, hix = -1e9, loy = 1e9, hiy = -1e9;
    v.forEach(p => {
      lox = Math.min(lox, p[0]);
      hix = Math.max(hix, p[0]);
      loy = Math.min(loy, p[1]);
      hiy = Math.max(hiy, p[1]);
    });
    const j = Math.min(hix - lox, hiy - loy) * amount;
    v.forEach((a, i) => {
      const b = v[(i + 1) % v.length];
      for (let k = 0; k < steps; k++) {
        const t = k / steps;
        out.push([a[0] + (b[0] - a[0]) * t + (r() - 0.5) * j, a[1] + (b[1] - a[1]) * t + (r() - 0.5) * j]);
      }
    });
    return out;
  }

  function centred(v) {
    let area = 0, cx = 0, cy = 0;
    for (let i = 0; i < v.length; i++) {
      const a = v[i], b = v[(i + 1) % v.length];
      const k = a[0] * b[1] - b[0] * a[1];
      area += k;
      cx += (a[0] + b[0]) * k;
      cy += (a[1] + b[1]) * k;
    }
    cx /= 3 * area;
    cy /= 3 * area;
    return v.map(p => [Math.round((p[0] - cx) * 100) / 100, Math.round((p[1] - cy) * 100) / 100]);
  }

  function deal(round, r) {
    const U = (a, b) => a + (b - a) * r();
    const pick = list => list[Math.floor(r() * list.length)];
    const chance = p => r() < p;
    const tier = round <= 1 ? 0 : round <= 3 ? 1 : round <= 6 ? 2 : 3;
    const palette = tier < 2 ? BRIGHT : DULL;
    const scraps = [];

    function make(role, shape, w, h, colour, kind) {
      kind = kind || pick(['paper', 'paper', 'card', 'cloth', 'felt']);
      let pattern = 'plain', colour2 = colour;
      if (kind === 'cloth') {
        pattern = pick(['gingham', 'stripe', 'spots', 'print']);
      } else if (kind === 'paper' && tier > 0 && chance(0.25)) {
        pattern = pick(['print', 'stripe', 'newsprint']);
      }
      if (pattern !== 'plain') {
        // a second colour close enough that the scrap still reads as one colour
        const lift = chance(0.6) ? 70 : -55;
        colour2 = hex(rgb(colour).map(v => v + lift));
      }
      const jag = kind === 'button' ? 0 : kind === 'paper' ? U(0.02, 0.05) : U(0.008, 0.022);
      const s = {
        id: '', kind: kind, pattern: pattern, colour: colour, colour2: colour2,
        points: centred(ragged(outline(shape, w, h, r), jag, r)), role: role,
      };
      scraps.push(s);
      return s;
    }

    // body
    const bw = U(SIZE.body[0], SIZE.body[1]);
    const bodyShape = pick([['oval', 'oval', 'blob', 'moon'], ['oval', 'blob', 'moon', 'bowl', 'drop'],
      ['blob', 'bowl', 'drop', 'leaf', 'quad', 'moon'], ['drop', 'leaf', 'quad', 'tri', 'bowl', 'moon']][tier]);
    const bh = bw * U(0.52, 0.68) * (bodyShape === 'moon' || bodyShape === 'bowl' ? 0.82 : 1);
    const mine = tier === 0 ? pick(DUCKY) : chance(0.45) ? pick(DUCKY) : pick(palette);
    const body = make('body', bodyShape, bw, bh, mine, tier === 0 ? pick(['paper', 'card', 'felt']) : undefined);

    // head: matching the body early on
    const hw = U(SIZE.head[0], SIZE.head[1]);
    const headShape = pick([['oval', 'blob'], ['oval', 'blob', 'blob'], ['blob', 'quad', 'moon', 'oval'], ['blob', 'quad', 'moon', 'bowl']][tier]);
    const headHeight = hw * U(0.9, 1.05) * (headShape === 'moon' || headShape === 'bowl' ? 0.78 : 1);
    const headColour = tier === 0 || chance(0.55) ? body.colour : pick(palette);
    const head = make('head', headShape, hw, headHeight, headColour, tier === 0 ? body.kind : undefined);

    // beak: must stand out from the head
    const kw = U(SIZE.beak[0], SIZE.beak[1]);
    const beakShape = pick([['tri'], ['tri', 'tri', 'leaf'], ['tri', 'leaf', 'drop', 'strip'], ['tri', 'leaf', 'strip', 'quad']][tier]);
    const bill = tier === 0 || chance(0.6) ? pick(BILLS) : pick(palette);
    const beak = make('beak', beakShape, kw, kw * (beakShape === 'strip' ? U(0.25, 0.36) : U(0.45, 0.65)), bill,
      pick(['paper', 'card', 'felt']));
    if (apart(beak, head) < 110) {
      const options = BILLS.concat(['#c8402f', '#221d1a', '#f6d44c', '#2f8f8b']);
      let best = options[0];
      options.forEach(c => {
        if (apart({ colour: c, pattern: 'plain' }, head) > apart({ colour: best, pattern: 'plain' }, head)) best = c;
      });
      beak.colour = beak.colour2 = best;
      beak.pattern = 'plain';
    }

    // eye: a dark button, or a pale one on a dark head
    const light = mean(head).reduce((a, b) => a + b, 0) / 3;
    const eyeColour = light > 85 ? pick(DARK) : '#f2eee2';
    const d = U(SIZE.eye[0] + 2, SIZE.eye[1]);
    make('eye', 'disc', d, d, eyeColour, 'button');

    // the rest
    const total = tier === 0 ? COUNT[0] : COUNT[0] + Math.floor(r() * (COUNT[1] - COUNT[0] + 1));
    const useless = tier === 3 ? 1 + Math.floor(r() * 2) : 0;
    if (chance(0.7)) make('eye', 'disc', d, d, eyeColour, 'button');
    for (let i = 0; i < useless; i++) {
      if (chance(0.5)) make('extra', 'strip', U(200, 290), U(14, 24), pick(palette));
      else make('extra', 'tri', U(34, 55), U(30, 50), pick(palette));
    }
    const spares = [
      () => make('extra', 'leaf', U(100, 160), U(50, 80), chance(0.5) ? body.colour : pick(palette)),     // wing
      () => make('extra', 'tri', U(70, 110), U(45, 75), body.colour),                                    // tail
      () => make('extra', 'strip', U(SIZE.extra[0], 110), U(15, 24), pick(BILLS)),                      // leg
      () => make('extra', 'strip', U(SIZE.extra[1], 260), U(28, 46), pick(['#3b72c2', '#6fb4d8', '#2f8f8b'])),  // water
      () => make('extra', pick(['moon', 'quad', 'oval', 'blob']), U(80, 150), U(50, 100), pick(palette)),
      () => make('extra', 'disc', U(22, 34), U(22, 34), pick(BRIGHT), 'button'),
    ];
    const order = [0, 1, 2, 3, 4, 5];
    for (let i = order.length - 1; i > 0; i--) {
      const j = Math.floor(r() * (i + 1));
      [order[i], order[j]] = [order[j], order[i]];
    }
    for (let i = 0; scraps.length < total; i++) spares[order[i % order.length]]();

    for (let i = scraps.length - 1; i > 0; i--) {
      const j = Math.floor(r() * (i + 1));
      [scraps[i], scraps[j]] = [scraps[j], scraps[i]];
    }
    scraps.forEach((s, i) => { s.id = 'r' + round + '-' + i + '-' + Math.floor(r() * 1e6).toString(36); });
    return scraps;
  }

  return { deal: deal, rng: rng };
})();
if (typeof module === 'object' && module.exports) module.exports = Scraps;
