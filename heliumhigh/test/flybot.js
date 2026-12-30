#!/usr/bin/env node
/* Flies Helium High with simple bots, using the game's own simulation, to prove that no
 * flyer is simply better than the others and that the puffer still flies as it did.
 *   node test/flybot.js             all checks, 600 runs for each flyer and skill
 *   node test/flybot.js --quick     all checks, fewer runs (well under a minute)
 *   node test/flybot.js --record OLD.html   rewrite puffer-baseline.json from that game
 *
 * Exits non-zero if a flyer's median score is more than 15% from the puffer's at any skill,
 * or if any puffer run differs from puffer-baseline.json. That file was recorded from the
 * game as it was before there was a choice of flyer. Record it again only when a change is
 * meant to alter how the puffer plays (a new hazard, say), and say so in the pull request.
 */
'use strict';
const fs = require('fs');
const path = require('path');

function load(file) {
  const html = fs.readFileSync(file, 'utf8');
  const from = html.indexOf('const CONFIG = {'), to = html.indexOf(' * Scenery:');
  if (from < 0 || to < 0) throw new Error(`${file}: cannot find the simulation`);
  return new Function('"use strict";' + html.slice(from, html.lastIndexOf('/*', to)) + 'return { CONFIG, Sim };')();
}

// mulberry32: small, seedable and good enough for a game.
function random(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const STEP = 1 / 60;
const LIMIT = 900; // s. A run still going is scored as it stands.

/* every: steps between decisions. error: px of aim wobble. margin: px of room wanted from a
 * bird. sight: s ahead that birds are noticed. over: helium above level float before burping.
 * hot: heat that prompts a burp. */
const SKILLS = {
  novice: { every: 20, error: 55, margin: 0, sight: 0.6, over: 0.3, hot: 75, lead: false },
  average: { every: 10, error: 26, margin: 8, sight: 1.0, over: 0.26, hot: 60, lead: true },
  expert: { every: 4, error: 8, margin: 10, sight: 1.4, over: 0.28, hot: 45, lead: true }
};

const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));

// Chooses the controls from what a player can see, plus how this flyer is known to float.
function decide(CONFIG, g, skill, rand) {
  const p = g.player, stats = p.stats || CONFIG.PLAYER;
  const float = stats.GRAVITY / stats.LIFT;
  const line = CONFIG.WORLD.HEIGHT * CONFIG.WORLD.HEAT_ZONE_FRACTION;
  const ground = CONFIG.WORLD.HEIGHT - CONFIG.WORLD.GROUND_HEIGHT;

  let target = null, cost = Infinity;
  for (const b of g.balloons) {
    if (b.type === 'lead' || b.x < p.x - p.r * 0.5 || b.x > g.viewW) continue;
    if (b.type === 'ice' && g.heat < 30) continue;
    if (b.y < line && (b.type !== 'gold' || g.heat > 25)) continue;
    const t = Math.max(0.05, (b.x - p.x) / (g.scrollSpeed - b.vx));
    const climb = b.y - p.y;
    // Far in height for the time left is as good as out of reach.
    const c = t + Math.abs(climb) / 150 + (Math.abs(climb) > 40 + 200 * t ? 10 : 0) - (b.type === 'gold' ? 0.5 : 0);
    if (c < cost) { cost = c; target = b; }
  }
  let aim = target ? target.y + (rand() * 2 - 1) * skill.error : CONFIG.WORLD.HEIGHT * 0.55;
  let burp = p.buoyancy > Math.min(0.97, float + skill.over) || (g.heat > skill.hot && p.buoyancy > float - 0.1);

  if (skill.lead) {
    for (const b of g.balloons) {
      if (b.type !== 'lead' || p.buoyancy > float + 0.15) continue;
      const dx = b.x - p.x;
      if (dx > 0 && dx < 220 && Math.abs(b.y - p.y) < p.r + b.r + 8) aim = b.y + (p.y < b.y ? -1 : 1) * (p.r + b.r + 25);
    }
  }

  for (const b of g.birds) {
    if (b.state === 'blasted') continue;
    const speed = b.state === 'warn' ? g.scrollSpeed + CONFIG.BIRDS.HAWK_SPEED : -b.vx;
    const dx = b.state === 'warn' ? g.viewW - p.x + b.warnTimer * speed : b.x - p.x;
    const t = dx / speed;
    if (t < -0.05 || t > skill.sight) continue;
    const room = p.r + b.r + skill.margin;
    if (Math.abs(b.y - p.y) >= room) continue;
    const up = b.y > p.y ? b.y - room > p.r : b.y + room > ground - p.r;
    aim = b.y + (up ? -1 : 1) * (room + 20);
    if (t < 0.2 && b.state === 'fly' && p.buoyancy > float - 0.05) burp = true;
  }

  const where = p.y + p.vy * 0.45;
  return {
    y: clamp((aim - where) / 35, -1, 1),
    x: clamp((g.viewW * 0.3 - p.x - p.vx * 0.3) / 60, -1, 1),
    burp
  };
}

function fly({ CONFIG, Sim }, flyer, skill, seed, width) {
  const g = Sim.create(width, random(seed), flyer);
  Sim.start(g);
  const rand = random(seed ^ 0x5bf03635);
  let input = { x: 0, y: 0, burp: false };
  let step = 0;
  for (; step < LIMIT / STEP && g.mode !== 'over'; step++) {
    if (step % skill.every === 0 && g.mode === 'playing') input = decide(CONFIG, g, skill, rand);
    Sim.update(g, input, STEP);
    input.burp = false;
    g.events.length = 0;
  }
  return { score: g.score, distance: g.distance, eaten: g.balloonsEaten, steps: step, death: g.deathReason || 'none', y: g.player.y };
}

const median = list => {
  const s = [...list].sort((a, b) => a - b);
  return (s[(s.length - 1) >> 1] + s[s.length >> 1]) / 2;
};

const BASELINE = path.join(__dirname, 'puffer-baseline.json');
const BASELINE_RUNS = 40;
const WIDTHS = [1280, 720]; // a laptop, and the narrowest view (a phone held upright)

const row = r => [r.score, r.distance, r.eaten, r.steps, r.death, r.y];

function pufferRuns(game) {
  const out = {};
  for (const width of WIDTHS) {
    for (const [name, skill] of Object.entries(SKILLS)) {
      out[`${name}@${width}`] = Array.from({ length: BASELINE_RUNS }, (_, i) => row(fly(game, 'puffer', skill, i + 1, width)));
    }
  }
  return out;
}

// The few rules that only some flyers have, checked directly.
function rules({ CONFIG, Sim }) {
  const faults = [];
  const check = (ok, what) => { if (!ok) faults.push(what); };
  const meetBird = g => {
    const p = g.player;
    g.birds = [{ id: 0, type: 'gull', state: 'fly', x: p.x, y: p.y, vx: 0, vy: 0, r: 20, phase: 0, warnTimer: 0, targetY: p.y, scored: false, angle: 0, gap: Infinity }];
    g.events.length = 0;
    Sim.update(g, { x: 0, y: 0 }, STEP);
    return g.events.map(e => e.type);
  };
  for (const id of Object.keys(CONFIG.CHARACTERS)) {
    const g = Sim.create(1280, random(1), id);
    Sim.start(g);
    for (let n = 0; n < g.player.stats.KNOCKS; n++) {
      const before = g.player.buoyancy;
      check(meetBird(g).includes('shrug') && g.player.buoyancy > before - 0.01, `${id} does not shrug off a knock`);
      g.player.invuln = 0;
    }
    check(meetBird(g).includes('birdHit'), `${id} cannot be hit`);
    Sim.choose(g, 'puffer');
    check(g.player.character === id, `${id} could be swapped in mid-flight`);
    Sim.start(g);
    check(g.player.knocks === g.player.stats.KNOCKS, `${id} does not get its knocks back for a new run`);
  }
  const g = Sim.create(1280, random(1), 'toString');
  check(g.player.character === 'puffer', 'an unknown flyer is not the puffer');
  Sim.choose(g, 'cow');
  check(g.player.character === 'cow', 'a flyer cannot be chosen before a run');
  return faults;
}

function main(args) {
  if (args[0] === '--record') {
    if (!args[1]) throw new Error('--record needs the old index.html');
    const runs = pufferRuns(load(args[1]));
    const lines = Object.entries(runs).map(([k, v]) => `${JSON.stringify(k)}: ${JSON.stringify(v)}`);
    fs.writeFileSync(BASELINE, `{\n${lines.join(',\n')}\n}\n`);
    console.log(`recorded ${BASELINE}`);
    return 0;
  }
  const quick = args.includes('--quick');
  const runs = quick ? 200 : 600;
  const game = load(args.find(a => a.endsWith('.html')) || path.join(__dirname, '..', 'index.html'));
  let failed = 0;

  const before = JSON.parse(fs.readFileSync(BASELINE, 'utf8')), now = pufferRuns(game);
  for (const key of Object.keys(now)) {
    const differ = now[key].filter((r, i) => JSON.stringify(r) !== JSON.stringify(before[key][i])).length;
    if (differ) { failed++; console.log(`FAIL puffer ${key}: ${differ} of ${BASELINE_RUNS} runs differ from the baseline`); }
  }
  if (!failed) console.log('ok   the puffer flies exactly as the baseline');

  for (const fault of rules(game)) { failed++; console.log(`FAIL ${fault}`); }

  const flyers = Object.keys(game.CONFIG.CHARACTERS);
  for (const width of WIDTHS) {
    // The narrow view is shorter in warning, so it is checked with fewer runs.
    const n = width === WIDTHS[0] ? runs : runs / 2;
    for (const [name, skill] of Object.entries(SKILLS)) {
      let base = 0;
      for (const flyer of flyers) {
        const results = Array.from({ length: n }, (_, i) => fly(game, flyer, skill, 1000 + i, width));
        const mid = median(results.map(r => r.score));
        if (flyer === 'puffer') base = mid;
        const off = (mid / base - 1) * 100;
        const bad = !(Math.abs(off) <= 15);
        if (bad) failed++;
        const seconds = median(results.map(r => r.steps * STEP));
        const sun = results.filter(r => r.death === 'sun').length / n * 100;
        console.log(`${bad ? 'FAIL' : 'ok  '} ${String(width).padEnd(5)} ${name.padEnd(8)} ${flyer.padEnd(10)} median ${String(mid).padStart(6)}  ${(off >= 0 ? '+' : '') + off.toFixed(1)}%  ${seconds.toFixed(0)} s  ${sun.toFixed(0)}% sun`);
      }
    }
  }
  console.log(failed ? `${failed} check(s) failed` : 'all checks passed');
  return failed ? 1 : 0;
}

process.exitCode = main(process.argv.slice(2));
