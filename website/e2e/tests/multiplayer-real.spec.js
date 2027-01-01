'use strict';
// Two players, each in their own browser, through the real web server and the real multiplayer
// service, with a tiny page made here as the game. It needs E2E_DATABASE_URL (a PostgreSQL 18 nobody
// minds being written to), psql, and the service's source: the multiplayer/ module, or the folder
// MULTIPLAYER_DIR names. Skipped without them.
const { execFileSync, spawn } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { test, expect } = require('@playwright/test');
const { watch, noRefusals } = require('../policy');

const root = path.join(__dirname, '..', '..');
const source = process.env.MULTIPLAYER_DIR || path.join(root, '..', 'multiplayer');
const url = process.env.E2E_DATABASE_URL;
const port = Number(process.env.E2E_PORT || 8123) + 2;
const base = `http://localhost:${port}`;
const servicePort = port + 1;
const password = 'purple kettle on the third';

// Putting somebody out needs the web server's route and the service's message.
const read = file => (fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : '');
const canRemove = read(path.join(root, 'internal/rooms/web.go')).includes('{code}/remove') &&
  /\bRemove\b/.test(read(path.join(source, 'protocol/protocol.go')));

const GAME = `<!DOCTYPE html><html lang="en-GB"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Test game</title></head><body><button id="play">Play with friends</button><script>
  window.moves = []; window.heard = []; window.loads = 0;
  const bytes = () => new TextEncoder().encode(JSON.stringify(moves));
  async function play() {
    window.room = await Shed.multiplayer.open({
      seats: [2, 3], build: 'e2e-1',
      load(b) { loads++; moves = b ? JSON.parse(new TextDecoder().decode(b)) : []; },
      action(seat, b) { moves.push(seat * 1000 + b[0]); },
      snapshot: bytes,
      checksum: () => Shed.checksum(bytes()),
      players(list) { window.players = list; },
      over(reason) { heard.push('over ' + reason); },
    });
    heard.push(room ? 'room' : 'closed');
  }
  addEventListener('load', async () => {
    if (!await window.Shed?.multiplayer?.available()) return;
    document.getElementById('play').addEventListener('click', play);
    document.body.dataset.ready = 'yes';
  });
</script></body></html>`;

test.describe('playing together', () => {
  test.skip(!url, 'E2E_DATABASE_URL is not set');
  test.skip(!fs.existsSync(path.join(source, 'go.mod')), 'the multiplayer service is not here');
  test.skip(({ isMobile }) => isMobile, 'once is enough: the lobby is tried at phone sizes in lobby.spec.js');

  let dir, bin, env, web, service, serviceEnv;
  const log = { web: '', service: '' };

  const sql = statement => execFileSync('psql', [url, '-qtA', '-v', 'ON_ERROR_STOP=1', '-c', statement], { encoding: 'utf8' }).trim();
  const listening = address => expect.poll(() => fetch(address).then(r => r.status, () => 0), { timeout: 20_000 }).toBeGreaterThan(0);

  async function startService() {
    service = spawn(path.join(bin, 'multiplayer'), [], { env: serviceEnv });
    service.stderr.on('data', d => { log.service += d; });
    await listening(`http://127.0.0.1:${servicePort}/healthz`);
  }
  async function stopService(signal) {
    const gone = new Promise(done => service.once('exit', done));
    service.kill(signal);
    await gone;
  }

  noRefusals(test, expect);

  test.beforeAll(async () => {
    test.setTimeout(180_000);
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-together-'));
    bin = path.join(dir, 'bin');
    fs.mkdirSync(path.join(dir, 'games', 'testgame'), { recursive: true });
    fs.mkdirSync(bin);
    fs.writeFileSync(path.join(dir, 'games', 'testgame', 'index.html'), GAME);
    fs.writeFileSync(path.join(dir, 'games', 'testgame', 'game.json'), '{"released": true, "description": "For tests.", "players": {"min": 1, "max": 3}}');

    fs.cpSync(path.join(root, 'games', 'heliumhigh'), path.join(dir, 'games', 'heliumhigh'), { recursive: true });

    execFileSync('go', ['build', '-o', bin + path.sep, '.', './cmd/gameshed-admin'], { cwd: root });
    execFileSync('go', ['build', '-o', path.join(bin, 'multiplayer'), './cmd/multiplayer'], { cwd: source });

    // A key pair for this run: the web server signs with the seed, the service checks with the public half.
    const seed = crypto.randomBytes(32);
    const key = crypto.createPrivateKey({ key: Buffer.concat([Buffer.from('302e020100300506032b657004220420', 'hex'), seed]), format: 'der', type: 'pkcs8' });
    const publicKey = crypto.createPublicKey(key).export({ format: 'der', type: 'spki' }).subarray(-32);

    env = { ...process.env, APP_ENV: 'development', DATABASE_URL: url, ENCRYPTION_KEY: Buffer.alloc(32, 7).toString('base64'), PORT: '' };
    const admin = (args, typed) => execFileSync(path.join(bin, 'gameshed-admin'), args, { cwd: root, env, input: typed, encoding: 'utf8' });
    admin(['migrate']);
    admin(['set', 'site_address'], base);
    admin(['set', 'multiplayer_address'], `ws://127.0.0.1:${servicePort}/v1`);
    admin(['set', 'multiplayer_ticket_key'], seed.toString('base64url'));
    admin(['collect', 'on']);
    sql("INSERT INTO gameshed.gate (gate_key, is_open) VALUES ('feature.multiplayer', true) ON CONFLICT (gate_key) DO UPDATE SET is_open = true, minimum_tier_id = NULL");

    web = spawn(path.join(bin, 'gameshed'), ['-addr', `localhost:${port}`, '-root', path.join(dir, 'games')], { cwd: root, env });
    web.stderr.on('data', d => { log.web += d; });
    await listening(base);

    serviceEnv = {
      ...process.env, MULTIPLAYER_ADDR: `127.0.0.1:${servicePort}`, MULTIPLAYER_TICKET_KEY: publicKey.toString('base64url'),
      MULTIPLAYER_ORIGINS: base, MULTIPLAYER_DATA: path.join(dir, 'rooms'),
    };
    await startService();
  });

  test.afterAll(() => {
    web?.kill();
    service?.kill('SIGKILL');
    // The next run has a new key, and nothing else should find a service that isn't there.
    if (web) {
      for (const key of ['multiplayer_address', 'multiplayer_ticket_key']) {
        execFileSync(path.join(bin, 'gameshed-admin'), ['set', key], { cwd: root, env, input: '' });
      }
      sql("UPDATE gameshed.gate SET is_open = false WHERE gate_key = 'feature.multiplayer'");
    }
    if (dir) fs.rmSync(dir, { recursive: true, force: true });
  });

  // A made-up player in a browser of their own, signed in.
  async function signedIn(browser, nickname, options) {
    const context = watch(await browser.newContext({ baseURL: base, ...options }));
    const page = await context.newPage();
    const email = `${nickname.toLowerCase()}-${Date.now()}@example.com`;
    await page.goto('/join');
    await page.getByLabel('13 or over').check();
    await page.getByLabel('Nickname').fill(nickname);
    await page.getByLabel('Email address').fill(email);
    await page.getByLabel('New password').fill(password);
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    // In development, emails go to the log.
    const link = () => log.web.split('\n').filter(l => l.includes(`to=${email} `)).at(-1)?.match(/link="?([^\s"]+)/)[1];
    await expect.poll(link).toBeTruthy();
    await page.goto(link());
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Confirm and sign in' }).click();
    await expect(page.getByRole('status')).toBeVisible();
    return page;
  }

  const open = async (page, address = '/testgame/') => {
    await page.goto(address);
    await expect(page.locator('body[data-ready]')).toBeAttached();
    await page.click('#play');
  };
  const act = (page, n) => page.evaluate(x => room.act(Uint8Array.of(x)), n);
  const moves = page => page.evaluate(() => [...moves]);
  // Every page holds the same moves, and these among them.
  async function agree(pages, ...wanted) {
    await expect.poll(async () => {
      const all = await Promise.all(pages.map(moves));
      const same = all.every(m => JSON.stringify(m) === JSON.stringify(all[0]));
      return same && wanted.every(w => all[0].includes(w)) ? 'agreed' : JSON.stringify(all);
    }, { timeout: 40_000 }).toBe('agreed');
  }

  test('two friends play through drops, restarts and a wrong game', async ({ browser }) => {
    test.setTimeout(240_000);
    const sam = await signedIn(browser, 'Otter');
    const bo = await signedIn(browser, 'Heron');
    const problems = [];
    for (const page of [sam, bo]) page.on('pageerror', e => problems.push(e.message));

    await open(sam);
    await sam.getByRole('button', { name: 'Make a game' }).click();
    const link = await sam.getByRole('textbox', { name: 'Link to your game' }).inputValue();
    const code = link.split('#room=')[1];
    expect(code).toMatch(/^[A-Z2-9]{8}$/);

    await open(bo, link);
    await bo.getByRole('button', { name: 'Ask to join' }).click();
    await expect(bo.getByText('Waiting for Otter to let you in…')).toBeVisible();
    await sam.getByRole('button', { name: 'Let Heron in' }).click();
    for (const page of [sam, bo]) await expect.poll(() => page.evaluate(() => heard.join())).toBe('room');
    expect(await sam.evaluate(() => [room.seat, room.isHost, room.seats])).toEqual([0, true, 2]);
    expect(bo.url()).not.toContain('#room');

    await act(sam, 1);
    await act(bo, 2);
    await agree([sam, bo], 1, 1002);

    // One drops, and comes back.
    await bo.context().setOffline(true);
    await expect(sam.getByText('Heron is away.')).toBeVisible();
    await expect(bo.getByText('Lost the connection. Trying again…')).toBeVisible();
    await act(sam, 3);
    await act(bo, 4);
    await bo.context().setOffline(false);
    await agree([sam, bo], 3, 1004);
    await expect(sam.getByText('Heron is away.')).toBeHidden();

    // The host stays away long enough for the job to move.
    await sam.context().setOffline(true);
    await expect.poll(() => bo.evaluate(() => room.isHost), { timeout: 30_000 }).toBe(true);
    await act(bo, 5);
    await sam.context().setOffline(false);
    await agree([sam, bo], 1005);

    // The service is killed, and restarted.
    await act(sam, 6);
    await agree([sam, bo], 6);
    await stopService('SIGKILL');
    await act(bo, 7);
    await expect(sam.getByText('Lost the connection. Trying again…')).toBeVisible();
    await startService();
    await agree([sam, bo], 6, 1007);

    // And restarted as planned.
    await stopService('SIGTERM');
    await act(sam, 8);
    await startService();
    await agree([sam, bo], 8, 1007);
    expect((await moves(sam)).length).toBe(8);

    // A wrong game is put right.
    const guest = await sam.evaluate(() => room.isHost) ? bo : sam;
    await guest.evaluate(() => { moves = []; });
    await act(sam, 9);
    await agree([sam, bo], 1, 8, 9);

    // A page shut and opened again goes back to the game from the start screen.
    await open(bo);
    await bo.getByRole('button', { name: 'Game with Otter' }).click();
    await expect.poll(() => bo.evaluate(() => heard.join())).toBe('room');
    await agree([sam, bo], 1, 8, 9);
    await act(bo, 10);
    await agree([sam, bo], 1010);

    await sam.evaluate(() => room.finished());
    await expect.poll(() => sql(`SELECT count(*) FROM gameshed.multiplayer_room WHERE room_code = '${code.replace(/[^A-Z0-9]/g, '')}' AND finished_at IS NOT NULL`)).toBe('1');

    // Nothing about the room is kept in the browser.
    for (const page of [sam, bo]) {
      const kept = await page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }, document.cookie]));
      expect(kept).not.toContain(code);
      expect(kept).not.toMatch(/Otter|Heron/);
    }

    // Telling a grown-up opens the shed's form over the list of players, with the room.
    await sam.getByRole('button', { name: 'Players' }).click();
    await sam.getByRole('button', { name: 'Something’s wrong' }).click();
    const form = sam.frameLocator('[data-shed-dialog] iframe');
    await expect(form.getByRole('heading').first()).toBeVisible();
    expect(await sam.locator('[data-shed-dialog] iframe').getAttribute('src')).toBe(`/concern?room=${code}`);
    await sam.keyboard.press('Escape');
    await expect(sam.locator('[data-shed-dialog]')).toHaveCount(0);
    await sam.getByRole('dialog', { name: 'Players' }).getByRole('button', { name: 'Close' }).click();

    if (canRemove) {
      await sam.getByRole('button', { name: 'Players' }).click();
      await sam.getByRole('button', { name: 'Remove Heron' }).click();
      await sam.getByRole('button', { name: 'Yes, remove' }).click();
      await expect(bo.getByText('You’ve left this game.')).toBeVisible();
    } else {
      await bo.evaluate(() => room.leave());
    }
    await expect.poll(() => bo.evaluate(() => heard.at(-1))).toBe('over left');
    await expect.poll(() => sam.evaluate(() => players.find(p => p.seat === 1).state)).toBe('left');
    expect(problems).toEqual([]);

    // Neither server writes down a room's code or a nickname.
    for (const text of [log.web, log.service]) {
      expect(text).not.toContain(code);
      expect(text).not.toMatch(/Otter|Heron/);
    }
    await sam.context().close();
    await bo.context().close();
  });

  test('two friends share a sky in Helium High, from an invitation', async ({ browser }, testInfo) => {
    test.setTimeout(180_000);
    const sam = await signedIn(browser, 'Badger');
    const bo = await signedIn(browser, 'Curlew', { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
    const problems = [];
    for (const page of [sam, bo]) page.on('pageerror', e => problems.push(e.message));

    await sam.goto('/heliumhigh/');
    await sam.getByRole('button', { name: 'Play with a friend' }).click();
    await sam.getByRole('button', { name: 'Make a game' }).click();
    const link = await sam.getByRole('textbox', { name: 'Link to your game' }).inputValue();
    // The invitation opens the lobby by itself.
    await bo.goto(link);
    await bo.getByRole('button', { name: 'Ask to join' }).click();
    await sam.getByRole('button', { name: 'Let Curlew in' }).click();
    for (const page of [sam, bo]) await expect(page.locator('#quit')).toBeVisible({ timeout: 20_000 });
    await sam.waitForTimeout(1500);
    for (const [name, page] of [['host', sam], ['guest', bo]]) await page.screenshot({ path: testInfo.outputPath(`sky-count-${name}.png`) });
    await sam.waitForTimeout(3500);
    for (const [name, page] of [['host', sam], ['guest', bo]]) await page.screenshot({ path: testInfo.outputPath(`sky-round-${name}.png`) });

    // One goes: the sky waits, and carries on when they are back.
    await bo.context().setOffline(true);
    await sam.waitForTimeout(2500);
    await sam.screenshot({ path: testInfo.outputPath('sky-away-host.png') });
    await bo.context().setOffline(false);

    // Nobody steers, so rounds end by themselves, and both hear the same end.
    for (const page of [sam, bo]) await expect(page.locator('#duelPanel')).toBeVisible({ timeout: 120_000 });
    const [ours, theirs] = [await sam.locator('#duelTitle').textContent(), await bo.locator('#duelTitle').textContent()];
    for (const [name, page] of [['host', sam], ['guest', bo]]) await page.screenshot({ path: testInfo.outputPath(`sky-end-${name}.png`) });
    expect([['You stayed up!', 'Badger stayed up!'], ['Curlew stayed up!', 'You stayed up!'], ["It's a draw!", "It's a draw!"]]).toContainEqual([ours, theirs]);

    await bo.locator('#duelLeave').click();
    await expect(sam.locator('#duelTitle')).toHaveText('Curlew has left', { timeout: 20_000 });
    expect(problems).toEqual([]);
    await sam.context().close();
    await bo.context().close();
  });
});
