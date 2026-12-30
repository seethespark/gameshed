'use strict';
// Joining, signing in and leaving, with a real database. Needs E2E_DATABASE_URL: a PostgreSQL 18
// nobody minds being written to. Skipped without it.
const { execFileSync, spawn } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { test, expect } = require('@playwright/test');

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

  test.beforeAll(async () => {
    const bin = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-'));
    // The same key every time, as the database outlives one run.
    const env = { ...process.env, APP_ENV: 'development', DATABASE_URL: url, ENCRYPTION_KEY: Buffer.alloc(32, 7).toString('base64'), PORT: '' };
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

    const childs = await (await browser.newContext({ baseURL: base })).newPage();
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
});
