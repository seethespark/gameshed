'use strict';
// Many seeds of a bad day: loss, delay, broken connections, host changes and restarts. Every browser
// must end with the same game. SEEDS=500 runs more; SEED=17 runs one.
const test = require('node:test');
const assert = require('node:assert/strict');
const pretend = require('../lib/pretend.js');
const game = require('./game.js');

const seeds = process.env.SEED ? [Number(process.env.SEED)] : Array.from({ length: Number(process.env.SEEDS || 60) }, (_, i) => i + 1);

async function day(seed) {
  let a = seed * 7919;
  const roll = n => { a = (Math.imul(a, 1103515245) + 12345) >>> 0; return (a >>> 8) % n; };
  const players = 2 + roll(3);
  // Even seeds have no restarts or wrong games, so nothing at all may be lost or done twice.
  const calm = seed % 2 === 0;
  const net = pretend({ players, seed, lose: 0.2, delay: [5, 20 + roll(400)] });
  const games = Array.from({ length: players }, (_, i) => game(net.player(i).shed, { seats: [2, 4] }));
  const rooms = await net.open(i => games[i].handlers);
  const down = new Set();
  const done = [];
  let sent = 0, restarts = 0;
  for (let step = 0; step < 250; step++) {
    const who = roll(players), what = roll(100);
    if (what < 45) { rooms[who].act(Uint8Array.from([step & 255, who])); sent++; }
    else if (what < 52) rooms[who].cast(Uint8Array.from([1]));
    else if (what < 58) rooms[who].save();
    else if (what < 61) { net.drop(who); down.add(who); done.push('drop'); }
    else if (what < 69 && down.size) { const i = [...down][0]; net.back(i); down.delete(i); }
    else if (what < 71) { net.changeHost(); done.push('host'); }
    else if (what < 73 && !calm && restarts < 3) { net.restart({ crash: roll(2) === 0, down: 500 + roll(4000) }); restarts++; done.push('restart'); }
    else if (what < 76 && !calm) { net.wrong(who); done.push('wrong'); }
    net.tick(roll(6) === 0 ? 3000 : roll(150));
  }
  for (const i of down) net.back(i);
  // Time to come back, and then an action each so that the checksums are compared once more.
  net.tick(150000);
  for (const p of rooms) p.act(Uint8Array.from([255]));
  net.tick(60000);
  return { net, games, rooms, sent, restarts, done };
}

test(`every browser ends with the same game (${seeds.length} seeds)`, async () => {
  const seen = { drop: 0, host: 0, restart: 0, wrong: 0 };
  for (const seed of seeds) {
    const { games, rooms, sent, done } = await day(seed);
    done.forEach(d => seen[d]++);
    const states = games.map(g => g.state());
    assert.equal(new Set(states).size, 1, `seed ${seed} (${done.join(' ')}): ${states.join(' | ')}`);
    const applied = games[0].counts.reduce((x, y) => x + y);
    // A crash may lose an action or repeat one, and a wrong game in the host's hands becomes everyone's.
    if (seed % 2 === 0) assert.equal(applied, sent + rooms.length, `seed ${seed}: sent ${sent}, applied ${applied}`);
    assert.equal(rooms.filter(r => r.isHost).length, 1, `seed ${seed}: one host`);
    assert.ok(games.every(g => g.over === null), `seed ${seed}: nobody is thrown out`);
  }
  if (seeds.length >= 20) assert.ok(Object.values(seen).every(n => n > 0), 'every misfortune happens');
});

test('nothing is left behind after leave()', async () => {
  for (const seed of seeds.slice(0, 20)) {
    // Even seeds have no restarts or wrong games, so nothing at all may be lost or done twice.
  const calm = seed % 2 === 0;
  const net = pretend({ players: 2, seed, lose: 0.2 });
    const games = [0, 1].map(i => game(net.player(i).shed));
    const rooms = await net.open(i => games[i].handlers);
    if (seed % 2) net.drop(1); // while waiting to try again, too
    net.tick(seed * 130);
    rooms.forEach(r => { r.act(Uint8Array.from([1])); r.leave(); });
    rooms.forEach(r => { r.act(Uint8Array.from([2])); r.cast(Uint8Array.from([2])); r.save(); r.leave(); });
    for (const i of [0, 1]) {
      const p = net.player(i);
      assert.equal(p.timers.size, 0, `seed ${seed}: player ${i} timers`);
      assert.equal(p.listeners.size, 0, `seed ${seed}: player ${i} listeners`);
      assert.ok([...p.sockets].every(c => c.closed), `seed ${seed}: player ${i} sockets`);
      assert.equal(games[i].over, 'left');
    }
    const asked = [0, 1].map(i => net.player(i).requests.length);
    net.tick(3600000);
    assert.deepEqual([0, 1].map(i => net.player(i).requests.length), asked, 'and nothing more is asked');
  }
});
