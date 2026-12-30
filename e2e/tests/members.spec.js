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

  test.beforeAll(async () => {
    const bin = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-'));
    // The same key every time, as the database outlives one run.
    const env = { ...process.env, APP_ENV: 'development', DATABASE_URL: url, ENCRYPTION_KEY: Buffer.alloc(32, 7).toString('base64'), PORT: '' };
    execFileSync('go', ['build', '-o', bin, '.', './cmd/gameshed-admin'], { cwd: root });
    const admin = (...args) => execFileSync(path.join(bin, 'gameshed-admin'), args, { cwd: root, env, input: base });
    admin('migrate');
    admin('set', 'site_address');
    admin('collect', 'on');
    server = spawn(path.join(bin, 'gameshed'), ['-addr', `localhost:${port}`], { cwd: root, env });
    server.stderr.on('data', d => { log += d; });
    await expect.poll(() => fetch(base).then(r => r.status, () => 0), { timeout: 15_000 }).toBe(200);
  });
  test.afterAll(() => server && server.kill());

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
});
