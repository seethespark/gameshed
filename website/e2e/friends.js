'use strict';
// The real web server and multiplayer service, and signed-in players in browsers of their own, for
// the tests of games played together. Needs E2E_DATABASE_URL, as multiplayer-real.spec.js does.
const { execFileSync, spawn } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { watch, noRefusals } = require('./policy');

const root = path.join(__dirname, '..');
const source = process.env.MULTIPLAYER_DIR || path.join(root, '..', 'multiplayer');
const url = process.env.E2E_DATABASE_URL;
const password = 'purple kettle on the third';

// Call inside a describe. `offset` picks this file's ports, above E2E_PORT, and `features` are any
// others to open: they must be before the server starts, as it remembers what is open.
function together(test, expect, offset, features = []) {
  const opened = ['feature.multiplayer', ...features];
  const port = Number(process.env.E2E_PORT || 8123) + offset;
  const base = `http://localhost:${port}`;
  const servicePort = port + 1;
  const log = { web: '', service: '' };
  let dir, bin, env, web, service;

  const sql = statement => execFileSync('psql', [url, '-qtA', '-v', 'ON_ERROR_STOP=1', '-c', statement], { encoding: 'utf8' }).trim();
  const listening = address => expect.poll(() => fetch(address).then(r => r.status, () => 0), { timeout: 20_000 }).toBeGreaterThan(0);

  test.skip(!url, 'E2E_DATABASE_URL is not set');
  test.skip(!fs.existsSync(path.join(source, 'go.mod')), 'the multiplayer service is not here');
  test.skip(({ isMobile }) => isMobile, 'once is enough: the sizes are tried by the pictures');

  noRefusals(test, expect);

  test.beforeAll(async () => {
    test.setTimeout(180_000);
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-friends-'));
    bin = path.join(dir, 'bin');
    fs.mkdirSync(bin);
    execFileSync('go', ['build', '-o', bin + path.sep, '.', './cmd/gameshed-admin'], { cwd: root });
    execFileSync('go', ['build', '-o', path.join(bin, 'multiplayer'), './cmd/multiplayer'], { cwd: source });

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
    for (const gate of opened) {
      sql(`INSERT INTO gameshed.gate (gate_key, is_open) VALUES ('${gate}', true) ON CONFLICT (gate_key) DO UPDATE SET is_open = true, minimum_tier_id = NULL`);
    }

    web = spawn(path.join(bin, 'gameshed'), ['-addr', `localhost:${port}`, '-root', path.join(root, 'games')], { cwd: root, env });
    web.stderr.on('data', d => { log.web += d; });
    await listening(base);
    service = spawn(path.join(bin, 'multiplayer'), [], {
      env: {
        ...process.env, MULTIPLAYER_ADDR: `127.0.0.1:${servicePort}`, MULTIPLAYER_TICKET_KEY: publicKey.toString('base64url'),
        MULTIPLAYER_ORIGINS: base, MULTIPLAYER_DATA: path.join(dir, 'rooms'),
      },
    });
    service.stderr.on('data', d => { log.service += d; });
    await listening(`http://127.0.0.1:${servicePort}/healthz`);
  });

  test.afterAll(() => {
    web?.kill();
    service?.kill('SIGKILL');
    if (web) {
      for (const key of ['multiplayer_address', 'multiplayer_ticket_key']) {
        execFileSync(path.join(bin, 'gameshed-admin'), ['set', key], { cwd: root, env, input: '' });
      }
      for (const gate of opened) sql(`UPDATE gameshed.gate SET is_open = false WHERE gate_key = '${gate}'`);
      // Everybody here joins from one address, which may only join 20 times an hour. Give the specs
      // after this one their tries back: this database is only for tests.
      sql('DELETE FROM gameshed.attempt_count');
    }
    if (dir) fs.rmSync(dir, { recursive: true, force: true });
  });

  // A made-up player in a browser of their own, signed in. Every message sent to the service is kept.
  async function signedIn(browser, nickname, options) {
    const context = watch(await browser.newContext({ baseURL: base, ...options }));
    const page = await context.newPage();
    page.problems = [];
    page.sent = [];
    page.on('pageerror', e => page.problems.push(e.message));
    page.on('websocket', ws => ws.on('framesent', f => page.sent.push(Buffer.from(f.payload))));
    const email = `${nickname.toLowerCase()}-${Date.now()}@example.com`;
    await page.goto('/join');
    await page.getByLabel('13 or over').check();
    await page.getByLabel('Nickname').fill(nickname);
    await page.getByLabel('Email address').fill(email);
    await page.getByLabel('New password').fill(password);
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    const link = () => log.web.split('\n').filter(l => l.includes(`to=${email} `)).at(-1)?.match(/link="?([^\s"]+)/)[1];
    await expect.poll(link).toBeTruthy();
    await page.goto(link());
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Confirm and sign in' }).click();
    await expect(page.getByRole('status')).toBeVisible();
    return page;
  }

  // The first makes a game at `address` and lets each of the others in.
  async function gather(browser, address, names, options = []) {
    const pages = [];
    for (let i = 0; i < names.length; i++) pages.push(await signedIn(browser, names[i], options[i]));
    await pages[0].goto(address);
    await pages[0].getByRole('button', { name: /^Play (with|together)/ }).click();
    if (names.length > 2) await pages[0].getByLabel(`${names.length} players`).check();
    await pages[0].getByRole('button', { name: 'Make a game' }).click();
    const link = await pages[0].getByRole('textbox', { name: 'Link to your game' }).inputValue();
    for (let i = 1; i < names.length; i++) {
      await pages[i].goto(link);
      await pages[i].getByRole('button', { name: 'Ask to join' }).click();
      await pages[0].getByRole('button', { name: `Let ${names[i]} in` }).click();
    }
    return { pages, link, code: link.split('#room=')[1] };
  }

  return { signedIn, gather, log, sql };
}

/* Screenshots at the three sizes, for a person to look at. */
async function shoot(page, label, sizes = [['desktop', 1280, 800], ['phone', 390, 844], ['side', 844, 390]]) {
  if (!process.env.SHOTS) return;
  for (const [name, width, height] of sizes) {
    await page.setViewportSize({ width, height });
    await page.waitForTimeout(900);
    await page.screenshot({ path: path.join(process.env.SHOTS, `${label}-${name}.png`) });
  }
  await page.setViewportSize({ width: sizes[0][1], height: sizes[0][2] });
  await page.waitForTimeout(300);
}

module.exports = { together, shoot };
