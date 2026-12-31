'use strict';
// Playing together (SPEC.md §8), over the pretend network (specs/multiplayer-library.md): the real
// library and the game's own record, moth and casts, with no screen. SEEDS=500 runs more; SEED=17
// runs one.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const pretend = require('../../../internal/multiplayer/lib/pretend.js');
const library = require('../../../internal/multiplayer/lib/multiplayer.js');

const html = fs.readFileSync(path.join(__dirname, '..', 'index.html'), 'utf8');
const from = html.indexOf('/* ===== CONFIG'), to = html.indexOf('/* ===== DRAWING');
const G = new Function('"use strict";' + html.slice(from, to) +
  'return { CONFIG, DUETS, DUO, SAY, RUN, FRIEND, COUNT, Sim, createPair, freshPair, applyPair, packPair, codeOf, duetHouse };')();
const { pack } = library;
const proofs = new Function('return ' + fs.readFileSync(path.join(__dirname, 'duet.js'), 'utf8').match(/const PROOFS = (\[\n[\s\S]*?\n\]);/)[1])();
const hex = g => Buffer.from(G.packPair(pack, g)).toString('hex');

const bytes = (...fields) => { const w = pack.writer(); for (const [type, v] of fields) w[type](v); return w.done(); };
const u8 = v => ['u8', v], vi = v => ['varint', v];
const tap = (id, n = 1, level = 0, attempt = 1) => bytes(u8(G.SAY.tap), u8(level), vi(attempt), vi(n), u8(G.codeOf(id)));
const point = (id, n = 1) => bytes(u8(G.SAY.point), u8(0), vi(1), vi(n), u8(G.codeOf(id)));
const restart = (attempt = 1, level = 0) => bytes(u8(G.SAY.restart), u8(level), vi(attempt), u8(0));
const go = (to, attempt = 1) => bytes(u8(G.SAY.room), u8(0), vi(attempt), u8(to));

test('every illegal, late or repeated action changes nothing', () => {
  const g = G.freshPair();
  const say = (seat, b) => G.applyPair(pack, g, seat, b);
  const refused = (seat, b, why) => {
    const before = hex(g);
    assert.equal(say(seat, b), null, why);
    assert.equal(hex(g), before, why);
  };
  refused(0, tap('L1'), 'your friend’s lamp');
  refused(1, tap('L0'), 'the other way about');
  refused(0, tap('L9'), 'no such lamp');
  refused(0, tap('D0'), 'no such door here');
  refused(0, point('L0'), 'pointing at your own');
  refused(2, tap('L0'), 'a third seat');
  refused(0, new Uint8Array(0), 'nothing');
  refused(0, tap('L0').slice(0, 3), 'cut short');
  refused(0, Uint8Array.from([...tap('L0'), 1]), 'bytes left over');
  refused(0, bytes(u8(99), u8(0), vi(1)), 'no such action');
  refused(0, tap('L0', 1, 1), 'another room');
  refused(0, tap('L0', 1, 0, 2), 'another attempt');
  refused(0, go(10), 'no such room');
  assert.equal(say(0, tap('L0')).t, 'tap');
  refused(0, tap('L0'), 'the same tap twice, which would switch it off again');
  assert.equal(say(1, point('L0')).t, 'point');
  refused(1, point('L0'), 'the same point twice');
  assert.equal(say(1, restart()).t, 'restart');
  refused(1, restart(), 'the same restart twice');
  refused(0, tap('L0', 2), 'a tap from the last attempt');
  assert.equal(say(0, go(3, 2)).t, 'room');
  assert.equal([g.level, g.attempt].join(), '3,3');
  const won = bytes(u8(G.SAY.won), u8(3), vi(3));
  assert.equal(say(0, won).t, 'won');
  refused(1, won, 'won twice');
});

async function pair(options = {}) {
  const net = pretend({ players: 2, seed: 1, ...options });
  const all = [0, 1].map(i => G.createPair(net.player(i).shed, () => net.time));
  const rooms = await net.open(i => all[i].handlers);
  const sent = [];
  rooms.forEach((room, i) => {
    for (const how of ['act', 'cast']) {
      const real = room[how];
      room[how] = (b, to) => { sent.push({ how, seat: i, bytes: Uint8Array.from(b) }); return real.call(room, b, to); };
    }
    all[i].attach(room);
  });
  const run = (ms, step = 50) => { for (let t = 0; t < ms; t += step) { net.tick(step); all.forEach(f => f.update()); } };
  const host = () => all.find(f => f.room && f.room.isHost);
  return { net, all, rooms, run, host, sent };
}

/* Both follow the proof, each on their own screen: a tap is made when your own page shows the moment
   for it, so a friend's lands late. Answers whether the room was won. */
function follow(t, level, attempts = 8) {
  const { all, run } = t;
  for (let go = 0; go < attempts; go++) {
    const attempt = all[0].game.attempt, sentTaps = new Set();
    for (let ms = 0; ms < 45000 && all[0].game.attempt === attempt; ms += 50) {
      proofs[level].forEach(([at, id], i) => {
        const me = all[G.DUETS[level].owners[id]];
        if (!sentTaps.has(i) && me.moth.taps >= i && me.moth.t >= at - 0.05 && me.waiting() === G.RUN && me.use(id)) sentTaps.add(i);
      });
      run(50);
      if (all[0].game.won & (1 << level)) return true;
    }
    if (all[0].game.attempt === attempt) { all[0].restart(); run(1000); }
  }
  return false;
}

test('two players can win every house over the network', async () => {
  const t = await pair({ delay: [15, 40] });
  t.run(2000);
  for (let level = 0; level < G.DUETS.length; level++) {
    t.all[level % 2].go(level);
    t.run(1500);
    assert.equal(t.all[1].game.level, level);
    assert.ok(follow(t, level), `house ${level + 1}`);
    t.run(1500);
    assert.equal(hex(t.all[0].game), hex(t.all[1].game));
  }
  assert.ok(t.net.finished >= 1);
  assert.ok(t.net.largest.act <= 32 && t.net.largest.cast <= 64 && t.net.largest.save <= 1024, JSON.stringify(t.net.largest));
  console.log('largest', JSON.stringify(t.net.largest));
});

test('the house waits for the first tap, and the friend sees the same moth', async () => {
  const { all, run, host } = await pair();
  run(3000);
  assert.equal(host().moth.t, 0, 'resting');
  assert.ok(all[1].use('L1'));
  run(2000);
  assert.ok(host().moth.t > 1);
  assert.equal(all[1].moth.lamps[1], true);
  assert.ok(Math.hypot(all[1].moth.x - host().moth.x, all[1].moth.y - host().moth.y) < 12);
  assert.ok(all[1].use('L0'), 'a tap on a friend’s lamp points at it');
  run(500);
  assert.ok(all[0].events.some(e => e.t === 'point' && e.id === 'L0'));
  assert.equal(all[0].moth.lamps[0], false, 'and switches nothing');
});

test('the moth holds still while either is away or hidden, and counts before carrying on', async () => {
  const { net, all, run, host } = await pair();
  run(1000);
  all[0].use('L0');
  run(1000);
  for (const hide of [() => net.drop(1), () => { all[1].hidden = true; }, () => { all[0].hidden = true; }]) {
    hide();
    run(3000);
    const at = { x: host().moth.x, t: host().moth.t };
    run(3000);
    assert.equal(host().moth.t, at.t, 'still');
    assert.equal(host().waiting(), G.FRIEND);
    const lamp = host().moth.lamps[0];
    all[0].use('L0');
    run(500);
    assert.equal(host().moth.lamps[0], lamp, 'and taps wait');
    net.back(1);
    all.forEach(f => { f.hidden = false; });
    for (let i = 0; i < 100 && host().waiting() !== G.COUNT; i++) run(50);
    assert.equal(host().waiting(), G.COUNT);
    run(2000);
    assert.equal(host().moth.t, at.t, 'still counting');
    run(1500);
    assert.equal(host().waiting(), G.RUN);
    assert.ok(host().moth.t > at.t);
    all[0].restart();
    run(500);
    all[0].use('L0');
    run(1000);
  }
});

test('a new host carries on the same moth', async () => {
  const { net, all, run } = await pair();
  run(1000);
  all[0].use('L0');
  run(1500);
  const before = { ...all[1].moth };
  net.drop(0);
  run(14000);
  assert.ok(all[1].room.isHost);
  assert.ok(Math.abs(all[1].moth.t - before.t) < 0.3, 'held where it was');
  net.back(0);
  for (let i = 0; i < 300 && all[1].waiting() !== G.COUNT; i++) run(50);
  assert.equal(all[1].waiting(), G.COUNT);
  run(3500);
  assert.equal(all[1].game.attempt, 1, 'the same try');
  assert.ok(all[1].moth.t > before.t, 'and on it goes');
  assert.ok(Math.hypot(all[0].moth.x - all[1].moth.x, all[0].moth.y - all[1].moth.y) < 12);
});

test('one who leaves is known to have left', async () => {
  const { all, run } = await pair();
  run(1000);
  all[1].leave();
  run(2000);
  assert.ok(all[0].friendLeft());
  assert.equal(all[0].waiting(), G.FRIEND);
});

const seeds = process.env.SEED ? [Number(process.env.SEED)] : Array.from({ length: Number(process.env.SEEDS || 30) }, (_, i) => i + 1);

/* A bad day: loss, delay, broken connections, drops, host changes, restarts and repeated actions. */
async function day(seed) {
  let a = seed * 7919;
  const roll = n => { a = (Math.imul(a, 1103515245) + 12345) >>> 0; return (a >>> 8) % n; };
  const t = await pair({ seed, lose: 0.1, delay: [5, 20 + roll(250)] });
  const { net, all, rooms, sent } = t;
  const down = new Map(), seen = { drop: 0, host: 0, restart: 0, repeat: 0, tap: 0, room: 0 };
  for (let step = 0; step < 1200; step++) {
    all.forEach((f, i) => {
      if (roll(100) >= 3) return;
      const ids = Object.keys(G.DUETS[f.game.level].owners);
      if (f.use(ids[roll(ids.length)])) seen.tap++;
    });
    const what = roll(1000), who = roll(2);
    if (what < 8 && !down.has(who)) { net.drop(who); down.set(who, step + 5 + roll(100)); seen.drop++; }
    else if (what < 12) { net.changeHost(); seen.host++; }
    else if (what < 14 && seen.restart < 2) { net.restart({ crash: roll(2) === 0, down: 500 + roll(3000) }); seen.restart++; }
    else if (what < 18) { all[who].restart(); }
    else if (what < 21) { all[who].go(roll(G.DUETS.length)); seen.room++; }
    else if (what < 70 && sent.length) {
      const old = sent[roll(sent.length)];
      if (old.how === 'act') { rooms[who].act(old.bytes); seen.repeat++; }
    }
    for (const [i, until] of down) if (step >= until) { net.back(i); down.delete(i); }
    t.run(200, 50);
  }
  for (const i of down.keys()) net.back(i);
  t.run(30000, 50);
  return { t, seen };
}

test(`both end with the same room and much the same moth (${seeds.length} seeds)`, async () => {
  const seen = {}, largest = { act: 0, cast: 0, save: 0 };
  for (const seed of seeds) {
    const { t, seen: s } = await day(seed);
    for (const k in s) seen[k] = (seen[k] || 0) + s[k];
    const [x, y] = t.all;
    assert.equal(hex(x.game), hex(y.game), `seed ${seed}`);
    assert.ok(Math.hypot(x.moth.x - y.moth.x, x.moth.y - y.moth.y) < 15, `seed ${seed}: moths apart`);
    assert.equal(x.moth.lamps.join(), y.moth.lamps.join(), `seed ${seed}`);
    const before = x.game.attempt;
    x.restart();
    t.run(3000);
    assert.equal(y.game.attempt, before + 1, `seed ${seed}: still playable`);
    for (const k in largest) largest[k] = Math.max(largest[k], t.net.largest[k]);
    t.net.close();
  }
  assert.ok(largest.act <= 32 && largest.cast <= 64 && largest.save <= 1024, JSON.stringify(largest));
  if (seeds.length >= 20) assert.ok(Object.values(seen).every(n => n > 0), 'every misfortune happens ' + JSON.stringify(seen));
  console.log('seen', JSON.stringify(seen), 'largest', JSON.stringify(largest));
});
