'use strict';
// Shed Golf with friends (shedgolf/SPEC.md §8): the real game, each player in a browser of their own,
// through the real web server and the real multiplayer service. It needs what multiplayer-real.spec.js
// needs, and is skipped without. SHOTS=folder also saves pictures of four playing, to look at.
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
const port = Number(process.env.E2E_PORT || 8123) + 4;
const base = `http://localhost:${port}`;
const servicePort = port + 1;
const password = 'purple kettle on the third';

test.describe('Shed Golf with friends', () => {
  test.skip(!url, 'E2E_DATABASE_URL is not set');
  test.skip(!fs.existsSync(path.join(source, 'go.mod')), 'the multiplayer service is not here');
  test.skip(({ isMobile }) => isMobile, 'once is enough: the sizes are tried below');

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
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-golf-'));
    bin = path.join(dir, 'bin');
    fs.mkdirSync(bin);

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

    web = spawn(path.join(bin, 'gameshed'), ['-addr', `localhost:${port}`, '-root', path.join(root, 'games')], { cwd: root, env });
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
  async function signedIn(browser, nickname) {
    const context = watch(await browser.newContext({ baseURL: base }));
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

  const play = async (page, address = '/shedgolf/') => {
    await page.goto(address);
    // a link into a room opens the lobby by itself
    if (!address.includes('#room=')) await page.getByRole('button', { name: 'Play with friends' }).click();
  };
  const here = page => page.evaluate(() => friends && friends.game.seats ? { hole: friends.game.hole, card: friends.game.card, balls: friends.game.balls } : null);
  async function agree(pages, what) {
    await expect.poll(async () => {
      const all = await Promise.all(pages.map(here));
      return all[0] && all.every(a => JSON.stringify(a) === JSON.stringify(all[0])) && what(all[0]) ? 'agreed' : JSON.stringify(all);
    }, { timeout: 40_000 }).toBe('agreed');
  }
  // A shot with the keys: one press to show the aim, one to putt.
  async function putt(page, turns = 0) {
    await expect.poll(() => page.evaluate(() => friends.ready()), { timeout: 30_000 }).toBe(true);
    for (let i = 0; i < Math.abs(turns); i++) await page.keyboard.press(turns < 0 ? 'ArrowLeft' : 'ArrowRight');
    await page.keyboard.press(' ');
    await page.keyboard.press(' ');
  }
  // As if a good shot had left the ball beside the cup, and then tapped in.
  async function tapIn(page) {
    await expect.poll(() => page.evaluate(() => {
      if (!friends.ready()) return false;
      const cup = HOLES[friends.game.hole].cup;
      for (let a = 0; a < 16; a++) {
        const way = a / 16 * 2 * Math.PI, x = cup[0] - Math.cos(way) * 50, y = cup[1] - Math.sin(way) * 50;
        const twin = JSON.parse(JSON.stringify(friends.mine));
        twin.ball.x = x; twin.ball.y = y;
        playShot(twin, way, 0.08);
        if (twin.holed) { friends.mine.ball.x = x; friends.mine.ball.y = y; return friends.putt(way, 0.08); }
      }
      return false;
    }), { timeout: 30_000 }).toBe(true);
  }

  async function gather(browser, names) {
    const pages = [];
    const problems = [];
    for (const name of names) {
      const page = await signedIn(browser, name);
      page.on('pageerror', e => problems.push(e.message));
      pages.push(page);
    }
    await play(pages[0]);
    if (names.length > 2) await pages[0].getByLabel(`${names.length} players`).check();
    await pages[0].getByRole('button', { name: 'Make a game' }).click();
    const link = await pages[0].getByRole('textbox', { name: 'Link to your game' }).inputValue();
    for (let i = 1; i < names.length; i++) {
      await play(pages[i], link);
      await pages[i].getByRole('button', { name: 'Ask to join' }).click();
      await pages[0].getByRole('button', { name: `Let ${names[i]} in` }).click();
    }
    await agree(pages, () => true);
    return { pages, problems, code: link.split('#room=')[1] };
  }

  test('two friends play, one drops and comes back, and one leaves', async ({ browser }) => {
    test.setTimeout(240_000);
    const { pages: [sam, bo], problems, code } = await gather(browser, ['Otter', 'Heron']);

    // Both at once, and each sees the other's shot.
    await putt(sam);
    await putt(bo, -6);
    await agree([sam, bo], g => g.balls[0].rest === 1 && g.balls[1].rest === 1);
    await expect(sam.locator('#chips')).toContainText('Heron');
    await expect(bo.locator('#chips')).toContainText('Otter');

    // One drops; the other carries on; they come back to the same balls.
    await bo.context().setOffline(true);
    await expect(sam.getByText('Heron is away.')).toBeVisible();
    await putt(sam, 3);
    await bo.context().setOffline(false);
    await agree([sam, bo], g => g.balls[0].rest === 2);

    await tapIn(sam);
    await sam.getByRole('button', { name: 'Cheer!' }).click();
    await expect(bo.locator('#live')).toContainText('Otter cheered.');
    await tapIn(bo);
    for (const page of [sam, bo]) await expect(page.getByRole('heading', { name: 'Hole 1 done' })).toBeVisible({ timeout: 20_000 });
    await agree([sam, bo], g => g.hole === 1 && g.card[0][0] > 128 && g.card[1][0] > 128);
    await expect(sam.locator('#hole-name')).toHaveText('2. Pot Luck');

    // The page opened again goes back to the game.
    await putt(bo);
    await agree([sam, bo], g => g.balls[1].rest === 1);
    await play(bo);
    await bo.getByRole('button', { name: 'Game with Otter' }).click();
    await agree([sam, bo], g => g.hole === 1 && g.balls[1].strokes === 1);

    // Leaving asks first, and the other plays on.
    await bo.getByRole('button', { name: 'Back to the start screen' }).click();
    await bo.getByRole('button', { name: 'Leave game' }).click();
    await bo.getByRole('button', { name: 'Yes, leave the game' }).click();
    await expect(bo.getByRole('button', { name: 'Tee off' })).toBeVisible();
    await expect(sam.locator('#chips')).toContainText('left');
    await tapIn(sam);
    await expect(sam.getByRole('heading', { name: 'Hole 2 done' })).toBeVisible({ timeout: 20_000 });
    await agree([sam], g => g.hole === 2);

    expect(problems).toEqual([]);
    for (const text of [log.web, log.service]) {
      expect(text).not.toContain(code);
      expect(text).not.toMatch(/Otter|Heron/);
    }
    for (const page of [sam, bo]) await page.context().close();
  });

  test('pictures of four playing', async ({ browser }) => {
    test.skip(!process.env.SHOTS, 'SHOTS is not set');
    test.setTimeout(600_000);
    const { pages, problems } = await gather(browser, ['Otter', 'Heron', 'Marmalade12', 'Vole']);
    const [me] = pages;
    const sizes = [['desktop', 1280, 800], ['phone', 390, 844], ['side', 844, 390]];
    const shoot = async label => {
      for (const [name, width, height] of sizes) {
        await me.setViewportSize({ width, height });
        await me.waitForTimeout(500);
        await me.screenshot({ path: path.join(process.env.SHOTS, `${label}-${name}.png`) });
      }
    };
    await me.waitForTimeout(2000);
    await shoot('1-tee');
    for (let i = 0; i < 4; i++) await putt(pages[i], i * 4 - 6);
    await me.waitForTimeout(6000);
    await shoot('2-spread');
    await tapIn(pages[1]);
    await me.waitForTimeout(2500);
    await tapIn(pages[0]);
    await me.waitForTimeout(2500);
    await shoot('3-in');
    await tapIn(pages[2]);
    await tapIn(pages[3]);
    await expect(me.getByRole('heading', { name: 'Hole 1 done' })).toBeVisible({ timeout: 20_000 });
    await shoot('4-card');
    for (let hole = 1; hole < 9; hole++) {
      await agree(pages, g => g.hole === hole);
      // the gadget holes are slow to tap into: whoever leads says the others are out of time
      await me.waitForTimeout(500);
      await me.evaluate(() => friends.room.act(Shed.pack.writer().u8(SAY.timeup).varint(friends.game.round).u8(friends.game.hole).done()));
      if (hole === 1) await shoot('5-picked-up');
    }
    await expect(me.getByRole('button', { name: 'Play again' })).toBeVisible({ timeout: 30_000 });
    await shoot('6-over');
    await me.getByRole('button', { name: 'Play again' }).click();
    await agree(pages, g => g.hole === 0 && g.card[0][0] === 0);
    await me.getByRole('button', { name: 'Back to the start screen' }).click();
    await shoot('7-leave');
    await me.getByRole('button', { name: 'Back to the hole' }).click();
    expect(problems).toEqual([]);
    for (const page of pages) await page.context().close();
  });
});
