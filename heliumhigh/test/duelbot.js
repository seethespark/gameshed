#!/usr/bin/env node
/* Two bots in one sky (SPEC.md §11), to prove the contest is fair and ends.
 *   node test/duelbot.js            all checks
 *   node test/duelbot.js --quick    all checks, fewer rounds
 *   node test/duelbot.js --report   print the numbers, check nothing
 */
'use strict';
const path = require('path');
const { load, random, decide, SKILLS } = require('./flybot.js');

const STEP = 1 / 60;
const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));

/* How a bot plays against somebody, on top of how it flies. forward: where across the sky it likes
 * to be. rival: it leaves a balloon that the other will plainly get first. shove: how often it takes
 * a chance to bump the other when it sees one. full: helium above level float at which it stops
 * eating, leaving the balloon alone. stock: after how many seconds it fills up more. */
const CONTEST = {
  novice: { forward: 0.34, rival: false, shove: 0.04, full: 1, stock: Infinity },
  average: { forward: 0.42, rival: false, shove: 0.12, full: 0.3, stock: 90 },
  expert: { forward: 0.45, rival: true, shove: 0.3, full: 0.16, stock: 70 }
};

function steer(CONFIG, g, me, skill, contest, rand) {
  const p = g.players[me], other = g.players[1 - me];
  const float = p.stats.GRAVITY / p.stats.LIFT;
  let balloons = g.balloons;
  if (contest.rival && !other.popped && !other.out) {
    const reach = (q, b) => Math.abs(b.x - q.x) / (g.scrollSpeed - b.vx) + Math.abs(b.y - q.y) / 220;
    balloons = balloons.filter(b => b.type === 'lead' || reach(p, b) < reach(other, b) + 0.25);
  }
  // A good player knows balloons run short later, and fills up while there are some.
  const hungry = g.time > contest.stock ? contest.full + 0.2 : contest.full;
  if (p.buoyancy > float + hungry) balloons = balloons.filter(b => b.type === 'ice' || b.type === 'lead');
  const view = { viewW: g.viewW, scrollSpeed: g.scrollSpeed, balloons, birds: g.birds, sky: g.sky, player: p, heat: p.heat };
  const input = decide(CONFIG, view, skill, rand);
  if (!(g.sky.now && g.sky.now.kind === 'cloud')) {
    input.x = clamp((g.viewW * contest.forward - p.x - p.vx * 0.3) / 60, -1, 1);
  }
  const near = Math.hypot(other.x - p.x, other.y - p.y) < p.r + other.r + p.stats.BLAST_RANGE;
  if (near && !other.popped && other.shoveShield <= 0 && p.buoyancy > float + (g.time > contest.stock ? 0.1 : -0.05) && rand() < contest.shove) input.burp = true;
  return input;
}

// One round. `bots` are the names of the two skills, in seat order.
function round(game, flyers, bots, seed, parity) {
  const { CONFIG, Sim } = game;
  const g = Sim.createDuel(flyers, random(seed));
  g.duel.round = parity;
  Sim.start(g);
  const rand = [random(seed ^ 0x5bf03635), random(seed ^ 0x2545f491)];
  const inputs = [{ x: 0, y: 0 }, { x: 0, y: 0 }];
  let n = 0, shoves = 0, winner = null;
  const eaten = [0, 0];
  for (; n < 600 / STEP && g.mode === 'playing'; n++) {
    for (const seat of [0, 1]) {
      const skill = SKILLS[bots[seat]];
      // Looks are staggered, so that neither seat always looks first at a newer sky.
      if (n % skill.every === 0) inputs[seat] = steer(CONFIG, g, seat, skill, CONTEST[bots[seat]], rand[seat]);
    }
    Sim.update(g, inputs, STEP);
    for (const input of inputs) input.burp = false;
    for (const e of g.events) {
      if (e.type === 'shoved') shoves++;
      if (e.type === 'eat') eaten[e.seat]++;
      if (e.type === 'roundOver') winner = e.winner;
    }
    g.events.length = 0;
  }
  const first = g.players.find(p => p.lostAt !== null);
  return { winner: winner ?? -1, seconds: n * STEP, shoves, eaten, how: first ? first.deathReason : 'none' };
}

const quantile = (list, q) => [...list].sort((a, b) => a - b)[Math.floor((list.length - 1) * q)];

// `n` rounds of one pairing, each flyer and bot taking both seats and both heights equally.
function series(game, a, b, n, seed) {
  const out = { a: 0, b: 0, draw: 0, seats: [0, 0], seconds: [], shoves: 0, sun: 0 };
  for (let i = 0; i < n; i++) {
    const parity = i % 2, swap = (i >> 1) % 2;
    const sides = swap ? [b, a] : [a, b];
    const r = round(game, sides.map(s => s.flyer), sides.map(s => s.bot), seed + i, parity);
    if (r.winner < 0) out.draw++;
    else {
      out.seats[r.winner]++;
      out[(r.winner === 0) !== !!swap ? 'a' : 'b']++;
    }
    out.seconds.push(r.seconds);
    out.shoves += r.shoves / n;
    out.sun += r.how === 'sun' ? 1 / n : 0;
  }
  return out;
}

const share = (wins, losses) => wins / Math.max(1, wins + losses) * 100;

module.exports = { round, series, steer, CONTEST };

// The rules of the contest, checked directly.
function rules({ CONFIG, Sim }) {
  const faults = [];
  const check = (ok, what) => { if (!ok) faults.push(what); };
  const D = CONFIG.DUEL;
  // Two still flyers in an empty sky, put where they are wanted.
  const sky = (a, b) => {
    const g = Sim.createDuel(['puffer', 'puffer'], random(1));
    Sim.start(g);
    g.balloons = [];
    g.nextSpawnAt = Infinity;
    g.sky.due = Infinity;
    g.gullTimer = g.hawkTimer = Infinity;
    g.players.forEach(p => { p.mercyTimer = Infinity; });
    Object.assign(g.players[0], a);
    Object.assign(g.players[1], b);
    return g;
  };
  const step = (g, one = {}, two = {}) => {
    g.events.length = 0;
    Sim.update(g, [one, two], STEP);
    return g.events;
  };
  const shoved = g => g.events.filter(e => e.type === 'shoved').map(e => e.seat);
  const burp = { burp: true };

  let g = sky({ x: 300, y: 360 }, { x: 370, y: 360 });
  const helium = g.players[1].buoyancy;
  step(g, burp);
  check(shoved(g).join() === '1' && g.players[1].vx > 300, 'a burp does not push a near rival away');
  check(g.players[1].buoyancy > helium - 0.01, 'a shove takes helium');
  g.players[0].burpCooldown = 0;
  Object.assign(g.players[1], { x: g.players[0].x + 70, y: g.players[0].y });
  step(g, burp);
  check(!shoved(g).length, 'a flyer just shoved can be shoved again at once');
  for (let i = 0; i < D.SHOVE_SHIELD / STEP; i++) step(g);
  g.players[0].burpCooldown = 0;
  Object.assign(g.players[0], { x: 300, y: 360, buoyancy: 0.6 });
  Object.assign(g.players[1], { x: 370, y: 360, buoyancy: 0.6 });
  step(g, burp);
  check(shoved(g).length === 1, 'the shield against shoves never wears off');

  g = sky({ x: 200, y: 360 }, { x: 500, y: 360 });
  step(g, burp);
  check(!shoved(g).length, 'a burp pushes a rival far away');

  g = sky({ x: 300, y: 360 }, { x: 370, y: 360 });
  step(g, burp, burp);
  check(shoved(g).length === 2 && g.players[0].vx < 0 && g.players[1].vx > 0, 'two burps at once do not push both apart');

  // Nothing is pushed further towards an edge it is already near.
  const pushed = (from, to) => { const g = sky(from, to); step(g, burp); check(shoved(g).length === 1, 'no shove near an edge'); return g.players[1]; };
  check(Math.abs(pushed({ x: 500, y: 360 }, { x: 570, y: 360 }).vx) < 50, 'a rival is pushed into the right wall');
  check(Math.abs(pushed({ x: 220, y: 360 }, { x: 150, y: 360 }).vx) < 50, 'a rival is pushed into the left wall');
  check(pushed({ x: 360, y: 410 }, { x: 360, y: 480 }).vy < 50, 'a rival is pushed into the ground');
  check(pushed({ x: 360, y: 350 }, { x: 360, y: 280 }).vy > -50, 'a rival is pushed into the sun');

  // Out, the winner, and both at once.
  const ground = CONFIG.WORLD.HEIGHT - CONFIG.WORLD.GROUND_HEIGHT;
  const fallen = { y: ground, vy: 0 };
  const finish = g => { for (let i = 0; i < 600 && g.mode !== 'over'; i++) step(g); return g; };
  g = sky(fallen, { y: 300 });
  step(g);
  check(g.mode === 'playing', 'a round ends before a second one could fall too');
  finish(g);
  check(g.mode === 'over' && g.winner === 1 && g.players[1].buoyancy > 0, 'the one left up does not win');
  g = finish(sky(fallen, fallen));
  check(g.winner === -1, 'two falling together is not a draw');
  g = sky(fallen, { y: 300 });
  for (let i = 0; i < 20; i++) step(g);
  Object.assign(g.players[1], fallen);
  check(finish(g).winner === -1, 'two falling a third of a second apart is not a draw');
  g = sky(fallen, { y: 300 });
  for (let i = 0; i < 45; i++) step(g);
  check(g.mode === 'won' && g.winner === 1, 'a second is not enough to win by');

  // A popped flyer comes down by parachute, and stays down.
  g = sky({ y: 40, heat: CONFIG.HEAT.MAX }, { y: 300 });
  step(g);
  finish(g);
  check(g.winner === 1 && g.players[0].out && g.players[0].y > ground - 60, 'a popped flyer does not land');

  // A balloon both can reach goes to one of them only, whichever is further into it.
  g = sky({ x: 300, y: 360 }, { x: 350, y: 360 });
  g.balloons = [{ id: 1, type: 'normal', x: 340, y: 360, baseY: 360, vx: 0, r: CONFIG.BALLOONS.RADIUS, phase: 0, hue: 0 }];
  const ate = step(g).filter(e => e.type === 'eat');
  check(ate.length === 1 && ate[0].seat === 1, 'a contested balloon does not go to the nearer flyer');

  check(Sim.match([0, 0]).winner === 0 && Sim.match([1, 0, 1]).winner === 1, 'two rounds do not win the match');
  check(!Sim.match([0, 1, -1]).over, 'a drawn round counts towards the match');
  check(Sim.match([0, -1, -1, -1, -1]).winner === 0 && Sim.match([0, 1, -1, -1, -1]).winner === -1 && Sim.match([0, 1, -1, -1, -1]).over, 'a match of draws does not end rightly');
  g = finish(sky(fallen, { y: 300 }));
  Sim.nextRound(g);
  check(g.mode === 'playing' && g.duel.results.length === 1 && g.players.every(p => !p.out && p.lostAt === null), 'the next round does not start afresh');
  g.duel.results = [1, 1];
  Sim.nextRound(g);
  check(g.duel.results.length === 0, 'play again does not start a new match');
  return faults;
}

function main(args) {
  const quick = args.includes('--quick'), report = args.includes('--report');
  const game = load(path.join(__dirname, '..', 'index.html'));
  const flyers = Object.keys(game.CONFIG.CHARACTERS);
  const each = quick ? 40 : 200; // rounds for each pairing of flyers at each skill
  // A quick run is small: its shares wander by several points either way.
  const slack = quick ? 6 : 0;
  let failed = 0;
  const check = (ok, what) => { if (!ok && !report) failed++; console.log(`${ok ? 'ok  ' : 'FAIL'} ${what}`); };

  const faults = rules(game);
  for (const fault of faults) check(false, fault);
  check(!faults.length, 'the rules of the contest');

  for (const bot of ['average', 'expert', 'novice']) {
    const seats = [0, 0], seconds = [], won = Object.fromEntries(flyers.map(f => [f, [0, 0]]));
    const add = s => { seats[0] += s.seats[0]; seats[1] += s.seats[1]; seconds.push(...s.seconds); };
    let draws = 0, shoves = 0, sun = 0, pairs = 0;
    const table = [];
    flyers.forEach((a, i) => flyers.slice(i).forEach((b, j) => {
      const s = series(game, { flyer: a, bot }, { flyer: b, bot }, each, 100 + 1000 * (i * 4 + j));
      add(s);
      draws += s.draw; shoves += s.shoves; sun += s.sun; pairs++;
      if (a === b) return;
      won[a][0] += s.a; won[a][1] += s.b; won[b][0] += s.b; won[b][1] += s.a;
      table.push(`${a} v ${b} ${share(s.a, s.b).toFixed(0)}%`);
    }));
    const mid = quantile(seconds, 0.5), low = quantile(seconds, 0.1), high = quantile(seconds, 0.9);
    console.log(`\n${bot} against ${bot}: ${seconds.length} rounds, ${(draws / seconds.length * 100).toFixed(1)}% drawn, ${(shoves / pairs).toFixed(1)} shoves a round, ${(sun / pairs * 100).toFixed(0)}% first out in the sun`);
    console.log(`     ${table.join(', ')}`);
    // Novices fall early whatever the sky does, so the length is held for those who can stay up.
    check(mid >= 60 && mid <= 180 && (bot === 'novice' || (low >= 35 && high <= 185)), `a round lasts ${mid.toFixed(0)} s (one in ten under ${low.toFixed(0)}, one in ten over ${high.toFixed(0)})`);
    const host = share(seats[0], seats[1]);
    check(host >= 45 - slack && host <= 55 + slack, `the host's seat wins ${host.toFixed(1)}%, the guest's ${(100 - host).toFixed(1)}%`);
    for (const flyer of flyers) {
      const s = share(...won[flyer]);
      check(s <= 55 + slack && s >= 43 - slack, `${flyer} wins ${s.toFixed(1)}% against the others`);
    }
  }

  console.log('');
  for (const [good, poor, least] of [['expert', 'novice', 80], ['expert', 'average', 57], ['average', 'novice', 68]]) {
    let wins = 0, losses = 0;
    flyers.forEach((flyer, i) => {
      const s = series(game, { flyer, bot: good }, { flyer: flyers[(i + 1) % flyers.length], bot: poor }, each, 70000 + 1000 * i);
      wins += s.a; losses += s.b;
    });
    const s = share(wins, losses), m = s / 100;
    // Best of three, from the share of rounds: 80% of rounds is about 90% of matches.
    check(s >= least - slack, `${good} beats ${poor} in ${s.toFixed(0)}% of rounds, so about ${(m * m * (3 - 2 * m) * 100).toFixed(0)}% of matches`);
  }
  console.log(failed ? `${failed} check(s) failed` : 'all checks passed');
  return failed ? 1 : 0;
}

if (require.main === module) process.exitCode = main(process.argv.slice(2));
