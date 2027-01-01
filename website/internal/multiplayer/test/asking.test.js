'use strict';
// The lobby's "Ask a friend" (specs/friends.md), against the pretend network.
const test = require('node:test');
const assert = require('node:assert/strict');
const pretend = require('../lib/pretend.js');
const game = require('./game.js');

const friends = [
  { ref: 'a', nickname: 'Sam' },
  { ref: 'b', nickname: 'Priya' },
  { ref: 'c', nickname: 'Kit', family: true },
];

// The maker alone in the lobby.
async function lobby(options = {}) {
  const net = pretend({ players: 2, seed: 1, friends, ...options });
  const me = net.player(0);
  me.shed.multiplayer.open(game(me.shed).handlers);
  for (let i = 0; i < 100 && me.screen?.screen !== 'waiting'; i++) {
    await new Promise(done => setImmediate(done));
    net.tick(20);
  }
  net.tick(1000);
  assert.equal(me.screen.screen, 'waiting');
  return { net, me };
}
const listsAsked = me => me.requests.filter(r => r.url === '/play/friends').length;

test('the maker is given their list once, and asks the ones ticked', async () => {
  const { net, me } = await lobby();
  assert.deepEqual(me.screen.friends, friends);
  me.actions.invite(['a', 'b']);
  net.tick(1000);
  assert.deepEqual(net.asked, [['a', 'b']]);
  assert.equal(me.screen.said, 'We’ve asked Sam and Priya.');
  net.tick(60000);
  assert.equal(listsAsked(me), 1);
});

test('asking with nobody ticked sends nothing', async () => {
  const { net, me } = await lobby();
  me.actions.invite([]);
  net.tick(1000);
  assert.deepEqual(net.asked, []);
  assert.notEqual(me.screen.said, '');
});

test('what the server says of the asker is shown as it is', async () => {
  const { net, me } = await lobby({ invite: [429, { code: 'limit', message: 'Too many just now.' }] });
  me.actions.invite(['a']);
  net.tick(1000);
  assert.equal(me.screen.said, 'Too many just now.');
  net.tick(130000);
  assert.equal(me.screen.lonely, false, 'nobody was asked');
});

test('after two minutes alone the lobby says to send the link', async () => {
  const { net, me } = await lobby();
  me.actions.invite(['a']);
  net.tick(119000);
  assert.equal(me.screen.lonely, false);
  net.tick(2000);
  assert.equal(me.screen.lonely, true);
});

test('nothing is offered with an empty list', async () => {
  const { me } = await lobby({ friends: [] });
  assert.deepEqual(me.screen.friends, []);
});

test('the list is not even asked for where friends is closed', async () => {
  const { me } = await lobby({ closed: ['friends'] });
  assert.deepEqual(me.screen.friends, []);
  assert.equal(listsAsked(me), 0);
});
