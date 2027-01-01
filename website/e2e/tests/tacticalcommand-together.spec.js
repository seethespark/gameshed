'use strict';
// Tactical Command with friends (tacticalcommand/SPEC.md §16): the real game, each player in a browser
// of their own, through the real web server and the real multiplayer service, which is killed and
// restarted halfway through the war. It needs what multiplayer-real.spec.js needs, and is skipped
// without. SHOTS=folder also saves pictures at three sizes, to look at.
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
const port = Number(process.env.E2E_PORT || 8123) + 6;
const base = `http://localhost:${port}`;
const servicePort = port + 1;
const password = 'purple kettle on the third';

test.describe('Tactical Command with friends', () => {
  test.skip(!url, 'E2E_DATABASE_URL is not set');
  test.skip(!fs.existsSync(path.join(source, 'go.mod')), 'the multiplayer service is not here');
  test.skip(({ isMobile }) => isMobile, 'once is enough: the sizes are tried below');

  let dir, bin, env, web, service, serviceEnv;
  const log = { web: '', service: '' };

  const sql = statement => execFileSync('psql', [url, '-qtA', '-v', 'ON_ERROR_STOP=1', '-c', statement], { encoding: 'utf8' }).trim();
  const listening = address => expect.poll(() => fetch(address).then(r => r.status, () => 0), { timeout: 20_000 }).toBeGreaterThan(0);

  const forgetAttempts = () => sql('DELETE FROM gameshed.attempt_count');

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
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-war-'));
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
    // Joining is limited by the hour and by address, and every spec file joins from this one.
    forgetAttempts();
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
      forgetAttempts(); // our players are not held against whoever joins next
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

  const problems = [];
  const sizes = [['desktop', 1280, 800], ['phone', 390, 844], ['side', 844, 390]];
  async function shoot(page, label, fullPage = false) {
    if (!process.env.SHOTS) return;
    const was = page.viewportSize();
    for (const [name, width, height] of sizes) {
      await page.setViewportSize({ width, height });
      await page.waitForTimeout(400);
      await page.screenshot({ path: path.join(process.env.SHOTS, `${label}-${name}.png`), fullPage: fullPage && name !== 'desktop' });
    }
    await page.setViewportSize(was);
  }

  async function gather(browser, names, theatre) {
    const pages = [];
    for (const name of names) {
      const page = await signedIn(browser, name);
      page.on('pageerror', e => problems.push(e.message));
      pages.push(page);
    }
    const [maker] = pages;
    await maker.goto('/tacticalcommand/');
    await maker.getByRole('button', { name: theatre }).click();
    await shoot(maker, '1-start');
    await maker.getByRole('button', { name: 'Play with friends' }).click();
    if (names.length > 2) await maker.getByLabel(`${names.length} players`).check();
    await maker.getByRole('button', { name: 'Make a game' }).click();
    const link = await maker.getByRole('textbox', { name: 'Link to your game' }).inputValue();
    for (let i = 1; i < names.length; i++) {
      await pages[i].goto(link); // an invitation opens the lobby by itself
      await pages[i].getByRole('button', { name: 'Ask to join' }).click();
      await maker.getByRole('button', { name: `Let ${names[i]} in` }).click();
    }
    for (const page of pages) await expect(page.getByRole('heading', { name: 'Choose your nation' })).toBeVisible({ timeout: 20_000 });
    return { pages, code: link.split('#room=')[1] };
  }

  const card = (page, nation) => page.locator('#choose-nations button', { hasText: nation }).first();

  // What the map says, without what only this player sees.
  const board = page => page.evaluate(() => [...document.querySelectorAll('#map [data-id]')]
    .map(n => n.getAttribute('aria-label').replace(/, (yours|selected|can attack|can move here|can deploy here|\d+ ready)/g, '')).join('; '));
  const round = page => page.locator('#turn-title').textContent().then(t => Number(/Round (\d+)/.exec(t)?.[1] || 0));
  async function agree(pages) {
    await expect.poll(async () => {
      const all = await Promise.all(pages.map(board));
      return all[0] && all.every(b => b === all[0]) ? 'agreed' : all.join('\n');
    }, { timeout: 40_000 }).toBe('agreed');
  }

  // Whoever has the turn presses on through it. Answers false if nobody can.
  async function move(pages) {
    for (const page of pages) {
      const button = page.locator('#phase-button');
      const label = await button.textContent();
      if ((label === 'Go to manoeuvre' || label === 'End turn') && await button.isEnabled()) {
        await button.click({ timeout: 2000 }).catch(() => {});
        return true;
      }
    }
    return false;
  }
  async function playUntil(pages, done, ms = 200_000) {
    const until = Date.now() + ms;
    while (!await done()) {
      expect(Date.now(), 'the war has stopped moving').toBeLessThan(until);
      if (!await move(pages)) await pages[0].waitForTimeout(200);
    }
  }

  test('two friends fight a war, through a killed service, to its end and a rematch', async ({ browser }) => {
    test.setTimeout(480_000);
    const { pages: [sam, bo], code } = await gather(browser, ['Otter', 'Heron'], 'Europe');

    // The first tap has the nation.
    await card(sam, 'Britain').click();
    await expect(card(bo, 'Britain')).toBeDisabled();
    await expect(card(bo, 'Britain')).toContainText('Taken by Otter');
    await card(bo, 'Germany').click();
    await expect(sam.locator('#choose-status')).toHaveText('Everybody has chosen.');
    await expect(bo.locator('#choose-status')).toHaveText('Otter starts the war.');
    await shoot(sam, '2-choose', true);
    await shoot(bo, '2-choose-friend', true);
    await sam.getByRole('button', { name: 'Start the war' }).click();
    for (const page of [sam, bo]) await expect(page.locator('#roster')).toContainText('Computer', { timeout: 20_000 });
    await expect(sam.locator('#roster')).toContainText('Heron');
    await expect(bo.locator('#roster')).toContainText('Otter');
    await agree([sam, bo]);

    // Somebody does something real: raises a unit, seen by both.
    const mover = async () => (await sam.locator('#phase-button').textContent()) === 'Go to manoeuvre' ? sam
      : (await bo.locator('#phase-button').textContent()) === 'Go to manoeuvre' ? bo : null;
    await expect.poll(async () => !!await mover(), { timeout: 60_000 }).toBe(true);
    const first = await mover();
    const other = first === sam ? bo : sam;
    await first.locator(`#map [data-id="${first === sam ? 'london' : 'berlin'}"]`).click();
    await first.getByRole('button', { name: /^Deploy 1/ }).click();
    for (const page of [sam, bo]) await expect(page.locator('#log')).toContainText('deploys 1', { timeout: 20_000 });
    await agree([sam, bo]);
    await shoot(first, '3-my-turn', true);

    // The other plans while they wait, and nothing is sent.
    const [from, to] = other === sam ? ['london', 'lowcountries'] : ['berlin', 'scandinavia'];
    await other.locator(`#map [data-id="${from}"]`).click();
    await other.locator(`#map [data-id="${to}"]`).click();
    await expect(other.locator('#actions')).toContainText('As things stand now');
    await expect(other.locator('#actions')).toContainText('to win');
    await shoot(other, '4-planning', true);
    await other.getByRole('button', { name: 'Cheer' }).click();
    await expect(first.locator('#log')).toContainText('cheers!');

    await playUntil([sam, bo], async () => await round(sam) >= 2);
    await agree([sam, bo]);

    // The service is killed halfway, somebody carries on, and it comes back with nothing but its disk.
    await stopService('SIGKILL');
    await expect(sam.getByText('Lost the connection. Trying again…')).toBeVisible();
    await move([sam, bo]);
    await startService();
    const after = await round(sam) + 2;
    await playUntil([sam, bo], async () => await round(sam) >= after || await sam.locator('#over').isVisible());
    await agree([sam, bo]);
    await shoot(sam, '5-after-restart', true);

    // Planned restarts too.
    await stopService('SIGTERM');
    await startService();
    await agree([sam, bo]);

    // A page shut and opened again goes back to the war.
    await bo.goto('/tacticalcommand/');
    await bo.getByRole('button', { name: 'Play with friends' }).click();
    await bo.getByRole('button', { name: 'Game with Otter' }).click();
    await expect(bo.locator('#roster')).toContainText('Otter', { timeout: 20_000 });
    await agree([sam, bo]);
    await shoot(bo, '6-back', true);

    // Neither friend fights, so the war comes to an end.
    for (const page of [sam, bo]) await page.locator('#speed').selectOption('instant');
    await playUntil([sam, bo], () => sam.locator('#over').isVisible(), 300_000);
    await expect(bo.locator('#over')).toBeVisible({ timeout: 30_000 });
    await expect(bo.locator('#over-title')).toHaveText(/Victory|The war is over/);
    await shoot(bo, '7-over');
    await bo.getByRole('button', { name: 'Play again' }).click();
    for (const page of [sam, bo]) await expect(page.getByRole('heading', { name: 'Choose your nation' })).toBeVisible({ timeout: 20_000 });
    await expect(card(sam, 'Britain')).toContainText('Yours');
    await sam.getByRole('button', { name: 'Start the war' }).click();
    for (const page of [sam, bo]) await expect(page.locator('#roster')).toBeVisible();
    await agree([sam, bo]);

    // Leaving asks first, and the computer takes the nation.
    await bo.getByRole('button', { name: 'Quit' }).click();
    await expect(bo.locator('#quit-question')).toContainText('Leave for good?');
    await bo.getByRole('button', { name: 'Leave game' }).click();
    await expect(bo.getByRole('button', { name: /as Britain|Carry on/ }).first()).toBeVisible();
    await expect(sam.locator('#log')).toContainText('Heron has left', { timeout: 20_000 });
    await expect(sam.locator('#roster')).not.toContainText('Heron');

    // Nothing of the shared war is saved as this player's own.
    expect(await sam.evaluate(() => localStorage.getItem('tactical-command-save'))).toBeNull();
    expect(problems).toEqual([]);
    for (const text of [log.web, log.service]) {
      expect(text).not.toContain(code);
      expect(text).not.toMatch(/Otter|Heron/);
    }
    for (const page of [sam, bo]) await page.context().close();
  });

  test('pictures of five powers', async ({ browser }) => {
    test.skip(!process.env.SHOTS, 'SHOTS is not set');
    test.setTimeout(240_000);
    const { pages } = await gather(browser, ['Marmalade12', 'Vole', 'Badger'], 'SE Asia');
    const [me, vole, badger] = pages;
    await card(me, 'Champa').click();
    await card(vole, 'Majapahit').click();
    await card(badger, 'Ternate').click();
    await expect(me.getByRole('button', { name: 'Start the war' })).toBeEnabled();
    await shoot(me, '8-five-choose', true);
    await me.getByRole('button', { name: 'Start the war' }).click();
    await expect(me.locator('#roster')).toContainText('Vole', { timeout: 20_000 });
    await me.waitForTimeout(2500);
    await shoot(me, '9-five-war', true);
    await vole.context().setOffline(true);
    await badger.context().setOffline(true);
    // wait until a friend who is away has the turn, or ours comes round
    await playUntil([me], async () => me.locator('#friends-box button', { hasText: 'Let the computer' }).isVisible(), 90_000);
    // the words kept for screen readers must not stretch the page under a phone on its side
    await me.setViewportSize({ width: 844, height: 390 });
    await expect.poll(() => me.evaluate(() => document.documentElement.scrollHeight)).toBeLessThanOrEqual(390);
    await me.setViewportSize({ width: 1280, height: 720 });
    await me.locator('#friends-box button', { hasText: 'Let the computer' }).click();
    await shoot(me, '10-cover-ask', true);
    expect(problems).toEqual([]);
    for (const page of pages) await page.context().close();
  });
});
