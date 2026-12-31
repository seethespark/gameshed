#!/usr/bin/env node
/* Two bots play each other over the pretend network (website/internal/multiplayer/lib/pretend.js), each
 * through its own copy of the game's Duet, seeing only what a player would see.
 *   node test/netbot.js            all checks
 *   node test/netbot.js --quick    all checks, fewer rounds
 */
'use strict';
const path = require('path');
const { load, random, SKILLS } = require('./flybot.js');
const { steer, CONTEST } = require('./duelbot.js');

const pretend = require(process.env.PRETEND || '../../../internal/multiplayer/lib/pretend.js');
const game = load(path.join(__dirname, '..', 'index.html'));
const STEP_MS = 1000 / 60;

async function table({ seed = 1, delay = [35, 45], lose = 0.01, flyers = ['puffer', 'puffer'] } = {}) {
  const net = pretend({ players: 2, seed, delay, lose, checkState: true });
  const events = [[], []];
  const duets = [0, 1].map(i => game.Duet.create({
    shed: net.player(i).shed, flyer: flyers[i], rng: random(seed * 7 + i), onEvent: e => events[i].push(e)
  }));
  const opened = duets.map(d => d.open());
  await net.open();
  await Promise.all(opened);
  const t = { net, duets, events, inputs: [{ x: 0, y: 0 }, { x: 0, y: 0 }], hidden: [false, false], steps: 0 };
  const rand = [random(seed ^ 0x5bf03635), random(seed ^ 0x2545f491)];
  // One step for both browsers and the network between them.
  t.step = (bots = ['average', 'average']) => {
    for (const i of [0, 1]) {
      const d = duets[i], s = d.status(), g = d.view(), skill = bots && SKILLS[bots[i]];
      if (skill && g && g.mode === 'playing' && t.steps % skill.every === 0 && !g.players[s.seat].popped && !g.players[s.seat].out) {
        t.inputs[i] = steer(game.CONFIG, g, s.seat, skill, CONTEST[bots[i]], rand[i]);
      }
      if (!t.hidden[i]) d.step(t.inputs[i]);
      t.inputs[i].burp = false;
    }
    net.tick(STEP_MS);
    t.steps++;
  };
  t.run = (seconds, bots) => { for (let i = 0; i < seconds * 60; i++) t.step(bots); };
  t.until = (ok, seconds = 60, bots) => {
    for (let i = 0; i < seconds * 60; i++) {
      if (ok()) return true;
      t.step(bots);
    }
    return ok();
  };
  return t;
}

// Play `rounds` rounds, taking both seats' results from what the host decided.
async function contest(rounds, options, bots) {
  const t = await table(options);
  const out = { wins: [0, 0], draws: 0, played: 0, seconds: [], shoves: [0, 0] };
  let counted = 0, began = 0;
  const host = () => t.duets[0].status().hosting ? 0 : 1;
  const results = () => t.duets[host()].status();
  let lastRound = -1, startStep = 0;
  for (let i = 0; out.played < rounds && i < rounds * 60 * 400; i++) {
    const s = results();
    const g = t.duets[host()].view();
    if (s.phase === 'play' && lastRound !== s.round + 10 * out.played) { lastRound = s.round + 10 * out.played; startStep = t.steps; }
    t.step(bots);
    const now = results();
    if (s.phase === 'play' && now.phase !== 'play') {
      out.played++;
      out.seconds.push(g.wonAt ?? g.time);
      if (now.lastWinner < 0) out.draws++;
      else out.wins[now.lastWinner]++;
    }
    if (now.phase === 'done') for (const d of t.duets) d.again();
  }
  for (const i of [0, 1]) out.shoves[i] = t.events[i].filter(e => e.type === 'shoved' && e.seat !== i).length;
  out.net = t.net;
  return out;
}

module.exports = { table, contest, game };

// The furthest each player's own flyer moves on its own screen in one step, during play.
async function jumps(options, seconds) {
  const t = await table(options);
  const most = [0, 0], at = [null, null], lagging = [0, 0];
  for (let i = 0; i < seconds * 60; i++) {
    t.step();
    for (const n of [0, 1]) {
      const d = t.duets[n], g = d.view(), s = d.status();
      const p = g && g.players[s.seat];
      const key = p && `${s.round}:${s.wins}`;
      if (p && at[n] && at[n].sky === g && at[n].key === key && g.mode === 'playing') most[n] = Math.max(most[n], Math.hypot(p.x - at[n].x, p.y - at[n].y));
      at[n] = p ? { x: p.x, y: p.y, key, sky: g } : null;   // a new sky starts them somewhere new
      if (s.phase === 'done') d.again();
    }
  }
  return most;
}

// The largest a cast can be: everything full at once.
function busiest({ CONFIG, Sim, Duet }, pack) {
  const g = Sim.createDuel(['cow', 'cow'], random(1));
  Sim.start(g);
  g.balloons = Array.from({ length: 80 }, (_, i) => ({ id: 4000 + i, type: 'lead', x: 1500, y: 600, baseY: 600, vx: -30, r: 24, phase: 6, hue: 359 }));
  g.birds = Array.from({ length: 30 }, (_, i) => ({ id: 1000000 + i, type: 'hawk', state: 'fly', x: 900, y: 600, vx: -900, vy: 500, r: 26, phase: 6, warnTimer: 1, angle: 6, aim: 1 }));
  g.sky.now = { kind: 'cloud', state: 'strike', timer: 3, x: 1000, y: 300, dir: 1, aim: 1 };
  g.players.forEach(p => Object.assign(p, { lostAt: 300, deathReason: 'sun', popped: true }));
  Object.assign(g, { time: 300, scrollX: 400000, winner: 1, wonAt: 300 });
  const events = Array.from({ length: 40 }, (_, i) => ({ n: i, type: 'eat', seat: 1, x: 900, y: 700, kind: 'gold', hue: 300 }));
  const world = Duet.encodeWorld(pack, g, { round: 255, tick: 65535, ack: 65535, age: 63, paused: true, count: 255 }, events);
  const controls = Duet.encodeControls(pack, { round: 255, step: 65535, x: -1, y: 1, burps: 255, lead: 24, hidden: true });
  // With the one byte of header the message has on the wire.
  return { world: world.length + 1, controls: controls.length + 1, back: Duet.decodeWorld(pack, world) };
}

const round = t => t.duets[0].view();
const hostOf = t => t.duets[0].status().hosting ? 0 : 1;
// A round under way, a few seconds in.
async function underWay(options) {
  const t = await table({ lose: 0.02, ...options });
  t.until(() => { const g = round(t); return g && g.time > 4; }, 30);
  return t;
}
const playing = t => { const g = t.duets[hostOf(t)].view(); return g && g.mode === 'playing'; };
const time = t => t.duets[hostOf(t)].view().time;

// Both can be carried on with: the sky moves again and both see much the same of it.
function carriesOn(t, before, check, what) {
  t.until(() => t.duets.every(d => !d.status().waiting && d.status().count === 0), 30, null);
  t.run(1, null);
  const s = t.duets.map(d => d.status()), g = t.duets.map(d => d.view());
  check(s.filter(x => x.hosting).length === 1, `${what}: there is not one host`);
  check(s[0].round === s[1].round && String(s[0].wins) === String([...s[1].wins]), `${what}: the two disagree about the match`);
  const host = g[hostOf(t)];
  check(host.time > before + 0.5 && host.time < before + 8, `${what}: the round did not carry on from where it was (${before.toFixed(1)} s, then ${host.time.toFixed(1)} s)`);
  check(Math.abs(g[0].scrollX - g[1].scrollX) < 150, `${what}: the two see skies ${Math.abs(g[0].scrollX - g[1].scrollX).toFixed(0)} px apart`);
}

const TROUBLE = {
  async 'the guest drops and comes back'(t, check) {
    const guest = 1 - hostOf(t);
    t.net.drop(guest);
    t.run(2, null);
    const before = time(t);
    t.run(5, null);
    check(time(t) === before && t.duets[1 - guest].status().waiting === 'friend', 'the sky did not stop while the guest was away');
    t.net.back(guest);
    t.until(() => !t.duets[1 - guest].status().waiting, 30, null);
    check(t.duets[1 - guest].status().count > 150, 'no countdown after the guest came back');
    return before;
  },
  async 'the host hides and shows'(t, check) {
    const host = hostOf(t);
    const before = time(t);
    t.duets[host].setHidden(true);
    t.hidden[host] = true;
    t.run(5, null);
    check(t.duets[1 - host].status().waiting === 'friend', 'the guest was not told the host had hidden');
    t.hidden[host] = false;
    t.duets[host].setHidden(false);
    return before;
  },
  async 'the guest hides and shows'(t, check) {
    const guest = 1 - hostOf(t);
    t.duets[guest].setHidden(true);
    t.hidden[guest] = true;
    t.run(2, null);
    const before = time(t);
    t.run(3, null);
    check(time(t) === before, 'the sky did not stop while the guest had the page hidden');
    t.hidden[guest] = false;
    t.duets[guest].setHidden(false);
    return before;
  },
  async 'the host changes'(t, check) {
    const before = time(t), was = hostOf(t);
    t.net.changeHost();
    t.run(1, null);
    check(hostOf(t) !== was, 'the host did not change');
    return before;
  },
  async 'the host drops for good, then returns'(t, check) {
    const was = hostOf(t), before = time(t);
    t.net.drop(was);
    t.run(14, null);
    check(t.duets[1 - was].status().hosting, 'nobody took over from a host who dropped');
    t.net.back(was);
    return before;
  },
  async 'the service restarts'(t) {
    const before = time(t);
    t.net.restart();
    t.run(3, null);
    return before;
  },
  async 'the service crashes'(t) {
    const before = time(t);
    t.net.restart({ crash: true });
    t.run(3, null);
    return before;
  }
};

async function main(args) {
  const quick = args.includes('--quick');
  let failed = 0;
  const check = (ok, what) => { if (!ok) { failed++; console.log(`FAIL ${what}`); } return ok; };

  const probe = await table({});
  const big = busiest(game, probe.net.player(0).shed.pack);
  check(big.world <= 512, `the busiest sky is ${big.world} bytes, over 512`);
  check(big.controls <= 16, `controls are ${big.controls} bytes, over 16`);
  check(big.back.balloons.length === game.Duet.MOST_BALLOONS && big.back.birds.length === game.Duet.MOST_BIRDS, 'a full sky does not come back whole');
  console.log(`ok?  the busiest sky is ${big.world} bytes of 512, controls ${big.controls} of 16`);

  const seeds = quick ? 2 : 12;
  for (const [what, trouble] of Object.entries(TROUBLE)) {
    const failedBefore = failed;
    for (let seed = 1; seed <= seeds; seed++) {
      // Flown by nobody while the trouble lasts, so nobody is lost to a bot's choices.
      const t = await underWay({ seed });
      if (!check(playing(t), `seed ${seed}: no round to trouble`)) continue;
      const say = (ok, why) => check(ok, `seed ${seed}: ${why}`);
      const before = await trouble(t, say);
      carriesOn(t, before, say, what);
    }
    console.log(`${failed === failedBefore ? 'ok  ' : 'FAIL'} ${what} (${seeds} seeds)`);
  }

  for (const [what, put] of [['the guest leaves', t => t.duets[1].leave()], ['the maker puts the guest out', t => t.net.remove(1)]]) {
    const t = await underWay({ seed: 5 });
    put(t);
    t.run(5, null);
    check(t.duets[0].status().left && t.duets[1].status().over === 'left', `${what}: the two are not told`);
  }
  console.log('ok?  leaving and being put out');

  const most = await jumps({ seed: 4, delay: [40, 40], lose: 0.05 }, quick ? 200 : 900);
  // 14 px a step is the fastest a flyer goes by itself (a popped one, or a shoved one).
  check(most[0] <= 14 && most[1] <= 16, `a flyer jumped on its own screen: ${most.map(m => m.toFixed(1))} px in a step`);
  console.log(`ok?  your own flyer moves at most ${most[0].toFixed(1)} px a step as host, ${most[1].toFixed(1)} px as guest`);

  const each = quick ? 30 : 100;
  let host = 0, guest = 0, draws = 0, largest = { act: 0, cast: 0 };
  const seconds = [];
  for (const seed of [3, 9, 21]) {
    const r = await contest(each, { seed, delay: [40, 40], lose: 0.01 }, ['average', 'average']);
    host += r.wins[0]; guest += r.wins[1]; draws += r.draws; seconds.push(...r.seconds);
    largest = { act: Math.max(largest.act, r.net.largest.act), cast: Math.max(largest.cast, r.net.largest.cast) };
  }
  const share = guest / (host + guest) * 100;
  const median = seconds.sort((a, b) => a - b)[seconds.length >> 1];
  // Ninety rounds can be ten points out by luck alone, so the quick run only catches a large unfairness.
  const [low, high] = quick ? [35, 65] : [42, 58];
  check(share >= low && share <= high, `the guest wins ${share.toFixed(0)}% of rounds`);
  check(largest.act <= 32 && largest.cast <= 512, `messages in play: ${JSON.stringify(largest)}`);
  console.log(`ok?  80 ms each way, ${host + guest + draws} rounds: the guest wins ${share.toFixed(1)}%, median ${median.toFixed(0)} s; largest in play: action ${largest.act}, cast ${largest.cast} bytes`);

  console.log(failed ? `${failed} check(s) failed` : 'all checks passed');
  return failed ? 1 : 0;
}

if (require.main === module) main(process.argv.slice(2)).then(code => { process.exitCode = code; }, e => { console.error(e); process.exitCode = 1; });
