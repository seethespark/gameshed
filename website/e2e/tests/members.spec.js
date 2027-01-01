'use strict';
// Joining, signing in and leaving, with a real database. Needs E2E_DATABASE_URL: a PostgreSQL 18
// nobody minds being written to. Skipped without it.
const { execFileSync, spawn } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { test, expect } = require('@playwright/test');
const { watch, noRefusals } = require('../policy');

const root = path.join(__dirname, '..', '..');
const url = process.env.E2E_DATABASE_URL;
const port = Number(process.env.E2E_PORT || 8123) + 1;
const base = `http://localhost:${port}`;
const password = 'purple kettle on the third';

test.describe('an account', () => {
  test.skip(!url, 'E2E_DATABASE_URL is not set');
  test.describe.configure({ mode: 'serial' });
  test.use({ baseURL: base });

  let server;
  let log = '';
  let google;
  let bin, env;
  const command = (what, typed) => execFileSync(path.join(bin, 'gameshed-admin'), [what], { cwd: root, env, input: typed, encoding: 'utf8' });

  noRefusals(test, expect);
  test.beforeEach(({ context }) => { watch(context); });

  test.beforeAll(async () => {
    bin = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-'));
    // The same key every time, as the database outlives one run.
    env = { ...process.env, APP_ENV: 'development', DATABASE_URL: url, ENCRYPTION_KEY: Buffer.alloc(32, 7).toString('base64'), PORT: '' };
    execFileSync('go', ['build', '-o', bin, '.', './cmd/gameshed-admin'], { cwd: root });
    const admin = (...args) => execFileSync(path.join(bin, 'gameshed-admin'), args, { cwd: root, env, input: base });
    admin('migrate');
    admin('set', 'site_address');
    admin('collect', 'on');
    // Made-up ones, so the button shows. Nothing here follows it to Google.
    google = (id, secret) => {
      execFileSync(path.join(bin, 'gameshed-admin'), ['set', 'google_client_id'], { cwd: root, env, input: id });
      execFileSync(path.join(bin, 'gameshed-admin'), ['set', 'google_client_secret'], { cwd: root, env, input: secret });
    };
    google('e2e.apps.googleusercontent.com', 'made-up');
    server = spawn(path.join(bin, 'gameshed'), ['-addr', `localhost:${port}`], { cwd: root, env });
    server.stderr.on('data', d => { log += d; });
    await expect.poll(() => fetch(base).then(r => r.status, () => 0), { timeout: 15_000 }).toBe(200);
  });
  test.afterAll(() => {
    if (server) server.kill();
    if (google) google('', '');
  });

  // The newest link emailed to an address. In development, emails go to the log.
  const linkTo = email => {
    const lines = log.split('\n').filter(l => l.includes(`to=${email} `));
    return lines.length ? lines.at(-1).match(/link="?([^\s"]+)/)[1] : '';
  };

  test('can be made, used, recovered and deleted', async ({ page, context }) => {
    test.setTimeout(90_000);
    const email = `moth-${Date.now()}-${test.info().project.name}@example.com`;
    const problems = [];
    page.on('console', m => { if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text()); });
    page.on('pageerror', e => problems.push(e.message));

    await page.goto('/');
    await page.getByRole('link', { name: 'Your account' }).click();
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
    await page.getByRole('link', { name: "I don't have an account" }).click();
    await page.getByLabel('13 or over').check();
    await page.getByLabel('Nickname').fill('Night Moth');
    await page.getByLabel('Email address').fill(email);
    await page.getByLabel('New password').fill('passwordpassword');
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('alert')).toContainText('easy to guess');
    await expect(page.getByLabel('Nickname')).toHaveValue('Night Moth');
    await expect(page.getByLabel('13 or over')).toBeChecked();
    await page.getByLabel('New password').fill(password);
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();

    await page.goto(linkTo(email));
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Confirm and sign in' }).click();
    await expect(page.getByRole('status')).toContainText('Welcome to the shed');
    const cookies = await context.cookies();
    expect(cookies.map(c => [c.name, c.httpOnly, c.sameSite])).toEqual([['session', true, 'Lax']]);

    await page.getByRole('button', { name: 'Sign out', exact: true }).click();
    await expect(page.getByRole('button', { name: 'Open the shed door' })).toBeVisible();
    expect(await context.cookies()).toEqual([]);

    await page.goto('/forgot');
    await page.getByLabel('Email address').fill(email);
    await page.getByRole('button', { name: 'Send the link' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    await page.goto(linkTo(email));
    await page.getByLabel('New password').fill('seven quiet geese in a row');
    await page.getByRole('button', { name: 'Save and sign in' }).click();
    await expect(page.getByRole('status')).toContainText('new password is saved');

    await page.getByText('Delete your account').click();
    await page.getByLabel('Password', { exact: true }).last().fill('seven quiet geese in a row');
    await page.getByRole('button', { name: 'Delete my account' }).click();
    await expect(page.getByRole('heading', { name: 'Your account is deleted' })).toBeVisible();
    expect(problems).toEqual([]);
  });

  test('plays every game with the shared script, and without it', async ({ page, context }) => {
    test.setTimeout(120_000);
    const games = fs.readdirSync(path.join(root, 'games'), { withFileTypes: true })
      .filter(e => e.isDirectory() && fs.existsSync(path.join(root, 'games', e.name, 'index.html'))).map(e => e.name);
    const problems = [];
    page.on('pageerror', e => problems.push(`${page.url()}: ${e.message}`));
    let blocked = false;
    await context.route('**/lib/shed.js', route => (blocked ? route.abort() : route.continue()));
    for (blocked of [false, true]) {
      for (const game of games) {
        await page.goto(`/${game}/`, { waitUntil: 'load' });
        await expect(page.locator('script[src="/lib/shed.js"]'), game).toHaveCount(1);
        await page.waitForTimeout(1000);
        // the library for playing together makes a Shed of its own, so ask for something only shed.js has
        expect(await page.evaluate(() => !!window.Shed?.can), game).toBe(!blocked);
      }
    }
    expect(problems).toEqual([]);
  });

  test('can set off to Google', async ({ page }, info) => {
    for (const at of ['/join', '/sign-in']) {
      await page.goto(at);
      await expect(page.getByRole('link', { name: 'Sign in with Google' })).toBeVisible();
      if (process.env.SHOTS) await page.screenshot({ path: path.join(process.env.SHOTS, `e2e${at.replace('/', '-')}-${info.project.name}.png`), fullPage: true });
    }
    const away = await page.request.get('/google', { maxRedirects: 0 });
    expect(away.status()).toBe(303);
    const to = new URL(away.headers().location);
    expect(to.origin).toBe('https://accounts.google.com');
    expect(to.searchParams.get('redirect_uri')).toBe(`${base}/google/callback`);
    expect(to.searchParams.get('scope')).toBe('openid email');
    expect(to.searchParams.get('code_challenge_method')).toBe('S256');
  });

  test('can look after a child', async ({ page, browser }, info) => {
    test.setTimeout(90_000);
    const stamp = `${Date.now()}`.slice(-9);
    const email = `parent-${stamp}-${info.project.name}@example.com`;
    const username = `newt-${stamp}-${info.project.name.slice(0, 3).toLowerCase()}`;
    const shot = (p, name) => process.env.SHOTS ? p.screenshot({ path: path.join(process.env.SHOTS, `${name}-${info.project.name}.png`), fullPage: true }) : null;

    await page.goto('/join');
    await page.getByLabel('13 or over').check();
    await page.getByLabel('Nickname').fill('Mothership');
    await page.getByLabel('Email address').fill(email);
    await page.getByLabel('New password').fill(password);
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    await page.goto(linkTo(email));
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Confirm and sign in' }).click();

    await page.getByRole('link', { name: 'Go to your family' }).click();
    await shot(page, 'family-empty');
    await page.getByLabel('Their nickname').fill('Newt');
    await page.getByLabel('A username for signing in').fill(username);
    await page.getByLabel('Your own password').first().fill(password);
    await page.getByLabel('I am 18 or over').check();
    await page.getByRole('button', { name: 'Make the login' }).click();
    await expect(page.getByRole('heading', { name: 'Write this down' })).toBeVisible();
    const words = await page.locator('.secret').last().textContent();
    expect(words).toMatch(/^[a-z]+(-[a-z]+){3}$/);
    await shot(page, 'secret-words');

    const childs = await (watch(await browser.newContext({ baseURL: base }))).newPage();
    await childs.goto('/sign-in');
    await childs.getByLabel('Email address or username').fill(username);
    await childs.getByLabel('Password or secret words').fill(words.replaceAll('-', ' '));
    await childs.getByRole('button', { name: 'Sign in' }).click();
    await childs.getByRole('link', { name: 'Your account' }).click();
    await expect(childs.getByRole('heading', { name: 'What your parent can do' })).toBeVisible();
    await expect(childs.getByText('You can play together with your family.')).toBeVisible();
    await shot(childs, 'child');

    await page.getByRole('link', { name: 'Back to your family' }).click();
    await page.locator('summary', { hasText: 'Playing with friends' }).click();
    await page.locator('details[open]').getByLabel('Your own password').fill(password);
    await shot(page, 'family');
    await page.getByRole('button', { name: 'Allow playing with friends' }).click();
    await expect(page.getByRole('status')).toBeVisible();
    await expect(page.getByText('Allowed', { exact: true })).toBeVisible();
    await childs.reload();
    await expect(childs.getByText('Your parent says you can play with friends')).toBeVisible();

    // A child says something is wrong (GS37), and their parent is told both ways.
    await childs.goto('/');
    await childs.getByRole('button', { name: 'Open the shed door' }).click();
    await childs.getByRole('link', { name: "Something's wrong" }).click();
    await expect(childs.getByText('so will your parent or carer')).toBeVisible();
    await childs.getByLabel("Someone I don't know").check();
    await shot(childs, 'concern-child');
    await childs.getByRole('button', { name: 'Tell them' }).click();
    await expect(childs.getByRole('status')).toContainText('tell a grown-up you trust');
    await expect.poll(() => linkTo(email)).toBe(`${base}/family`);
    await page.goto('/family');
    await expect(page.getByText("Someone I don't know")).toBeVisible();
    await shot(page, 'family-concern');

    await page.goto('/account');
    await page.getByText('Delete your account').click();
    await expect(page.getByText("children's logins that only you look after")).toBeVisible();
    await page.locator('details[open]').getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Delete my account' }).click();
    await expect(page.getByRole('heading', { name: 'Your account is deleted' })).toBeVisible();
    await childs.goto('/account');
    await expect(childs.getByRole('heading', { name: 'Sign in' })).toBeVisible();
    await childs.context().close();
  });

  test('can look after the site', async ({ page, context }, info) => {
    test.setTimeout(120_000);
    const stamp = `${Date.now()}`.slice(-9);
    const email = `boss-${stamp}-${info.project.name}@example.com`;
    const shot = name => process.env.SHOTS ? page.screenshot({ path: path.join(process.env.SHOTS, `${name}-${info.project.name}.png`), fullPage: true }) : null;
    const problems = [];
    page.on('console', m => { if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text()); });
    page.on('pageerror', e => problems.push(e.message));
    // A pretend security key, plugged into the browser itself.
    const cdp = await context.newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });

    await page.goto('/join');
    await page.getByLabel('13 or over').check();
    await page.getByLabel('Nickname').fill('Shed Keeper');
    await page.getByLabel('Email address').fill(email);
    await page.getByLabel('New password').fill(password);
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    await page.goto(linkTo(email));
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Confirm and sign in' }).click();
    await expect(page.getByRole('status')).toBeVisible();
    expect((await page.goto('/admin')).status()).toBe(404);

    const code = command('make-admin', email).match(/[a-z2-7]{4}(-[a-z2-7]{4}){3}/)[0];
    await page.goto('/account');
    await page.getByRole('link', { name: 'Look after the site' }).click();
    await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();
    await shot('admin-first');
    await page.getByLabel('Recovery code').fill(code);
    await page.getByLabel('What should we call it?').fill('Test key');
    await page.getByRole('button', { name: 'Add it' }).click();
    await expect(page.locator('.secret')).toHaveCount(8);
    await page.getByRole('link', { name: "I've saved them" }).click();
    await expect(page.getByRole('heading', { name: 'Looking after the shed' })).toBeVisible();
    for (const name of ['Accounts', 'Roles', 'Settings', 'Changes', 'Your passkeys']) {
      await page.getByRole('navigation').getByRole('link', { name }).click();
      await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(wide, `${name} is too wide`).toBeLessThanOrEqual(0);
      await shot(`admin-${name.split(' ').at(-1).toLowerCase()}`);
    }

    // A game only staff can see (GS11's measure of success).
    const visitor = await (watch(await context.browser().newContext({ baseURL: base }))).newPage();
    const onShelf = async p => { await p.goto('/'); return p.locator('.shelves a[href="/duckface/"]').count(); };
    await page.getByRole('navigation').getByRole('link', { name: 'Staff groups' }).click();
    const group = `Testers ${stamp} ${info.project.name}`;
    await page.getByLabel('Its name').fill(group);
    await page.getByRole('button', { name: 'Make the group' }).click();
    const card = page.locator('section', { has: page.getByRole('heading', { name: group }) });
    await card.getByLabel('The address somebody signs in with').fill(email);
    await card.getByRole('button', { name: 'Add them' }).click();
    await expect(card.getByText('Shed Keeper')).toBeVisible();
    await shot('admin-groups');
    await page.getByRole('navigation').getByRole('link', { name: 'Games and features' }).click();
    const duck = page.locator('section', { has: page.getByRole('heading', { name: 'Duck Face' }) });
    expect(await onShelf(visitor)).toBe(1);
    await duck.getByLabel('Open', { exact: true }).uncheck();
    await duck.getByRole('button', { name: 'Save' }).click();
    await duck.getByText('Let somebody in').click();
    await duck.locator('form', { hasText: group }).getByRole('button').click();
    await duck.getByText('Let somebody in').click();
    await shot('admin-gates');
    expect(await onShelf(visitor)).toBe(0);
    expect((await visitor.goto('/duckface/')).status()).toBe(404);
    expect(await onShelf(page)).toBe(1);
    expect((await page.goto('/duckface/')).status()).toBe(200);
    await page.goto('/admin/gates');
    await duck.getByLabel('Open', { exact: true }).check();
    await duck.getByLabel('Who it is open to').selectOption('1');
    await duck.getByRole('button', { name: 'Save' }).click();
    await visitor.goto('/');
    await visitor.getByRole('button', { name: 'Open the shed door' }).click();
    await expect(visitor.getByText('Needs an account')).toBeVisible();
    await visitor.waitForTimeout(1500);
    if (process.env.SHOTS) await visitor.screenshot({ path: path.join(process.env.SHOTS, `locked-${info.project.name}.png`) });
    expect((await visitor.goto('/duckface/')).status()).toBe(403);
    await duck.getByLabel('Who it is open to').selectOption('0');
    await duck.getByRole('button', { name: 'Save' }).click();
    await visitor.context().close();

    // Usage and errors (GS12 to GS14). A visitor plays, and the administrator sees it counted.
    const plays = async () => {
      await page.goto('/admin/usage?by=day');
      return Number(await page.locator('tbody tr', { hasText: 'Moth to a Flame' }).locator('td').nth(1).textContent());
    };
    const before = await plays();
    const player = watch(await context.browser().newContext({ ...info.project.use, baseURL: base }));
    // What the script sends, as the browser is handed it.
    await player.addInitScript(() => {
      const send = navigator.sendBeacon.bind(navigator);
      navigator.sendBeacon = (url, body) => { console.log(`sent ${url} ${body}`); return send(url, body); };
    });
    const game = await player.newPage();
    const sent = [];
    const posted = [];
    game.on('console', m => { if (m.text().startsWith('sent ')) sent.push(m.text().slice(5)); });
    player.on('request', r => { if (r.method() !== 'GET') posted.push(new URL(r.url()).pathname); });
    // A fault of the game's own, put into its page: the first key breaks something.
    await player.route('**/mothtoaflame/', async route => {
      const response = await route.fetch();
      const broken = `<script>addEventListener('keydown', () => { throw new Error("lost the moth 'Sam Smith' 42"); }, { once: true });</script></body>`;
      await route.fulfill({ response, body: (await response.text()).replace('</body>', broken) });
    });
    const play = async () => {
      await game.goto('/mothtoaflame/', { waitUntil: 'load' });
      const { width, height } = game.viewportSize();
      await game.mouse.click(width / 2, height / 2);
      for (let i = 0; i < 6; i++) {
        await game.waitForTimeout(400);
        await game.mouse.move(width / 2 + i * 5, height / 3);
      }
      await game.keyboard.press('a');
    };
    await play();
    await game.waitForTimeout(300);
    await game.goto('/');
    await expect.poll(() => posted.filter(p => p === '/api/visit').length).toBeGreaterThanOrEqual(2);
    expect(posted).toContain('/api/error');
    const last = JSON.parse(sent.filter(s => s.startsWith('/api/visit')).at(-1).slice('/api/visit '.length));
    expect(last).toMatchObject({ g: 'mothtoaflame', e: true });
    expect(last.s).toBeGreaterThanOrEqual(1);
    expect(last.r).toBeGreaterThan(0);
    console.log(`one play sent ${sent.length} messages:\n${sent.map(s => `  ${s.length - s.indexOf(' ') - 1} bytes to ${s}`).join('\n')}`);
    await expect.poll(plays).toBe(before + 1);
    await shot('admin-usage');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'usage is too wide').toBeLessThanOrEqual(0);
    for (const by of ['week', 'month', 'day']) {
      await page.goto(`/admin/usage?by=${by}&game=mothtoaflame`);
      await expect(page.locator('svg.chart path').first()).toBeAttached();
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(wide, `${by} is too wide`).toBeLessThanOrEqual(0);
      if (by === 'day') await shot('admin-usage-game');
    }
    await page.goto('/admin/errors');
    await expect(page.getByText('lost the moth ‘…’ #')).toBeVisible();
    await expect(page.locator('main')).not.toContainText('Sam Smith');
    await expect(page.locator('main')).toContainText(/index\.html:\d+:\d+/);
    await shot('admin-errors');

    // The Insights API (GS17): a token is made on the page, shown once, reads, and can be revoked.
    await page.goto('/admin');
    await page.getByRole('navigation').getByRole('link', { name: 'Insights access' }).click();
    await page.getByLabel('Agent').fill(`agent.test.e2e-${info.project.name}`);
    await page.getByRole('button', { name: 'Make the token' }).click();
    const token = await page.locator('.secret').textContent();
    expect(token).toMatch(/^gsi_[\w-]{43}$/);
    await shot('admin-insights-new');
    const read = (what, key) => page.request.get(`/insights/v1/${what}`, { headers: { Authorization: `Bearer ${key}` } });
    for (const what of ['events', 'feedback', 'errors', 'jobs', 'deploys']) {
      const answer = await read(what, token);
      expect(answer.status(), what).toBe(200);
      const body = await answer.text();
      expect(body, what).not.toMatch(/Shed Keeper|Sam Smith|lost the moth|@/);
      if (process.env.SHOTS) fs.writeFileSync(path.join(process.env.SHOTS, `insights-${what}.json`), body);
    }
    await page.goto('/admin/insights');
    await expect(page.locator('main')).not.toContainText(token);
    const size = page.viewportSize();
    for (const [width, height] of [[1280, 800], [390, 844]]) {
      await page.setViewportSize({ width, height });
      await shot(`admin-insights-${width}`);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `insights is too wide at ${width}`).toBeLessThanOrEqual(0);
    }
    await page.setViewportSize(size);
    await page.locator('tbody tr', { hasText: `agent.test.e2e-${info.project.name}` }).first().getByRole('button', { name: 'Revoke' }).click();
    await expect(page.getByRole('status')).toContainText('no longer works');
    expect((await read('events', token)).status()).toBe(401);

    // Statistics off, on the privacy page: nothing more is sent, errors included.
    await game.goto('/privacy');
    await game.getByLabel('Send play statistics and error reports').uncheck();
    await expect(game.getByRole('status')).toContainText('send nothing');
    if (process.env.SHOTS) await game.screenshot({ path: path.join(process.env.SHOTS, `privacy-off-${info.project.name}.png`), fullPage: true });
    posted.length = 0;
    await play();
    await game.evaluate(() => setTimeout(() => { throw new Error('unheard'); }));
    await game.waitForTimeout(300);
    await game.goto('/');
    await game.waitForTimeout(500);
    expect(posted).toEqual([]);
    expect(await plays()).toBe(before + 1);
    await game.goto('/privacy');
    await expect(game.getByLabel('Send play statistics and error reports')).not.toBeChecked();
    await player.close();

    // A signed-in player's game is told who they are.
    await page.goto('/mothtoaflame/');
    expect(await page.evaluate(() => window.Shed.ready.then(() => window.Shed.player))).toEqual({ nickname: 'Shed Keeper' });

    // Feedback and "Something's wrong" (GS15, GS37). The button shows once the feature is open.
    const ask = page.getByRole('button', { name: 'Tell us what you think' });
    const feature = page.locator('section', { has: page.getByRole('heading', { name: 'Feedback', exact: true }) });
    const open = async yes => {
      await page.goto('/admin/gates');
      await feature.getByLabel('Open', { exact: true }).setChecked(yes);
      await feature.getByRole('button', { name: 'Save' }).click();
    };
    // Shut it, as another run may have left it open.
    await open(false);
    await page.goto('/mothtoaflame/', { waitUntil: 'load' });
    await page.evaluate(() => window.Shed.ready);
    await expect(ask).toHaveCount(0);
    await open(true);
    const games = fs.readdirSync(path.join(root, 'games'), { withFileTypes: true })
      .filter(e => e.isDirectory() && fs.existsSync(path.join(root, 'games', e.name, 'index.html'))).map(e => e.name);
    for (const each of games) {
      await page.goto(`/${each}/`, { waitUntil: 'load' });
      await expect(ask, `${each} has no clear corner`).toBeVisible();
      await page.waitForTimeout(1200);
      await shot(`button-${each}`);
    }
    await page.goto('/mothtoaflame/', { waitUntil: 'load' });
    // What the game would hear.
    await page.evaluate(() => {
      window.heard = [];
      ['keydown', 'keyup', 'keypress'].forEach(t => addEventListener(t, e => window.heard.push(e.key)));
    });
    await ask.click();
    const dialog = page.frameLocator('dialog iframe');
    await dialog.getByRole('radio', { name: 'Good', exact: true }).check();
    const words = `Lovely moth ${stamp} ${info.project.name}`;
    await dialog.getByLabel('Anything to add?').click();
    await page.keyboard.type(words);
    await expect(dialog.getByRole('link')).toHaveCount(0);
    await shot('dialog-feedback');
    await dialog.getByRole('button', { name: 'Send' }).click();
    await expect(dialog.getByRole('status')).toContainText("We've got it");
    expect(await page.evaluate(() => window.heard)).toEqual([]);
    await page.getByRole('button', { name: 'Close' }).click();
    await expect(page.locator('[data-shed-dialog]')).toHaveCount(0);
    // What the multiplayer lobby will call.
    await page.evaluate(() => window.Shed.concern({ room: 'abcd2345' }));
    await dialog.getByLabel('A bad name').check();
    await shot('dialog-concern');
    await dialog.getByRole('button', { name: 'Tell them' }).click();
    await expect(dialog.getByRole('status')).toContainText('somebody will look');
    await page.getByRole('button', { name: 'Close' }).click();

    await page.goto('/');
    await page.getByRole('button', { name: 'Open the shed door' }).click();
    await page.waitForTimeout(1500);
    await shot('shed-links');
    await page.getByRole('link', { name: 'Feedback', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'What do you think of the shed?' })).toBeVisible();
    await page.getByRole('radio', { name: 'Brilliant' }).check();
    await shot('feedback-page');
    await page.getByRole('button', { name: 'Send' }).click();
    await expect(page.getByRole('status')).toContainText("We've got it");

    await page.goto('/admin/feedback');
    await expect(page.getByText(words)).toBeVisible();
    await shot('admin-feedback');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'feedback is too wide').toBeLessThanOrEqual(0);
    await page.goto('/admin/concerns');
    await shot('admin-concerns');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'concerns is too wide').toBeLessThanOrEqual(0);
    const waiting = page.getByLabel('What did you do?');
    const left = await waiting.count();
    await waiting.first().fill('Looked, and reset the name');
    await page.getByRole('button', { name: 'Mark as dealt with' }).first().click();
    await expect(page.getByRole('status')).toBeVisible();
    await expect(waiting).toHaveCount(left - 1);

    // Stars (GS16): none until the feature is open, then one for each game, well clear of it.
    const stars = page.locator('section', { has: page.getByRole('heading', { name: 'Stars on the shelf', exact: true }) });
    const openStars = async yes => {
      await page.goto('/admin/gates');
      await stars.getByLabel('Open', { exact: true }).setChecked(yes);
      await stars.getByRole('button', { name: 'Save' }).click();
    };
    await openStars(false);
    await page.goto('/');
    await expect(page.locator('.star')).toHaveCount(0);
    await openStars(true);
    await page.goto('/');
    await page.getByRole('button', { name: 'Open the shed door' }).click();
    await expect(page.locator('.star')).toHaveCount(games.length);
    const gap = await page.locator('.shelves li').evaluateAll(all => Math.min(...all.map(li =>
      li.querySelector('button').getBoundingClientRect().top - li.querySelector('a').getBoundingClientRect().bottom)));
    expect(gap, 'a star is too near its game').toBeGreaterThanOrEqual(5);
    const links = await page.locator('.corner a').evaluateAll(all => all.map(a => [Math.round(a.getBoundingClientRect().top), a.getBoundingClientRect().left]));
    expect(new Set(links.map(l => l[0])).size, 'the corner links take more than one line').toBe(1);
    expect(Math.min(...links.map(l => l[1])), 'a corner link is off the screen').toBeGreaterThanOrEqual(0);
    const give = page.getByRole('button', { name: 'Give Shed Golf your star' });
    const take = page.getByRole('button', { name: 'Take your star back from Shed Golf' });
    // As another run may have left it.
    if (await take.count()) { await take.click(); await expect(give).toBeFocused(); }
    await give.click();
    // Back with the shed open, at that game.
    await expect(take).toBeFocused();
    await expect(take).toBeInViewport();
    expect(new URL(page.url()).hash).toBe('');
    await page.waitForTimeout(1000);
    await shot('stars');
    await take.press('Enter');
    await expect(give).toBeFocused();
    // With no script the door stands open and the form works the same.
    const plain = await context.browser().newContext({ ...info.project.use, baseURL: base, javaScriptEnabled: false, storageState: await context.storageState() });
    const bare = await plain.newPage();
    await bare.goto('/');
    await bare.getByRole('button', { name: 'Give Duck Face your star' }).or(bare.getByRole('button', { name: 'Take your star back from Duck Face' })).click();
    await expect(bare).toHaveURL(/\/#star-duckface$/);
    await expect(bare.locator('#star-duckface')).toBeInViewport();
    await plain.close();
    await page.goto('/admin/feedback');
    await expect(page.getByRole('heading', { name: 'Stars', exact: true })).toBeVisible();
    await expect(page.locator('table', { has: page.getByRole('columnheader', { name: 'Stars' }) })).toContainText('Duck Face');
    await shot('admin-stars');
    await openStars(false);

    // Signing in again elsewhere asks for the passkey.
    await page.goto('/account');
    await page.getByRole('button', { name: 'Sign out', exact: true }).click();
    await page.goto('/sign-in');
    await page.getByLabel('Email address or username').fill(email);
    await page.getByLabel('Password or secret words').fill(password);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('button', { name: 'Open the shed door' })).toBeVisible();
    await page.goto('/admin/audit');
    await shot('admin-passkey');
    await page.getByRole('button', { name: 'Use my passkey' }).click();
    await expect(page.getByRole('heading', { name: 'Looking after the shed' })).toBeVisible();
    expect(problems).toEqual([]);
  });
});
