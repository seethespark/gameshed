'use strict';
// Playing with friends (SPEC.md §8), over the pretend network (specs/multiplayer-library.md): the
// real library and the game's own record, actions and balls, with no screen. SEEDS=500 runs more;
// SEED=17 runs one.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const pretend = require('../../../internal/multiplayer/lib/pretend.js');
const library = require('../../../internal/multiplayer/lib/multiplayer.js');

const html = fs.readFileSync(path.join(__dirname, '..', 'index.html'), 'utf8');
const between = name => html.slice(html.indexOf(`/*@@${name}-START*/`), html.indexOf(`/*@@${name}-END*/`));
const G = new Function(between('CORE') + between('TOGETHER') +
  '\nreturn { CONFIG, HOLES, FRIENDS, SAY, IN, NOT_DONE, PICKED_UP, createFriends, freshGame, applyAction, packGame, unpackGame, shotsOf, totalOf, winners, allDone };')();
const { pack } = library;

const bytes = (...fields) => {
  const w = pack.writer();
  for (const [type, v] of fields) w[type](v);
  return w.done();
};
const u8 = v => ['u8', v], u16 = v => ['u16', v], vi = v => ['varint', v];
const xy = (hole, at) => [u16(G.HOLES[hole][at][0] * 32), u16(G.HOLES[hole][at][1] * 32)];
const start = n => bytes(u8(G.SAY.start), u8(n));
const putt = (o = {}) => bytes(u8(G.SAY.putt), vi(o.round ?? 1), u8(o.hole ?? 0), vi(o.n ?? 1), u8(o.strokes ?? 1), ...(o.xy ?? xy(o.hole ?? 0, 'tee')), u16(100), u16(30000), vi(240));
const rest = (o = {}) => bytes(u8(G.SAY.rest), vi(o.round ?? 1), u8(o.hole ?? 0), vi(o.n ?? 2), u8(o.strokes ?? 1), ...(o.xy ?? xy(o.hole ?? 0, 'tee')), u8(o.flags ?? 0));
const holed = (hole, o = {}) => rest({ hole, xy: xy(hole, 'cup'), flags: 1, ...o });
const about = (kind, hole = 0, round = 1) => bytes(u8(kind), vi(round), u8(hole));

const table = (seats = 2) => {
  const g = G.freshGame();
  const say = (seat, b) => G.applyAction(pack, g, seat, b);
  say(0, start(seats));
  return { g, say, record: () => Buffer.from(G.packGame(pack, g)).toString('hex') };
};

test('every illegal or repeated action changes nothing', () => {
  const { g, say, record } = table(2);
  const refused = (seat, b, why) => {
    const before = record();
    assert.equal(say(seat, b), null, why);
    assert.equal(record(), before, why);
  };
  refused(0, start(4), 'a second set-up');
  refused(2, putt(), 'a seat with no player');
  refused(0, bytes(u8(99)), 'no such action');
  refused(0, new Uint8Array(0), 'nothing');
  refused(0, putt().slice(0, 5), 'cut short');
  refused(0, Uint8Array.from([...putt(), 0]), 'bytes left over');
  refused(0, putt({ hole: 1 }), 'another hole');
  refused(0, putt({ round: 2 }), 'another round');
  refused(0, putt({ strokes: 11 }), 'too many shots');
  refused(0, putt({ xy: [u16(0), u16(0)] }), 'off the course');
  refused(0, holed(0, { strokes: 0 }), 'in without a shot');
  refused(0, rest({ flags: 1 }), 'in, but not at the cup');
  refused(0, about(G.SAY.next), 'the next hole while balls are out');
  refused(0, bytes(u8(G.SAY.again), vi(1)), 'a rematch before the end');
  refused(0, bytes(u8(G.SAY.gone), u8(0)), 'saying you have gone');
  refused(0, bytes(u8(G.SAY.gone), u8(3)), 'nobody has gone');
  assert.equal(say(0, putt()).t, 'putt');
  refused(0, putt(), 'the same putt twice');
  refused(0, putt({ n: 2 }), 'the same stroke twice');
  const short = rest({ n: 2 }), moved = rest({ n: 3, xy: xy(0, 'cup') }); // the train carried it on
  assert.equal(say(0, short).t, 'rest');
  refused(0, short, 'the same resting place twice');
  assert.equal(say(0, moved).t, 'rest');
  refused(0, short, 'an old resting place, after a newer one');
  assert.equal(say(0, holed(0, { n: 4 })).t, 'in');
  refused(0, holed(0, { n: 4 }), 'the same result twice');
  refused(0, holed(0, { n: 5, strokes: 2 }), 'a ball already in');
  refused(0, putt({ n: 6, strokes: 3 }), 'putting a ball that is in');
  assert.equal(g.card[0][0], 129);
});

test('the clock, the card, leaving, the last hole and a rematch', () => {
  const { g, say } = table(3);
  say(0, putt());
  say(0, rest({ strokes: 6 }));
  assert.equal(say(1, about(G.SAY.timeup)).t, 'timeup');
  assert.deepEqual(g.card.map(c => c[0]), [7, 4, 4, 0], 'one more than taken, and at least par plus 2');
  assert.equal(say(0, about(G.SAY.timeup)), null, 'once is enough');
  assert.equal(say(0, about(G.SAY.next)).t, 'hole');
  assert.equal(say(0, about(G.SAY.next)), null, 'and only once');
  say(0, bytes(u8(G.SAY.gone), u8(2)));
  say(0, holed(1));
  say(1, rest({ hole: 1, strokes: 10 }));
  assert.equal(g.card[1][1], 10, 'ten shots and pick up');
  assert.ok(G.allDone(g), 'whoever left is not waited for');
  for (let hole = 1; hole < 9; hole++) {
    if (hole > 1) { say(0, holed(hole)); say(1, holed(hole, { strokes: 2 })); }
    assert.ok(say(0, about(G.SAY.next, hole)), 'hole ' + hole);
  }
  assert.ok(g.over);
  assert.deepEqual(G.winners(g), [0]);
  const back = G.unpackGame(pack, G.packGame(pack, g));
  assert.deepEqual(back, g);
  assert.equal(say(1, bytes(u8(G.SAY.again), vi(1))).t, 'hole');
  assert.equal(say(0, bytes(u8(G.SAY.again), vi(1))), null, 'two presses make one rematch');
  assert.deepEqual([g.round, g.hole, g.over, G.totalOf(g, 0)], [2, 0, false, 0]);
  say(2, bytes(u8(G.SAY.cheer)));
  assert.equal(g.gone[2], false, 'whoever speaks is here again');
});

test('a tie is shared', () => {
  const { g, say } = table(2);
  say(0, holed(0)); say(1, holed(0));
  assert.deepEqual(G.winners(g), [0, 1]);
});

test('messages and the snapshot keep within multiplayer/SPEC.md §4', () => {
  // The longest each can be: header 1, number 5 and id 3 on top of the game's own bytes.
  const big = putt({ round: 100000, n: 100000, strokes: 10 });
  assert.ok(big.length + 9 <= 32, String(big.length));
  const { g } = table(4);
  g.round = 1e6; g.balls.forEach(b => { b.n = 1e6; });
  assert.ok(G.packGame(pack, g).length < 1024, String(G.packGame(pack, g).length));
});

// ---------- over the pretend network ----------

async function friends(players, options) {
  const net = pretend({ players, seed: 1, ...options });
  const all = Array.from({ length: players }, (_, i) => G.createFriends(net.player(i).shed, () => net.time));
  const rooms = await net.open(i => all[i].handlers);
  all.forEach((f, i) => f.attach(rooms[i]));
  const run = (ms, step = 100) => {
    for (let at = 0; at < ms; at += step) {
      net.tick(step);
      all.forEach(f => f.update());
    }
  };
  const same = () => {
    const records = all.map(f => Buffer.from(f.handlers.snapshot()).toString('hex'));
    return new Set(records).size === 1;
  };
  return { net, all, rooms, run, same };
}

/* Puts a ball just short of the cup, as if a good shot had left it there, and taps it in. */
function tapIn(f) {
  if (!f.ready()) return false;
  const h = G.HOLES[f.game.hole], s = f.mine;
  for (let a = 0; a < 16; a++) {
    const x = h.cup[0] - Math.cos(a / 16 * 2 * Math.PI) * 50, y = h.cup[1] - Math.sin(a / 16 * 2 * Math.PI) * 50;
    const twin = JSON.parse(JSON.stringify(s));
    twin.ball.x = x; twin.ball.y = y;
    const M = new Function(between('CORE') + 'return { playShot };')();
    M.playShot(twin, a / 16 * 2 * Math.PI, 0.08);
    if (twin.holed) { s.ball.x = x; s.ball.y = y; return f.putt(a / 16 * 2 * Math.PI, 0.08); }
  }
  return false;
}

test('two friends putt at once, see each other, and finish a hole', async () => {
  const { net, all, run, same } = await friends(2);
  run(2000);
  assert.equal(all[0].game.seats, 2);
  assert.ok(all[0].ready() && all[1].ready(), 'both at once');
  assert.ok(all[0].putt(0, 0.4));
  assert.ok(all[1].putt(-1, 0.4), 'without waiting');
  run(300);
  assert.ok(all[1].ballOf(0).rolling, 'a friend watches it roll');
  run(12000);
  assert.ok(same());
  for (const [me, other] of [[0, 1], [1, 0]]) {
    const theirs = all[other].ballOf(me), mine = all[me].mine.ball;
    assert.ok(Math.hypot(theirs.x - mine.x, theirs.y - mine.y) < 2, 'and sees it where it stopped');
  }
  assert.ok(tapIn(all[0]));
  assert.equal(all[0].cheer(), false, 'not before the ball is in');
  run(3000);
  assert.ok(all[0].cheer());
  run(1000);
  assert.ok(all[1].events.some(e => e.t === 'cheer' && e.seat === 0));
  assert.ok(all[1].hurry() <= 75, 'the others are told the time');
  assert.ok(tapIn(all[1]));
  run(3000);
  assert.ok(same());
  assert.ok(all[0].nextIn() > 0);
  run(9000);
  assert.equal(all[1].game.hole, 1);
  assert.ok(all[1].ready());
  assert.ok(net.largest.act <= 32, String(net.largest.act));
});

test('nobody is waited for long', async () => {
  const { net, all, run } = await friends(3);
  run(2000);
  tapIn(all[0]);
  run(70000, 500);
  assert.equal(all[0].game.hole, 0);
  run(20000, 500);
  assert.equal(all[0].game.hole, 1, '75 seconds after the first ball, then the card');
  assert.deepEqual(all[2].game.card.map(c => c[0]), [129, 4, 4, 0]);

  run(235000, 500);
  assert.equal(all[0].game.hole, 1);
  run(20000, 500);
  assert.equal(all[0].game.hole, 2, 'four minutes when nobody gets in');

  net.drop(2);
  tapIn(all[0]); tapIn(all[1]);
  run(35000, 500);
  assert.equal(all[0].game.hole, 3, '20 seconds for a player who is away');
  net.back(2);
  run(10000);
  assert.equal(all[2].game.hole, 3);

  all[2].leave();
  tapIn(all[0]); tapIn(all[1]);
  run(12000);
  assert.equal(all[0].game.hole, 4, 'not at all for one who has left');
});

test('a page opened again goes back to its own ball', async () => {
  const { net, all, rooms, run, same } = await friends(2);
  run(2000);
  all[1].putt(0.3, 0.5);
  run(12000);
  const b = { ...all[1].mine.ball };
  // the page again: a new game object on the same seat, given the record
  const again = G.createFriends(net.player(1).shed, () => net.time);
  again.handlers.load(all[1].handlers.snapshot());
  again.attach(rooms[1]);
  again.update();
  assert.ok(Math.hypot(again.mine.ball.x - b.x, again.mine.ball.y - b.y) < 1);
  assert.equal(again.mine.strokes, 1);
  assert.ok(same());
});

test('the host moving does not stop the game', async () => {
  const { net, all, run } = await friends(2);
  run(2000);
  net.drop(0);
  run(15000, 500);
  assert.ok(all[1].room.isHost);
  tapIn(all[1]);
  run(40000, 500);
  assert.equal(all[1].game.hole, 1);
  net.back(0);
  run(10000);
  assert.equal(all[0].game.hole, 1);
});

const seeds = process.env.SEED ? [Number(process.env.SEED)] : Array.from({ length: Number(process.env.SEEDS || 30) }, (_, i) => i + 1);

/* Nine holes on a bad day: loss, delay, broken connections, drops, host changes, restarts, somebody
   leaving, and repeated actions. */
async function day(seed) {
  let a = seed * 7919;
  const roll = n => { a = (Math.imul(a, 1103515245) + 12345) >>> 0; return (a >>> 8) % n; };
  const players = 2 + roll(3);
  const table = await friends(players, { seed, lose: 0.1, delay: [5, 20 + roll(300)] });
  const { net, all, rooms } = table;
  const cards = new Map(), down = new Map(), seen = { drop: 0, host: 0, restart: 0, leave: 0, repeat: 0 };
  let leaver = -1, restarts = 0;
  // Every browser that has finished a hole must have the same card for it.
  const note = () => all.forEach((f, i) => {
    if (i === leaver) return;
    const g = f.game;
    for (let h = 0; h < (g.over ? 9 : g.hole); h++) {
      const column = g.card.map(c => c[h]).join();
      const k = g.round + ':' + h;
      if (!cards.has(k)) cards.set(k, column);
      assert.equal(column, cards.get(k), `seed ${seed}: player ${i + 1}, round ${k}`);
    }
  });
  let last = [];
  for (let step = 0; step < 20000 && !all.every((f, i) => i === leaver || f.game.over); step++) {
    all.forEach((f, i) => {
      if (i === leaver || roll(100) >= 8 || !f.ready()) return;
      const h = G.HOLES[f.game.hole], b = f.mine.ball;
      if (roll(100) < 35) tapIn(f);
      else f.putt(Math.atan2(h.cup[1] - b.y, h.cup[0] - b.x) + (roll(1000) - 500) / 500, 0.2 + roll(600) / 1000);
    });
    const what = roll(1000), who = roll(players);
    if (what < 6 && who !== leaver && !down.has(who)) { net.drop(who); down.set(who, step + 10 + roll(150)); seen.drop++; }
    else if (what < 9) { net.changeHost(); seen.host++; }
    else if (what < 11 && restarts < 2) { net.restart({ crash: roll(2) === 0, down: 500 + roll(4000) }); restarts++; seen.restart++; }
    else if (what < 12 && players > 2 && leaver < 0 && step > 100 && who && !down.has(who)) { leaver = who; all[who].leave(); seen.leave++; }
    else if (what < 40 && who !== leaver && last.length) { rooms[who].act(last[roll(last.length)]); seen.repeat++; }
    for (const [i, until] of down) if (step >= until) { net.back(i); down.delete(i); }
    // old actions, to be said again later
    if (all[0].mine && roll(100) < 5) {
      const g = all[0].game;
      last.push(roll(2) ? about(G.SAY.next, g.hole, g.round) : rest({ hole: g.hole, round: g.round, n: 1 }));
      if (last.length > 20) last.shift();
    }
    table.run(500, 250);
    note();
  }
  for (const i of down.keys()) net.back(i);
  table.run(60000, 500);
  return { table, leaver, seen, note, players };
}

test(`everybody ends every hole with the same balls and scores (${seeds.length} seeds)`, async () => {
  const seen = { drop: 0, host: 0, restart: 0, leave: 0, repeat: 0 };
  let largest = { act: 0, save: 0 };
  for (const seed of seeds) {
    const { table, leaver, seen: s, note, players } = await day(seed);
    note();
    for (const k in s) seen[k] += s[k];
    const staying = table.all.filter((f, i) => i !== leaver);
    assert.ok(staying.every(f => f.game.over), `seed ${seed}: the round finishes, at hole ${staying.map(f => f.game.hole)}`);
    assert.equal(new Set(staying.map(f => Buffer.from(f.handlers.snapshot()).toString('hex'))).size, 1, `seed ${seed}: the same at the end`);
    const g = staying[0].game;
    for (let i = 0; i < players; i++) {
      if (i !== leaver) assert.ok(g.card[i].every(e => e > 0), `seed ${seed}: player ${i + 1} has nine scores, ${g.card[i]}`);
    }
    largest = { act: Math.max(largest.act, table.net.largest.act), save: Math.max(largest.save, table.net.largest.save) };
    table.net.close();
  }
  assert.ok(largest.act <= 32 && largest.save <= 1024, JSON.stringify(largest));
  if (seeds.length >= 20) assert.ok(Object.values(seen).every(n => n > 0), 'every misfortune happens ' + JSON.stringify(seen));
  console.log('seen', JSON.stringify(seen), 'largest', JSON.stringify(largest));
});
