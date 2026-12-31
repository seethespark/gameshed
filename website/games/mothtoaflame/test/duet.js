#!/usr/bin/env node
/* Proves every house for two (SPEC.md §8) with the game's own simulation.
 *   node test/duet.js           wide searches as well (several minutes)
 *   node test/duet.js --quick   replays, and narrower searches (under a minute)
 *   node test/duet.js 3 4       just those houses
 * For each: two win it without smoke, also with the friend's taps late; neither wins it alone, even
 * smoking; neither can get away with one tap; and taking its idea away changes the answer.
 * PROOFS were found by this search; after changing a house a new one is needed (node test/duet.js --find).
 */
'use strict';
const fs = require('fs');
const path = require('path');

const html = fs.readFileSync(path.join(__dirname, '..', 'index.html'), 'utf8');
const from = html.indexOf('/* ===== CONFIG'), to = html.indexOf('/* ===== DRAWING');
const { DUETS, DUO, Sim } = new Function('"use strict";' + html.slice(from, to) + 'return { DUETS, DUO, Sim };')();

const PROOFS = [
  [[0,"L0"],[0.5,"L1"],[0.75,"L0"],[6.75,"L1"]],
  [[0,"L0"],[0.25,"L1"],[0.5,"D0"],[0.75,"L0"],[1,"L1"],[1.75,"L1"],[9.5,"L1"]],
  [[0,"L0"],[4,"L0"],[4.25,"L1"],[8.25,"L1"],[12,"L0"]],
  [[0,"L0"],[0.25,"C0"],[0.5,"L1"],[2.5,"C1"],[2.75,"L0"],[4.25,"L1"]],
  [[0,"L0"],[3.75,"L0"],[4.75,"L1"],[6,"L1"],[6.5,"L1"],[8,"L1"]],
  [[0,"L0"],[1.25,"L0"],[1.5,"L1"],[8,"L1"],[8.25,"L2"],[12.25,"L0"]],
  [[0,"L0"],[1.25,"L1"],[1.5,"L0"],[5.25,"L2"],[5.5,"L1"],[8.25,"L2"],[9,"L2"],[10.5,"L2"]],
  [[0,"L0"],[4.5,"L0"],[5,"L1"],[11,"L2"],[11.25,"L1"],[13.5,"L1"],[14.75,"L2"],[15.25,"L1"]],
  [[0,"L0"],[4.25,"L0"],[5,"L1"],[11.5,"L1"],[12,"L2"],[18,"L2"],[18.5,"L2"],[19.25,"L3"],[19.5,"L2"],[20,"L3"]],
  [[0,"L2"],[2.75,"L2"],[4,"L0"],[4.25,"D0"],[7.5,"L0"],[7.75,"L0"],[10.5,"L0"],[10.75,"L3"],[16.5,"L3"]]
];

// The idea of each house; 'turns' is the taking of turns itself, which the searches alone prove.
const IDEAS = ['turns', 'door', 'link', 'candle', 'web', 'fuse', 'fire', 'cat', 'turns', 'door'];
const JITTER = 0.2, LAG = 0.3;

const DECIDE = 15, MAX_T = 40;
  function advance(H, s, n) { for (let i = 0; i < n && !s.result; i++) Sim.step(H, s); }
  const key = s => [Math.round(s.x / 7), Math.round(s.y / 7), Math.round(s.vx / 18), Math.round(s.vy / 18), Math.round(s.heat * 4), s.target,
    s.lamps.map(Number).join(''), s.doors.map(Number).join(''), s.candles.map(Math.ceil).join('.'),
    s.cats.map(c => Math.round(c.wake * 2) + (c.awake ? 'a' : '')).join('.'), Math.ceil(s.blackout * 4), s.web, Math.round(s.held * 4), s.freed, s.taps ? 1 : 0].join(',');
  function thin(list, beam) {
    if (list.length <= beam) return list;
    const cells = new Map(), first = [], rest = [];
    for (const n of list) {
      const c = Math.round(n.s.x / 28) + ',' + Math.round(n.s.y / 28) + ',' + n.s.lamps.map(Number).join('') + n.s.doors.map(Number).join('') + n.s.target;
      const seen = cells.get(c) || 0; cells.set(c, seen + 1); (seen < 2 ? first : rest).push(n);
    }
    const out = first.slice(0, beam);
    for (let i = 0; i < rest.length && out.length < beam; i++) out.push(rest[(i * 7919) % rest.length]);
    return out;
  }
  /* The house waits for the first tap. `who`: only that player's things. `most`: [player, taps] at most. */
  function search(level, { beam = 200, maxTaps = 10, who = null, most = null, smoke = false, ban = '' } = {}) {
    const H = Sim.prepare(level), seen = new Set(), moments = MAX_T * 4;
    const ids = Sim.tapList(H).filter(id => (who === null || level.owners[id] === who) && !ban.includes(id[0]));
    let now = [], next = [];
    for (let q = 0; q <= moments; q++) { now.push([]); next.push([]); }
    now[0].push({ s: Sim.start(H), taps: [], mine: 0 });
    for (let k = 0; k <= maxTaps; k++) {
      for (let q = 0; q < moments; q++) {
        for (const n of thin(now[q], k <= 1 ? beam * 20 : k === 2 ? beam * 4 : beam)) {
          for (let j = -1; j < ids.length; j++) {
            const act = j < 0 ? null : ids[j];
            if (!act && !n.s.taps) continue;                      // nothing moves before the first tap
            const counted = act && most && level.owners[act] === most[0] ? 1 : 0;
            if (act && (k >= maxTaps || !Sim.canTap(H, n.s, act) || (most && n.mine + counted > most[1]))) continue;
            const s = Sim.clone(n.s), taps = act ? n.taps.concat([[+n.s.t.toFixed(3), act]]) : n.taps;
            if (act) Sim.tap(H, s, act);
            advance(H, s, DECIDE);
            if (s.smoked && !smoke) continue;
            if (s.result === 'win') return taps;
            if (s.result) continue;
            const id = key(s) + (most ? ':' + (n.mine + counted) : '') + (s.smoked ? 's' : '');
            if (seen.has(id)) continue;
            seen.add(id);
            (act ? next : now)[q + 1].push({ s, taps, mine: n.mine + counted });
          }
        }
      }
      now = next; next = now.map(() => []);
    }
    return null;
  }
  /* Replays a proof; `lag` seconds (or a function giving them) holds back every tap of player 1, as
     the network does a friend's. */
  function replay(level, taps, lag = 0, maxT = 60) {
    const H = Sim.prepare(level), s = Sim.start(H);
    let prev = 0;
    const list = taps.map(([t, id]) => { const at = Math.max(prev, t + (level.owners[id] === 1 ? (typeof lag === 'function' ? lag() : lag) : 0)); prev = at; return [at, id]; });
    let i = 0;
    while (!s.result && s.t < maxT) {
      while (i < list.length && (list[i][0] <= s.t + 1e-6 || !s.taps)) Sim.tap(H, s, list[i++][1]);
      Sim.step(H, s);
    }
    return s;
  }

const searchWithout = (v, ban, maxTaps) => search(v, { beam: 500, maxTaps, ban });
function rng(seed) { return () => { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; }; }
// taps land early or late, and the friend's later still
function robust(level, taps, runs) {
  const r = rng(99);
  let ok = 0;
  for (let k = 0; k < runs; k++) {
    const shaken = taps.map(([t, id]) => [Math.max(0, t + (r() * 2 - 1) * JITTER), id]).sort((a, b) => a[0] - b[0]);
    if (replay(level, shaken, () => r() * LAG).result === 'win') ok++;
  }
  return ok / runs;
}
function without(level, what) {
  const v = Object.assign({}, level);
  if (what === 'door') return { v, ban: 'D' };
  if (what === 'candle') return { v, ban: 'C' };
  if (what === 'fuse') delete v.fuse;
  else v[{ link: 'links', web: 'webs', fire: 'fires', cat: 'cats' }[what]] = [];
  return { v, ban: '' };
}

const args = process.argv.slice(2);
const quick = args.includes('--quick');
const which = args.filter(a => /^\d+$/.test(a)).map(Number);
const list = which.length ? which : DUETS.map((l, i) => i + 1);
let failures = 0;
for (const n of list) {
  const level = Object.assign({ pace: DUO.pace }, DUETS[n - 1]), bad = [];
  if (args.includes('--find')) { console.log(n, JSON.stringify(search(level, { beam: 200, maxTaps: 12 }))); continue; }
  const taps = PROOFS[n - 1];
  const end = replay(level, taps), late = replay(level, taps, 0.2), jit = robust(level, taps, 200);
  const count = [0, 1].map(p => taps.filter(x => level.owners[x[1]] === p).length);
  if (end.result !== 'win' || end.smoked) bad.push('the proof does not win cleanly');
  if (late.result !== 'win') bad.push('loses with a late friend');
  if (jit < 0.6) bad.push('too fiddly');
  if (Math.min(...count) < 2) bad.push('a player has too little to do');
  if (replay(level, []).result === 'win') bad.push('wins by doing nothing');
  for (const p of [0, 1]) {
    // exhaustive enough to matter: only that player's things, smoke allowed
    if (search(level, { who: p, beam: quick ? 60 : 800, maxTaps: quick ? 7 : 12, smoke: true })) bad.push('player ' + (p + 1) + ' can do it alone');
    if (search(level, { most: [p, 1], beam: quick ? 60 : 500, maxTaps: taps.length + (quick ? 0 : 2) })) bad.push('player ' + (p + 1) + ' need only tap once');
  }
  let idea = IDEAS[n - 1];
  if (!quick && idea !== 'turns') {
    const best = search(level, { beam: 500, maxTaps: taps.length });
    const least = best ? Math.min(best.length, taps.length) : taps.length;
    const { v, ban } = without(level, idea);
    const other = searchWithout(v, ban, least);
    idea += ': ' + (other ? other.length : 'none') + ' without, ' + least + ' with';
    if (other && other.length === least) bad.push(IDEAS[n - 1] + ' not needed');
  }
  if (bad.length) failures++;
  console.log(String(n).padStart(2), level.name.padEnd(28), 'taps', count.join('+'), 'robust', Math.round(jit * 100) + '%', idea.padEnd(30), bad.length ? 'FAIL ' + bad.join('; ') : 'ok');
}
console.log(failures ? failures + ' failure(s)' : 'all ' + list.length + ' house(s) for two proven');
process.exit(failures ? 1 : 0);
