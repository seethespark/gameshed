'use strict';
// The lobby of Shed.multiplayer (specs/multiplayer-library.md), with the web routes and the service
// answered by the test. It needs no database. multiplayer-real.spec.js runs the real ones.
const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');
const lib = require('../../internal/multiplayer/lib/multiplayer.js');

const SOURCE = fs.readFileSync(path.join(__dirname, '../../internal/multiplayer/lib/multiplayer.js'), 'utf8');
const PAGE = `<!DOCTYPE html><html lang="en-GB"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Test game</title><style>body{margin:0;min-height:100vh;background:#0d1b20;color:#eee;font:16px sans-serif}button{color:red;font-size:40px}</style></head><body>
<button id="play">Play with friends</button>
<script>window.concerns = []; window.Shed = { ready: Promise.resolve(), can: () => true, concern: a => concerns.push(a.room) }; window.keys = []; addEventListener('keydown', e => { keys.push(e.key); e.preventDefault(); });</script>
<script src="/lib/multiplayer.js"></script>
<script>
  window.log = [];
  const play = async () => {
    window.room = await Shed.multiplayer.open({ seats: [2, 3], build: 't1', load: () => log.push('load'), action() {}, snapshot: () => new Uint8Array([1]),
      over: why => log.push('over ' + why) });
    log.push(room ? 'room' : 'closed');
  };
  document.getElementById('play').addEventListener('click', play);
</script></body></html>`;

const CODE = 'K7QM2XWP';
const player = (seat, nickname) => ({ seat, nickname });
const view = (players, asking, state = 'in', seat = 0) => ({ code: CODE, game: 'testgame', seats: 3, you: { state, seat }, players, asking });
const WIDE = 'Wwwwwwwwwwwwwwwwwwww';

// The web server and service, answered by the test.
async function stub(page, answers = {}) {
  const world = {
    requests: [], sent: [], ws: null, room: view([player(0, 'Sam')]),
    states: [[0, 1, 'Sam']],
    players() {
      const w = lib.pack.writer().u8(this.states.length);
      for (const [seat, state, name] of this.states) { const b = Buffer.from(name); w.u8(seat).u8(state).u8(b.length); for (const x of b) w.u8(x); }
      return w.done();
    },
    tell() { this.ws.send(Buffer.from([0x40, ...this.players()])); },
  };
  await page.route('**/testgame/**', r => r.fulfill({ contentType: 'text/html', body: PAGE }));
  await page.route('**/lib/multiplayer.js', r => r.fulfill({ contentType: 'text/javascript', body: SOURCE }));
  await page.route('**/play/rooms**', async r => {
    const url = new URL(r.request().url()), what = url.pathname.split('/')[4] || '', method = r.request().method();
    world.requests.push(method + ' ' + url.pathname);
    const pass = { address: 'wss://pretend.invalid/v1', ticket: 'AQID' };
    let status = 200, body = {};
    const own = answers[method + ' ' + (url.pathname === '/play/rooms' ? 'rooms' : what || 'room')];
    if (own) [status, body] = own(world);
    else if (url.pathname === '/play/rooms') body = method === 'GET' ? { rooms: [] } : { room: world.room, pass };
    else if (what === 'ticket') body = pass;
    else if (what === 'let-in') {
      const who = world.room.asking.shift();
      world.room.players.push(player(1, who.nickname));
      body = world.room;
    } else if (!what || what === 'ask' || what === 'refuse') body = world.room;
    await r.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
  });
  await page.routeWebSocket('wss://pretend.invalid/v1', ws => {
    world.ws = ws;
    ws.onMessage(m => {
      world.sent.push(m[0]);
      if (m[0] >> 4 !== 1) return;
      const w = lib.pack.writer().u8(0x10).u8(0).varint(0).varint(0).varint(0);
      ws.send(Buffer.from([...w.done(), ...world.players(), 0]));
    });
  });
  return world;
}

// The sizes the shed is looked at in.
test.beforeEach(async ({ page }, info) => {
  if (info.project.name === 'phone') await page.setViewportSize({ width: 390, height: 844 });
});

const dialog = (page, name) => page.getByRole('dialog', { name });
const noSideScroll = async page => expect(await page.evaluate(() => {
  const d = document.querySelector('[data-shed-multiplayer]').shadowRoot.querySelector('dialog[open]');
  return [d.scrollWidth - d.clientWidth, document.documentElement.scrollWidth - innerWidth];
})).toEqual([0, 0]);
const shot = async (page, info, name) => {
  if (process.env.SHOTS) await page.screenshot({ path: path.join(process.env.SHOTS, `${name}-${info.project.name}-${page.viewportSize().width}.png`) });
};

test('make a game, let a friend in, play, and put them out, all by keyboard', async ({ page }, info) => {
  const world = await stub(page);
  await page.goto('/testgame/');
  await page.click('#play');
  const start = dialog(page, 'Play with friends');
  await expect(start.getByRole('heading')).toBeFocused();
  await expect(start.getByRole('radio', { name: '2 players' })).toBeChecked();
  await shot(page, info, '1-start');
  await start.getByRole('radio', { name: '2 players' }).focus();
  await page.keyboard.press('ArrowRight');
  await expect(start.getByRole('radio', { name: '3 players' })).toBeChecked();
  await start.getByRole('button', { name: 'Make a game' }).focus();
  await page.keyboard.press('Enter');

  const waiting = dialog(page, 'Waiting for your friends');
  await expect(waiting.getByRole('textbox', { name: 'Link to your game' })).toHaveValue(new RegExp(`/testgame/#room=${CODE}$`));
  expect(page.url()).toContain('#room=' + CODE);
  await expect(waiting.getByText('Sam (you)')).toBeVisible();
  await expect(waiting.getByText('Only let in people you know.')).toBeVisible();

  await waiting.getByRole('button', { name: 'Something’s wrong' }).click();
  expect(await page.evaluate(() => window.concerns)).toEqual([CODE]);

  world.room.asking = [{ id: 'a', nickname: WIDE }];
  const letIn = waiting.getByRole('button', { name: `Let ${WIDE} in` });
  await expect(letIn).toBeVisible();
  await expect(waiting.getByRole('status').filter({ hasText: 'wants to join' }).first()).toBeAttached();
  await letIn.focus();
  await page.waitForTimeout(2500); // another look at the room mustn't move the focus
  await expect(letIn).toBeFocused();
  await shot(page, info, '2-waiting');
  await noSideScroll(page);
  await page.keyboard.press('Enter');
  await expect(letIn).toBeHidden();

  // The third arrives, and everybody is connected.
  world.room.players.push(player(2, 'Bo'));
  world.states = [[0, 1, 'Sam'], [1, 1, WIDE], [2, 1, 'Bo']];
  world.tell();
  await expect.poll(() => page.evaluate(() => window.log.join())).toBe('load,room');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(page.url()).not.toContain('#room');
  expect(await page.evaluate(() => window.keys)).toEqual([]); // the game heard none of the lobby's keys

  // The lobby asks for no more news.
  const asked = world.requests.length;
  await page.waitForTimeout(4500);
  expect(world.requests.length).toBe(asked);

  world.states[2][1] = 0;
  world.tell();
  await expect(page.getByText('Bo is away.')).toBeVisible();
  await shot(page, info, '3-away');
  await page.getByRole('button', { name: 'Players' }).focus();
  await page.keyboard.press('Enter');
  const list = dialog(page, 'Players');
  await expect(list.getByRole('listitem')).toHaveCount(3);
  await list.getByRole('button', { name: 'Something’s wrong' }).click();
  expect(await page.evaluate(() => window.concerns)).toEqual([CODE, CODE]);
  await list.getByRole('button', { name: 'Remove Bo' }).focus();
  await page.keyboard.press('Enter');
  await expect(list.getByText('Remove Bo from this game?')).toBeVisible();
  expect(world.requests.filter(r => r.endsWith('/remove'))).toEqual([]);
  await shot(page, info, '4-remove');
  await noSideScroll(page);
  await expect(list.getByRole('button', { name: 'Yes, remove' })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect.poll(() => world.sent).toContain(0xa2);
  expect(world.requests).toContain(`POST /play/rooms/${CODE}/remove`);
  world.states[2][1] = 2;
  world.tell();
  await expect(list.getByText('has left')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(list).toBeHidden();
  await expect(page.getByText('Bo has left the game.')).toBeVisible();

  // Then this player is put out, from elsewhere.
  world.ws.send(Buffer.from([0x80, 14, 0]));
  await expect(page.getByText('You’ve left this game.')).toBeVisible();
  expect(await page.evaluate(() => window.log.at(-1))).toBe('over left');
  await page.getByRole('button', { name: 'OK' }).click();
  await expect(page.locator('[data-shed-multiplayer]')).toHaveCount(0);
});

test('join from a link at 320 px', async ({ page }, info) => {
  await page.setViewportSize({ width: 320, height: 640 });
  let asked = false;
  const world = await stub(page, {
    'GET room': w => (asked ? [200, w.room] : [404, { message: 'That game isn\'t there.' }]),
    'POST ask': w => { asked = true; return [200, w.room]; },
  });
  world.room = view([player(0, WIDE)], undefined, 'waiting');
  await page.goto('/testgame/#room=' + CODE);
  await page.click('#play');
  const join = dialog(page, 'Join a game');
  await noSideScroll(page);
  await shot(page, info, '5-join');
  await join.getByRole('button', { name: 'Ask to join' }).click();
  await expect(dialog(page, 'Waiting to be let in').getByText(`Waiting for ${WIDE} to let you in…`)).toBeVisible();
  await noSideScroll(page);
  await shot(page, info, '6-asked');
});

test('signed out: a way to sign in, and the room stays in the address', async ({ page }, info) => {
  const world = await stub(page, { 'GET room': () => [401, { message: 'Sign in first.' }] });
  await page.goto('/testgame/#room=' + CODE);
  await page.click('#play');
  const d = dialog(page, 'Sign in first');
  await expect(d.getByRole('link', { name: /Sign in/ })).toHaveAttribute('href', '/sign-in');
  await shot(page, info, '7-signed-out');
  await page.keyboard.press('Escape');
  await expect(d).toBeHidden();
  expect(page.url()).toContain('#room=' + CODE);
  expect(await page.evaluate(() => window.log)).toEqual(['closed']);
  expect(world.requests).toHaveLength(1);
});

test("a refusal shows the server's words and a way out", async ({ page }, info) => {
  await stub(page, { 'POST rooms': () => [403, { message: 'You can only play with your family for now.' }] });
  await page.goto('/testgame/');
  await page.click('#play');
  await page.getByRole('button', { name: 'Make a game' }).click();
  const d = dialog(page, 'Sorry');
  await expect(d.getByRole('alert')).toHaveText('You can only play with your family for now.');
  await shot(page, info, '8-family');
  await d.getByRole('button', { name: 'Close' }).last().click();
  await expect(d).toBeHidden();
  await expect(page.locator('#play')).toBeFocused();
});

test('no news is asked for while the page is hidden, or once the lobby is closed', async ({ page }) => {
  const world = await stub(page);
  await page.goto('/testgame/');
  await page.click('#play');
  await page.getByRole('button', { name: 'Make a game' }).click();
  const looks = () => world.requests.filter(r => r === 'GET /play/rooms/' + CODE).length;
  await expect.poll(looks, { timeout: 8000 }).toBeGreaterThan(1);
  const hide = state => page.evaluate(s => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => s });
    document.dispatchEvent(new Event('visibilitychange'));
  }, state);
  await hide('hidden');
  await page.waitForTimeout(300);
  let before = looks();
  await page.waitForTimeout(4500);
  expect(looks()).toBe(before);
  await hide('visible');
  await expect.poll(looks).toBeGreaterThan(before);
  await page.getByRole('button', { name: 'Close' }).click();
  await page.waitForTimeout(300);
  before = looks();
  await page.waitForTimeout(4500);
  expect(looks()).toBe(before);
  await expect(page.locator('[data-shed-multiplayer]')).toHaveCount(0);
});

test('putting out somebody who never connected is said again if they do', async ({ page }) => {
  const world = await stub(page, {
    'POST remove': w => { w.room.players[1].left = true; return [200, w.room]; },
  });
  world.room = view([player(0, 'Sam'), player(1, 'Bo')]);
  await page.goto('/testgame/');
  await page.click('#play');
  await page.getByRole('button', { name: 'Make a game' }).click();
  await page.getByRole('button', { name: 'Remove Bo' }).click();
  await page.getByRole('button', { name: 'Yes, remove' }).click();
  await expect.poll(() => world.sent.filter(b => b === 0xa1).length).toBe(1);
  world.states = [[0, 1, 'Sam'], [1, 1, 'Bo']]; // the service sees them after all
  world.tell();
  await expect.poll(() => world.sent.filter(b => b === 0xa1).length).toBe(2);
});
