#!/usr/bin/env node
/* Flies Helium High with simple bots, using the game's own simulation, to prove that no
 * flyer is simply better than the others and that the puffer still flies as it did.
 *   node test/flybot.js             all checks, 600 runs for each flyer and skill
 *   node test/flybot.js --quick     all checks, fewer runs (under a minute)
 *   node test/flybot.js --record OLD.html   rewrite puffer-baseline.json from that game
 *
 * Exits non-zero if a flyer's median score is more than 10% from the puffer's at any skill,
 * if there is no way past a cloud or kite, or if any puffer run differs from puffer-baseline.json. That file was recorded from the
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
  return new Function('"use strict";' + html.slice(from, html.lastIndexOf('/*', to)) + 'return { CONFIG, Sim, Duet: typeof Duet === "undefined" ? null : Duet };')();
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
// % from the puffer's median. A quick run is too small to measure that finely: its medians wander by
// about 10% from seed set to seed set, so it only catches what is well out.
const LIMIT_OFF = { full: 10, quick: 20 };
const LIMIT = 900; // s. A run still going is scored as it stands.

/* every: steps between decisions. error: px of aim wobble. margin: px of room wanted from a
 * bird. sight: s ahead that birds are noticed. over: helium above level float before burping.
 * hot: heat that prompts a burp. spot: s of a cloud's charge before it is acted on. ride: goes out of
 * its way for a tailwind. */
const SKILLS = {
  novice: { every: 20, error: 55, margin: 0, sight: 0.6, over: 0.3, hot: 75, lead: false, spot: 0.6, ride: false },
  average: { every: 10, error: 26, margin: 8, sight: 1.0, over: 0.26, hot: 60, lead: true, spot: 0.3, ride: true },
  expert: { every: 4, error: 8, margin: 10, sight: 1.4, over: 0.28, hot: 45, lead: true, spot: 0.15, ride: true }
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

  let home = g.viewW * 0.3;
  const w = g.sky ? g.sky.now : null;
  if (w && w.kind === 'gust' && w.state === 'blow' && w.dir > 0 && skill.ride &&
      w.x < p.x + 250 && w.x + CONFIG.WIND.LENGTH > p.x && Math.abs(aim - w.y) < 130) {
    aim = clamp(aim, w.y - CONFIG.WIND.HALF_HEIGHT / 2, w.y + CONFIG.WIND.HALF_HEIGHT / 2);
  }
  if (w && w.kind === 'cloud' && (w.state === 'strike' || (w.state === 'charge' && CONFIG.STORM.CHARGE - w.timer >= skill.spot))) {
    const clear = CONFIG.STORM.BOLT_HALF_WIDTH + p.r + 12;
    if (p.y > w.y - p.r && Math.abs(p.x - w.x) < clear) {
      home = w.x + (p.x >= w.x || w.x - clear < p.r + 12 ? 1 : -1) * (clear + 40);
    } else if (p.y > w.y - p.r) home = p.x;
  }
  if (w && w.kind === 'kite' && w.state !== 'wait') {
    const speed = g.scrollSpeed || 200;
    const dx = w.state === 'warn' ? g.viewW - p.x + w.timer * speed : w.x - p.x;
    if (dx > -(p.r + 30) && dx / speed < skill.sight * 1.6) {
      const room = p.r + 8 + skill.margin;
      const over = w.y - room, under = w.y + CONFIG.KITE.LENGTH + room;
      // A full flyer rises easily and an empty one sinks easily.
      const goOver = under > ground - p.r * 0.5 || (over > p.r && p.y - over < under - p.y + (p.buoyancy - float) * 500);
      aim = goOver ? over - 25 : under + 25;
      burp = !goOver && p.y < under && p.buoyancy > float - 0.05;
    }
  }

  const where = p.y + p.vy * 0.45;
  return {
    y: clamp((aim - where) / 35, -1, 1),
    x: clamp((home - p.x - p.vx * 0.3) / 60, -1, 1),
    burp
  };
}

// While a cloud or kite is in the sky there must be no bird to get round as well.
const crowded = g => !!g.sky && !!g.sky.now && g.sky.now.kind !== 'gust' && g.sky.now.state !== 'wait' &&
  g.birds.some(b => b.state !== 'blasted');

function fly({ CONFIG, Sim }, flyer, skill, seed, width) {
  const g = Sim.create(width, random(seed), flyer);
  Sim.start(g);
  const rand = random(seed ^ 0x5bf03635);
  let input = { x: 0, y: 0, burp: false };
  let step = 0, hits = 0, broken = 0, seen = null;
  const met = {};
  for (; step < LIMIT / STEP && g.mode !== 'over'; step++) {
    if (step % skill.every === 0 && g.mode === 'playing') input = decide(CONFIG, g, skill, rand);
    Sim.update(g, input, STEP);
    input.burp = false;
    for (const e of g.events) if (e.type === 'hazardHit') hits++;
    g.events.length = 0;
    const now = g.sky && g.sky.now;
    if (now && now !== seen) {
      seen = now;
      if (!(now.kind in met)) met[now.kind] = g.distance;
    }
    if (crowded(g)) broken++;
  }
  return { met, hits, broken, score: g.score, distance: g.distance, eaten: g.balloonsEaten, steps: step, death: g.deathReason || 'none', y: g.player.y };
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
  if (CONFIG.SKY) weatherRules({ CONFIG, Sim }, check);
  return faults;
}

const BLAND = { x: 0, y: 0 };

// A run with nothing in it but one flyer, held where it is put.
function alone({ Sim }, flyer, width, now) {
  const g = Sim.create(width, random(1), flyer);
  Sim.start(g);
  g.balloons = [];
  g.nextSpawnAt = Infinity;
  g.mercyTimer = Infinity; // a rescue balloon would change the question
  g.sky.now = now;
  g.sky.due = Infinity;
  return g;
}

function step(Sim, g, input = BLAND) {
  g.events.length = 0;
  Sim.update(g, input, STEP);
  return g.events.map(e => e.type);
}

function weatherRules(game, check) {
  const { CONFIG, Sim } = game;
  const struck = (dx, dy, state) => {
    const g = alone(game, 'puffer', 1280, { kind: 'cloud', state, timer: state === 'strike' ? 0.2 : 1, x: 400, y: 240 });
    Object.assign(g.player, { x: 400 + dx, y: 240 + dy, vx: 0, vy: 0 });
    return step(Sim, g).includes('hazardHit');
  };
  check(struck(0, 150, 'strike'), 'a strike does not hit beneath the cloud');
  check(!struck(0, -90, 'strike'), 'a strike hits above the cloud');
  check(!struck(150, 150, 'strike'), 'a strike hits well to one side');
  check(!struck(0, 0, 'charge') && !struck(0, 150, 'charge'), 'a cloud hurts before it strikes');

  const tangled = y => {
    const g = alone(game, 'puffer', 1280, { kind: 'kite', state: 'fly', timer: 0, x: 400, y: 280 });
    Object.assign(g.player, { x: 400, y, vx: 0, vy: 0 });
    return step(Sim, g).includes('hazardHit');
  };
  check(tangled(300) && tangled(440), 'a kite or its string cannot be flown into');
  check(!tangled(200) && !tangled(540), 'a kite catches what goes over or under it');

  const blown = dir => {
    const g = alone(game, 'puffer', 1280, dir && { kind: 'gust', state: 'blow', timer: 0, x: 0, y: 360, dir });
    const x = g.player.x;
    for (let i = 0; i < 30; i++) step(Sim, g);
    return { moved: g.player.x - x, scroll: g.scrollSpeed, helium: g.player.buoyancy };
  };
  const still = blown(0), along = blown(1), back = blown(-1);
  check(along.moved > 20 && along.scroll > still.scroll && along.helium > still.helium, 'a tailwind does not push, speed up and save helium');
  check(back.moved < -20 && back.scroll < still.scroll, 'a headwind does not push back and slow down');
}

/* Is there a way past every cloud and kite? Each flyer is put at many heights, places and helium
 * levels as one is announced, and flown with a few simple plans using the game's own physics,
 * with no bubble and no moment of safety to hide behind. One plan must get through untouched.
 * A start that ends the run even in an empty sky is not counted. */
function wayThrough(game) {
  const { CONFIG, Sim } = game;
  const faults = [];
  let tried = 0;
  const expert = SKILLS.expert, keen = Object.assign({}, expert, { spot: 0 });
  const survives = (g, plan) => {
    let hit = false, steps = 0;
    // Past it: the lightning is spent, or the kite is behind.
    const past = w => !w || w.state === 'spent' || (w.kind === 'kite' && w.state === 'fly' && w.x < g.player.x - g.player.r - CONFIG.KITE.HALF_WIDTH);
    do {
      const events = step(Sim, g, plan(g));
      hit = hit || events.includes('hazardHit');
      g.player.invuln = 0;
      steps++;
    } while (!hit && g.mode === 'playing' && !past(g.sky.now) && steps < 900);
    return !hit && g.mode === 'playing';
  };
  const hold = (y, x) => g => {
    const p = g.player, float = p.stats.GRAVITY / p.stats.LIFT;
    return {
      y: clamp((y - p.y - p.vy * 0.45) / 35, -1, 1),
      x: clamp((x - p.x - p.vx * 0.3) / 60, -1, 1),
      burp: p.y < y - 60 && p.buoyancy > float
    };
  };
  for (const width of WIDTHS) {
    for (const flyer of Object.keys(CONFIG.CHARACTERS)) {
      for (const kind of ['cloud', 'kite']) {
        const [low, high] = kind === 'cloud' ? [CONFIG.STORM.TOP, CONFIG.STORM.BOTTOM] : [CONFIG.KITE.TOP, CONFIG.KITE.BOTTOM];
        for (const height of [low, (low + high) / 2, high]) {
          for (const y of [160, 260, 360, 460, 540]) {
            for (const buoyancy of [0.15, 0.4, 0.6, 0.8, 1]) {
              for (const across of [0.1, 0.3, 0.6, 0.95]) {
                for (const distance of [1000, 3000]) {
                  const set = () => {
                    const g = alone(game, flyer, width, {
                      kind, state: kind === 'cloud' ? 'drift' : 'warn', timer: kind === 'cloud' ? 0 : CONFIG.KITE.WARN,
                      x: kind === 'cloud' ? width + CONFIG.STORM.HALF_WIDTH : width - CONFIG.SKY.WARN_INSET, y: height
                    });
                    g.scrollX = distance * CONFIG.WORLD.PX_PER_METRE;
                    const x = clamp(width * across, 80, width - 80);
                    Object.assign(g.player, { x, y, buoyancy, knocks: 0, r: g.player.stats.RADIUS_MIN + (g.player.stats.RADIUS_MAX - g.player.stats.RADIUS_MIN) * buoyancy });
                    return g;
                  };
                  const empty = set();
                  empty.sky.now = null;
                  if (!survives(Object.assign(empty, { sky: { now: { kind: 'gust', state: 'warn', timer: 1.5, dir: 1 }, due: Infinity, met: {} } }), hold(360, width * 0.3))) continue;
                  tried++;
                  const rand = () => 0.5;
                  const plans = kind === 'cloud'
                    ? [g => decide(CONFIG, g, keen, rand), hold(360, width * 0.1), hold(360, width * 0.9), hold(120, width * 0.3), hold(480, width * 0.5)]
                    : [g => decide(CONFIG, g, expert, rand), hold(height - 90, width * 0.2), hold(height + CONFIG.KITE.LENGTH + 80, width * 0.2), hold(height - 110, width * 0.1), hold(600, width * 0.1)];
                  // Slip aside at the height you are at, without the forward dash of a burp.
                  if (kind === 'cloud') for (const x of [0.1, 0.9]) plans.push(g => ({ ...hold(y, width * x)(g), burp: false }));
                  if (!plans.some(plan => survives(set(), plan))) {
                    faults.push(`no way past a ${kind} at ${height} for ${flyer} at ${width}: y ${y}, helium ${buoyancy}, x ${across}, ${distance} m`);
                  }
                }
              }
            }
          }
        }
      }
    }
  }
  return { faults, tried };
}

/* Today's sky. A "ghost" is carried through a day's course, untouched, at a set place on the
 * screen, and writes down everything as it appears. Ghosts of every flyer, near either edge (so
 * travelling at different speeds), at different frame rates and on different screens must write
 * the same list. */
const FRAMES = {
  '60 fps': () => 1 / 60,
  '30 fps': () => 1 / 30,
  '144 fps': () => 1 / 144,
  uneven: n => [0.004, 0.09, 0.017, 0.05][n % 4]
};
const FAR = 4000; // m of each day's sky compared

function ghost({ CONFIG, Sim }, day, { flyer, across, frames, screen, helium = 0.6, heat = 0 }) {
  const g = Sim.create(screen, Math.random, flyer, day);
  Sim.start(g);
  const seen = new Set(), list = [], faults = [];
  const about = t => Math.round(t * 1000) / 1000;
  const look = () => {
    for (const thing of [...g.balloons, ...g.birds, g.sky.now]) {
      if (!thing || seen.has(thing)) continue;
      seen.add(thing);
      const at = thing.at ?? thing.setOff;
      const what = thing.kind || thing.type;
      // Where it is and what it is, for anything whose place is fixed by the course.
      const fixed = thing.kind ? [about(thing.y), thing.dir || 0] : thing.ratio ? [about(thing.x0), about(thing.y0), about(thing.ratio), about(thing.phase0)] : [];
      list.push({ at, line: [what, about(at), ...fixed].join(' ') });
      const late = g.scrollX - at;
      if (!(late >= 0 && late < 12)) faults.push(`${what} due at ${Math.round(at)} px appeared ${Math.round(late)} px late`);
      if (thing.kind && at < 500 * CONFIG.WORLD.PX_PER_METRE) faults.push(`${what} before 500 m`);
    }
    for (const b of [...g.balloons, ...g.birds]) {
      if (b.ratio && b.state !== 'blasted' && Math.abs(b.x - (b.x0 - b.ratio * (g.scrollX - b.at))) > 1e-6) faults.push('a thing has left its place on the course');
    }
    if (crowded(g)) faults.push('a bird beside a cloud or kite');
  };
  look();
  for (let frame = 0, n = 0; g.distance < FAR && g.mode === 'playing'; frame++) {
    for (let due = Sim.due(g, frames(frame)); due > 0; due--, n++) {
      Object.assign(g.player, { x: across * g.viewW, y: 360 + 220 * Math.sin(n / 97), vx: 0, vy: 0, buoyancy: helium, invuln: 1 });
      g.heat = heat;
      Sim.update(g, { x: 0, y: 0, burp: n % 500 === 0 }, STEP);
      g.events.length = 0;
      look();
    }
  }
  if (g.distance < FAR) faults.push(`the ghost stopped at ${Math.round(g.distance)} m`);
  return { list: list.filter(t => t.at < FAR * CONFIG.WORLD.PX_PER_METRE).map(t => t.line).sort(), faults, width: g.viewW };
}

// A real run of the day's sky, played with the given frame lengths.
function played({ CONFIG, Sim }, day, flyer, frames) {
  const g = Sim.create(1280, Math.random, flyer, day);
  Sim.start(g);
  const rand = random(7);
  let input = { x: 0, y: 0, burp: false }, n = 0;
  for (let frame = 0; n < LIMIT / STEP && g.mode !== 'over'; frame++) {
    for (let due = Sim.due(g, frames(frame)); due > 0 && g.mode !== 'over'; due--, n++) {
      if (n % SKILLS.average.every === 0 && g.mode === 'playing') input = decide(CONFIG, g, SKILLS.average, rand);
      Sim.update(g, input, STEP);
      input.burp = false;
      g.events.length = 0;
    }
  }
  return JSON.stringify([g.score, g.distance, g.balloonsEaten, n, g.deathReason, g.player.x, g.player.y]);
}

function dailyRules(game, days) {
  const { CONFIG, Sim } = game;
  const faults = new Set();
  const check = (ok, what) => { if (!ok) faults.add(what); };

  // The day is the UK's, whatever the device thinks, summer time and all.
  const zone = process.env.TZ;
  for (const tz of ['UTC', 'Pacific/Auckland', 'America/Los_Angeles']) {
    process.env.TZ = tz;
    check(Sim.ukDay(new Date('2026-06-30T23:30:00Z')) === '2026-07-01', `the day is wrong in summer on a ${tz} device`);
    check(Sim.ukDay(new Date('2026-12-30T23:30:00Z')) === '2026-12-30', `the day is wrong in winter on a ${tz} device`);
    check(Sim.ukDay(new Date('2027-01-01T00:00:00Z')) === '2027-01-01', `the day is wrong at new year on a ${tz} device`);
  }
  if (zone === undefined) delete process.env.TZ; else process.env.TZ = zone;

  const flyers = Object.keys(CONFIG.CHARACTERS);
  const unseeded = Math.random;
  Math.random = () => { throw new Error("today's sky used Math.random"); };
  try {
    const skies = new Set();
    for (let d = 0; d < days; d++) {
      const day = new Date(Date.UTC(2027, 0, 1 + d)).toISOString().slice(0, 10);
      const first = ghost(game, day, { flyer: 'puffer', across: 0.3, frames: FRAMES['60 fps'], screen: 1280 });
      const others = flyers.flatMap((flyer, i) => [
        // Starving near the left, and hot near the right: states the ordinary game would answer.
        { flyer, across: 0.1, frames: Object.values(FRAMES)[i], screen: 390, helium: 0.1 },
        { flyer, across: 0.9, frames: Object.values(FRAMES)[(i + 1) % 4], screen: 1700, heat: 80 }
      ]);
      for (const fault of first.faults) faults.add(`${day}: ${fault}`);
      check(first.width === CONFIG.DAILY.WIDTH, 'the view is not the set width');
      for (const o of others) {
        const other = ghost(game, day, o);
        for (const fault of other.faults) faults.add(`${day}: ${fault}`);
        const at = first.list.findIndex((line, i) => line !== other.list[i]);
        check(at < 0 && other.list.length === first.list.length, `${day}: ${o.flyer} at ${o.across} sees a different sky (${first.list[at]} / ${other.list[at]})`);
      }
      check(first.list.some(l => l.startsWith('cloud')) && first.list.some(l => l.startsWith('kite')) && first.list.some(l => l.startsWith('gust')), `${day}: a kind of weather never comes`);
      skies.add(first.list.join('\n'));
      for (const flyer of flyers) {
        const at60 = played(game, day, flyer, FRAMES['60 fps']);
        check(Object.values(FRAMES).every(f => played(game, day, flyer, f) === at60), `${day}: ${flyer} flies differently at another frame rate`);
      }
    }
    check(skies.size === days, 'two days share a sky');
    const again = Sim.create(720, Math.random, 'puffer', '2027-01-01');
    Sim.start(again);
    const before = JSON.stringify(again.balloons);
    Sim.start(again);
    check(JSON.stringify(again.balloons) === before, 'another go gets a different sky');
  } finally {
    Math.random = unseeded;
  }
  return [...faults];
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
  const runs = quick ? 160 : 600;
  const allowed = quick ? LIMIT_OFF.quick : LIMIT_OFF.full;
  const game = load(args.find(a => a.endsWith('.html')) || path.join(__dirname, '..', 'index.html'));
  let failed = 0;

  const before = JSON.parse(fs.readFileSync(BASELINE, 'utf8')), now = pufferRuns(game);
  for (const key of Object.keys(now)) {
    const differ = now[key].filter((r, i) => JSON.stringify(r) !== JSON.stringify(before[key][i])).length;
    if (differ) { failed++; console.log(`FAIL puffer ${key}: ${differ} of ${BASELINE_RUNS} runs differ from the baseline`); }
  }
  if (!failed) console.log('ok   the puffer flies exactly as the baseline');

  for (const fault of rules(game)) { failed++; console.log(`FAIL ${fault}`); }

  const way = wayThrough(game);
  for (const fault of way.faults.slice(0, 10)) console.log(`FAIL ${fault}`);
  if (way.faults.length) failed++;
  console.log(`${way.faults.length ? 'FAIL' : 'ok  '} a way past: ${way.tried - way.faults.length} of ${way.tried} clouds and kites can be avoided`);

  const days = quick ? 4 : 40;
  const daily = dailyRules(game, days);
  for (const fault of daily.slice(0, 10)) console.log(`FAIL today's sky: ${fault}`);
  if (daily.length) failed++;
  else console.log(`ok   today's sky is the same for every flyer, screen and frame rate (${days} days)`);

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
        const bad = !(Math.abs(off) <= allowed);
        if (bad) failed++;
        const seconds = median(results.map(r => r.steps * STEP));
        const sun = results.filter(r => r.death === 'sun').length / n * 100;
        const broken = results.filter(r => r.broken).length;
        const early = results.filter(r => Object.values(r.met).some(m => m < 500)).length;
        if (broken || early) { failed++; console.log(`FAIL ${flyer}: ${broken} runs had a bird beside a hazard, ${early} had weather before 500 m`); }
        const share = kind => (results.filter(r => kind in r.met).length / n * 100).toFixed(0);
        const hits = results.reduce((a, r) => a + r.hits, 0) / n;
        console.log(`${bad ? 'FAIL' : 'ok  '} ${String(width).padEnd(5)} ${name.padEnd(8)} ${flyer.padEnd(10)} median ${String(mid).padStart(6)}  ${(off >= 0 ? '+' : '') + off.toFixed(1)}%  ${seconds.toFixed(0)} s  ${sun.toFixed(0)}% sun  met ${share('gust')}/${share('cloud')}/${share('kite')}%  ${hits.toFixed(2)} hits`);
      }
    }
  }
  console.log(failed ? `${failed} check(s) failed` : 'all checks passed');
  return failed ? 1 : 0;
}

if (require.main === module) process.exitCode = main(process.argv.slice(2));
module.exports = { load, random, decide, SKILLS };
