// ===== CONFIG =====
// Every number worth tuning. The judge and the scraps have their own settings further down.
const CONFIG = {
  times: [90, 60, 50, 45, 40, 36, 33, 30],   // seconds for rounds 1, 2, 3 and so on; more = easier
  lateStep: 2,                  // seconds lost per round after the list runs out; more = harsher late game
  lateFloor: 15,                // shortest round in seconds; more = gentler late game
  passMarks: [                  // the last entry whose "from" is not above the round applies
    { from: 1, pass: 0.70 },    // duck certainty 0-1 needed; more = harder
    { from: 2, pass: 0.75 },
    { from: 4, pass: 0.80 },
  ],
  ordersFrom: 3,                // first round with an order; more = a gentler start
  pairsFrom: 8,                 // first round with two orders at once; more = gentler
  atLeast: [                    // scraps demanded by "use at least", from each round; more = harder
    { from: 1, n: 5 },
    { from: 6, n: 6 },
    { from: 10, n: 7 },
  ],
  inSight: 0.3,                 // share of a scrap that must show for it to count as used; more = less hiding allowed
  orderPass: 0.75,              // duck certainty needed in any round with an order, 0-1; more = harder
  ringRadius: 140,              // the "Tiny" pencil ring, mat units; more = roomier
  chalkLow: 80,                 // the "Enormous" chalk lines, mat units from the near edge; more = easier
  chalkHigh: 520,               // the same for the far line; less = easier
  tinyScale: 0.62,              // size of the scraps dealt for "Tiny"; more = harder to fit the ring
  hugeScale: 1.5,               // size of the scraps dealt for "Enormous"; more = easier to reach the lines
  hugeLimit: 390,               // longest any enlarged scrap may be, mat units; more = crowds the tray
  strayGap: 60,                 // clear space that makes the judge ask about a lone scrap, mat units; more = asks less
  holdTime: 1,                  // seconds the needle must stay in the duck zone; more = steadier duck wanted
  holdSlack: 0.03,              // how far below the mark the needle may wobble without losing the hold; more = forgiving
  pointsBase: 100,              // points per duck; more = each duck worth more
  pointsPerSecond: 5,           // points per whole second left; more = rewards haste
  pointsPerPercent: 1,          // points per percent of certainty above the mark; more = rewards quality
  orderPoints: 25,              // points for each order met; more = orders worth more
  noveltyPoints: 50,            // most points for a duck unlike your earlier ones; more = rewards variety
  sameLikeness: 0.80,           // silhouette overlap 0-1 called "that one again"; less = stricter
  newLikeness: 0.55,            // overlap at or below which a duck is wholly new; less = harder to earn
  nextDelay: 1.6,               // seconds from the quack to the next deal; more = longer to admire
  overDelay: 1.6,               // seconds "Time!" stays up before the gallery; more = slower ending
  lowTime: 10,                  // seconds left at which the clock hurries; more = earlier panic
  nearMiss: 0.15,               // within this of the mark counts as a near miss; more = kinder wording
  judgeEvery: 1 / 12,           // shortest gap between looks, seconds; more = lazier needle, less work
  needleCold: 0.002,            // judge's certainty at which the needle lifts off the stop; lower = keener to show progress
  needleTau: 0.12,              // needle smoothing, seconds; more = calmer and slower
  sayEvery: 1.5,                // shortest time a remark stays, seconds; more = quieter judge
  liveEvery: 4,                 // shortest gap between remarks read aloud, seconds; more = calmer screen reader
  sureAt: 0.6,                  // score at which the judge sounds confident, 0-1; more = hesitates more often
  grabSlop: 10,                 // forgiveness around a scrap's outline, screen px; more = easier to grab
  grabSlopTouch: 22,            // the same for tiny scraps under a finger, px; more = easier to grab
  wheelTurn: 0.0009,            // radians per wheel pixel; more = faster turning
  keyTurn: 5,                   // degrees per Q or E press (1 with Shift); more = coarser
  buttonTurn: 7.5,              // degrees per turn button press; more = coarser
  keyMove: 8,                   // mat units per arrow press (1 with Shift); more = coarser
  turnEase: 0.05,               // seconds for a scrap to catch up with a turn; more = floatier
  tiltPerSpeed: 0.00009,        // radians of lean per px/s of drag; more = floppier
  tiltMax: 0.09,                // most a dragged scrap leans, radians; more = floppier
  volume: 0.5,                  // overall loudness 0-1
  matColour: '#6e7670',         // cutting mat; keep the same as MAT in the judge, which sees this colour
};
// END CONFIG

// ===== RULES: no DOM, no drawing =====
const Rules = {
  spec(round) {
    let mark = CONFIG.passMarks[0];
    for (const m of CONFIG.passMarks) if (round >= m.from) mark = m;
    const n = CONFIG.times.length;
    const time = round <= n ? CONFIG.times[round - 1] : Math.max(CONFIG.lateFloor, CONFIG.times[n - 1] - CONFIG.lateStep * (round - n));
    return { time, pass: mark.pass };
  },

  // ----- orders: all judged by plain geometry, never by what a scrap was dealt to be -----
  ORDERS: ['atleast', 'exactly3', 'must', 'tiny', 'enormous', 'without'],
  // Pairs that cannot contradict each other and that the proving run found could be met.
  PAIRS: [
    ['atleast', 'tiny'], ['atleast', 'enormous'], ['atleast', 'must'], ['atleast', 'without'],
    ['must', 'tiny'], ['must', 'enormous'], ['must', 'without'], ['without', 'tiny'], ['without', 'enormous'],
    ['exactly3', 'tiny'], ['exactly3', 'without'],
  ],
  // No order type is asked for twice running.
  chooseOrder(round, last, rand) {
    if (round < CONFIG.ordersFrom) return [];
    const pool = round < CONFIG.pairsFrom ? Rules.ORDERS.map(t => [t]) : Rules.PAIRS;
    const open = pool.filter(types => types.every(t => !last.includes(t)));
    return open[Math.floor(rand() * open.length)];
  },
  atLeast(round) {
    let row = CONFIG.atLeast[0];
    for (const r of CONFIG.atLeast) if (round >= r.from) row = r;
    return row.n;
  },
  outline(p) {
    const c = Math.cos(p.angle), s = Math.sin(p.angle), f = p.flipped ? -1 : 1;
    return p.scrap.points.map(q => [p.x + f * q[0] * c - q[1] * s, p.y + f * q[0] * s + q[1] * c]);
  },
  inside(poly, x, y) {
    let hit = false;
    for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
      const a = poly[i], b = poly[j];
      if ((a[1] > y) !== (b[1] > y) && x < (b[0] - a[0]) * (y - a[1]) / (b[1] - a[1]) + a[0]) hit = !hit;
    }
    return hit;
  },
  bounds(pts) {
    let l = Infinity, t = Infinity, r = -Infinity, b = -Infinity;
    for (const [x, y] of pts) { l = Math.min(l, x); r = Math.max(r, x); t = Math.min(t, y); b = Math.max(b, y); }
    return { l, t, r, b };
  },
  area(scrap) {
    const p = scrap.points;
    return Math.abs(p.reduce((n, a, i) => { const b = p[(i + 1) % p.length]; return n + a[0] * b[1] - b[0] * a[1]; }, 0)) / 2;
  },
  // Which scraps can be seen: a piece buried under others has not been used.
  shown(layout) {
    const polys = layout.map(Rules.outline), boxes = polys.map(Rules.bounds);
    return polys.map((poly, i) => {
      const box = boxes[i], step = Math.max(2, Math.max(box.r - box.l, box.b - box.t) / 16);
      let all = 0, clear = 0;
      for (let y = box.t + step / 2; y < box.b; y += step) {
        for (let x = box.l + step / 2; x < box.r; x += step) {
          if (!Rules.inside(poly, x, y)) continue;
          all += 1;
          let hidden = false;
          for (let j = i + 1; j < polys.length && !hidden; j++) {
            const o = boxes[j];
            hidden = x >= o.l && x <= o.r && y >= o.t && y <= o.b && Rules.inside(polys[j], x, y);
          }
          if (!hidden) clear += 1;
        }
      }
      return all === 0 || clear / all >= CONFIG.inSight;
    });
  },
  /* layout: the scraps on the mat, bottom first. Returns { met, parts: [{ type, met, have, want }] }. */
  orderState(order, layout) {
    const shown = order.types.some(t => t === 'atleast' || t === 'must') ? Rules.shown(layout) : [];
    const parts = order.types.map(type => {
      let met = false, have = 0, want = 1;
      if (type === 'atleast') {
        have = shown.filter(Boolean).length;
        want = order.n;
        met = have >= want;
      } else if (type === 'exactly3') {
        have = layout.length;
        want = 3;
        met = have === 3;
      } else if (type === 'must') {
        have = layout.some((p, i) => p.scrap.id === order.must && shown[i]) ? 1 : 0;
        met = have === 1;
      } else if (type === 'without') {
        have = layout.some(p => p.scrap.id === order.without) ? 0 : 1;
        met = layout.length > 0 && have === 1;
      } else if (type === 'tiny') {
        const out = layout.filter(p => Rules.outline(p).some(q => Math.hypot(q[0] - 300, q[1] - 300) > CONFIG.ringRadius)).length;
        have = layout.length - out;
        want = layout.length;
        met = layout.length > 0 && out === 0;
      } else {
        const axis = order.axis === 'y' ? 1 : 0;
        const all = layout.flatMap(p => Rules.outline(p).map(q => q[axis]));
        have = (all.some(v => v <= CONFIG.chalkLow) ? 1 : 0) + (all.some(v => v >= CONFIG.chalkHigh) ? 1 : 0);
        want = 2;
        met = have === 2;
      }
      return { type, met, have, want };
    });
    return { met: parts.every(p => p.met), parts };
  },
  // Deals a round and settles its order. Scraps is handed in so that this runs anywhere.
  deal(Scraps, round, types, seed) {
    const long = x => { const b = Rules.bounds(x.points); return Math.max(b.r - b.l, b.b - b.t); };
    const bySize = list => list.slice().sort((a, b) => Rules.area(b) - Rules.area(a));
    const rand = Scraps.rng(seed >>> 0);
    let scraps = Scraps.deal(round, rand);
    const order = { types, n: Rules.atLeast(round), axis: rand() < 0.5 ? 'x' : 'y' };
    if (types.includes('without')) {
      // Cross out the most useful big piece, and slip in another that could stand in for it.
      order.without = bySize(scraps)[0].id;
      const spare = bySize(Scraps.deal(round, Scraps.rng((seed + 104729) >>> 0)))[0];
      spare.id += '-spare';
      scraps.splice(Math.floor(rand() * (scraps.length + 1)), 0, spare);
    }
    if (types.includes('must')) {
      // An odd one: neither of the two biggest, not a button, and large enough to carry a pin.
      const rest = bySize(scraps).slice(2).filter(s => s.kind !== 'button' && s.id !== order.without);
      const fair = rest.filter(s => Rules.area(s) > 1500 && Rules.area(s) < 12000);
      const from = fair.length ? fair : rest;
      order.must = from[Math.floor(rand() * from.length)].id;
    }
    // "Tiny" and "Enormous" come with scraps to match; the judge hardly minds what size a duck is.
    const scale = types.includes('tiny') ? () => CONFIG.tinyScale
      : types.includes('enormous') ? x => Math.min(CONFIG.hugeScale, Math.max(1, CONFIG.hugeLimit / long(x))) : null;
    if (scraps.length && scale) scraps = scraps.map(x => { const k = scale(x); return Object.assign({}, x, { points: x.points.map(q => [q[0] * k, q[1] * k]) }); });
    return { scraps, order };
  },
  // The one scrap lying well clear of all the others, if there is exactly one.
  stray(layout) {
    if (layout.length < 3) return null;
    const polys = layout.map(Rules.outline);
    // Distance from a point to an edge, so that long straight sides count.
    const near = (p, poly) => poly.reduce((best, a, i) => {
      const b = poly[(i + 1) % poly.length], vx = b[0] - a[0], vy = b[1] - a[1];
      const t = Math.max(0, Math.min(1, ((p[0] - a[0]) * vx + (p[1] - a[1]) * vy) / (vx * vx + vy * vy || 1)));
      return Math.min(best, Math.hypot(p[0] - a[0] - vx * t, p[1] - a[1] - vy * t));
    }, Infinity);
    const touches = (a, b) => a.some(p => Rules.inside(b, p[0], p[1]) || near(p, b) <= CONFIG.strayGap);
    const alone = polys.map((a, i) => polys.every((b, j) => i === j || !(touches(a, b) || touches(b, a))));
    return alone.filter(Boolean).length === 1 ? layout[alone.indexOf(true)].scrap.id : null;
  },

  // ----- originality: a small silhouette, compared whichever way round it faces -----
  silhouette(layout) {
    const N = 24, polys = layout.map(Rules.outline), box = Rules.bounds(polys.flat());
    const side = Math.max(box.r - box.l, box.b - box.t) || 1;
    const x0 = (box.l + box.r - side) / 2, y0 = (box.t + box.b - side) / 2;
    const out = new Uint8Array(N * N);
    for (let j = 0; j < N; j++) {
      for (let i = 0; i < N; i++) {
        const x = x0 + (i + 0.5) * side / N, y = y0 + (j + 0.5) * side / N;
        out[j * N + i] = polys.some(p => Rules.inside(p, x, y)) ? 1 : 0;
      }
    }
    return out;
  },
  likeness(a, b) {
    const N = 24;
    let best = 0;
    for (const mirror of [false, true]) {
      let both = 0, either = 0;
      for (let i = 0; i < N * N; i++) {
        const v = b[mirror ? i - i % N + N - 1 - i % N : i];
        both += a[i] & v;
        either += a[i] | v;
      }
      best = Math.max(best, either ? both / either : 1);
    }
    return best;
  },
  // The first duck of a game has nothing to differ from, so it earns no bonus and no remark.
  novelty(mark, earlier) {
    if (!earlier.length) return { likeness: null, points: 0 };
    const likeness = Math.max(...earlier.map(e => Rules.likeness(mark, e)));
    const share = Math.max(0, Math.min(1, (1 - likeness) / (1 - CONFIG.newLikeness)));
    return { likeness, points: Math.round(CONFIG.noveltyPoints * share) };
  },

  passFor(round, types) { return types.length ? CONFIG.orderPass : Rules.spec(round).pass; },
  create(mode) {
    const s = { mode, round: 0, score: 0, ducks: 0, phase: 'playing', timeLeft: 0, pass: 0.7, hold: 0, armed: true };
    Rules.next(s);
    return s;
  },
  next(s) {
    s.round += 1;
    const sp = Rules.spec(s.mode === 'just' ? 1 : s.round);
    s.pass = sp.pass;
    s.timeLeft = s.mode === 'just' ? Infinity : sp.time;
    s.phase = 'playing';
    s.hold = 0;
    s.armed = true;
  },
  points(secondsLeft, certainty, pass, ordersMet, novelty) {
    return CONFIG.pointsBase
      + CONFIG.pointsPerSecond * Math.max(0, Math.floor(secondsLeft))
      + CONFIG.pointsPerPercent * Math.max(0, Math.round((certainty - pass) * 100))
      + CONFIG.orderPoints * ordersMet
      + novelty;
  },
  /* Where the needle points. The judge is so sure of itself that its raw answer sits at nothing until
     the last piece lands, which tells a player nothing about getting warmer. Below the pass mark the
     needle therefore follows the log-odds instead. At and above the mark it is the raw answer, so what
     counts as a duck is unchanged. */
  warmth(duck, pass) {
    if (duck >= pass) return duck;
    const odds = p => Math.log(p / (1 - p));
    const cold = odds(CONFIG.needleCold);
    return pass * Math.max(0, (odds(Math.max(duck, 1e-9)) - cold) / (odds(pass) - cold));
  },
  // Advances the clock and the hold. Returns 'pass', 'quack' (Just Ducks), 'timeup' or null.
  step(s, dt, needle, met = true) {
    if (s.phase !== 'playing') return null;
    const just = s.mode === 'just';
    if (!just) s.timeLeft = Math.max(0, s.timeLeft - dt);
    // The ring fills only for a duck that also does as it was told.
    if (met && needle >= s.pass) s.hold = Math.min(CONFIG.holdTime, s.hold + dt);
    else if (!met || needle < s.pass - CONFIG.holdSlack) { s.hold = 0; s.armed = true; }
    if (s.hold >= CONFIG.holdTime - 1e-9) {
      if (!just) { s.phase = 'passed'; return 'pass'; }
      if (s.armed) { s.armed = false; return 'quack'; }
    }
    // A duck already in the zone when the clock runs out is allowed to finish its second.
    if (!just && s.timeLeft <= 0 && !(met && needle >= s.pass)) { s.phase = 'over'; return 'timeup'; }
    return null;
  },
  award(s, certainty, ordersMet = 0, novelty = 0) {
    const pts = Rules.points(s.timeLeft === Infinity ? 0 : s.timeLeft, certainty, s.pass, ordersMet, novelty);
    if (s.mode !== 'just') s.score += pts;
    s.ducks += 1;
    return pts;
  },
};

if (typeof module !== 'undefined') module.exports = { CONFIG, Rules };

if (typeof document !== 'undefined') (() => {
  const $ = id => document.getElementById(id);
  const TAU = Math.PI * 2;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)');
  const store = {
    get(k) { try { return localStorage.getItem('duckface.' + k); } catch (e) { return null; } },
    set(k, v) { try { localStorage.setItem('duckface.' + k, v); } catch (e) { /* private mode: forget it */ } },
  };

  // ===== DRAWING: scraps =====
  function hexRgb(h) { return [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16)); }
  function shade(h, f) {
    const c = hexRgb(h).map(v => Math.round(f < 0 ? v * (1 + f) : v + (255 - v) * f));
    return 'rgb(' + c.join(',') + ')';
  }
  function colourName(h) {
    const [r, g, b] = hexRgb(h).map(v => v / 255);
    const mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2, d = mx - mn;
    if (d < 0.12) return l > 0.75 ? 'white' : l < 0.3 ? 'black' : 'grey';
    if (l > 0.8) return 'cream';
    let hue = mx === r ? ((g - b) / d + 6) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
    hue *= 60;
    if (hue < 15 || hue >= 340) return l > 0.65 ? 'pink' : 'red';
    if (hue < 42) return l < 0.42 ? 'brown' : 'orange';
    if (hue < 68) return l < 0.4 ? 'olive' : 'yellow';
    if (hue < 165) return 'green';
    if (hue < 255) return 'blue';
    if (hue < 300) return 'purple';
    return 'pink';
  }
  const seedOf = str => { let h = 2166136261; for (let i = 0; i < str.length; i++) h = Math.imul(h ^ str.charCodeAt(i), 16777619); return h >>> 0; };
  function trace(g, pts) {
    g.beginPath();
    pts.forEach((p, i) => i ? g.lineTo(p[0], p[1]) : g.moveTo(p[0], p[1]));
    g.closePath();
  }
  // Resamples an outline and pushes each point along its outward normal by offset(i).
  function edge(pts, step, offset) {
    let area = 0;
    pts.forEach((p, i) => { const q = pts[(i + 1) % pts.length]; area += p[0] * q[1] - q[0] * p[1]; });
    const side = area > 0 ? 1 : -1, out = [];
    let n = 0;
    pts.forEach((p, i) => {
      const q = pts[(i + 1) % pts.length], dx = q[0] - p[0], dy = q[1] - p[1], len = Math.hypot(dx, dy);
      if (!len) return;
      const nx = side * dy / len, ny = -side * dx / len, m = Math.max(1, Math.round(len / step));
      for (let j = 0; j < m; j++) {
        const o = offset(n++);
        out.push([p[0] + dx * j / m + nx * o, p[1] + dy * j / m + ny * o]);
      }
    });
    return out;
  }
  function paintPattern(g, s, box, rng) {
    const [x0, y0, w, h] = box, R = Math.hypot(w, h) / 2 + 10, cx = x0 + w / 2, cy = y0 + h / 2;
    g.save();
    g.translate(cx, cy);
    g.fillStyle = g.strokeStyle = s.colour2;
    if (s.pattern === 'stripe') {
      g.rotate((rng() - 0.5) * 0.5);
      for (let y = -R; y < R; y += 28) g.fillRect(-R, y, R * 2, 14);
    } else if (s.pattern === 'gingham') {
      g.rotate((rng() - 0.5) * 0.3);
      g.globalAlpha = 0.5;
      for (let v = -R; v < R; v += 30) { g.fillRect(v, -R, 15, R * 2); g.fillRect(-R, v, R * 2, 15); }
    } else if (s.pattern === 'spots') {
      for (let y = -R, row = 0; y < R; y += 24, row++) {
        for (let x = -R + (row % 2) * 14; x < R; x += 28) { g.beginPath(); g.arc(x, y, 9.2, 0, TAU); g.fill(); }
      }
    } else if (s.pattern === 'print') {
      for (let y = -R, row = 0; y < R; y += 27, row++) {
        for (let x = -R + (row % 2) * 15; x < R; x += 31) {
          const a = rng() * TAU;
          for (let i = 0; i < 5; i++) { g.beginPath(); g.arc(x + Math.cos(a + i * 1.257) * 6, y + Math.sin(a + i * 1.257) * 6, 4.4, 0, TAU); g.fill(); }
        }
      }
    } else if (s.pattern === 'newsprint') {
      g.rotate((rng() - 0.5) * 0.2);
      g.lineWidth = 2.7;
      for (let y = -R, line = 0; y < R; y += 7.5, line++) {
        if (line % 11 === 4) { g.fillRect(-R + rng() * 30, y - 3, R * (0.7 + rng()), 6); continue; }
        for (let x = -R; x < R;) {
          const len = 5 + rng() * 14;
          if ((x + R) % 74 < 62) {
            g.beginPath();
            g.moveTo(x, y);
            for (let u = 2.4; u < len; u += 2.4) g.lineTo(x + u, y + (rng() - 0.5) * 3.4);
            g.stroke();
          }
          x += len + 4;
        }
      }
    }
    g.restore();
  }
  function paintScrap(s, res) {
    const xs = s.points.map(p => p[0]), ys = s.points.map(p => p[1]);
    const pad = 14, x0 = Math.min(...xs) - pad, y0 = Math.min(...ys) - pad;
    const w = Math.max(...xs) + pad - x0, h = Math.max(...ys) + pad - y0;
    const make = () => {
      const c = document.createElement('canvas');
      c.width = Math.ceil(w * res);
      c.height = Math.ceil(h * res);
      const g = c.getContext('2d');
      g.scale(res, res);
      g.translate(-x0, -y0);
      return [c, g];
    };
    const rng = Scraps.rng(seedOf(s.id + s.kind + s.colour));
    const [art, g] = make();
    const box = [x0, y0, w, h];
    let outline = s.points;
    const fill = (pts, style) => { trace(g, pts); g.fillStyle = style; g.fill(); };
    const inside = (pts, draw) => { g.save(); trace(g, pts); g.clip(); draw(); g.restore(); };
    const grain = (count, len, alpha) => {
      g.lineWidth = 0.8;
      for (const [col, n] of [['#fff', count], ['#000', count]]) {
        g.strokeStyle = col;
        g.globalAlpha = alpha;
        g.beginPath();
        for (let i = 0; i < n; i++) {
          const x = x0 + rng() * w, y = y0 + rng() * h, a = rng() * TAU;
          g.moveTo(x, y);
          g.lineTo(x + Math.cos(a) * len, y + Math.sin(a) * len);
        }
        g.stroke();
      }
      g.globalAlpha = 1;
    };
    const count = Math.round(w * h / 90);

    if (s.kind === 'paper') {
      // The pale core of torn paper shows unevenly round the printed face.
      outline = edge(s.points, 7, () => rng() * 3.6 - 0.4);
      fill(outline, '#fbf6e8');
      const face = edge(s.points, 9, () => rng() * 2.4 - 2.4);
      fill(face, s.colour);
      inside(face, () => { paintPattern(g, s, box, rng); grain(count, 3, 0.09); });
    } else if (s.kind === 'cloth') {
      outline = edge(s.points, 5, i => (i % 2 ? 2.6 : -2.2));
      fill(outline, s.colour);
      inside(outline, () => {
        paintPattern(g, s, box, rng);
        g.globalAlpha = 0.09;
        g.fillStyle = '#000';
        for (let x = x0; x < x0 + w; x += 4) g.fillRect(x, y0, 1.3, h);
        g.fillStyle = '#fff';
        for (let y = y0; y < y0 + h; y += 4) g.fillRect(x0, y, w, 1.3);
        g.globalAlpha = 1;
        grain(count / 2, 4, 0.1);
      });
    } else if (s.kind === 'card') {
      g.save();
      g.translate(2.2, 3.2);
      fill(s.points, shade(s.colour, -0.42));
      g.restore();
      fill(s.points, s.colour);
      inside(s.points, () => { paintPattern(g, s, box, rng); grain(count, 1.6, 0.14); });
      trace(g, s.points);
      g.strokeStyle = shade(s.colour, 0.35);
      g.lineWidth = 1.2;
      g.stroke();
    } else if (s.kind === 'felt') {
      outline = edge(s.points, 4, () => rng() * 1.6 - 0.8);
      fill(outline, s.colour);
      g.strokeStyle = s.colour;
      g.lineWidth = 1;
      g.beginPath();
      for (const p of edge(s.points, 2.2, () => 0)) {
        const a = rng() * TAU, l = 1.5 + rng() * 3;
        g.moveTo(p[0], p[1]);
        g.lineTo(p[0] + Math.cos(a) * l, p[1] + Math.sin(a) * l);
      }
      g.stroke();
      inside(outline, () => { paintPattern(g, s, box, rng); grain(count * 2, 4, 0.13); });
    } else {
      const r = Math.min(...s.points.map(p => Math.hypot(p[0], p[1])));
      fill(s.points, s.colour);
      inside(s.points, () => paintPattern(g, s, box, rng));
      const ring = (rad, col, lw, a, b) => { g.beginPath(); g.arc(0, 0, rad, a, b); g.strokeStyle = col; g.lineWidth = lw; g.stroke(); };
      ring(r * 0.74, shade(s.colour, -0.35), r * 0.09, 0, TAU);
      ring(r * 0.87, shade(s.colour, 0.4), r * 0.09, Math.PI * 0.95, Math.PI * 1.6);
      for (const [x, y] of [[-1, -1], [1, -1], [1, 1], [-1, 1]]) {
        g.beginPath();
        g.arc(x * r * 0.19, y * r * 0.19, r * 0.11, 0, TAU);
        g.fillStyle = shade(s.colour, -0.6);
        g.fill();
      }
      // thread: a plain button has no second colour, so borrow a paler shade of its own
      g.strokeStyle = s.colour2 === s.colour ? shade(s.colour, 0.5) : s.colour2;
      g.lineWidth = r * 0.07;
      g.lineCap = 'round';
      g.beginPath();
      g.moveTo(-r * 0.19, -r * 0.19);
      g.lineTo(r * 0.19, r * 0.19);
      g.stroke();
    }
    // A faint edge keeps a scrap readable against another of the same colour.
    trace(g, outline);
    g.strokeStyle = 'rgba(43,23,16,.38)';
    g.lineWidth = 1.1;
    g.stroke();

    const [shadow, sg] = make();
    const far = 5000;
    sg.shadowColor = 'rgba(28,10,4,.45)';
    sg.shadowBlur = 5 * res;
    sg.shadowOffsetX = far;
    sg.translate(-far / res, 0);
    trace(sg, outline);
    sg.fillStyle = '#000';
    sg.fill();
    return { art, shadow, x0, y0, w, h };
  }

  // ===== DRAWING: the table and mat =====
  function paintTable(g, W, H, L) {
    const rng = Scraps.rng(77);
    g.fillStyle = '#a9713f';
    g.fillRect(0, 0, W, H);
    for (let y = 0, i = 0; y < H; y += 96, i++) {
      g.fillStyle = i % 2 ? 'rgba(60,25,5,.10)' : 'rgba(255,220,170,.06)';
      g.fillRect(0, y, W, 96);
      g.fillStyle = 'rgba(43,23,16,.38)';
      g.fillRect(0, y, W, 2);
      g.strokeStyle = 'rgba(60,25,5,.17)';
      g.lineWidth = 1.2;
      for (let n = 0; n < W / 90; n++) {
        const x = rng() * W, yy = y + 8 + rng() * 80, len = 50 + rng() * 180;
        g.beginPath();
        g.moveTo(x, yy);
        g.bezierCurveTo(x + len * 0.3, yy - 4, x + len * 0.6, yy + 5, x + len, yy);
        g.stroke();
      }
    }
    // A mug ring, never quite closed.
    g.strokeStyle = 'rgba(70,30,8,.34)';
    const mug = (x, y, r) => {
      g.lineWidth = r * 0.11;
      g.beginPath(); g.arc(x, y, r, 0.5, 5.6); g.stroke();
      g.lineWidth = r * 0.045;
      g.beginPath(); g.arc(x + 3, y + 2, r * 1.04, 2.2, 7.1); g.stroke();
    };
    mug(W * 0.93, H * 0.9, clamp(W * 0.035, 26, 56));
    // Pencil shavings: a curl of thin wood with the paint still on its scalloped edge.
    const shaving = (x, y, r, a, paint) => {
      g.save();
      g.translate(x, y);
      g.rotate(a);
      const fan = (rad, frill) => {
        g.beginPath();
        for (let i = 0; i <= 24; i++) { const t = i / 24 * 3.9, rr = rad + (i % 4 === 2 ? -frill : i % 2 ? -frill / 2 : 0); g.lineTo(Math.cos(t) * rr, Math.sin(t) * rr); }
        for (let i = 24; i >= 0; i--) { const t = i / 24 * 3.9; g.lineTo(Math.cos(t) * r * 0.22, Math.sin(t) * r * 0.22); }
        g.closePath();
      };
      fan(r, r * 0.18);
      g.fillStyle = paint;
      g.fill();
      g.strokeStyle = 'rgba(43,23,16,.55)';
      g.lineWidth = 1.2;
      g.stroke();
      fan(r * 0.8, r * 0.14);
      g.fillStyle = '#ecc891';
      g.fill();
      g.strokeStyle = 'rgba(150,95,45,.5)';
      g.beginPath();
      for (let i = 1; i < 9; i++) { const t = i / 9 * 3.9; g.moveTo(Math.cos(t) * r * 0.25, Math.sin(t) * r * 0.25); g.lineTo(Math.cos(t + 0.12) * r * 0.66, Math.sin(t + 0.12) * r * 0.66); }
      g.stroke();
      g.restore();
    };
    const small = Math.min(W, H) < 500;
    if (L.trays.length > 1 && !small) {
    shaving(W * 0.035, H - (small ? 16 : 34), small ? 14 : 24, 2.4, '#c9402c');
    shaving(W * 0.035 + (small ? 24 : 42), H - (small ? 8 : 16), small ? 10 : 17, 4.6, '#2f6fae');
    shaving(W * 0.975, H * 0.62, small ? 9 : 18, 0.3, '#c9402c');
    }
    const { x, y, s } = L.mat, rim = Math.max(5, s * 0.014);
    g.fillStyle = 'rgba(30,10,0,.3)';
    g.fillRect(x - rim + 5, y - rim + 7, s + rim * 2, s + rim * 2);
    g.fillStyle = '#2f5449';
    g.fillRect(x - rim, y - rim, s + rim * 2, s + rim * 2);
    g.strokeStyle = '#2b1710';
    g.lineWidth = 2.5;
    g.strokeRect(x - rim, y - rim, s + rim * 2, s + rim * 2);
    paintMat(g, x, y, s);
  }
  function paintMat(g, x, y, s) {
    g.fillStyle = CONFIG.matColour;
    g.fillRect(x, y, s, s);
    g.lineWidth = 1;
    for (let i = 1; i < 12; i++) {
      g.strokeStyle = i % 2 ? 'rgba(220,240,220,.07)' : 'rgba(220,240,220,.15)';
      const v = Math.round(s * i / 12) + 0.5;
      g.beginPath(); g.moveTo(x + v, y); g.lineTo(x + v, y + s); g.moveTo(x, y + v); g.lineTo(x + s, y + v); g.stroke();
    }
    g.strokeStyle = 'rgba(220,240,220,.3)';
    g.beginPath();
    for (let i = 0; i <= 48; i++) {
      const v = s * i / 48, l = i % 4 ? 4 : 8;
      g.moveTo(x + v, y); g.lineTo(x + v, y + l);
      g.moveTo(x, y + v); g.lineTo(x + l, y + v);
    }
    g.stroke();
  }

  // ===== SOUND: made on the spot =====
  const Sound = (() => {
    let ac = null, out = null, noise = null, muted = store.get('mute') === '1';
    function wake() {
      if (!ac) {
        const AC = window.AudioContext || window.webkitAudioContext;
        if (!AC) return;
        ac = new AC();
        out = ac.createGain();
        out.gain.value = muted ? 0 : CONFIG.volume;
        out.connect(ac.destination);
        noise = ac.createBuffer(1, ac.sampleRate, ac.sampleRate);
        const d = noise.getChannelData(0);
        for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
      }
      if (ac.state === 'suspended') ac.resume();
    }
    function env(t, peak, attack, dur) {
      const v = ac.createGain();
      v.gain.setValueAtTime(0.0001, t);
      v.gain.exponentialRampToValueAtTime(peak, t + attack);
      v.gain.exponentialRampToValueAtTime(0.0001, t + dur);
      v.connect(out);
      return v;
    }
    function hiss(freq, q, peak, dur, delay, to) {
      if (!ac || muted) return;
      const t = ac.currentTime + (delay || 0), src = ac.createBufferSource(), f = ac.createBiquadFilter();
      src.buffer = noise;
      f.type = 'bandpass';
      f.frequency.setValueAtTime(freq, t);
      if (to) f.frequency.exponentialRampToValueAtTime(to, t + dur);
      f.Q.value = q;
      src.connect(f);
      f.connect(env(t, peak, 0.008, dur));
      src.start(t, Math.random() * 0.5, dur + 0.05);
    }
    function tone(type, f0, f1, peak, dur, delay, lp) {
      if (!ac || muted) return;
      const t = ac.currentTime + (delay || 0), o = ac.createOscillator();
      o.type = type;
      o.frequency.setValueAtTime(f0, t);
      o.frequency.exponentialRampToValueAtTime(f1, t + dur);
      let last = o;
      if (lp) { const f = ac.createBiquadFilter(); f.type = 'lowpass'; f.frequency.value = lp; o.connect(f); last = f; }
      last.connect(env(t, peak, 0.015, dur));
      o.start(t);
      o.stop(t + dur + 0.05);
    }
    // Two nasal syllables: a sawtooth with a rasp on it, pushed through a pair of formants.
    function syllable(delay, pitch, dur, peak) {
      const t = ac.currentTime + delay, o = ac.createOscillator(), rasp = ac.createOscillator(), depth = ac.createGain();
      o.type = 'sawtooth';
      o.frequency.setValueAtTime(pitch * 0.82, t);
      o.frequency.linearRampToValueAtTime(pitch * 1.12, t + dur * 0.2);
      o.frequency.exponentialRampToValueAtTime(pitch * 0.68, t + dur);
      rasp.frequency.value = 62;
      depth.gain.value = pitch * 0.16;
      rasp.connect(depth);
      depth.connect(o.frequency);
      for (const [f, q, gain] of [[950, 5, 1], [1750, 6, 0.75], [2900, 8, 0.25]]) {
        const b = ac.createBiquadFilter();
        b.type = 'bandpass';
        b.frequency.setValueAtTime(f * 0.7, t);
        b.frequency.exponentialRampToValueAtTime(f * 1.15, t + dur * 0.3);
        b.frequency.exponentialRampToValueAtTime(f * 0.8, t + dur);
        b.Q.value = q;
        o.connect(b);
        b.connect(env(t, peak * gain, 0.02, dur));
      }
      o.start(t); rasp.start(t);
      o.stop(t + dur + 0.05); rasp.stop(t + dur + 0.05);
    }
    return {
      wake,
      get muted() { return muted; },
      toggle() {
        muted = !muted;
        store.set('mute', muted ? '1' : '0');
        if (out) out.gain.value = muted ? 0 : CONFIG.volume;
      },
      lift(cloth) { hiss(cloth ? 900 : 2600, 0.8, cloth ? 0.16 : 0.22, 0.12, 0, cloth ? 500 : 5200); },
      drop(cloth) { tone('sine', 150, 70, cloth ? 0.16 : 0.2, 0.09); hiss(cloth ? 500 : 1800, 1, 0.14, 0.08); },
      turn() { hiss(3400, 3, 0.05, 0.035); },
      tick(urgent) { hiss(urgent ? 2400 : 1500, 9, urgent ? 0.5 : 0.12, 0.04); },
      deal() { for (let i = 0; i < 7; i++) hiss(1500 + Math.random() * 2000, 1, 0.12, 0.09, i * 0.07); },
      hum(up) { if (ac && !muted) { tone('sawtooth', up ? 118 : 138, up ? 138 : 112, 0.09, 0.2, 0, 520); tone('sawtooth', up ? 140 : 110, up ? 170 : 92, 0.09, 0.3, 0.24, 520); } },
      quack() { if (ac && !muted) { syllable(0, 330, 0.17, 0.5); syllable(0.21, 300, 0.36, 0.75); } },
      stamp() { tone('sine', 110, 45, 0.6, 0.18); hiss(700, 0.8, 0.45, 0.09); },
      shutter() { hiss(3800, 2, 0.35, 0.04); hiss(2200, 2, 0.3, 0.05, 0.09); },
      over() { tone('triangle', 330, 320, 0.3, 0.3); tone('triangle', 262, 250, 0.3, 0.6, 0.3); },
    };
  })();

  // ===== THE QUACKOMETER'S REMARKS =====
  const SAYS = {
    duck: [
      ['Duck, I think. Now convince me.', 'That is a duck in want of tidying.', 'I am leaning duck. Lean with me.', 'Duck. Not yet a stamping duck.'],
      ['Duck-adjacent. Keep going.', 'There is a duck in there somewhere.', 'A duck, if I squint. I rarely squint.', 'Possibly a duck. Possibly on its day off.'],
    ],
    teapot: [
      ['Teapot. Definitely a teapot.', 'A fine teapot. I asked for a duck.', 'I would like milk with that.', 'Short and stout. Not a bird.'],
      ['Teapot-ish? Is that a spout?', 'It may be a teapot with ambitions.', 'Something brews. It is not a duck.', 'Could hold tea. Could hold anything.'],
    ],
    fish: [
      ['That is a fish. A confident one.', 'Fish. It lives in the pond, admittedly.', 'Splendid fish. Wrong department.', 'I can smell the chip shop from here.'],
      ['Faintly fishy.', 'Is that a tail or a whole fish?', 'Something with fins, I suspect.', 'A fish, perhaps, having a think.'],
    ],
    cat: [
      ['Cat. It will not be quacking.', 'That is a cat, and it knows it.', 'A cat. Ducks everywhere are nervous.', 'Ears, whiskers, attitude. Cat.'],
      ['Rather cat-like, if you ask me.', 'Is that an ear? That feels like an ear.', 'Possibly a cat. It will not confirm.', 'Something is looking smug. A cat?'],
    ],
    rabbit: [
      ['Rabbit. Lovely ears. No.', 'That is a rabbit, through and through.', 'A rabbit. Ducks wear their ears inside.', 'Hop it. I mean the rabbit.'],
      ['Are those ears? Rabbit, maybe.', 'A touch rabbity.', 'Could be a rabbit sitting very still.', 'I am getting carrot, not pond.'],
    ],
    boot: [
      ['A boot. One boot. Where is the other?', 'That is footwear.', 'Sturdy boot. Good for visiting ducks.', 'Boot. Size nine, I should think.'],
      ['Boot-like. Heel and all.', 'Is this going on a foot?', 'Perhaps a welly having a lie down.', 'Something to stand in. A boot?'],
    ],
    snail: [
      ['Snail. No hurry, though there is.', 'That is a snail. Ducks eat those.', 'A very handsome snail. Alas.', 'Shell, stalks, patience. Snail.'],
      ['A bit snail about the middle.', 'Might be a snail on the move. Slowly.', 'Curly. Suspiciously curly.', 'Snail-ish. Give it a week.'],
    ],
    flower: [
      ['A flower. Very nice. Not waterfowl.', 'That wants a vase, not a pond.', 'Blooming marvellous. Still no duck.', 'Petals. Ducks rarely have petals.'],
      ['Going a bit floral.', 'Is it budding? I hoped for beaking.', 'Daisy-ish, from where I sit.', 'A flower, or a very surprised duck.'],
    ],
    boat: [
      ['A boat. It floats. Halfway there.', 'That is a boat. All aboard.', 'Shipshape. Not duckshape.', 'I see a sail. Ducks manage without.'],
      ['Rather nautical.', 'Something afloat. A boat, I think.', 'Is that a hull or a tummy?', 'Boat-like, with a hint of bath toy.'],
    ],
    face: [
      ['A face. It is looking right at me.', 'That is somebody. Not a duck somebody.', 'Hello. You are not a duck.', 'A face. Has it got a beak? It has not.'],
      ['I think something is looking at me.', 'Face-like. A bit unsettling.', 'Is that a nose? Ducks prefer a beak.', 'A portrait, possibly. Of whom?'],
    ],
    mess: [
      ['That is a heap. A sincere heap.', 'I see scraps. Only scraps.', 'Abstract. The gallery may like it.', 'This is what my desk looks like.'],
      ['Early days.', 'Something is happening. I cannot say what.', 'Promising litter.', 'I am withholding judgement. Barely.'],
    ],
  };
  const EXTRA = {
    empty: ['Nothing on the mat. I can wait.', 'An empty mat. Bold opening.', 'Show me something. Anything.'],
    hold: ['Hold it there...', 'Now that is a duck. Do not touch it.', 'Yes. Duck. Put the scissors down.', 'Yes... yes... steady.'],
    pass: ['QUACK. That is a duck.', 'QUACK. I am rarely this pleased.', 'QUACK. Frame it.', 'QUACK. Splendid bird.'],
    stray: ['Is that bit over there part of it?', 'One scrap has wandered off. Is it meant to?', 'I keep looking at that lonely piece.'],
    near: ['So nearly a duck. One nudge.', 'Tremendously close. Fiddle with it.', 'I can almost hear it quack.'],
    over: ['Time. Pencils down. Scraps down.', 'That is your lot.'],
  };

  // ===== THE QUACKOMETER =====
  const NS = 'http://www.w3.org/2000/svg';
  const svg = (parent, tag, attrs) => {
    const e = document.createElementNS(NS, tag);
    for (const k in attrs) e.setAttribute(k, attrs[k]);
    parent.appendChild(e);
    return e;
  };
  const dial = $('dial');
  const onArc = (v, r) => [120 - Math.cos(v * Math.PI) * r, 140 - Math.sin(v * Math.PI) * r];
  const arcPath = (a, b, r) => 'M' + onArc(a, r) + 'A' + r + ' ' + r + ' 0 0 1 ' + onArc(b, r);
  svg(dial, 'path', { d: arcPath(0, 1, 86) + 'L206 148L34 148Z', fill: '#fbf5e6', stroke: '#2b1710', 'stroke-width': 3, 'stroke-linejoin': 'round' });
  const zone = svg(dial, 'path', { fill: 'none', stroke: '#2f8a55', 'stroke-width': 17 });
  for (let i = 1; i < 10; i++) svg(dial, 'path', { d: 'M' + onArc(i / 10, 84) + 'L' + onArc(i / 10, i === 5 ? 68 : 75), stroke: '#2b1710', 'stroke-width': 2 });
  const label = (x, y, text, size, anchor) => {
    const t = svg(dial, 'text', { x, y, 'font-size': size, 'font-weight': 800, 'text-anchor': anchor, fill: '#2b1710', 'font-family': 'Trebuchet MS, sans-serif' });
    t.textContent = text;
    return t;
  };
  label(34, 176, 'NO', 18, 'start');
  label(208, 176, 'DUCK', 18, 'end');
  const pct = label(120, 176, '0%', 18, 'middle');
  const ringBg = svg(dial, 'circle', { cx: 120, cy: 140, r: 15, fill: 'none', stroke: '#d9cdb0', 'stroke-width': 6 });
  const ring = svg(dial, 'circle', { cx: 120, cy: 140, r: 15, fill: 'none', stroke: '#2f8a55', 'stroke-width': 6, 'stroke-dasharray': '0 95', transform: 'rotate(-90 120 140)' });
  const needleEl = svg(dial, 'path', { d: 'M120 140L44 140', stroke: '#a92f22', 'stroke-width': 4.5, 'stroke-linecap': 'round' });
  svg(dial, 'circle', { cx: 120, cy: 140, r: 8, fill: '#2b1710' });
  const eyes = [88, 152].map(x => {
    const white = svg(dial, 'circle', { cx: x, cy: 29, r: 24, fill: '#fff', stroke: '#2b1710', 'stroke-width': 3.5 });
    const pupil = svg(dial, 'circle', { cx: x, cy: 34, r: 10, fill: '#2b1710' });
    const glint = svg(dial, 'circle', { cx: x, cy: 30, r: 3, fill: '#fff' });
    const lid = svg(dial, 'path', { fill: '#d3a566', stroke: '#2b1710', 'stroke-width': 3.5, 'stroke-linejoin': 'round', display: 'none' });
    lid.setAttribute('d', 'M' + (x - 24) + ' 29a24 24 0 1 0 48 0a24 24 0 1 0 -48 0M' + (x - 24) + ' 31q24 9 48 0');
    return { x, y: 29, white, pupil, glint, lid, px: 0, py: 5, vx: 0, vy: 0 };
  });
  for (const eye of eyes) dial.appendChild(eye.lid);
  dial.setAttribute('viewBox', '0 0 240 180');

  // ===== SHELL: state and layout =====
  const table = $('table'), play = $('play'), tg = table.getContext('2d'), pg = play.getContext('2d');
  let W = 0, H = 0, dpr = 1, L = null;
  let state = null, items = [], cycle = [], selected = null, drag = null, twist = null, handle = null;
  let order = { types: [] }, ordered = { met: true, parts: [] }, lastTypes = [], marks = [], adrift = null;
  let needle = 0, reading = null, onCount = 0, dirty = true, lastLook = 0, lookCost = 0;
  let friends = null; // the record and our part in it, while playing with friends
  let paused = false, screen = 'start', sequence = null, peak = null, firstGuess = null, shots = [];
  let now = 0, lastTick = 99, blinkAt = 3, dealSeed = (Date.now() & 0xffffff) || 1;
  const say = { text: '', key: '', at: -9, liveAt: -9, pending: null, turn: 0 };

  const matToScreen = (x, y) => [L.mat.x + x * L.k, L.mat.y + y * L.k];
  const onMat = (sx, sy) => sx >= L.mat.x && sx <= L.mat.x + L.mat.s && sy >= L.mat.y && sy <= L.mat.y + L.mat.s;

  function computeLayout() {
    const app = $('app').getBoundingClientRect();
    const X = app.left, Y = app.top, w = app.width, h = app.height, p = 8;
    const rect = (x, y, rw, rh) => ({ x: X + x, y: Y + y, w: rw, h: rh });
    let l;
    const names = friends ? friends.game.seats || (friends.room && friends.room.seats) || 2 : 0;
    if (w / h >= 1.12 && h >= 560) {
      const bar = 60, toolH = 56;
      const s = Math.min(h - bar - toolH - 10, w - 2 * Math.max(250, w * 0.21));
      const mx = (w - s) / 2, side = mx - 26;
      const qw = Math.min(side, 380), qh = Math.min(qw * 1.04 + 40, h * 0.54);
      const qx = w - side / 2 - qw / 2 - 8;
      l = {
        mat: { x: X + mx, y: Y + bar + 4, s },
        hud: rect(10, 8, w - 20, 48),
        quack: rect(qx, bar + 4, qw, qh),
        tools: rect(mx, bar + s + 12, s, 48),
        trays: [rect(10, bar + 4, side, h - bar - 12), rect(w - side - 10, bar + qh + 18, side, h - bar - qh - 26)],
        col: false,
      };
    } else if (w / h >= 1.12) {
      const s = h - 2 * p - 4, tw = 54;
      const rest = w - s - tw - 5 * p;
      const left = Math.floor(rest * 0.46), right = rest - left;
      const mx = left + 2 * p + tw;
      const qh = Math.min(right * 1.2, h * 0.7);
      const hudH = 104 + (names ? names * 20 + 8 : 0);
      l = {
        mat: { x: X + mx, y: Y + p + 2, s },
        hud: rect(p, p, left, hudH),
        quack: rect(w - right - p, p, right, qh),
        tools: rect(left + p + 2, p, tw - 4, h - 2 * p),
        trays: [rect(p, hudH + p, left, h - hudH - 2 * p), rect(w - right - p, qh + 2 * p, right, h - qh - 3 * p)],
        col: true,
      };
    } else {
      const bar = names ? 92 : 60, toolH = 56;
      const qh = clamp(h * 0.19, 134, 250);
      const s = Math.min(w - 12, h - bar - qh - toolH - clamp(h * 0.23, 150, 300));
      const mx = (w - s) / 2;
      const top = bar + qh + 10;
      const ty = top + s + 8 + toolH;
      const qw = Math.min(w - 16, 560);
      l = {
        mat: { x: X + mx, y: Y + top, s },
        hud: rect(8, 8, w - 16, bar - 12),
        quack: rect((w - qw) / 2, bar, qw, qh),
        tools: rect(4, top + s + 8, w - 8, 48),
        trays: [rect(6, ty, w - 12, h - ty - 4)],
        col: false,
      };
    }
    l.k = l.mat.s / 600;
    return l;
  }
  const place = (el, r) => Object.assign(el.style, { left: (r.x - L.app.x) + 'px', top: (r.y - L.app.y) + 'px', width: r.w + 'px', height: r.h + 'px' });

  function layoutAll() {
    W = window.innerWidth;
    H = window.innerHeight;
    dpr = Math.min(2, window.devicePixelRatio || 1);
    L = computeLayout();
    const a = $('app').getBoundingClientRect();
    L.app = { x: a.left, y: a.top };
    for (const c of [table, play]) {
      c.width = Math.round(W * dpr);
      c.height = Math.round(H * dpr);
      c.style.width = W + 'px';
      c.style.height = H + 'px';
    }
    tg.setTransform(dpr, 0, 0, dpr, 0, 0);
    paintTable(tg, W, H, L);
    place($('hud'), L.hud);
    place($('quack'), L.quack);
    place($('tools'), L.tools);
    place($('waiting'), L.col ? { x: L.mat.x, y: L.mat.y + L.mat.s - 112, w: L.mat.s, h: 108 } : L.tools);
    place($('hint'), L.col ? { x: L.tools.x, y: L.tools.y, w: 0, h: 0 } : L.tools);
    $('tools').classList.toggle('col', L.col);
    $('hud').classList.toggle('col', L.col);
    sizeQuack();
    for (const it of items) it.sprite = null;
    packTray();
    for (const it of items) { const t = home(it); it.px = t[0]; it.py = t[1]; it.ds = t[2]; }
    dirty = true;
  }

  // Finds a place beside the mat for every scrap, at true size if it will fit.
  function packTray() {
    const boxes = items.map(it => {
      const c = Math.cos(it.angle), s = Math.sin(it.angle);
      const pts = it.scrap.points.map(p => [(it.flipped ? -p[0] : p[0]) * c - p[1] * s, (it.flipped ? -p[0] : p[0]) * s + p[1] * c]);
      const xs = pts.map(p => p[0]), ys = pts.map(p => p[1]);
      return { it, x0: Math.min(...xs), y0: Math.min(...ys), w: Math.max(...xs) - Math.min(...xs), h: Math.max(...ys) - Math.min(...ys) };
    }).sort((a, b) => b.w * b.h - a.w * a.h);
    for (let s = 1; ; s -= 0.04) {
      const last = s < 0.2;
      const used = L.trays.map(() => []);
      let ok = true;
      for (const b of boxes) {
        const w = Math.max(30, b.w * L.k * s) + 8, h = Math.max(30, b.h * L.k * s) + 8;
        const by = L.trays.map((t, i) => i).sort((i, j) =>
          used[i].reduce((n, r) => n + r.w * r.h, 0) / (L.trays[i].w * L.trays[i].h) - used[j].reduce((n, r) => n + r.w * r.h, 0) / (L.trays[j].w * L.trays[j].h));
        let found = null;
        for (const i of by) {
          const t = L.trays[i];
          for (let y = 0; !found && y + h <= t.h; y += 6) {
            for (let x = 0; x + w <= t.w; x += 6) {
              if (used[i].every(r => x >= r.x + r.w || x + w <= r.x || y >= r.y + r.h || y + h <= r.y)) { found = { i, x, y, w, h, b }; break; }
            }
          }
          if (found) break;
        }
        if (!found) { ok = false; break; }
        used[found.i].push(found);
      }
      if (!ok && !last) continue;
      used.forEach((list, i) => {
        if (!list.length) return;
        const t = L.trays[i];
        const dx = (t.w - Math.max(...list.map(r => r.x + r.w))) / 2, dy = (t.h - Math.max(...list.map(r => r.y + r.h))) / 2;
        for (const r of list) {
          const b = r.b;
          b.it.slot = [t.x + r.x + dx + r.w / 2 - (b.x0 + b.w / 2) * L.k * s, t.y + r.y + dy + r.h / 2 - (b.y0 + b.h / 2) * L.k * s, s];
        }
      });
      if (!ok) boxes.forEach((b, i) => { if (!b.it.slot) b.it.slot = [L.trays[0].x + 30 + i * 30, L.trays[0].y + 30, s]; });
      return;
    }
  }
  const home = it => it.on ? [...matToScreen(it.x, it.y), 1] : it.slot;

  function deal(round, types = []) {
    dealSeed = (dealSeed * 48271) % 2147483647;
    const dealt = Rules.deal(Scraps, round, types, dealSeed), scraps = dealt.scraps;
    order = dealt.order;
    ordered = { met: !types.length, parts: [] };
    const r = Scraps.rng(dealSeed ^ 0x5f5f);
    items = scraps.map((scrap, i) => ({
      scrap, x: 300, y: 300, on: false, angle: (r() - 0.5) * 0.7, flipped: false, turnTo: 0, lift: 0, flop: 0, tilt: 0, tiltV: 0,
      sprite: null, slot: null, wait: i * 0.06, px: 0, py: 0, ds: 1,
    }));
    for (const it of items) it.turnTo = it.angle;
    cycle = items.slice();
    selected = drag = twist = handle = null;
    packTray();
    for (const it of items) { it.px = L.mat.x + L.mat.s / 2; it.py = L.mat.y - L.mat.s * 0.2; it.ds = it.slot[2] * 0.6; }
    needle = 0;
    reading = null;
    peak = null;
    firstGuess = null;
    lastTick = 99;
    dirty = true;
  }

  const layoutNow = () => items.filter(it => it.on).map(it => ({ scrap: it.scrap, x: it.x, y: it.y, angle: it.angle, flipped: it.flipped }));

  // ===== SHELL: judging and remarks =====
  function look() {
    const lay = layoutNow();
    onCount = lay.length;
    ordered = order.types.length ? Rules.orderState(order, lay) : { met: true, parts: [] };
    showSlip();
    adrift = drag ? null : Rules.stray(lay);
    const t0 = performance.now();
    reading = lay.length ? Judge.look(lay) : null;
    lookCost = performance.now() - t0;
    if (reading && lay.length >= 2 && !drag && !firstGuess && reading.top !== 'mess') firstGuess = reading.top;
  }
  function speak(key, list, urgent) {
    if (!urgent && (now - say.at < CONFIG.sayEvery)) return;
    say.key = key;
    say.at = now;
    let text = list[say.turn++ % list.length];
    if (text === say.text) text = list[say.turn++ % list.length];
    say.text = text;
    $('sayText').textContent = text;
    say.pending = text;
  }
  function remark() {
    if (state && state.phase === 'playing') {
      let key, list, hum = null;
      if (!reading) { key = 'empty'; list = EXTRA.empty; }
      else if (needle >= state.pass && !ordered.met) {
        const type = ordered.parts.find(p => !p.met).type;
        key = 'but-' + type;
        list = [BUT[type]()];
      } else if (needle >= state.pass) { key = 'hold'; list = EXTRA.hold; }
      else if (adrift && needle < state.pass - 0.1) { key = 'stray'; list = EXTRA.stray; }
      else if (reading.top === 'duck' && needle >= state.pass - 0.1) { key = 'near'; list = EXTRA.near; }
      else {
        const sure = (reading.scores[reading.top] || 0) >= CONFIG.sureAt;
        key = reading.top + (sure ? '+' : '-');
        list = (SAYS[reading.top] || SAYS.mess)[sure ? 0 : 1];
        if (reading.top !== 'mess') hum = reading.top === 'duck';
      }
      // A remark that still holds stays put for a while before the next of its kind.
      if (key !== say.key || now - say.at > 6) {
        const before = say.at;
        speak(key, list);
        if (before !== say.at && hum !== null) Sound.hum(hum);
      }
    }
    if (say.pending && now - say.liveAt >= CONFIG.liveEvery) {
      $('live').textContent = 'Quackometer: ' + say.pending + ' ' + Math.round(needle * 100) + ' per cent duck.';
      say.pending = null;
      say.liveAt = now;
    }
  }

  // ===== SHELL: the order slip =====
  const NUMBER = ['no', 'one', 'two', 'three', 'four', 'five', 'six', 'seven'];
  const ASK = {
    atleast: () => 'At least ' + order.n + ' scraps',
    exactly3: () => 'Exactly three scraps',
    must: () => 'Use the pinned one',
    tiny: () => 'Tiny: in the ring',
    enormous: () => 'Enormous: both lines',
    without: () => 'Not the crossed one',
  };
  const BUT = {
    atleast: () => 'A duck, yes. But I asked for ' + NUMBER[order.n] + ' scraps.',
    exactly3: () => 'A duck, yes. But I asked for exactly three.',
    must: () => 'A duck, yes. But where is my pinned scrap?',
    tiny: () => 'A duck, yes. But it has strayed out of my ring.',
    enormous: () => 'A duck, yes. But it must touch both lines.',
    without: () => 'A duck, yes. But that one was crossed out.',
  };
  const progress = p => p.type === 'must' ? (p.met ? '' : 'not yet')
    : p.type === 'without' ? (p.met ? '' : 'take it off')
      : p.type === 'tiny' ? (p.met || !p.want ? '' : (p.want - p.have) + ' outside')
        : p.have + ' of ' + p.want;
  function showSlip() {
    const slip = $('slip');
    const rows = order.types.map((type, i) => {
      const p = ordered.parts[i] || { type, met: false, have: 0, want: type === 'atleast' ? order.n : type === 'exactly3' ? 3 : type === 'enormous' ? 2 : 0 };
      return [ASK[type](), onCount || type === 'atleast' || type === 'exactly3' || type === 'enormous' ? progress(p) : '', p.met];
    });
    const key = JSON.stringify(rows);
    if (slip.dataset.key === key) return;
    slip.dataset.key = key;
    slip.textContent = '';
    for (const [text, have, met] of rows) {
      const row = document.createElement('p');
      row.className = met ? 'met' : '';
      for (const [tag, words] of [['span', text], ['b', have]]) {
        const e = document.createElement(tag);
        e.textContent = words;
        row.appendChild(e);
      }
      if (met) row.lastChild.setAttribute('aria-label', 'done');
      slip.appendChild(row);
    }
  }
  // The dial gives up room to the slip, so it is measured again whenever the slip comes or goes.
  function sizeQuack() {
    const q = $('quack'), row = L.quack.w / L.quack.h > 1.75, slip = order.types.length;
    q.classList.toggle('row', row);
    q.classList.toggle('small', L.quack.h < 190 || (L.quack.w < 420 && L.quack.h < 300));
    q.classList.toggle('big', L.quack.w >= 340 && L.quack.h >= 330);
    let dw;
    if (row) dw = Math.min((L.quack.h - 20) * 240 / 180, L.quack.w * (slip ? 0.44 : 0.52));
    else dw = Math.min(L.quack.w - 24, (L.quack.h - (L.col ? 52 : Math.max(62, L.quack.h * 0.3)) - 28 - slip * 26) * 240 / 180);
    dial.style.width = dw + 'px';
    dial.style.height = dw * 180 / 240 + 'px';
  }

  // ===== SHELL: scraps under the pointer =====
  function localPoint(it, x, y) {
    const k = L.k * it.ds, dx = (x - it.px) / k, dy = (y - it.py) / k, c = Math.cos(it.angle), s = Math.sin(it.angle);
    const lx = dx * c + dy * s;
    return [it.flipped ? -lx : lx, -dx * s + dy * c];
  }
  function outlineDistance(pts, x, y) {
    let inside = false, best = Infinity;
    for (let i = 0, j = pts.length - 1; i < pts.length; j = i++) {
      const a = pts[i], b = pts[j];
      if ((a[1] > y) !== (b[1] > y) && x < (b[0] - a[0]) * (y - a[1]) / (b[1] - a[1]) + a[0]) inside = !inside;
      const vx = b[0] - a[0], vy = b[1] - a[1], t = clamp(((x - a[0]) * vx + (y - a[1]) * vy) / (vx * vx + vy * vy || 1), 0, 1);
      best = Math.min(best, Math.hypot(x - a[0] - vx * t, y - a[1] - vy * t));
    }
    return inside ? 0 : best;
  }
  const radiusOf = it => Math.max(...it.scrap.points.map(p => Math.hypot(p[0], p[1])));
  function pick(x, y, touch) {
    let near = null;
    for (let i = items.length - 1; i >= 0; i--) {
      const it = items[i];
      const [lx, ly] = localPoint(it, x, y);
      const d = outlineDistance(it.scrap.points, lx, ly) * L.k * it.ds;
      const tiny = radiusOf(it) * L.k * it.ds < 24;
      if (d === 0) return near && near.tiny ? near.it : it;
      if (d <= (touch && tiny ? CONFIG.grabSlopTouch : CONFIG.grabSlop) && (!near || (tiny && !near.tiny) || d < near.d)) near = { it, d, tiny };
    }
    return near && near.it;
  }
  const overlaps = (a, b) => Math.hypot(a.px - b.px, a.py - b.py) < (radiusOf(a) * a.ds + radiusOf(b) * b.ds) * L.k * 0.75;
  function covered(it) {
    const above = items.slice(items.indexOf(it) + 1).filter(o => o.on);
    if (!above.length || !it.on) return false;
    const c = Math.cos(it.angle), s = Math.sin(it.angle), k = L.k * it.ds;
    return it.scrap.points.concat([[0, 0]]).some(p => {
      const lx = (it.flipped ? -p[0] : p[0]) * 0.85, ly = p[1] * 0.85;
      const x = it.px + (lx * c - ly * s) * k, y = it.py + (lx * s + ly * c) * k;
      return above.some(o => { const q = localPoint(o, x, y); return outlineDistance(o.scrap.points, q[0], q[1]) === 0; });
    });
  }
  function raise(it) { items.splice(items.indexOf(it), 1); items.push(it); }
  function reorder(dir) {
    if (!selected) return;
    const i = items.indexOf(selected);
    let j = i + dir;
    while (j >= 0 && j < items.length && !overlaps(items[j], selected)) j += dir;
    if (j < 0 || j >= items.length) return;
    items.splice(i, 1);
    items.splice(j, 0, selected);
    selected.flop = 0.6;
    Sound.lift(selected.scrap.kind === 'cloth');
    dirty = true;
  }
  function turn(it, by) {
    it.turnTo += by;
    Sound.turn();
  }
  function flip(it) {
    it.flipped = !it.flipped;
    it.flop = 1;
    Sound.lift(it.scrap.kind === 'cloth');
    dirty = true;
  }
  function putAway(it) {
    it.on = false;
    it.flop = 0.7;
    Sound.lift(it.scrap.kind === 'cloth');
    dirty = true;
  }
  const describe = it => colourName(it.scrap.colour) + ' ' + (it.scrap.pattern === 'plain' ? '' : it.scrap.pattern + ' ') + it.scrap.kind +
    (it.on ? ', on the mat' : ', beside the mat');
  const active = () => state && state.phase === 'playing' && !paused && !screen;

  function handlePos() {
    const it = selected, r = radiusOf(it) * L.k * it.ds;
    const d = clamp(r * 0.8 + 22, 40, 150);
    let x = it.px + Math.sin(it.angle) * d, y = it.py - Math.cos(it.angle) * d;
    if (x < 24 || x > W - 24 || y < 24 || y > H - 24) { x = it.px * 2 - x; y = it.py * 2 - y; }
    return [x, y];
  }

  // ===== SHELL: pointer input =====
  const pointers = new Map();
  let lastTap = { it: null, at: 0 };
  const angleOfTwo = (a, b) => Math.atan2(b.y - a.y, b.x - a.x);

  function pointerDown(e) {
    Sound.wake();
    if (screen) return;
    if (state && state.phase === 'passed') { skip(); return; }
    if (!active()) return;
    e.preventDefault();
    if (e.pointerType !== 'mouse') document.body.dataset.touch = '1';
    play.focus({ preventScroll: true, focusVisible: false });
    const p = { x: e.clientX, y: e.clientY, type: e.pointerType };
    pointers.set(e.pointerId, p);
    try { play.setPointerCapture(e.pointerId); } catch (err) { /* synthetic pointers */ }
    if (pointers.size === 2) {
      const target = drag ? drag.it : selected;
      if (target) {
        const [a, b] = [...pointers.values()];
        twist = { it: target, id: e.pointerId, from: angleOfTwo(a, b) };
      }
      return;
    }
    if (pointers.size > 2 || e.button > 0) return;
    if (selected && !selected.wait) {
      const [hx, hy] = handlePos();
      if (Math.hypot(p.x - hx, p.y - hy) <= 24) {
        handle = { it: selected, id: e.pointerId, from: Math.atan2(p.y - selected.py, p.x - selected.px) };
        return;
      }
    }
    const it = pick(p.x, p.y, e.pointerType === 'touch');
    selected = it;
    if (!it) return;
    const k = L.k * it.ds;
    drag = {
      it, id: e.pointerId, ox: (p.x - it.px) / k, oy: (p.y - it.py) / k, sx: p.x, sy: p.y, moved: false, t: performance.now(),
      lastX: p.x, lastT: performance.now(), vx: 0,
    };
    Sound.lift(it.scrap.kind === 'cloth');
  }
  function startMoving() {
    drag.moved = true;
    const it = drag.it;
    // A piece that has been tucked underneath stays tucked; anything else comes up on top.
    if (!covered(it)) raise(it);
    it.wait = 0;
  }
  function pointerMove(e) {
    const p = pointers.get(e.pointerId);
    if (!p) {
      if (e.pointerType === 'mouse' && active()) {
        const onHandle = selected && Math.hypot(e.clientX - handlePos()[0], e.clientY - handlePos()[1]) <= 24;
        play.style.cursor = onHandle || pick(e.clientX, e.clientY) ? 'grab' : 'default';
      }
      return;
    }
    p.x = e.clientX;
    p.y = e.clientY;
    if (!active()) return;
    if (twist && pointers.size >= 2) {
      const [a, b] = [...pointers.values()];
      const ang = angleOfTwo(a, b);
      let d = Math.atan2(Math.sin(ang - twist.from), Math.cos(ang - twist.from));
      twist.from = ang;
      twist.it.turnTo += d;
      twist.it.angle += d;
      dirty = true;
    }
    if (handle && handle.id === e.pointerId) {
      const it = handle.it, ang = Math.atan2(p.y - it.py, p.x - it.px);
      const d = Math.atan2(Math.sin(ang - handle.from), Math.cos(ang - handle.from));
      handle.from = ang;
      it.turnTo += d;
      it.angle += d;
      dirty = true;
    }
    if (drag && drag.id === e.pointerId) {
      if (!drag.moved && Math.hypot(p.x - drag.sx, p.y - drag.sy) > (p.type === 'mouse' ? 3 : 7)) startMoving();
      if (drag.moved) {
        const t = performance.now(), dt = Math.max(8, t - drag.lastT);
        drag.vx = drag.vx * 0.6 + (p.x - drag.lastX) / dt * 1000 * 0.4;
        drag.lastX = p.x;
        drag.lastT = t;
        follow();
      }
    }
  }
  // Keeps the held scrap under the finger, even while it is still growing to full size.
  function follow() {
    const it = drag.it, p = pointers.get(drag.id), k = L.k * it.ds;
    it.px = clamp(p.x - drag.ox * k, 6, W - 6);
    it.py = clamp(p.y - drag.oy * k, 6, H - 6);
    const on = onMat(it.px, it.py);
    const x = (it.px - L.mat.x) / L.k, y = (it.py - L.mat.y) / L.k;
    if (on !== it.on || x !== it.x || y !== it.y) dirty = true;
    it.on = on;
    if (on) { it.x = x; it.y = y; }
  }
  function pointerUp(e) {
    if (!pointers.delete(e.pointerId)) return;
    if (twist && (pointers.size < 2)) twist = null;
    if (handle && handle.id === e.pointerId) handle = null;
    if (!drag || drag.id !== e.pointerId) return;
    const it = drag.it, t = performance.now();
    if (drag.moved) {
      it.flop = 1;
      Sound.drop(it.scrap.kind === 'cloth');
    } else if (e.type === 'pointerup' && t - drag.t < 350) {
      if (lastTap.it === it && t - lastTap.at < 380) { flip(it); lastTap.it = null; }
      else lastTap = { it, at: t };
    }
    drag = null;
    dirty = true;
  }
  play.addEventListener('pointerdown', pointerDown);
  play.addEventListener('pointermove', pointerMove);
  play.addEventListener('pointerup', pointerUp);
  play.addEventListener('pointercancel', pointerUp);
  play.addEventListener('lostpointercapture', pointerUp);
  play.addEventListener('contextmenu', e => e.preventDefault());
  play.addEventListener('wheel', e => {
    e.preventDefault();
    if (!active()) return;
    const it = drag ? drag.it : pick(e.clientX, e.clientY) || selected;
    if (!it) return;
    selected = it;
    const px = e.deltaY * (e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 300 : 1) || e.deltaX;
    turn(it, clamp(px, -240, 240) * CONFIG.wheelTurn * (e.shiftKey ? 0.25 : 1));
  }, { passive: false });
  document.addEventListener('touchmove', e => { if (e.target === play) e.preventDefault(); }, { passive: false });

  // ===== SHELL: keys =====
  const overlay = () => screen ? $(screen) : null;
  document.addEventListener('keydown', e => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    Sound.wake();
    const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (key === 'm') { toggleMute(); return; }
    const box = overlay();
    if (box) {
      if (key === 'Escape' && screen === 'pause') resume();
      if (key === 'Escape' && screen === 'leave') stay();
      if (key === 'Tab') {
        const f = [...box.querySelectorAll('button:not([hidden])')], i = f.indexOf(document.activeElement);
        e.preventDefault();
        if (f.length) f[(i + (e.shiftKey ? -1 : 1) + f.length) % f.length].focus();
      }
      return;
    }
    if (key === 'Escape') { if (friends) askLeave(); else pause(); return; }
    if (state && state.phase === 'passed' && (key === 'Enter' || key === ' ')) { skip(); e.preventDefault(); return; }
    if (!active()) return;
    if (key === 'Tab' && document.activeElement === play) {
      const i = cycle.indexOf(selected);
      const j = i < 0 ? (e.shiftKey ? cycle.length - 1 : 0) : i + (e.shiftKey ? -1 : 1);
      // Past either end, let focus travel on to the buttons.
      if (j < 0 || j >= cycle.length) { selected = null; return; }
      e.preventDefault();
      selected = cycle[j];
      const mark = selected.scrap.id === order.must ? ', pinned' : selected.scrap.id === order.without ? ', crossed out' : '';
      $('live2').textContent = 'Scrap ' + (j + 1) + ' of ' + cycle.length + ': ' + describe(selected) + mark;
      return;
    }
    const it = selected;
    if (!it) return;
    const arrows = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    if (arrows[key]) {
      e.preventDefault();
      if (!it.on) {
        it.on = true;
        it.x = 300;
        it.y = 300;
        raise(it);
        it.flop = 1;
      } else {
        const step = e.shiftKey ? 1 : CONFIG.keyMove;
        it.x = clamp(it.x + arrows[key][0] * step, 0, 600);
        it.y = clamp(it.y + arrows[key][1] * step, 0, 600);
      }
      it.wait = 0;
      dirty = true;
    } else if (key === 'q' || key === 'e') {
      turn(it, (key === 'q' ? -1 : 1) * (e.shiftKey ? 1 : CONFIG.keyTurn) * Math.PI / 180);
    } else if (key === 'f') flip(it);
    else if (key === ']') reorder(1);
    else if (key === '[') reorder(-1);
    else if (key === 'Delete' || key === 'Backspace') { e.preventDefault(); putAway(it); }
  });

  // ===== SHELL: screens and the run of play =====
  function show(name) {
    screen = name;
    for (const id of ['start', 'pause', 'gallery', 'card', 'leave']) $(id).hidden = id !== name;
    const playing = name !== 'start';
    $('hud').hidden = $('quack').hidden = !playing;
    if (name) {
      $('tools').hidden = $('hint').hidden = true;
      const b = $(name).querySelector('button.main:not([hidden])') || $(name).querySelector('button:not([hidden])');
      b.focus({ preventScroll: true });
      $(name).scrollTop = 0;
    } else play.focus({ preventScroll: true, focusVisible: false });
  }
  function hudButtons() {
    const just = state.mode === 'just';
    $('bNew').hidden = $('bSnap').hidden = $('bDone').hidden = !just;
    $('bPause').hidden = !!friends;
    $('bLeave').hidden = $('mates').hidden = !friends;
    $('clock').hidden = just;
    $('pile').hidden = just && L.col;
  }
  function start(mode) {
    Sound.wake();
    state = Rules.create(mode);
    shots = [];
    marks = [];
    lastTypes = [];
    paused = false;
    sequence = null;
    pointers.clear();
    $('pile').textContent = '';
    hudButtons();
    show(null);
    newRound();
  }
  function newRound() {
    sequence = null;
    pointers.clear();
    const types = state.mode === 'just' ? [] : Rules.chooseOrder(state.round, lastTypes, Scraps.rng(dealSeed ^ 0x3c3c));
    lastTypes = types;
    table_(types);
  }
  function table_(types) {
    if (state.mode !== 'just') state.pass = Rules.passFor(state.round, types);
    deal(state.mode === 'just' ? 1 + (state.round % 6) : state.round, types);
    onCount = 0;
    $('slip').hidden = !types.length;
    $('slip').dataset.key = '';
    showSlip();
    sizeQuack();
    zone.setAttribute('d', arcPath(state.pass, 1, 76));
    Sound.deal();
    say.key = '';
    speak('empty', EXTRA.empty, true);
    $('round').textContent = 'Round ' + state.round;
    $('live2').textContent = (state.mode === 'just' ? 'Just Ducks. ' : 'Round ' + state.round + '. ' + state.timeLeft + ' seconds, ' + Math.round(state.pass * 100) + ' per cent needed. ') + items.length + ' scraps dealt.' + (types.length ? ' Order: ' + types.map(t => ASK[t]()).join('. ') + '.' : '');
  }
  function pause() {
    if (friends || !state || screen || state.phase === 'over') return;
    paused = true;
    for (const id of [...pointers.keys()]) pointerUp({ pointerId: id, type: 'pointercancel' });
    show('pause');
  }
  function resume() {
    paused = false;
    show(null);
  }
  function quit() {
    state = null;
    paused = false;
    sequence = null;
    deal(1);
    showBest();
    show('start');
  }
  function toggleMute() {
    Sound.toggle();
    $('bMute').setAttribute('aria-pressed', String(Sound.muted));
    $('waves').setAttribute('d', Sound.muted ? 'M16 9l6 6M22 9l-6 6' : 'M16 9q2.5 3 0 6M19 6.5q4.5 5.5 0 11');
  }

  // Draws a mat and its scraps on to a canvas of their own.
  function photograph(list, size) {
    const c = document.createElement('canvas');
    c.width = c.height = size;
    const g = c.getContext('2d');
    const pts = list.flatMap(p => p.scrap.points.map(q => {
      const lx = p.flipped ? -q[0] : q[0], co = Math.cos(p.angle), si = Math.sin(p.angle);
      return [p.x + lx * co - q[1] * si, p.y + lx * si + q[1] * co];
    }));
    const xs = pts.map(p => p[0]), ys = pts.map(p => p[1]);
    const side = clamp(Math.max(Math.max(...xs) - Math.min(...xs), Math.max(...ys) - Math.min(...ys)) * 1.22, 260, 700);
    const x0 = (Math.min(...xs) + Math.max(...xs) - side) / 2, y0 = (Math.min(...ys) + Math.max(...ys) - side) / 2;
    const k = size / side;
    g.fillStyle = CONFIG.matColour;
    g.fillRect(0, 0, size, size);
    paintMat(g, -x0 * k, -y0 * k, 600 * k);
    for (const p of list) drawSprite(g, paintScrap(p.scrap, k), (p.x - x0) * k, (p.y - y0) * k, p.angle, p.flipped, k, k, 4 * k);
    return c;
  }
  function drawSprite(g, sp, x, y, angle, flipped, kx, ky, drop) {
    g.save();
    g.translate(x + drop * 0.7, y + drop);
    g.rotate(angle);
    g.scale(flipped ? -kx : kx, ky);
    g.drawImage(sp.shadow, sp.x0, sp.y0, sp.w, sp.h);
    g.restore();
    g.save();
    g.translate(x, y);
    g.rotate(angle);
    g.scale(flipped ? -kx : kx, ky);
    g.drawImage(sp.art, sp.x0, sp.y0, sp.w, sp.h);
    g.restore();
  }
  function takeShot(certainty, pts) {
    const list = layoutNow();
    const shot = { extra: sequence && sequence.extra, canvas: photograph(list, 600), certainty, points: pts, first: firstGuess || (reading && reading.top) || 'duck', round: state.round, near: false };
    shots.push(shot);
    return shot;
  }
  function addToPile(shot) {
    const mini = document.createElement('canvas');
    mini.width = mini.height = 72;
    mini.getContext('2d').drawImage(shot.canvas, 0, 0, 72, 72);
    const n = $('pile').childElementCount;
    mini.style.transform = 'rotate(' + [-8, 6, -2, 10][n % 4] + 'deg)';
    $('pile').appendChild(mini);
    if ($('pile').childElementCount > 4) $('pile').firstChild.remove();
  }
  function flyToPile(shot) {
    const c = document.createElement('canvas');
    const s = L.mat.s;
    c.width = c.height = 300;
    c.getContext('2d').drawImage(shot.canvas, 0, 0, 300, 300);
    c.className = 'fly';
    Object.assign(c.style, { left: L.mat.x + 'px', top: L.mat.y + 'px', width: s + 'px', height: s + 'px' });
    document.body.appendChild(c);
    const to = $('pile').getBoundingClientRect();
    const tx = to.width ? to.left + 6 : W - 60, ty = to.width ? to.top + 2 : 8;
    c.getBoundingClientRect();
    c.style.transform = 'translate(' + (tx - L.mat.x) + 'px,' + (ty - L.mat.y) + 'px) scale(' + 36 / s + ') rotate(-8deg)';
    setTimeout(() => { c.remove(); addToPile(shot); }, calm.matches ? 120 : 580);
  }
  function flashScreen() {
    if (calm.matches) return;
    const f = $('flash');
    f.classList.remove('go');
    f.getBoundingClientRect();
    f.classList.add('go');
  }
  function passed() {
    const certainty = reading ? reading.duck : needle;
    const mark = Rules.silhouette(layoutNow());
    const fresh = Rules.novelty(mark, marks);
    marks.push(mark);
    const pts = Rules.award(state, certainty, order.types.length, fresh.points);
    for (const id of [...pointers.keys()]) pointerUp({ pointerId: id, type: 'pointercancel' });
    selected = null;
    for (const it of items) it.turnTo = it.angle;
    // Stamp whichever side of the picture the duck has left freest.
    const list = layoutNow();
    const ys = list.flatMap(p => p.scrap.points.map(q => p.y + Math.sin(p.angle) * (p.flipped ? -q[0] : q[0]) + Math.cos(p.angle) * q[1]));
    const at = [0.66, 600 - Math.max(...ys) >= Math.min(...ys) ? 0.88 : 0.13];
    sequence = { kind: 'pass', t: 0, done: {}, certainty, points: pts, at };
    if (friends) friends.duck();
    Sound.quack();
    const verdict = fresh.likeness === null ? '' : fresh.likeness >= CONFIG.sameLikeness ? ' That one again?' : fresh.likeness <= CONFIG.newLikeness + 0.15 ? ' Now that is new.' : '';
    speak('pass', verdict ? EXTRA.pass.map(t => t.split('. ')[0] + '.' + verdict) : EXTRA.pass, true);
    sequence.extra = [order.types.length ? (order.types.length > 1 ? 'Orders met' : 'Order met') : '', fresh.points ? '+' + fresh.points + ' for originality' : ''].filter(Boolean).join(', ');
    $('live2').textContent = 'Quack! A duck, ' + Math.round(certainty * 100) + ' per cent. ' + pts + ' points. ' + say.text + ' ' + sequence.extra;
  }
  function skip() {
    if (!friends && sequence && sequence.kind === 'pass' && sequence.t > 0.6) {
      if (!sequence.done.snap) snapPass();
      Rules.next(state);
      newRound();
    }
  }
  function snapPass() {
    sequence.done.snap = true;
    sequence.shot = takeShot(sequence.certainty, sequence.points);
    Sound.shutter();
    flashScreen();
  }
  function timeUp() {
    for (const id of [...pointers.keys()]) pointerUp({ pointerId: id, type: 'pointercancel' });
    selected = null;
    sequence = { kind: 'over', t: 0, done: {} };
    Sound.over();
    speak('over', EXTRA.over, true);
    $('live2').textContent = 'Time!';
  }
  function photographNow() {
    if (!active() || state.mode !== 'just') return;
    if (drag) return;
    look();
    if (!onCount) { speak('empty', ['There is nothing to photograph yet.'], true); return; }
    const certainty = reading.duck;
    const shot = takeShot(certainty, null);
    shot.round = shots.length;
    Sound.shutter();
    flashScreen();
    flyToPile(shot);
    $('live2').textContent = 'Photographed: ' + Math.round(certainty * 100) + ' per cent duck.';
  }
  function showBest() {
    const best = Number(store.get('best')) || 0;
    $('bestLine').hidden = !best;
    $('bestLine').textContent = 'Best score: ' + best;
  }
  function savePng(shot, n) {
    const c = document.createElement('canvas');
    c.width = 660;
    c.height = 760;
    const g = c.getContext('2d');
    g.fillStyle = '#fff';
    g.fillRect(0, 0, 660, 760);
    g.drawImage(shot.canvas, 30, 30, 600, 600);
    g.fillStyle = '#2b1710';
    g.textAlign = 'center';
    g.font = 'bold 40px "Courier New", monospace';
    g.fillText(Math.round(shot.certainty * 100) + '% duck', 330, 690);
    g.font = '24px "Courier New", monospace';
    g.fillText('At first: ' + shot.first, 330, 730);
    c.toBlob(blob => {
      if (!blob) return;
      const a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = 'duckface-duck-' + n + '.png';
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(a.href), 4000);
    }, 'image/png');
  }
  function gallery() {
    const just = state.mode === 'just';
    const list = $('shots');
    list.textContent = '';
    const all = shots.slice();
    let miss = null;
    if (!just && peak) {
      miss = { canvas: photograph(peak.list, 600), certainty: Rules.warmth(peak.duck, state.pass), first: firstGuess || peak.top, near: true };
      all.push(miss);
    }
    all.forEach((shot, i) => {
      const card = document.createElement('div');
      card.className = 'shot' + (shot.near ? ' near' : '');
      const view = document.createElement('canvas');
      view.width = view.height = 388;
      view.getContext('2d').drawImage(shot.canvas, 0, 0, 388, 388);
      view.setAttribute('role', 'img');
      view.setAttribute('aria-label', shot.near ? 'The one that nearly was' : 'Duck ' + (i + 1));
      card.appendChild(view);
      const line = (text, strong) => {
        const p = document.createElement('p');
        const e = document.createElement(strong ? 'b' : 'span');
        e.textContent = text;
        p.appendChild(e);
        card.appendChild(p);
      };
      const pc = Math.floor(shot.certainty * 100 + 1e-6);
      if (shot.near) {
        const short = Math.round(state.pass * 100) - pc;
        const close = state.pass - shot.certainty <= CONFIG.nearMiss;
        line(short <= 0 ? 'A duck, but not as ordered.' : close ? 'So close! ' + short + (short === 1 ? ' point short.' : ' points short.') : 'Not yet a duck.', true);
        line('Best: ' + pc + '% of the ' + Math.round(state.pass * 100) + '% needed');
        if (order.types.length && !ordered.met) line('And the order was not met.');
      } else {
        line((just ? 'Photo ' : 'Duck ') + (i + 1) + ': ' + Math.round(shot.certainty * 100) + '% duck', true);
        if (shot.points !== null) line(shot.points + ' points');
        if (shot.extra) line(shot.extra);
      }
      line('At first: ' + shot.first);
      if (!shot.near) {
        const b = document.createElement('button');
        b.textContent = 'Save picture';
        b.addEventListener('click', () => savePng(shot, i + 1));
        card.appendChild(b);
      }
      list.appendChild(card);
    });
    if (just) {
      $('hGal').textContent = 'Your pictures';
      $('galLine').textContent = shots.length ? 'Made at leisure.' : 'No photographs this time.';
    } else {
      const best = Math.max(Number(store.get('best')) || 0, state.score);
      const fresh = state.score > (Number(store.get('best')) || 0);
      store.set('best', String(best));
      $('hGal').textContent = shots.length ? 'Your ducks' : 'No ducks today';
      $('galLine').textContent = shots.length + (shots.length === 1 ? ' duck, ' : ' ducks, ') + state.score + ' points. ' + (fresh ? 'A new best!' : 'Best: ' + best + '.');
    }
    paused = true;
    show('gallery');
  }

  $('bPlay').addEventListener('click', () => start('clock'));
  $('bJust').addEventListener('click', () => start('just'));
  $('bAgain').addEventListener('click', () => start('clock'));
  $('bJust2').addEventListener('click', () => start('just'));
  $('bPause').addEventListener('click', pause);
  $('bResume').addEventListener('click', resume);
  $('bRestart').addEventListener('click', () => start(state.mode));
  $('bQuit').addEventListener('click', quit);
  $('bMute').addEventListener('click', () => { Sound.wake(); toggleMute(); });
  $('bNew').addEventListener('click', () => { if (active()) { state.round += 1; newRound(); play.focus({ preventScroll: true, focusVisible: false }); } });
  $('bSnap').addEventListener('click', photographNow);
  $('bDone').addEventListener('click', () => { if (active()) gallery(); });
  $('tLeft').addEventListener('click', () => { if (active() && selected) turn(selected, -CONFIG.buttonTurn * Math.PI / 180); });
  $('tRight').addEventListener('click', () => { if (active() && selected) turn(selected, CONFIG.buttonTurn * Math.PI / 180); });
  $('tFlip').addEventListener('click', () => { if (active() && selected) flip(selected); });
  $('tUp').addEventListener('click', () => { if (active()) reorder(1); });
  $('tDown').addEventListener('click', () => { if (active()) reorder(-1); });
  document.addEventListener('visibilitychange', () => { if (document.hidden) pause(); });
  window.addEventListener('resize', () => { layoutAll(); if (state) hudButtons(); });

  // ===== SHELL: the loop =====
  function update(dt) {
    now += dt;
    for (const it of items) {
      if (it.wait > 0) { it.wait = Math.max(0, it.wait - dt); continue; }
      const held = drag && drag.it === it;
      const before = it.angle;
      it.angle += (it.turnTo - it.angle) * (1 - Math.exp(-dt / CONFIG.turnEase));
      if (Math.abs(it.turnTo - it.angle) < 0.001) it.angle = it.turnTo;
      if (it.angle !== before && it.on) dirty = true;
      it.lift += ((held ? 1 : 0) - it.lift) * (1 - Math.exp(-dt / 0.06));
      it.flop = Math.max(0, it.flop - dt * 3.2);
      const lean = held && !calm.matches && performance.now() - drag.lastT < 90 ? clamp(drag.vx * CONFIG.tiltPerSpeed, -CONFIG.tiltMax, CONFIG.tiltMax) : 0;
      it.tiltV += ((lean - it.tilt) * 220 - it.tiltV * 17) * dt;
      it.tilt += it.tiltV * dt;
      const ease = 1 - Math.exp(-dt / 0.08);
      if (held && drag.moved) {
        it.ds += (1 - it.ds) * ease;
        follow();
      } else if (!held) {
        const [x, y, s] = home(it);
        it.px += (x - it.px) * ease;
        it.py += (y - it.py) * ease;
        it.ds += (s - it.ds) * ease;
      }
    }
    if (!state || paused) return;
    if (dirty && now - lastLook >= Math.max(CONFIG.judgeEvery, lookCost * 0.004) && state.phase === 'playing') {
      lastLook = now;
      dirty = false;
      look();
    }
    if (state.phase === 'playing') {
      const raw = reading ? Rules.warmth(reading.duck, state.pass) : 0;
      needle += (raw - needle) * (1 - Math.exp(-dt / CONFIG.needleTau));
      if (Math.abs(raw - needle) < 0.002) needle = raw;
      if (reading && state.mode !== 'just' && (!peak || reading.duck > peak.duck + 0.005)) peak = { duck: reading.duck, list: layoutNow(), top: reading.top };
      // With friends the clock is everybody's.
      if (friends) state.timeLeft = friends.secondsLeft() + dt;
      const event = Rules.step(state, dt, needle, ordered.met);
      if (event === 'pass') passed();
      else if (event === 'quack') { Sound.quack(); speak('pass', EXTRA.pass, true); say.key = 'hold'; }
      else if (event === 'timeup') timeUp();
      if (state.mode !== 'just' && state.phase === 'playing') {
        const left = state.timeLeft, step = left <= CONFIG.lowTime ? Math.ceil(left * 2) / 2 : Math.ceil(left);
        if (step < lastTick) {
          if (lastTick !== 99) Sound.tick(left <= CONFIG.lowTime);
          lastTick = step;
        }
      }
    } else if (sequence) {
      sequence.t += dt;
      const t = sequence.t;
      if (sequence.kind === 'pass') {
        if (t > 0.3 && !sequence.done.stamp) { sequence.done.stamp = true; Sound.stamp(); }
        if (t > 0.75 && !sequence.done.snap) snapPass();
        if (t > 1.05 && !sequence.done.fly) { sequence.done.fly = true; flyToPile(sequence.shot); }
        if (t > CONFIG.nextDelay) {
          if (!friends) { Rules.next(state); newRound(); } else sequence = null;
        }
      } else if (t > CONFIG.overDelay) {
        sequence = null;
        if (!friends) gallery();
      }
    }
    remark();
  }

  const shown = {};
  const put = (key, value, fn) => { if (shown[key] !== value) { shown[key] = value; fn(value); } };
  function chrome(dt) {
    if (!state) return;
    if (state.mode !== 'just') {
      const t = Math.ceil(state.timeLeft);
      put('time', t >= 60 ? Math.floor(t / 60) + ':' + String(t % 60).padStart(2, '0') : String(t), v => { $('time').textContent = v; });
      put('low', t <= CONFIG.lowTime, v => $('clock').classList.toggle('low', v));
      const score = friends ? (friends.game.stars[friends.seat] || 0) + ' ★' : state.score + ' points';
      put('score', score, v => { $('score').textContent = v; });
    }
    const n = Math.round(needle * 1000) / 1000;
    put('needle', n, v => {
      const [x, y] = onArc(v, 76);
      needleEl.setAttribute('d', 'M120 140L' + x.toFixed(1) + ' ' + y.toFixed(1));
    });
    put('pct', Math.floor(needle * 100 + 1e-6) + '%', v => { pct.textContent = v; });
    put('ring', Math.round(state.hold / CONFIG.holdTime * 95), v => { ring.setAttribute('stroke-dasharray', v + ' 95'); ringBg.style.opacity = v ? 1 : 0; ring.style.opacity = v ? 1 : 0; });

    // Googly eyes: the pupils are loose weights that chase whatever is being moved.
    const rect = dial.getBoundingClientRect();
    const watch = drag ? drag.it : selected;
    const tx = watch ? watch.px : L.mat.x + L.mat.s / 2, ty = watch ? watch.py : L.mat.y + L.mat.s / 2;
    const keen = needle > state.pass - 0.12;
    blinkAt -= dt;
    if (blinkAt < -0.12) blinkAt = 2 + Math.random() * 4;
    for (const eye of eyes) {
      const ex = rect.left + eye.x / 240 * rect.width, ey = rect.top + eye.y / 180 * rect.height;
      const d = Math.hypot(tx - ex, ty - ey) || 1, reach = keen ? 11 : 12;
      const gx = (tx - ex) / d * reach, gy = (ty - ey) / d * reach;
      if (calm.matches) { eye.px = gx; eye.py = gy; }
      else {
        eye.vx += ((gx - eye.px) * 160 - eye.vx * 11) * dt;
        eye.vy += ((gy - eye.py) * 160 - eye.vy * 11) * dt;
        eye.px += eye.vx * dt;
        eye.py += eye.vy * dt;
      }
      eye.white.setAttribute('r', keen ? 28 : 24);
      eye.lid.setAttribute('display', blinkAt < 0 && !keen ? 'inline' : 'none');
      for (const [el, dx, dy] of [[eye.pupil, 0, 0], [eye.glint, -3, -4]]) {
        el.setAttribute('cx', (eye.x + eye.px + dx).toFixed(1));
        el.setAttribute('cy', (eye.y + eye.py + dy).toFixed(1));
      }
    }

    const tools = !!selected && !drag && state.phase === 'playing' && !screen;
    $('tools').hidden = !tools;
    const hint = !screen && !tools && !L.col && state.phase === 'playing' && !drag;
    if (friends) chromeFriends();
    $('hint').hidden = !hint;
    if (hint) {
      const touch = document.body.dataset.touch;
      put('hint', !onCount ? 'Drag scraps onto the mat' : touch ? 'Second finger turns. Double-tap flips.' : 'Wheel turns. Double-click flips.', v => { $('hint').textContent = v; });
    }
  }

  function draw() {
    pg.setTransform(dpr, 0, 0, dpr, 0, 0);
    pg.clearRect(0, 0, W, H);
    const { x, y, s } = L.mat;
    if (state && state.hold > 0 && state.phase !== 'over') {
      // The hold is a ribbon running round the mat, impossible to miss while looking at the duck.
      const f = state.hold / CONFIG.holdTime, o = Math.max(2, s * 0.007);
      pg.strokeStyle = '#ffd84a';
      pg.lineWidth = Math.max(6, s * 0.016);
      pg.setLineDash([s * 4 * f, s * 5]);
      pg.strokeRect(x - o, y - o, s + o * 2, s + o * 2);
      pg.setLineDash([]);
    }
    drawGuides();
    for (const it of items) {
      if (it.wait > 0) continue;
      const k = L.k * it.ds;
      if (!it.sprite) it.sprite = paintScrap(it.scrap, Math.max(L.k, 0.5) * dpr * 1.06);
      const grow = 1 + 0.05 * it.lift;
      const flop = calm.matches ? 0 : Math.sin(it.flop * Math.PI * 2) * it.flop * (it.scrap.kind === 'cloth' ? 0.09 : 0.05);
      drawSprite(pg, it.sprite, it.px, it.py - it.lift * 4, it.angle + it.tilt, it.flipped, k * grow * (1 + flop), k * grow * (1 - flop), (3.5 + it.lift * 13) * Math.max(0.6, k));
    }
    drawMarks();
    if (selected && !selected.wait && state && state.phase === 'playing' && !screen) {
      const it = selected;
      pg.save();
      pg.translate(it.px, it.py - it.lift * 4);
      pg.rotate(it.angle);
      pg.scale(it.flipped ? -1 : 1, 1);
      trace(pg, it.scrap.points.map(p => [p[0] * L.k * it.ds * 1.05, p[1] * L.k * it.ds * 1.05]));
      pg.restore();
      pg.setLineDash([6, 6]);
      pg.lineWidth = 3.5;
      pg.strokeStyle = 'rgba(43,23,16,.7)';
      pg.stroke();
      pg.lineWidth = 1.6;
      pg.strokeStyle = '#fff6c8';
      pg.stroke();
      pg.setLineDash([]);
      if (!drag) {
        const [hx, hy] = handlePos();
        pg.beginPath();
        pg.arc(hx, hy, 13, 0, TAU);
        pg.fillStyle = '#fff6c8';
        pg.fill();
        pg.strokeStyle = '#2b1710';
        pg.lineWidth = 2.5;
        pg.stroke();
        pg.beginPath();
        pg.arc(hx, hy, 6, 0.6, 5.4);
        pg.moveTo(hx + 1, hy - 7);
        pg.lineTo(hx + 4.5, hy - 4.2);
        pg.lineTo(hx + 0.5, hy - 2);
        pg.lineWidth = 2;
        pg.stroke();
      }
    }
    if (sequence) stampMark();
  }
  // The pencil ring and chalk lines lie on the mat, under the scraps; the judge never sees them.
  function drawGuides() {
    if (!state) return;
    const { x, y, s } = L.mat, k = L.k;
    pg.lineCap = 'round';
    if (order.types.includes('tiny')) {
      pg.setLineDash([9, 7]);
      for (const [colour, width, dy] of [['rgba(43,23,16,.75)', 4.5, 0], ['#f4efe0', 2, 0]]) {
        pg.strokeStyle = colour;
        pg.lineWidth = width;
        pg.beginPath();
        pg.arc(x + 300 * k, y + 300 * k + dy, CONFIG.ringRadius * k, 0, TAU);
        pg.stroke();
      }
      pg.setLineDash([]);
    }
    if (order.types.includes('enormous')) {
      const r = Scraps.rng(9);
      for (const at of [CONFIG.chalkLow, CONFIG.chalkHigh]) {
        for (let pass = 0; pass < 3; pass++) {
          pg.strokeStyle = 'rgba(255,253,240,' + [0.75, 0.45, 0.35][pass] + ')';
          pg.lineWidth = Math.max(2, (6 - pass * 1.6) * k);
          pg.beginPath();
          for (let i = 0; i <= 14; i++) {
            const along = s * (0.02 + 0.96 * i / 14), across = at * k + (r() - 0.5) * 5 * k + (pass - 1) * 2 * k;
            if (order.axis === 'y') pg.lineTo(x + along, y + across); else pg.lineTo(x + across, y + along);
          }
          pg.stroke();
        }
      }
    }
    pg.lineCap = 'butt';
  }
  function drawMarks() {
    for (const it of items) {
      if (it.wait > 0) continue;
      const id = it.scrap.id, k = L.k * it.ds;
      if (id === order.must) {
        const px = it.px, py = it.py;
        pg.fillStyle = 'rgba(30,10,0,.35)';
        pg.beginPath(); pg.ellipse(px + 7, py + 3, 8, 4, 0.5, 0, TAU); pg.fill();
        pg.strokeStyle = '#2b1710';
        pg.lineWidth = 2;
        pg.beginPath(); pg.moveTo(px, py); pg.lineTo(px - 3, py - 9); pg.stroke();
        pg.fillStyle = '#d63a2a';
        pg.beginPath(); pg.arc(px - 4, py - 13, 8, 0, TAU); pg.fill(); pg.stroke();
        pg.fillStyle = '#fff';
        pg.beginPath(); pg.arc(px - 6.5, py - 15.5, 2.2, 0, TAU); pg.fill();
      } else if (id === order.without) {
        const r = clamp(radiusOf(it) * k * 0.45, 12, 46);
        pg.lineCap = 'round';
        for (const [colour, width] of [['#fbf6e8', 10], ['#a92f22', 5.5]]) {
          pg.strokeStyle = colour;
          pg.lineWidth = width;
          pg.beginPath();
          pg.moveTo(it.px - r, it.py - r * 0.8); pg.lineTo(it.px + r, it.py + r * 0.8);
          pg.moveTo(it.px + r, it.py - r * 0.8); pg.lineTo(it.px - r, it.py + r * 0.8);
          pg.stroke();
        }
        pg.lineCap = 'butt';
      }
    }
  }
  function stampMark() {
    const { x, y, s } = L.mat;
    const over = sequence.kind === 'over';
    const t = sequence.t - (over ? 0 : 0.3);
    if (t < 0) return;
    const punch = calm.matches ? 1 : 1 + Math.max(0, 1 - t / 0.14) * 1.2;
    const size = s * (over ? 0.2 : 0.12);
    pg.save();
    pg.translate(x + s * (over ? 0.5 : sequence.at[0]), y + s * (over ? 0.5 : sequence.at[1]));
    pg.rotate(over ? -0.06 : -0.16);
    pg.scale(punch, punch);
    pg.globalAlpha = clamp(t / 0.07, 0, 1);
    pg.fillStyle = 'rgba(251,245,230,.93)';
    pg.fillRect(-size * 1.75, -size * 0.75, size * 3.5, size * (over ? 1.4 : 1.6));
    pg.strokeStyle = pg.fillStyle = '#a92f22';
    pg.lineWidth = size * 0.09;
    pg.strokeRect(-size * 1.65, -size * 0.65, size * 3.3, size * (over ? 1.2 : 1.4));
    pg.textAlign = 'center';
    pg.textBaseline = 'middle';
    pg.font = '900 ' + size + 'px "Trebuchet MS", sans-serif';
    pg.fillText(over ? 'Time!' : 'DUCK', 0, over ? 0 : -size * 0.12);
    if (!over) {
      pg.font = '900 ' + size * 0.36 + 'px "Courier New", monospace';
      pg.fillText(Math.round(sequence.certainty * 100) + (friends ? '% duck' : '%  +' + sequence.points), 0, size * 0.5);
    }
    pg.restore();
  }

  const STEP = 1 / 60;
  let lastFrame = 0, carry = 0;
  function frame(ts) {
    const real = lastFrame ? Math.min(0.1, (ts - lastFrame) / 1000) : STEP;
    lastFrame = ts;
    carry += real;
    while (carry >= STEP) {
      if (!paused) update(STEP);
      carry -= STEP;
    }
    chrome(real);
    draw();
    requestAnimationFrame(frame);
  }

  // ===== SHELL: playing with friends (SPEC.md §8) =====
  let dealt = '', carded = '', ticker = 0, behind = null;
  // The Quackometer's only remarks about friends: who has a duck. Nothing about how anybody is getting on.
  const FRIEND_SAYS = {
    first: ['{name}’s duck is in first. {time} for yours!', '{name} was first! Yours still counts: {time}.'],
    also: ['{name} has a duck too.', 'Another duck in: {name}’s.'],
    last: ['{name} has a duck in. Take your time with yours.'],
    quack: '{name} quacked!',
  };
  const names = list => list.length < 2 ? list.join('') : list.slice(0, -1).join(', ') + ' and ' + list[list.length - 1];
  const fill = (text, values) => text.replace(/\{(\w+)\}/g, (_, k) => values[k]);
  function tell(text) {
    speak('friend', [text], true);
    say.at = now + 2;
    say.pending = null;
    $('live2').textContent = text;
  }

  async function playFriends() {
    if (friends) return;
    Sound.wake();
    const f = Together.create(window.Shed, () => performance.now(), Rules, Scraps.rng, Math.random);
    f.onOver = () => soloAgain();
    const room = await window.Shed.multiplayer.open(f.handlers);
    if (!room) return;
    friends = f;
    state = Rules.create('clock');
    state.phase = 'waiting';
    shots = [];
    marks = [];
    paused = false;
    sequence = null;
    dealt = carded = '';
    pointers.clear();
    $('pile').textContent = '';
    $('clock').hidden = false;
    document.body.classList.add('together');
    f.attach(room);
    hudButtons();
    show(null);
    layoutAll();
    deal(1);
    for (const it of items) it.wait = 1e9; // nothing on the table until the round is dealt
    speak('empty', ['Waiting for the first scraps.'], true);
    ticker = setInterval(() => f.update(), 200);
    f.update();
  }
  function soloAgain() {
    if (!friends) return;
    clearInterval(ticker);
    friends = null;
    document.body.classList.remove('together');
    $('bQuack').hidden = $('waiting').hidden = true;
    hudButtons();
    quit();
    layoutAll();
  }
  function askLeave() { if (screen !== 'leave') { behind = screen; show('leave'); } }
  function stay() { show(behind === 'card' ? 'card' : null); }

  // A new round from the record: the same seed deals everybody the same pile and the same order.
  function dealFriends() {
    const g = friends.game;
    state.round = g.round;
    state.phase = 'playing';
    state.hold = 0;
    state.armed = true;
    state.timeLeft = friends.secondsLeft();
    sequence = null;
    pointers.clear();
    dealSeed = (g.seed % 2147483646) + 1;
    if (screen !== 'leave') show(null);
    table_(g.types.slice());
    if (friends.done(friends.seat)) { state.phase = 'passed'; for (const it of items) it.wait = 1e9; }
  }

  function friendsNews() {
    const g = friends.game;
    for (const ev of friends.events.splice(0)) {
      if (ev.t === 'duck' && ev.seat !== friends.seat && g.phase === Together.MAKING) {
        const name = friends.nameOf(ev.seat);
        const list = friends.done(friends.seat) ? FRIEND_SAYS.also : ev.first ? FRIEND_SAYS.first : FRIEND_SAYS.last;
        tell(fill(list[(g.round + ev.seat) % list.length], { name, time: Math.min(Together.RULES.finish, friends.left()) + ' seconds' }));
        if (ev.first) Sound.hum(true);
      } else if (ev.t === 'quack') {
        if (ev.seat !== friends.seat) tell(fill(FRIEND_SAYS.quack, { name: friends.nameOf(ev.seat) }));
        Sound.quack();
      }
    }
  }

  // Everything on screen that is about friends, from the record.
  function chromeFriends() {
    const g = friends.game;
    friendsNews();
    const key = g.match + ':' + g.round;
    if (g.phase === Together.MAKING && dealt !== key) { dealt = key; dealFriends(); }
    // Once our duck is in, the clock still shows what the others have.
    if (g.phase === Together.MAKING && state.phase === 'passed') state.timeLeft = friends.secondsLeft();
    const playing = g.phase === Together.MAKING;
    const mine = friends.done(friends.seat);
    const seats = Together.seatsIn(g);
    const rows = (g.seats ? seats : []).map(i => (friends.done(i) ? '✓ ' : '') + (i === friends.seat ? 'You' : friends.nameOf(i)) + ' ' + g.stars[i] + ' ★');
    put('mates', rows.join('|'), () => {
      $('mates').textContent = '';
      for (const text of rows) { const e = document.createElement('span'); e.textContent = text; $('mates').appendChild(e); }
    });
    const wait = playing && mine;
    const others = friends.making().filter(i => i !== friends.seat).map(i => friends.nameOf(i));
    $('waiting').hidden = !wait || !!screen;
    $('bQuack').hidden = !wait || !!screen || friends.hasQuacked();
    if (wait) put('waiting', 'Your duck is in! ' + (others.length ? 'Still making: ' + names(others) + '.' : ''), v => { $('waitingText').textContent = v; });
    if (playing && !mine && state.phase === 'over' && !sequence) put('bell', key, () => tell('Time! Let’s see how everybody did.'));

    if (g.phase !== Together.CARD && g.phase !== Together.OVER) {
      if (screen === 'card') show(null);
      return;
    }
    if (screen !== 'leave') {
      const shown = key + ':' + g.phase + ':' + g.done + ':' + seats.length;
      if (screen !== 'card' || carded !== shown) { carded = shown; drawCard(); }
    }
    const next = friends.nextIn();
    put('next', next === null ? '' : next ? 'Next round in ' + next : 'Next round…', v => { $('cardNext').textContent = v; });
  }

  function drawCard() {
    const g = friends.game, seats = Together.seatsIn(g), over = g.phase === Together.OVER;
    for (const id of [...pointers.keys()]) pointerUp({ pointerId: id, type: 'pointercancel' });
    selected = null;
    if (sequence && sequence.kind === 'pass' && !sequence.done.snap) snapPass();
    sequence = null;
    state.phase = 'over';
    const won = Together.winners(g), you = won.includes(friends.seat);
    const who = names(won.map(i => i === friends.seat ? 'you' : friends.nameOf(i)));
    const title = !over ? 'Round ' + g.round + ' done'
      : seats.length < 2 ? 'Everyone else has gone' : won.length > 1 ? 'A tie: ' + who + '!' : you ? 'You win!' : who + ' wins!';
    $('hCard').textContent = title;
    $('cardLine').textContent = over && seats.length < 2 ? 'Make a new game to play with friends again.'
      : (over ? 'Last round. ' : '') + (g.first === Together.NOBODY ? 'No ducks this time. The Quackometer blames the scraps.'
        : 'First duck: ' + (g.first === friends.seat ? 'you!' : friends.nameOf(g.first) + '.'));
    $('cardRows').textContent = '';
    for (const i of seats) {
      const li = document.createElement('li'), a = document.createElement('span'), b = document.createElement('b');
      a.textContent = (i === friends.seat ? 'You' : friends.nameOf(i)) + (friends.done(i) ? ' · made a duck' : '');
      b.textContent = g.stars[i] + ' ★';
      li.append(a, b);
      $('cardRows').appendChild(li);
    }
    const picture = $('cardDuck');
    picture.hidden = !friends.done(friends.seat) || !shots.length || shots[shots.length - 1].round !== g.round;
    if (!picture.hidden) picture.getContext('2d').drawImage(shots[shots.length - 1].canvas, 0, 0, 200, 200);
    $('bMatch').hidden = !over || seats.length < 2;
    $('cardNext').hidden = over;
    $('live2').textContent = title + '. ' + $('cardLine').textContent;
    show('card');
  }

  $('bFriends').addEventListener('click', playFriends);
  $('bQuack').addEventListener('click', () => { if (friends) friends.quack(); });
  $('bMatch').addEventListener('click', () => { if (friends) friends.again(); });
  $('bLeave').addEventListener('click', askLeave);
  $('bCardLeave').addEventListener('click', askLeave);
  $('bStay').addEventListener('click', stay);
  $('bGo').addEventListener('click', () => { if (friends) friends.leave(); });
  addEventListener('load', async () => {
    if (!await window.Shed?.multiplayer?.available()) return;
    $('bFriends').hidden = false;
    if (location.hash.startsWith('#room=')) playFriends();
  });

  // For automated play-throughs: a look at the table, and a way to hurry the clock along.
  window.duckface = {
    peek: () => ({
      screen, phase: state && state.phase, round: state && state.round, timeLeft: state && state.timeLeft, score: state && state.score,
      pass: state && state.pass, needle, hold: state && state.hold, top: reading && reading.top, mat: L.mat, said: say.text,
      selected: selected && selected.scrap.id, lookCost,
      order, ordered,
      items: items.map(it => ({ id: it.scrap.id, scrap: it.scrap, role: it.scrap.role, on: it.on, x: it.x, y: it.y, px: it.px, py: it.py, ds: it.ds, angle: it.angle, flipped: it.flipped })),
    }),
    hasten: s => { if (state) state.timeLeft = Math.min(state.timeLeft, s); },
    // Lays scraps on the mat where a test says, bottom first.
    arrange: list => {
      for (const p of list) {
        const it = items.find(i => i.scrap.id === p.scrap.id);
        Object.assign(it, { on: true, x: p.x, y: p.y, angle: p.angle, turnTo: p.angle, flipped: p.flipped, wait: 0 });
        raise(it);
      }
      dirty = true;
    },
    together: () => friends && { game: friends.game, left: friends.left(), seat: friends.seat, host: friends.room && friends.room.isHost },
  };

  layoutAll();
  deal(1);
  if (Sound.muted) { Sound.toggle(); toggleMute(); }
  showBest();
  show('start');
  requestAnimationFrame(frame);
})();
