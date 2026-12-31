'use strict';
// Playing with friends (SPEC.md §8), over the pretend network (specs/multiplayer-library.md): the
// real library and the game's own record, actions and clock, with no screen. SEEDS=500 runs more;
// SEED=17 runs one.
const test = require('node:test');
const assert = require('node:assert/strict');
const pretend = require('../../../internal/multiplayer/lib/pretend.js');
const library = require('../../../internal/multiplayer/lib/multiplayer.js');
const { Rules } = require('../game.js');
const Scraps = require('../scraps.js');
const T = require('../together.js');

const { pack } = library;
const rng = Scraps.rng;
const hex = g => Buffer.from(T.pack(pack, Rules, g)).toString('hex');

const bytes = (...fields) => { const w = pack.writer(); for (const [type, v] of fields) w[type](v); return w.done(); };
const u8 = v => ['u8', v], vi = v => ['varint', v], u32 = v => ['u32', v];
const round = (n = 1, seats = 2, match = 1, seed = 99) => bytes(u8(T.SAY.round), vi(match), u8(n), u8(seats), u32(seed));
const said = (kind, n = 1, match = 1) => bytes(u8(kind), vi(match), u8(n));
const gone = who => bytes(u8(T.SAY.gone), u8(who));
const again = (match = 1) => bytes(u8(T.SAY.again), vi(match));

const table = (seats = 2) => {
  const g = T.fresh();
  const say = (seat, b) => T.apply(pack, Rules, rng, g, seat, b);
  say(0, round(1, seats));
  return { g, say };
};

test('the first duck wins the round, and every duck counts', () => {
  const { g, say } = table(3);
  assert.equal(say(2, said(T.SAY.duck)).first, true);
  assert.equal(g.phase, T.MAKING, 'the others carry on');
  assert.equal(say(0, said(T.SAY.duck)).first, false);
  say(1, said(T.SAY.duck));
  assert.equal(g.phase, T.CARD);
  assert.deepEqual(g.stars, [1, 1, 3, 0]);
});

test('every illegal, late or repeated action changes nothing', () => {
  const { g, say } = table(3);
  const refused = (seat, b, why) => {
    const before = hex(g);
    assert.equal(say(seat, b), null, why);
    assert.equal(hex(g), before, why);
  };
  refused(0, round(1, 3), 'the same round again');
  refused(0, round(2, 3), 'the next round while this one is on');
  refused(3, said(T.SAY.duck), 'a seat with no player');
  refused(0, bytes(u8(99), vi(1)), 'no such action');
  refused(0, new Uint8Array(0), 'nothing');
  refused(0, said(T.SAY.duck).slice(0, 2), 'cut short');
  refused(0, Uint8Array.from([...said(T.SAY.duck), 7]), 'bytes left over, such as a place');
  refused(0, said(T.SAY.duck, 2), 'another round');
  refused(0, said(T.SAY.duck, 1, 2), 'another match');
  refused(0, said(T.SAY.quack), 'a quack before your duck is in');
  refused(0, again(), 'a rematch before the end');
  refused(0, gone(0), 'saying you have gone');
  refused(0, gone(3), 'nobody has gone');
  say(0, said(T.SAY.duck));
  refused(0, said(T.SAY.duck), 'the same duck twice');
  assert.equal(say(0, said(T.SAY.quack)).t, 'quack');
  refused(0, said(T.SAY.quack), 'the same quack twice');
  assert.equal(say(1, said(T.SAY.time)).t, 'time');
  refused(1, said(T.SAY.duck), 'a duck after time');
  refused(1, said(T.SAY.time), 'time twice');
  refused(0, round(3, 3), 'skipping a round');
  refused(0, round(2, 2), 'fewer players than before');
});

test('five rounds, a winner, a rematch, and a late word from the last match does nothing', () => {
  const { g, say } = table(2);
  for (let n = 1; n <= 5; n++) {
    if (n > 1) say(0, round(n, 2));
    say(n === 3 ? 1 : 0, said(T.SAY.duck, n));
    say(0, said(T.SAY.time, n));
  }
  assert.equal(g.phase, T.OVER);
  assert.deepEqual(T.winners(g), [0]);
  assert.equal(say(0, round(6, 2)), null);
  assert.equal(say(1, again()).t, 'again');
  assert.equal(say(1, again()), null, 'the second press does nothing');
  assert.equal(say(0, round(1, 2, 1)), null, 'a round of the last match');
  assert.equal(say(0, round(1, 2, 2)).t, 'round');
  assert.deepEqual(g.stars, [0, 0, 0, 0]);
});

test('somebody who has gone is not waited for, and one left alone ends the match', () => {
  const { g, say } = table(3);
  say(0, said(T.SAY.duck));
  say(1, said(T.SAY.duck));
  say(0, gone(2));
  assert.equal(g.phase, T.CARD);
  assert.equal(say(2, said(T.SAY.duck)), null, 'and says nothing more');
  say(0, round(2, 3));
  say(0, gone(1));
  assert.equal(g.phase, T.OVER);
});

test('orders are the same everywhere, and asked for from round 3', () => {
  const a = table(2), b = table(2);
  for (const t of [a, b]) {
    for (let n = 2; n <= 5; n++) { t.say(0, said(T.SAY.time, n - 1)); t.say(0, round(n, 2)); assert.equal(t.g.types.length > 0, n >= 3); }
  }
  assert.equal(hex(a.g), hex(b.g));
});

/* Players on the pretend network. Every message a page sends is kept, to be read back. */
async function friends(players, options = {}) {
  const net = pretend({ players, seed: 1, ...options });
  const all = Array.from({ length: players }, (_, i) => {
    let r = (options.seed || 1) * 31 + i;
    return T.create(net.player(i).shed, () => net.time, Rules, rng, rng(r));
  });
  const rooms = await net.open(i => all[i].handlers);
  const sent = [];
  rooms.forEach((room, i) => {
    for (const how of ['act', 'cast']) {
      const real = room[how];
      room[how] = (b, to) => { sent.push({ how, seat: i, bytes: Uint8Array.from(b) }); return real.call(room, b, to); };
    }
    all[i].attach(room);
  });
  const run = (ms, step = 250) => { for (let t = 0; t < ms; t += step) { net.tick(step); all.forEach(f => f.update()); } };
  const same = () => new Set(all.map(f => hex(f.game))).size === 1;
  return { net, all, rooms, run, same, sent };
}

/* What a message may hold, whole: a kind, then only numbers about the match. */
const SHAPES = { round: ['varint', 'u8', 'u8', 'u32'], duck: ['varint', 'u8'], time: ['varint', 'u8'], gone: ['u8'], again: ['varint'], quack: ['varint', 'u8'], clock: ['varint', 'u8', 'u8'] };
function read({ how, bytes: b }) {
  const r = pack.reader(b), kind = r.u8();
  const name = Object.keys(T.SAY).find(k => T.SAY[k] === kind);
  assert.ok(name, 'a kind the game knows');
  assert.equal(how, name === 'clock' ? 'cast' : 'act', name);
  const fields = SHAPES[name].map(type => r[type]());
  r.done(); // nothing more
  assert.ok(b.length <= 8, `${name} is ${b.length} bytes`);
  return { name, fields };
}

test('a whole match: everybody agrees, and no message has room for where a scrap is', async () => {
  const { all, run, same, sent, net } = await friends(3);
  run(2000);
  for (let n = 1; n <= 5; n++) {
    assert.equal(all[2].game.round, n);
    assert.equal(all[2].game.phase, T.MAKING);
    assert.ok(all.every(f => f.left() > 10), 'the clock is running');
    all[n % 3].duck();
    run(1000);
    assert.ok(all.every(f => f.left() <= T.RULES.finish), 'twenty seconds for the rest');
    all[(n + 1) % 3].duck();
    all[(n + 1) % 3].duck();
    run(1000);
    all[(n + 1) % 3].quack();
    run(25000);
    assert.notEqual(all[0].game.phase, T.MAKING, 'time is called');
    assert.ok(same());
    run(9000);
  }
  assert.equal(all[1].game.phase, T.OVER);
  all[1].again();
  run(3000);
  assert.ok(same());
  assert.equal(all[0].game.match, 2);
  assert.equal(all[0].game.round, 1);
  assert.ok(net.finished >= 1, 'the room is counted as finished');
  const kinds = new Set(sent.map(m => read(m).name));
  assert.deepEqual([...kinds].sort(), ['again', 'clock', 'duck', 'quack', 'round', 'time']);
  assert.ok(net.largest.act <= 32 && net.largest.cast <= 16 && net.largest.save <= 1024, JSON.stringify(net.largest));
});

test('an away player does not stretch a round, and comes back to the same match', async () => {
  const { net, all, run, same } = await friends(2);
  run(2000);
  net.drop(1);
  run(500);
  all[0].duck();
  run(15000, 500);
  assert.notEqual(all[0].game.phase, T.MAKING, '10 seconds, not the whole clock');
  net.back(1);
  run(40000, 500);
  assert.ok(same());
});

test('a page opened again mid-round gets the same pile and the same clock', async () => {
  const { net, all, rooms, run } = await friends(2);
  run(30000, 500);
  const again = T.create(net.player(1).shed, () => net.time, Rules, rng, rng(5));
  again.handlers.load(all[1].handlers.snapshot());
  again.attach(rooms[1]);
  assert.equal(again.game.seed, all[0].game.seed);
  const real = all[1].handlers.cast;
  assert.ok(again.left() > all[0].left(), 'a fresh clock at first');
  const w = pack.writer().u8(T.SAY.clock).varint(1).u8(1).u8(all[0].left()).done();
  again.handlers.cast(0, w);
  assert.ok(Math.abs(again.left() - all[0].left()) <= 1);
  assert.ok(real);
});

test('the host moving does not stop the game', async () => {
  const { net, all, run } = await friends(2);
  run(2000);
  net.drop(0);
  run(15000, 500);
  assert.ok(all[1].room.isHost);
  all[1].duck();
  run(30000, 500);
  assert.equal(all[1].game.round >= 2, true);
  net.back(0);
  run(10000, 500);
  assert.equal(all[0].game.round, all[1].game.round);
});

const seeds = process.env.SEED ? [Number(process.env.SEED)] : Array.from({ length: Number(process.env.SEEDS || 40) }, (_, i) => i + 1);

/* A match on a bad day: loss, delay, broken connections, drops, host changes, restarts, somebody
   leaving, and repeated actions. */
async function day(seed) {
  const roll = rng(seed * 7919);
  const pick = n => Math.floor(roll() * n);
  const players = 2 + pick(3);
  const t = await friends(players, { seed, lose: 0.1, delay: [5, 20 + pick(300)] });
  const { net, all, rooms, sent } = t;
  const down = new Map(), seen = { drop: 0, host: 0, restart: 0, leave: 0, repeat: 0 };
  const stars = new Map();
  const note = () => all.forEach((f, i) => {
    const g = f.game;
    if (i === leaver || (g.phase !== T.CARD && g.phase !== T.OVER)) return;
    const k = g.match + ':' + g.round + ':' + g.phase;
    // Two browsers showing the same card must show the same stars, but for somebody gone since.
    const row = g.stars.join();
    if (!stars.has(k)) stars.set(k, row);
    assert.equal(row, stars.get(k), `seed ${seed}: player ${i + 1}, ${k}`);
  });
  let leaver = -1, restarts = 0;
  for (let step = 0; step < 3000 && !all.every((f, i) => i === leaver || f.game.phase === T.OVER); step++) {
    all.forEach((f, i) => {
      if (i !== leaver && f.game.phase === T.MAKING && pick(100) < 3) f.duck();
      if (i !== leaver && pick(100) < 3) f.quack();
    });
    const what = pick(1000), who = pick(players);
    if (what < 8 && who !== leaver && !down.has(who)) { net.drop(who); down.set(who, step + 4 + pick(80)); seen.drop++; }
    else if (what < 12) { net.changeHost(); seen.host++; }
    else if (what < 15 && restarts < 2) { net.restart({ crash: pick(2) === 0, down: 500 + pick(4000) }); restarts++; seen.restart++; }
    else if (what < 18 && players > 2 && leaver < 0 && step > 40 && who && !down.has(who)) { leaver = who; all[who].leave(); seen.leave++; }
    else if (what < 80 && who !== leaver && sent.length) {
      const old = sent[pick(sent.length)];
      if (old.how === 'act') { rooms[who].act(old.bytes); seen.repeat++; }
    }
    for (const [i, until] of down) if (step >= until) { net.back(i); down.delete(i); }
    t.run(500, 250);
    note();
  }
  for (const i of down.keys()) net.back(i);
  t.run(60000, 500);
  return { t, leaver, seen, players };
}

test(`everybody ends every match with the same stars (${seeds.length} seeds)`, async () => {
  const seen = { drop: 0, host: 0, restart: 0, leave: 0, repeat: 0 };
  const largest = { act: 0, cast: 0, save: 0 };
  for (const seed of seeds) {
    const { t, leaver, seen: s } = await day(seed);
    for (const k in s) seen[k] += s[k];
    const staying = t.all.filter((f, i) => i !== leaver);
    // A repeated "again" from the last match does nothing, so the match stays over.
    assert.ok(staying.every(f => f.game.phase === T.OVER), `seed ${seed}: the match finishes, at ${staying.map(f => f.game.round + '/' + f.game.phase)}`);
    assert.equal(new Set(staying.map(f => hex(f.game))).size, 1, `seed ${seed}: the same at the end`);
    t.sent.forEach(read);
    for (const k in largest) largest[k] = Math.max(largest[k], t.net.largest[k]);
    t.net.close();
  }
  assert.ok(largest.act <= 32 && largest.cast <= 16 && largest.save <= 1024, JSON.stringify(largest));
  if (seeds.length >= 20) assert.ok(Object.values(seen).every(n => n > 0), 'every misfortune happens ' + JSON.stringify(seen));
  console.log('seen', JSON.stringify(seen), 'largest', JSON.stringify(largest));
});
