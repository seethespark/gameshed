'use strict';
// The library, run against the pretend service. node --test website/internal/multiplayer/test/
const test = require('node:test');
const assert = require('node:assert/strict');
const pretend = require('../lib/pretend.js');
const game = require('./game.js');

async function table(options = {}, gameOptions = {}) {
  const net = pretend({ players: 2, seed: 1, ...options });
  const games = Array.from({ length: options.players ?? 2 }, (_, i) => game(net.player(i).shed, gameOptions));
  const rooms = await net.open(i => games[i].handlers);
  return { net, games, rooms };
}
const agree = games => games.slice(1).forEach(g => assert.equal(g.state(), games[0].state()));
const total = g => g.counts.reduce((a, b) => a + b);
const bytes = (...b) => Uint8Array.from(b);
const message = e => e.message;

test('everybody is let in, seated and loaded', async () => {
  const { games, rooms } = await table({ players: 3 });
  assert.deepEqual(rooms.map(r => r.seat), [0, 1, 2]);
  assert.deepEqual(rooms.map(r => r.seats), [3, 3, 3]);
  assert.equal(rooms.filter(r => r.isHost).length, 1);
  assert.ok(games.every(g => g.loads >= 1));
  assert.deepEqual(rooms[1].players.map(p => [p.seat, p.nickname, p.state]), [[0, 'Ada', 'here'], [1, 'Bo', 'here'], [2, 'Cy', 'here']]);
  // Nothing but load and players is heard before open() resolves.
  assert.ok(games.every(g => !g.hosts.length && !g.connected.length));
});

test('actions reach everyone in one order, the sender included', async () => {
  const { net, games, rooms } = await table();
  rooms[0].act(bytes(1));
  rooms[1].act(bytes(2));
  assert.equal(total(games[0]), 0, 'nothing happens until it comes back');
  net.tick(1000);
  agree(games);
  assert.equal(total(games[0]), 2);
});

test('casts go to the others, or to one seat', async () => {
  const { net, games, rooms } = await table({ players: 3 });
  rooms[0].cast(bytes(7));
  rooms[1].cast(bytes(8), 2);
  net.tick(500);
  assert.deepEqual(games[1].casts, [[0, 7]]);
  assert.deepEqual(games[2].casts.sort(), [[0, 7], [1, 8]]);
  assert.deepEqual(games[0].casts, []);
});

test('the same seed plays out the same, and another differently', async () => {
  const play = async seed => {
    const { net, games, rooms } = await table({ seed, lose: 0.2 });
    for (let i = 0; i < 20; i++) { rooms[i % 2].act(bytes(i)); net.tick(100); }
    net.tick(30000);
    return [net.time, games[0].state(), games[0].loads, games[1].loads];
  };
  assert.deepEqual(await play(5), await play(5));
  assert.notDeepEqual(await play(5), await play(6));
});

test('a player drops, the others are told, and they come back to the same game', async () => {
  const { net, games, rooms } = await table();
  rooms[0].act(bytes(1));
  net.tick(500);
  net.drop(1);
  rooms[0].act(bytes(2));
  rooms[1].act(bytes(3));
  net.tick(3000);
  assert.equal(rooms[0].players[1].state, 'away');
  assert.deepEqual(games[1].connected, [false]);
  assert.equal(net.player(1).line.trouble, true);
  net.back(1);
  net.tick(3000);
  agree(games);
  assert.equal(total(games[0]), 3, 'what was done while away is sent once');
  assert.deepEqual(games[1].connected, [false, true]);
});

test('the host role moves after 10 seconds, and when the test says', async () => {
  const { net, games, rooms } = await table();
  const h = rooms.findIndex(r => r.isHost), g = 1 - h;
  net.drop(h);
  net.tick(9000);
  assert.equal(rooms[g].isHost, false);
  net.tick(3000);
  assert.equal(rooms[g].isHost, true);
  assert.deepEqual(games[g].hosts, [true]);
  net.back(h);
  net.tick(8000);
  assert.equal(rooms[h].isHost, false);
  net.changeHost();
  net.tick(1000);
  assert.equal(rooms[h].isHost, true);
  assert.deepEqual(games[g].hosts, [true, false]);
});

for (const crash of [false, true]) {
  test(`the service ${crash ? 'is killed' : 'restarts'} and nothing is lost`, async () => {
    const { net, games, rooms } = await table({ players: 3 });
    for (let i = 0; i < 9; i++) { rooms[i % 3].act(bytes(i)); net.tick(100); }
    net.tick(6000);
    rooms[0].save();
    for (let i = 0; i < 6; i++) { rooms[i % 3].act(bytes(i)); net.tick(100); }
    net.tick(500);
    const before = games.map(total);
    net.restart({ crash });
    rooms[1].act(bytes(99));
    net.tick(40000);
    agree(games);
    assert.equal(total(games[0]), before[0] + 1);
    assert.equal(net.service.recovering, false);
  });
}

test('a wrong game is found by the checksum and put right', async () => {
  const { net, games, rooms } = await table();
  rooms[0].act(bytes(1));
  net.tick(500);
  const guest = rooms.findIndex(r => !r.isHost), loads = games[guest].loads;
  net.wrong(guest);
  assert.notEqual(games[0].state(), games[1].state());
  net.tick(100);
  rooms[0].act(bytes(2));
  net.tick(2000);
  agree(games);
  assert.equal(total(games[0]), 2);
  assert.equal(games[guest].loads, loads + 2, 'once for the wrong game, once to be put right');
});

test('a burst over the limit is slowed, and all of it arrives in order', async () => {
  const { net, games, rooms } = await table();
  for (let i = 0; i < 80; i++) rooms[1].act(bytes(i));
  net.tick(30000);
  agree(games);
  assert.equal(games[0].counts[1], 80);
});

test('a full log is emptied by the host saving', async () => {
  const { net, games, rooms } = await table();
  const guest = rooms.findIndex(r => !r.isHost);
  for (let i = 0; i < 400; i++) { rooms[guest].act(bytes(i & 255, i >> 8)); net.tick(120); }
  net.tick(10000);
  agree(games);
  assert.equal(total(games[0]), 400);
  assert.ok(net.service.snapSeq > 100, 'the host saved by itself');
});

test('a game that changes outside load, action and cast is an error', async () => {
  const { net, games } = await table();
  games[1].counts[1] = 5;
  assert.throws(() => net.tick(100), /player 2's game changed its snapshot\(\) outside load\(\), action\(\) and cast\(\)/);
});

test('so is one that changes itself and then calls act()', async () => {
  const { games, rooms } = await table();
  games[0].hash = 1;
  assert.throws(() => rooms[0].act(bytes(1)), /outside load/);
});

test('a game that casts runs its own world, and is let be', async () => {
  const { net, games, rooms } = await table();
  rooms[0].cast(bytes(1));
  games[0].hash = 1;
  net.tick(100);
});

test('a handler that throws fails the test, not the game', async () => {
  const { net, games, rooms } = await table({}, { checksum: false });
  const real = games[0].handlers.action;
  games[0].handlers.action = (seat, b) => { if (b[0] === 1) throw new Error('broken rule'); real(seat, b); };
  rooms[1].act(bytes(1));
  assert.throws(() => net.tick(1000), /broken rule/);
  rooms[1].act(bytes(2));
  net.tick(1000);
  assert.equal(games[0].counts[1], 1);
});

test('a game that never calls open() is named', async () => {
  const net = pretend({ players: 2 });
  net.player(0).shed.multiplayer.open(game(net.player(0).shed).handlers);
  await assert.rejects(net.open(), e => /player 2 never called open\(\)/.test(message(e)));
});

test("a game's own play() works unchanged", async () => {
  const net = pretend({ players: 2 });
  const played = [0, 1].map(async i => {
    const Shed = net.player(i).shed, g = game(Shed);
    if (!await Shed.multiplayer.available()) return null;
    const room = await Shed.multiplayer.open(g.handlers);
    if (room.isHost) room.act(bytes(1));
    return { room, g };
  });
  await net.open();
  const both = await Promise.all(played);
  net.tick(1000);
  agree(both.map(x => x.g));
  assert.equal(total(both[0].g), 1);
});

test('the maker puts somebody out, and nobody else can', async () => {
  const { net, games, rooms } = await table({ players: 3 });
  net.player(1).actions.remove(2);
  net.tick(1000);
  assert.equal(games[2].over, null);
  net.remove(2);
  net.tick(2000);
  assert.equal(games[2].over, 'left');
  assert.equal(net.player(2).message, 'You’ve left this game.');
  for (const i of [0, 1]) assert.equal(rooms[i].players[2].state, 'left');
  rooms[0].act(bytes(1));
  net.tick(1000);
  agree(games.slice(0, 2));
  assert.equal(net.player(2).timers.size, 0);
});

test('a removal made while the maker is cut off still reaches the service', async () => {
  const { net, games } = await table({ players: 3 });
  net.remove(1);
  net.tick(200); // the web server has heard, and maybe not the service
  net.drop(0);
  net.tick(3000);
  net.back(0);
  net.tick(20000);
  assert.equal(games[1].over === 'left' || games[1].over === 'gone', true);
  assert.equal(games[2].players[1].state, 'left');
});

test('an action made while the game is being loaded again never overtakes one still waiting', async () => {
  const { net, games, rooms } = await table({}, { checksum: false });
  const real = games[1].handlers.action;
  let answered = false;
  games[1].handlers.action = (seat, b) => {
    real(seat, b);
    if (b[0] === 1 && seat === 0 && !answered) { answered = true; rooms[1].act(bytes(3)); }
  };
  net.drop(1);
  net.tick(1000);
  rooms[1].act(bytes(2)); // waits for the connection
  rooms[0].act(bytes(1)); // replayed to player 2 when they come back
  net.tick(1000);
  net.back(1);
  net.tick(20000);
  agree(games);
  assert.equal(games[0].counts[1], 2, 'both arrive');
});

test('over() may open the lobby again', async () => {
  const { net, games } = await table({ players: 3 });
  games[2].handlers.over = () => { net.player(2).shed.multiplayer.open(games[2].handlers); };
  net.remove(2);
  net.tick(2000);
  assert.equal(net.player(2).screen.screen, 'start', 'a new lobby, not the old room');
});

test('tickets are renewed, so a long game is not cut off', async () => {
  const { net, games, rooms } = await table();
  net.tick(3600000);
  assert.ok(games.every(g => !g.connected.length), 'never disconnected');
  for (const i of [0, 1]) assert.equal(net.player(i).requests.filter(r => r.url.endsWith('/ticket')).length >= 5, true);
  rooms[0].act(bytes(1));
  net.tick(1000);
  agree(games);
});

test('after 2 minutes it stops trying, until asked', async () => {
  const { net, games } = await table();
  net.drop(1);
  net.tick(130000);
  assert.equal(net.player(1).line.stopped, true);
  const asked = net.player(1).requests.length;
  net.tick(600000);
  assert.equal(net.player(1).requests.length, asked, 'nothing more is asked');
  net.player(1).down = false; // the network is back, but nothing says so
  net.player(1).actions.reconnect();
  net.tick(5000);
  assert.deepEqual(games[1].connected, [false, true]);
  assert.equal(net.player(1).line.stopped, false);
});

test('the site is told when somebody gets back in, and only then', async () => {
  const { net } = await table();
  net.tick(30000);
  assert.equal(net.cameBacks, 0, 'arriving is not coming back');
  net.drop(1);
  net.tick(30000);
  assert.equal(net.cameBacks, 0, 'still away');
  net.back(1);
  net.tick(30000);
  assert.equal(net.cameBacks, 1);
});
