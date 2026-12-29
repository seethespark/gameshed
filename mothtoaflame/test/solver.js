#!/usr/bin/env node
/* Proves every level of Moth to a Flame with the game's own simulation.
 *   node test/solver.js            searches and all checks (several minutes)
 *   node test/solver.js --quick    replay checks only, no searching (seconds)
 *   node test/solver.js 8 9        just levels 8 and 9
 *
 * PROOFS holds one tap list per level: [seconds, object]. They were found with a faster copy of
 * this search; here each is replayed and shaken, and the search looks for shorter ways in.
 * After changing a level or the pace, a failing proof means a new one is needed.
 */
'use strict';
const fs = require('fs');
const path = require('path');

const html = fs.readFileSync(path.join(__dirname, '..', 'index.html'), 'utf8');
const from = html.indexOf('/* ===== CONFIG'), to = html.indexOf('/* ===== DRAWING');
const { CONFIG, LEVELS, Sim } = new Function('"use strict";' + html.slice(from, to) + 'return { CONFIG, LEVELS, Sim };')();

const PROOFS = [
  [[0,"L0"],[5.25,"L0"]],
  [[0,"L1"],[5.5,"L1"]],
  [[0,"L0"],[2.75,"L0"],[2.75,"L2"],[7.75,"L2"]],
  [[0,"L0"],[0.5,"L3"],[4.25,"L0"]],
  [[0.25,"C0"],[5.75,"L1"],[7,"L1"],[7.25,"L0"],[10,"L0"]],
  [[0,"L3"],[4.75,"L3"],[5,"L2"],[7.5,"L2"]],
  [[0.35,"L2"],[2.75,"L0"],[4.6,"L2"],[8.35,"L0"]],
  [[0.1,"L2"],[2.1,"L2"],[4.35,"L0"],[5.1,"L0"],[6.35,"L0"]],
  [[0,"L2"],[0.85,"L2"],[4.0,"L0"],[4.25,"L1"]],
  [[0,"L1"],[0.15,"L2"],[2.15,"L2"],[2.4,"L0"],[4.9,"L1"]],
  [[0.5,"D0"],[0.65,"L1"],[4.25,"L0"],[6.0,"L1"]],
  [[0.0,"L0"],[3.35,"L2"],[3.6,"L0"],[3.85,"D0"],[5.85,"L2"]],
  [[0,"L1"],[0.35,"C1"],[0.45,"C0"],[0.85,"L1"],[1.7,"L1"],[2.6,"L1"]],
  [[0,"L2"],[0.1,"D0"],[0.25,"L0"],[2.6,"L2"],[5.15,"L1"]],
  [[0.6,"L2"],[0.85,"L3"],[2.75,"L3"],[5.35,"L3"],[7.0,"L3"]],
  [[0,"L0"],[0,"L2"],[1.75,"L2"],[3.6,"L2"],[4.95,"L2"],[8.6,"L0"]],
  [[0.85,"L0"],[3.2,"L0"],[3.55,"L2"],[5.55,"L2"],[5.7,"C0"],[14.2,"L0"]],
  [[0.1,"C0"],[9.0,"L0"],[9.1,"L2"],[10.65,"D0"],[14.65,"L0"],[14.9,"L3"],[17.25,"L3"],[20.1,"L3"],[21.45,"L3"]]
];

// What each level is about. Taking any of these away must change the least number of taps
// or leave the level impossible: otherwise it is only decoration.
const SUBJECTS = [
  ['lamp'], ['wall'], ['wall'], ['fuse'], ['candle'], ['fuse'],
  ['link'], ['link'], ['web'], ['fuse'], ['door'], ['door', 'link'],
  ['fire', 'candle'], ['fire', 'door'], ['cat'], ['cat', 'link'], ['fuse', 'candle'], ['door', 'candle', 'cat']
];
// The first house was kept as it was. Levels 2 and 4 introduce the doorway and the fuse, but both
// can be won just as cheaply without them, so they are reported and not failed.
const UNPROVEN = { 2: true, 4: true };

const DECIDE = 15;               // sim steps between decisions (0.25 s)
const BEAM = 300;                // states kept at each moment for each tap count
const BEAM_WITHOUT = 600;        // wider when an object is removed, so "impossible" is not just a miss
const MAX_T = 40;                // s of play searched
const JITTER = 0.25;             // s of random error on every tap
const BANDS = [[0.9, 1], [0.8, 0.96], [0.7, 0.93]];   // share of shaken replays that should win, by house
const LENGTH = [[2, 5], [4, 6], [5, 9]];              // least taps, by house

function advance(H, s, n) { for (let i = 0; i < n && !s.result; i++) Sim.step(H, s); }

function stateKey(s) {
  return [
    Math.round(s.x / 7), Math.round(s.y / 7), Math.round(s.vx / 18), Math.round(s.vy / 18), Math.round(s.heat * 4), s.target,
    s.lamps.map(Number).join(''), s.doors.map(Number).join(''), s.candles.map(Math.ceil).join('.'),
    s.cats.map(c => Math.round(c.wake * 2) + (c.awake ? 'a' : '')).join('.'),
    Math.ceil(s.blackout * 4), s.web, Math.round(s.held * 4), s.freed
  ].join(',');
}

// Keep a crowded moment spread over places and switch settings
function thin(list, beam) {
  if (list.length <= beam) return list;
  const cells = new Map(), first = [], rest = [];
  for (const n of list) {
    const c = Math.round(n.s.x / 28) + ',' + Math.round(n.s.y / 28) + ',' + n.s.lamps.map(Number).join('') + n.s.doors.map(Number).join('') + n.s.target;
    const seen = cells.get(c) || 0;
    cells.set(c, seen + 1);
    (seen < 2 ? first : rest).push(n);
  }
  const out = first.slice(0, beam);
  for (let i = 0; i < rest.length && out.length < beam; i++) out.push(rest[(i * 7919) % rest.length]);
  return out;
}

// Every way with k taps is tried, moment by moment, before any with k + 1, so the first
// smoke-free win found has the fewest taps the search can manage
function search(level, { beam = BEAM, maxTaps = 11, ban = '' } = {}) {
  const H = Sim.prepare(level), seen = new Set(), moments = MAX_T * 4;
  const ids = Sim.tapList(H).filter(id => !ban.includes(id[0]));
  let now = [], next = [];
  for (let q = 0; q <= moments; q++) { now.push([]); next.push([]); }
  now[0].push({ s: Sim.start(H), taps: [] });
  for (let k = 0; k <= maxTaps; k++) {
    for (let q = 0; q < moments; q++) {
      // early tap counts get a far wider beam, so that no short way in is thinned away
      for (const n of thin(now[q], k <= 1 ? beam * 20 : k === 2 ? beam * 4 : beam)) {
        for (let j = -1; j < ids.length; j++) {
          const act = j < 0 ? null : ids[j];
          if (act && (k >= maxTaps || !Sim.canTap(H, n.s, act))) continue;
          const s = Sim.clone(n.s), taps = act ? n.taps.concat([[+n.s.t.toFixed(3), act]]) : n.taps;
          if (act) Sim.tap(H, s, act);
          advance(H, s, DECIDE);
          if (s.smoked) continue;
          if (s.result === 'win') return taps;
          if (s.result) continue;
          const key = stateKey(s);
          if (seen.has(key)) continue;
          seen.add(key);
          (act ? next : now)[q + 1].push({ s, taps });
        }
      }
    }
    now = next;
    next = now.map(() => []);
  }
  return null;
}

// The level with one of its objects taken away or made inert
function without(level, what) {
  const v = Object.assign({}, level);
  if (what === 'candle') return { v, ban: 'C' };              // cannot be lit
  if (what === 'door') return { v, ban: 'D' };                // stays as it starts
  if (what === 'fuse') delete v.fuse;                         // unlimited
  else v[{ lamp: 'lamps', wall: 'walls', link: 'links', web: 'webs', fire: 'fires', cat: 'cats' }[what]] = [];
  return { v, ban: '' };
}

function replay(level, taps, maxT = 60) {
  const H = Sim.prepare(level), s = Sim.start(H);
  const list = taps.slice().sort((a, b) => a[0] - b[0]);
  let i = 0;
  while (!s.result && s.t < maxT) {
    while (i < list.length && list[i][0] <= s.t + 1e-6) Sim.tap(H, s, list[i++][1]);
    Sim.step(H, s);
  }
  return s;
}

function rng(seed) { return () => { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; }; }

// Every tap lands up to JITTER early or late, keeping their order
function robust(level, taps, runs, seed) {
  const r = rng(seed);
  let ok = 0;
  for (let k = 0; k < runs; k++) {
    let prev = 0;
    const shaken = taps.map(([t, id]) => { const u = Math.max(prev, t + (r() * 2 - 1) * JITTER); prev = u + 0.001; return [u, id]; });
    if (replay(level, shaken).result === 'win') ok++;
  }
  return ok / runs;
}

// Exhaustive: one tap on anything at any tenth of a second
function oneTapWins(level) {
  const H = Sim.prepare(level), s = Sim.start(H);
  for (let k = 0; s.t < 30 && !s.result; k++) {
    for (const id of Sim.tapList(H)) {
      const c = Sim.clone(s);
      if (!Sim.tap(H, c, id)) continue;
      while (!c.result && c.t < s.t + 25) Sim.step(H, c);
      if (c.result === 'win') return true;
    }
    advance(H, s, 6);
  }
  return false;
}

// Random play, watching for a moth that wants to move and cannot (snagged on a corner)
function longestSnag(level, runs) {
  const H = Sim.prepare(level), ids = Sim.tapList(H), r = rng(11);
  let worst = 0, where = '';
  for (let k = 0; k < runs; k++) {
    const s = Sim.start(H);
    let mark = [s.x, s.y], since = 0;
    while (!s.result && s.t < 40) {
      if (r() < CONFIG.step / 1.5 && ids.length) Sim.tap(H, s, ids[Math.floor(r() * ids.length)]);
      Sim.step(H, s);
      let far = false;
      if (s.target && s.web < 0) {
        const lit = Sim.lights(H, s).concat([{ key: 'M', x: level.moon[0], y: level.moon[1] }]);
        const tg = lit.find(l => l.key === s.target);
        far = tg && Math.hypot(tg.x - s.x, tg.y - s.y) > 40;
      }
      if (!far || Math.hypot(s.x - mark[0], s.y - mark[1]) > 12) { mark = [s.x, s.y]; since = s.t; }
      else if (s.t - since > worst) { worst = s.t - since; where = Math.round(s.x) + ',' + Math.round(s.y); }
    }
  }
  return { worst, where };
}

// An answer made only of switching plain lamps on and off again
function pairsOnly(level, taps) {
  return taps.every(([, id]) => id[0] === 'L' && !(level.links || []).some(p => p.includes(+id.slice(1))) &&
    taps.filter(x => x[1] === id).length % 2 === 0);
}

const args = process.argv.slice(2);
const quick = args.includes('--quick');
const which = args.filter(a => /^\d+$/.test(a)).map(Number);
const list = which.length ? which : LEVELS.map((l, i) => i + 1);
let failures = 0;
const paired = [];

console.log('lvl  name                  house par least proof jitter  1-tap  snag  without each subject (least taps)   verdict');
for (const n of list) {
  const level = LEVELS[n - 1], taps = PROOFS[n - 1], bad = [];
  const end = replay(level, taps);
  const jit = robust(level, taps, 400, 99);
  const idle = replay(level, []);
  const one = oneTapWins(level);
  const snag = longestSnag(level, 60);
  const [lo, hi] = BANDS[level.house];
  let least = null;
  const needs = [];
  if (!quick) {
    const found = search(level, { maxTaps: taps.length });
    least = found ? Math.min(found.length, taps.length) : taps.length;
    const [few, many] = LENGTH[level.house];
    if (least < few || least > many) bad.push('length outside ' + few + '-' + many);
    for (const what of SUBJECTS[n - 1]) {
      const { v, ban } = without(level, what);
      const other = search(v, { beam: BEAM_WITHOUT, maxTaps: least, ban });
      const mattered = !other || other.length !== least;
      needs.push(what + ': ' + (other ? other.length : 'none') + (mattered ? '' : UNPROVEN[n] ? ' (same, exempt)' : ' (same)'));
      if (!mattered && !UNPROVEN[n]) bad.push(what + ' not needed');
    }
  }
  if (end.result !== 'win') bad.push('proof loses');
  if (end.smoked) bad.push('proof smokes');
  if (taps.length > level.par) bad.push('proof over par');
  if (jit < lo - 0.005 || jit > hi + 0.005) bad.push('jitter outside ' + lo * 100 + '-' + hi * 100 + '%');
  if (idle.result === 'win') bad.push('wins by doing nothing');
  if (one && n > 2) bad.push('one tap wins');
  if (snag.worst > 3) bad.push('snags at ' + snag.where);
  if (pairsOnly(level, taps)) paired.push(n);
  if (bad.length) failures++;
  console.log([
    String(n).padStart(3), level.name.padEnd(21), String(level.house + 1).padStart(4), String(level.par).padStart(4),
    String(least === null ? '-' : least).padStart(5), String(taps.length).padStart(5), (Math.round(jit * 100) + '%').padStart(6),
    (one ? 'yes' : 'no').padStart(6), (snag.worst.toFixed(1) + 's').padStart(5),
    ' ' + (needs.join(', ') || '-').padEnd(36), bad.length ? 'FAIL ' + bad.join('; ') : 'ok'
  ].join(' '));
}

console.log('answers that are only lamp on/off pairs: levels ' + (paired.join(', ') || 'none'));
if (paired.some(n => n > 6)) { failures++; console.log('FAIL a later level is just lamps in pairs'); }
console.log(failures ? failures + ' failure(s)' : 'all ' + list.length + ' level(s) proven');
process.exit(failures ? 1 : 0);
