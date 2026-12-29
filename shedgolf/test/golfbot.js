'use strict';
/*
 * The automated player. Loads the CONFIG, HOLES and physics out of ../index.html,
 * so it tests exactly what people play.
 *
 *   node test/golfbot.js              full report (all holes)
 *   node test/golfbot.js ace 3        one job, one hole (1-9): ace | fuzz | route | human
 *   node test/golfbot.js --quick      smaller samples
 */
const fs = require('fs');
const path = require('path');
const os = require('os');
const { Worker, isMainThread, parentPort, workerData } = require('worker_threads');

function loadCore(file) {
  const src = fs.readFileSync(file, 'utf8');
  const a = src.indexOf('/*@@CORE-START*/'), b = src.indexOf('/*@@CORE-END*/');
  if (a < 0 || b < 0) throw new Error('core markers missing in ' + file);
  return new Function(src.slice(a, b) +
    '\nreturn { CONFIG, HOLES, makeState, shoot, step, atRest, playShot, compile, inPoly, segDist, previewPath };')();
}

const FILE = process.env.GOLF_FILE || path.join(__dirname, '..', 'index.html');
const G = loadCore(FILE);
const { CONFIG, HOLES } = G;
const RAD = Math.PI / 180;

/* The bot has its own seeded randomness; the physics has none. */
function rng(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6D2B79F5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const gauss = r => Math.sqrt(-2 * Math.log(r() + 1e-12)) * Math.cos(2 * Math.PI * r());

const clone = s => JSON.parse(JSON.stringify(s));

/* Seconds in one cycle of whatever moves on a hole (0 if nothing does). */
function cycle(i) {
  const h = HOLES[i];
  return h.cat ? CONFIG.tailPeriod : h.train ? CONFIG.trainPeriod : 0;
}

/* The state after waiting a while, so shots can be timed. */
function waited(s, seconds) {
  const c = clone(s);
  const n = Math.round(seconds / CONFIG.dt);
  for (let k = 0; k < n; k++) G.step(c, null);
  return c;
}

/* Walking distance to the cup, round walls and paint, on a coarse grid. */
const fields = [];
function field(i) {
  if (fields[i]) return fields[i];
  const h = HOLES[i], C = G.compile(i), N = 16, W = 100, H = 63;
  const open = new Uint8Array(W * H), dist = new Float64Array(W * H).fill(1e9);
  for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) {
    const px = x * N + 8, py = y * N + 8;
    let ok = G.inPoly(px, py, h.outline) && !h.blocks.some(b => G.inPoly(px, py, b.pts));
    ok = ok && !C.segs.some(g => G.segDist(px, py, g.ax, g.ay, g.bx, g.by) < CONFIG.wallR + CONFIG.ballR - 4);
    ok = ok && !h.pots.some(p => Math.hypot(px - p[0], py - p[1]) < p[2] + 8);
    const plank = h.zones.some(z => z.k === 'plank' && G.segDist(px, py, z.a[0], z.a[1], z.b[0], z.b[1]) < z.w / 2 - 10);
    ok = ok && (plank || !h.zones.some(z => z.k === 'water' && G.inPoly(px, py, z.poly)));
    open[y * W + x] = ok ? 1 : 0;
  }
  const start = Math.floor(h.cup[1] / N) * W + Math.floor(h.cup[0] / N);
  dist[start] = 0;
  const queue = [start];
  const relax = () => {
    while (queue.length) {
      const c = queue.shift();
      for (let dy = -1; dy <= 1; dy++) for (let dx = -1; dx <= 1; dx++) {
        const x = c % W + dx, y = Math.floor(c / W) + dy;
        if (x < 0 || y < 0 || x >= W || y >= H || !open[y * W + x]) continue;
        const nd = dist[c] + N * Math.hypot(dx, dy);
        if (nd < dist[y * W + x] - 0.01) { dist[y * W + x] = nd; queue.push(y * W + x); }
      }
    }
  };
  relax();
  // gadgets are short cuts: standing at their mouth is nearly as good as being at the far end
  const link = (x, y, cost) => {
    const k = Math.floor(y / N) * W + Math.floor(x / N);
    if (cost < dist[k]) { dist[k] = cost; queue.push(k); relax(); }
  };
  if (h.can) link(h.can.rose[0], h.can.rose[1], 120);
  if (h.rake) link(h.rake.px - (h.rake.rMin + h.rake.rMax) / 2, h.rake.py, 200);
  fields[i] = (x, y) => {
    const k = Math.floor(y / N) * W + Math.floor(x / N);
    if (dist[k] < 1e8) return dist[k];
    let best = 1e8;
    for (let dy = -3; dy <= 3; dy++) for (let dx = -3; dx <= 3; dx++) {
      const v = dist[k + dy * W + dx];
      if (v !== undefined && v + N * Math.hypot(dx, dy) < best) best = v + N * Math.hypot(dx, dy);
    }
    return best;
  };
  return fields[i];
}

/* How good is the position after a shot? Lower is better; shots count. */
function value(s) {
  if (s.holed) return -1000;
  const i = s.hole, h = HOLES[i];
  let d = field(i)(s.ball.x, s.ball.y);
  // a saucer armed by a marble is as good as next to the cup
  if (h.tidy && s.armed >= 0 && Math.hypot(s.ball.x - h.tidy.pot.x, s.ball.y - h.tidy.pot.y) < h.tidy.pot.r) d = 100;
  return Math.min(d, 4000) + s.penalties * 900;
}

function aceJob(i, quick) {
  const ang = quick ? 360 : 720, pow = quick ? 50 : 96;
  const per = cycle(i), phases = per ? (quick ? 6 : 8) : 1;
  let hits = 0, total = 0, best = null;
  const holed = new Uint8Array(ang * pow * phases);
  for (let f = 0; f < phases; f++) {
    const base = waited(G.makeState(i), per * f / phases);
    for (let a = 0; a < ang; a++) for (let p = 0; p < pow; p++) {
      const s = clone(base);
      G.playShot(s, a / ang * 2 * Math.PI, 0.05 + 0.95 * p / (pow - 1));
      total++;
      if (s.holed && s.strokes === 1) { hits++; holed[(f * ang + a) * pow + p] = 1; }
    }
  }
  // the most forgiving ace: the one whose neighbours also go in
  const at = (f, a, p) => p >= 0 && p < pow && holed[(f * ang + (a + ang) % ang) * pow + p];
  for (let f = 0; f < phases; f++) for (let a = 0; a < ang; a++) for (let p = 0; p < pow; p++) {
    if (!at(f, a, p)) continue;
    let wa = 1, wp = 1;
    for (let k = 1; k < 40 && at(f, a + k, p); k++) wa++;
    for (let k = 1; k < 40 && at(f, a - k, p); k++) wa++;
    for (let k = 1; k < 40 && at(f, a, p + k); k++) wp++;
    for (let k = 1; k < 40 && at(f, a, p - k); k++) wp++;
    const size = wa * (360 / ang) * wp * (95 / (pow - 1));
    if (!best || size > best.size) {
      best = { size: size, angle: a * 360 / ang, power: 0.05 + 0.95 * p / (pow - 1), wait: per * f / phases, angWin: wa * 360 / ang, powWin: wp * 95 / (pow - 1) };
    }
  }
  return { rate: hits / total, total: total, best: best };
}

function fuzzJob(i, quick) {
  const n = quick ? 4000 : 20000, h = HOLES[i], C = G.compile(i), r = rng(1000 + i);
  const times = [];
  let escaped = 0, stuck = 0, nan = 0, long = 0, forced = 0, differ = 0;
  let s = waited(G.makeState(i), 0);
  for (let k = 0; k < n; k++) {
    // wander: keep playing from where the last shot stopped, so odd corners get tried
    if (s.holed || s.strokes > 6 || k % 7 === 0) s = waited(G.makeState(i), r() * (cycle(i) || 0.1));
    const before = s.forced;
    const angle = r() * 2 * Math.PI, power = r();
    // the same shot from a state that has been through JSON must end identically
    const twin = k % 100 === 0 ? clone(s) : null;
    const t = G.playShot(s, angle, power);
    if (twin) {
      G.playShot(twin, angle, power);
      if (JSON.stringify(twin) !== JSON.stringify(s)) differ++;
    }
    times.push(t);
    if (t > 12) long++;
    forced += s.forced - before;
    const b = s.ball;
    if (![b.x, b.y, b.vx, b.vy].every(Number.isFinite)) { nan++; s = G.makeState(i); continue; }
    if (!G.inPoly(b.x, b.y, h.outline)) { escaped++; s = G.makeState(i); continue; }
    if (!s.holed && !s.held) {
      const inWall = C.segs.some(g => G.segDist(b.x, b.y, g.ax, g.ay, g.bx, g.by) < CONFIG.wallR + CONFIG.ballR - 2);
      const inPot = h.pots.some(p => Math.hypot(b.x - p[0], b.y - p[1]) < p[2] + CONFIG.ballR - 2);
      const inBlock = h.blocks.some(q => G.inPoly(b.x, b.y, q.pts));
      if (inWall || inPot || inBlock) { stuck++; s = G.makeState(i); }
    }
  }
  times.sort((a, b) => a - b);
  return { n: n, differ: differ, escaped: escaped, stuck: stuck, nan: nan, over12: long, forced: forced, median: times[n >> 1], p99: times[Math.floor(n * 0.99)], max: times[n - 1] };
}

/* Every shot on a coarse grid of angle, strength and waiting time, best first. */
function choose(s, nA, nP) {
  const per = cycle(s.hole);
  const waits = per ? [0, per * 0.2, per * 0.4, per * 0.6, per * 0.8] : [0];
  const list = [];
  for (const w of waits) {
    const base = w ? waited(s, w) : s;
    const na = per ? Math.ceil(nA / 2) : nA, np = per ? Math.ceil(nP * 0.75) : nP;
    for (let a = 0; a < na; a++) for (let p = 0; p < np; p++) {
      const angle = (a + 0.5 * (p % 2)) / na * 2 * Math.PI;
      const power = 0.03 + 0.97 * Math.pow((p + 0.5) / np, 1.25);
      const c = clone(base);
      G.playShot(c, angle, power);
      list.push({ angle: angle, power: power, wait: w, v: value(c), after: c });
    }
  }
  return list.sort((x, y) => x.v - y.v);
}

/* Best route: greedy with one look ahead over the few most promising shots. */
function routeJob(i, quick) {
  const par = HOLES[i].par;
  let frontier = [{ s: G.makeState(i), shots: [] }];
  for (let depth = 1; depth <= par + 1; depth++) {
    const next = [];
    for (const node of frontier) {
      const list = choose(node.s, quick ? 72 : 144, quick ? 16 : 28);
      if (list[0].after.holed) {
        const path = node.shots.concat([list[0]]);
        return { shots: list[0].after.strokes, path: path.map(c => ({ deg: +(c.angle / RAD).toFixed(1), power: +c.power.toFixed(2), wait: +c.wait.toFixed(1) })) };
      }
      const kept = [];
      for (const c of list) {
        if (kept.some(o => Math.hypot(o.after.ball.x - c.after.ball.x, o.after.ball.y - c.after.ball.y) < 140)) continue;
        kept.push(c);
        if (kept.length >= 4) break;
      }
      kept.forEach(c => next.push({ s: c.after, shots: node.shots.concat([c]), v: c.v + c.after.strokes * 300 }));
    }
    next.sort((a, b) => a.v - b.v);
    frontier = next.slice(0, 5);
  }
  return { shots: 99, path: [] };
}

/*
 * A decent person: follows the safe route, aiming at the next landmark they can
 * see, has practised each shot enough to know the line and weight, and then has
 * a wobbly hand (aim sd 1.5 degrees, power sd 4%). No trick ricochets.
 * A leg is a point to roll to; { via, to } means bank off `via`.
 */
const ROUTES = [
  [[350, 300], [800, 340], [1170, 450], [1270, 340], { via: [350, 354], to: [1040, 410] }],
  [[430, 280], [900, 205], [1330, 360]],
  [[360, 760], [800, 815], [1240, 700], [1330, 400]],
  [[640, 250], [900, 240], [1100, 330], [1110, 620], [1260, 700]],
  [[370, 390], [806, 318], [1250, 400], [1340, 780]],
  [[420, 760], [760, 800], [980, 780], [1150, 690], [1040, 440], [945, 230]],
  [[320, 180], [640, 180], [950, 500]],
  [[445, 620], [445, 300], [640, 170], [920, 175], [1350, 260]],
  [[780, 760], [1070, 720], [1100, 470], [1330, 290]]
];

function clearLine(i, x, y, tx, ty) {
  const n = Math.ceil(Math.hypot(tx - x, ty - y) / 12), C = G.compile(i), h = HOLES[i];
  for (let k = 1; k <= n; k++) {
    const px = x + (tx - x) * k / n, py = y + (ty - y) * k / n;
    if (C.segs.some(g => G.segDist(px, py, g.ax, g.ay, g.bx, g.by) < CONFIG.wallR + CONFIG.ballR + 1)) return false;
    if (h.pots.some(p => Math.hypot(px - p[0], py - p[1]) < p[2] + CONFIG.ballR)) return false;
    if (h.cat && G.segDist(px, py, h.cat.x, h.cat.top, h.cat.x, h.cat.bottom) < 54) return false;
    // the careful player stays off the plank and out of the sawdust
    if (h.zones.some(z => z.k !== 'plank' && G.inPoly(px, py, z.poly))) return false;
  }
  return true;
}

/* Launch speed that would leave the ball at `end` speed after the straight line. */
function speedFor(i, x, y, tx, ty, end) {
  const d = Math.hypot(tx - x, ty - y), n = Math.ceil(d / 10);
  let v = end;
  for (let k = n - 1; k >= 0; k--) {
    const f = (k + 0.5) / n, px = x + (tx - x) * f, py = y + (ty - y) * f;
    const saw = HOLES[i].zones.some(z => z.k === 'saw' && G.inPoly(px, py, z.poly));
    v = Math.sqrt(v * v + 2 * ((saw ? CONFIG.sawRoll : CONFIG.roll) + CONFIG.drag * v) * d / n);
  }
  return v;
}

function plan(s) {
  const i = s.hole, route = ROUTES[i], h = HOLES[i], b = s.ball;
  const dist = field(i);
  let leg = null, reached = -1;
  route.forEach((w, k) => { const p = w.via || w.to || w; if (Math.hypot(b.x - p[0], b.y - p[1]) < 110 && k < route.length - 1) reached = k; });
  for (let k = route.length - 1; k > reached && !leg; k--) {
    const w = route[k], p = w.via || w;
    // a bank is only a practised shot from the tee
    if (w.via && Math.hypot(b.x - h.tee[0], b.y - h.tee[1]) > 40) continue;
    if (clearLine(i, b.x, b.y, p[0], p[1])) leg = w;
  }
  // tucked behind something: head for the landmark nearest on foot
  if (!leg && reached >= 0) leg = route[reached + 1];
  if (!leg) {
    leg = route.slice().sort((u, v) => Math.abs(dist(b.x, b.y) - dist((u.via || u)[0], (u.via || u)[1]) - 250) - Math.abs(dist(b.x, b.y) - dist((v.via || v)[0], (v.via || v)[1]) - 250))[0];
  }
  const aim = leg.via || leg, to = leg.to || leg;
  const cup = to[0] === h.cup[0] && to[1] === h.cup[1];
  const len = leg.via ? Math.hypot(aim[0] - b.x, aim[1] - b.y) + Math.hypot(to[0] - aim[0], to[1] - aim[1]) : 0;
  const sp = leg.via
    ? speedFor(i, 0, 0, len, 0, 190) * 1.08
    : speedFor(i, b.x, b.y, to[0], to[1], cup ? 190 : 40);
  const a0 = Math.atan2(aim[1] - b.y, aim[0] - b.x);
  const p0 = Math.max(0, Math.min(1, (sp - CONFIG.minSpeed) / (CONFIG.maxSpeed - CONFIG.minSpeed)));
  const per = cycle(i);
  let best = null;
  for (let w = 0; w < (per ? 6 : 1); w++) {
    const base = per ? waited(s, per * w / 6) : s;
    for (let da = -6; da <= 6; da++) for (let dp = -5; dp <= 5; dp++) {
      const angle = a0 + da * RAD, power = Math.max(0, Math.min(1, p0 * (1 + dp * 0.035)));
      const c = clone(base);
      G.playShot(c, angle, power);
      // aim for the landmark (only a shot meant for the cup goes looking for it), least fuss breaks ties
      const e = (c.holed && cup ? -2000 : Math.hypot(c.ball.x - to[0], c.ball.y - to[1])) +
        c.penalties * 3000 + Math.abs(da) * 3 + Math.abs(dp) * 3;
      if (!best || e < best.e) best = { e: e, angle: angle, power: power, wait: base.tick * CONFIG.dt };
    }
  }
  return best;
}

function humanJob(i, quick) {
  const games = quick ? 41 : 201;
  const r = rng(7 + i * 31);
  const plans = new Map();
  const scores = [];
  for (let g = 0; g < games; g++) {
    let s = G.makeState(i);
    while (!s.holed && s.strokes < CONFIG.maxShots) {
      const key = [Math.round(s.ball.x / 20), Math.round(s.ball.y / 20), s.marbles ? s.armed >= 0 : 0].join();
      let c = plans.get(key);
      if (!c) { c = plan(s); plans.set(key, c); }
      // timing is judged by eye, so it wobbles too
      const per = cycle(i);
      if (per) {
        const now = (s.tick * CONFIG.dt) % per;
        s = waited(s, ((c.wait - now + per * 2) % per) + Math.abs(gauss(r)) * 0.08);
      }
      G.playShot(s, c.angle + gauss(r) * 1.5 * RAD, c.power * (1 + gauss(r) * 0.04));
    }
    scores.push(s.holed ? s.strokes : CONFIG.maxShots);
  }
  scores.sort((a, b) => a - b);
  return { games: games, median: scores[games >> 1], mean: scores.reduce((a, b) => a + b, 0) / games, aces: scores.filter(v => v === 1).length, pickups: scores.filter(v => v >= CONFIG.maxShots).length };
}

const JOBS = { ace: aceJob, fuzz: fuzzJob, route: routeJob, human: humanJob };

function run(job, i, quick) {
  return JOBS[job](i, quick);
}

if (!isMainThread) {
  parentPort.on('message', m => parentPort.postMessage({ m: m, r: run(m.job, m.i, workerData.quick) }));
} else if (require.main === module) {
  const args = process.argv.slice(2);
  const quick = args.includes('--quick');
  const words = args.filter(a => a !== '--quick');
  if (words.length === 2 && +words[1] > 0) {
    console.log(JSON.stringify(run(words[0], +words[1] - 1, quick)));
  } else {
    const names = words.length ? words : ['ace', 'fuzz', 'route', 'human'];
    const queue = [];
    names.forEach(job => HOLES.forEach((h, i) => queue.push({ job: job, i: i })));
    const out = HOLES.map(() => ({}));
    const total = queue.length;
    let done = 0;
    const n = Math.max(1, Math.min(os.cpus().length, 4));
    for (let k = 0; k < n; k++) {
      const w = new Worker(__filename, { workerData: { quick: quick } });
      const feed = () => { const m = queue.shift(); if (m) w.postMessage(m); else w.terminate(); };
      w.on('message', msg => {
        out[msg.m.i][msg.m.job] = msg.r;
        done++;
        process.stderr.write('[' + done + '/' + total + '] hole ' + (msg.m.i + 1) + ' ' + msg.m.job + ' ' + JSON.stringify(msg.r) + '\n');
        if (done === total) report(out);
        feed();
      });
      feed();
    }
  }
}

function report(out) {
  console.log('\nhole            par | ace %    best window (deg x power%) | route | human med mean ace | fuzz esc stuck nan >12s forced  t50   max');
  let bad = 0;
  out.forEach((o, i) => {
    const h = HOLES[i];
    let line = ((i + 1) + ' ' + h.name).padEnd(16) + String(h.par).padStart(3) + ' | ';
    if (o.ace) {
      line += (o.ace.rate * 100).toFixed(3).padStart(6) + '  ' + (o.ace.best ? ('±' + (o.ace.best.angWin / 2).toFixed(1) + ' x ±' + (o.ace.best.powWin / 2).toFixed(1)).padEnd(26) : 'none'.padEnd(26));
      if (o.ace.rate <= 0) bad++;
    }
    if (o.route) { line += ' | ' + String(o.route.shots).padStart(5); if (o.route.shots > h.par) bad++; }
    if (o.human) line += ' | ' + String(o.human.median).padStart(9) + o.human.mean.toFixed(2).padStart(5) + String(o.human.aces).padStart(4);
    if (o.fuzz) {
      const f = o.fuzz;
      line += ' | ' + [f.escaped, f.stuck, f.nan, f.over12, f.forced].map(v => String(v).padStart(5)).join('') + f.median.toFixed(1).padStart(6) + f.max.toFixed(1).padStart(6);
      if (f.escaped || f.stuck || f.nan || f.over12 || f.differ || f.median >= 6) bad++;
    }
    console.log(line);
  });
  const diff = out.reduce((n, o) => n + (o.fuzz ? o.fuzz.differ : 0), 0);
  console.log('replays that differed: ' + diff);
  console.log(bad ? '\n' + bad + ' problem(s).' : '\nAll holes pass.');
  process.exitCode = bad ? 1 : 0;
}

module.exports = { loadCore };
