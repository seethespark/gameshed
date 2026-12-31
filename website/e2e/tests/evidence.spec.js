'use strict';
// Keeping evidence and keeping somebody out (specs/evidence.md). Needs E2E_DATABASE_URL, as
// members.spec.js does. Skipped without it.
const { execFileSync, spawn } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { test, expect } = require('@playwright/test');

const root = path.join(__dirname, '..', '..');
const url = process.env.E2E_DATABASE_URL;
const port = Number(process.env.E2E_PORT || 8123) + 4;
const base = `http://localhost:${port}`;
const password = 'purple kettle on the third';

test.describe('a serious report', () => {
  test.skip(!url, 'E2E_DATABASE_URL is not set');
  test.use({ baseURL: base });

  let server;
  let log = '';
  let bin, env;
  test.beforeAll(async () => {
    bin = fs.mkdtempSync(path.join(os.tmpdir(), 'gameshed-'));
    // The same key as members.spec.js, as they share the database.
    env = { ...process.env, APP_ENV: 'development', DATABASE_URL: url, ENCRYPTION_KEY: Buffer.alloc(32, 7).toString('base64'), PORT: '' };
    execFileSync('go', ['build', '-o', bin, '.', './cmd/gameshed-admin'], { cwd: root });
    const admin = (...args) => execFileSync(path.join(bin, 'gameshed-admin'), args, { cwd: root, env, input: base });
    admin('migrate');
    admin('set', 'site_address');
    admin('collect', 'on');
    server = spawn(path.join(bin, 'gameshed'), ['-addr', `localhost:${port}`], { cwd: root, env });
    server.stderr.on('data', d => { log += d; });
    await expect.poll(() => fetch(base).then(r => r.status, () => 0), { timeout: 15_000 }).toBe(200);
  });
  test.afterAll(() => { if (server) server.kill(); });

  const linkTo = email => {
    const lines = log.split('\n').filter(l => l.includes(`to=${email} `));
    return lines.length ? lines.at(-1).match(/link="?([^\s"]+)/)[1] : '';
  };
  const join = async (page, nickname, email) => {
    await page.goto('/join');
    await page.getByLabel('13 or over').check();
    await page.getByLabel('Nickname').fill(nickname);
    await page.getByLabel('Email address').fill(email);
    await page.getByLabel('New password').fill(password);
    await page.getByRole('button', { name: 'Join' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    await page.goto(linkTo(email));
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Confirm and sign in' }).click();
    await expect(page.getByRole('status')).toBeVisible();
  };

  test('is kept, downloaded and ended, and its maker kept out', async ({ page, context, browser }, info) => {
    test.setTimeout(90_000);
    const stamp = `${Date.now()}`.slice(-9);
    const email = `keeper-${stamp}-${info.project.name}@example.com`;
    const other = `rude-${stamp}-${info.project.name}@example.com`;
    const problems = [];
    page.on('pageerror', e => problems.push(e.message));
    // Each page at both widths, with nothing off the side.
    const shots = async (p, name) => {
      const size = p.viewportSize();
      for (const [width, height] of [[1280, 800], [390, 844]]) {
        await p.setViewportSize({ width, height });
        if (process.env.SHOTS) await p.screenshot({ path: path.join(process.env.SHOTS, `${name}-${width}.png`), fullPage: true });
        expect(await p.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `${name} is too wide at ${width}`).toBeLessThanOrEqual(0);
      }
      await p.setViewportSize(size);
    };
    const cdp = await context.newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });

    // Somebody says something is wrong.
    const them = await (await browser.newContext({ baseURL: base })).newPage();
    await join(them, 'Cross Crab', other);
    await them.goto('/');
    await them.getByRole('button', { name: 'Open the shed door' }).click();
    await them.getByRole('link', { name: "Something's wrong" }).click();
    await them.getByLabel('A bad name').check();
    await them.getByRole('button', { name: 'Tell them' }).click();
    await expect(them.getByRole('status')).toBeVisible();

    await join(page, 'Shed Keeper', email);
    const code = execFileSync(path.join(bin, 'gameshed-admin'), ['make-admin'], { cwd: root, env, input: email, encoding: 'utf8' }).match(/[a-z2-7]{4}(-[a-z2-7]{4}){3}/)[0];
    await page.goto('/admin/passkey/add');
    await page.getByLabel('Recovery code').fill(code);
    await page.getByLabel('What should we call it?').fill('Test key');
    await page.getByRole('button', { name: 'Add it' }).click();
    await expect(page.locator('.secret')).toHaveCount(8);

    await page.goto('/admin/concerns');
    // Those waiting are listed oldest first, so this run's is the last of them.
    const card = page.locator('.card', { hasText: 'Cross Crab' }).filter({ has: page.locator('textarea') }).last();
    await card.getByRole('link', { name: 'Keep the evidence' }).click();
    await expect(page.getByLabel('Cross Crab')).toBeChecked();
    await expect(page.getByText('If a child is in danger now, call 999.')).toBeVisible();
    await shots(page, 'evidence-keep');
    await page.getByRole('button', { name: 'Keep the evidence' }).click();
    await expect(page.getByRole('status')).toContainText('The evidence is kept');

    // The newest is first.
    const held = page.locator('.card').first();
    const downloading = page.waitForEvent('download');
    await held.getByRole('button', { name: 'Download the copy' }).click();
    const download = await downloading;
    expect(download.suggestedFilename()).toMatch(/^evidence-[0-9a-f-]{36}\.json$/);
    const copy = JSON.parse(fs.readFileSync(await download.path(), 'utf8'));
    expect(copy.concern.raised_by_nickname).toBe('Cross Crab');
    expect(copy.people.map(p => p.sign_in_with[0].email)).toEqual([other]);
    expect(JSON.stringify(copy)).not.toMatch(/secret_hash|argon2/);
    await page.reload();
    await expect(held).toContainText('downloaded it');

    await held.getByText('Add a reference number').click();
    await held.getByLabel('Reference number').fill('TEST-1234');
    await held.getByRole('button', { name: 'Save the number' }).click();
    await held.getByText('Keep it for another year').click();
    await held.getByLabel('Why?').selectOption('police_asked');
    await held.getByRole('button', { name: 'Add a year' }).click();
    await expect(page.getByRole('status')).toContainText('another year');
    await expect(held).toContainText('TEST-1234');
    await held.getByText('Keep it for another year').click();
    await shots(page, 'evidence');
    await held.getByRole('button', { name: 'Delete it early' }).click();
    await expect(page.getByText('It can\'t be brought back')).toBeVisible();
    await shots(page, 'evidence-end');
    await page.getByRole('button', { name: 'Yes, delete it' }).click();
    await expect(page.getByRole('status')).toContainText('deleted');
    await shots(page, 'evidence-ended');

    // Stopped and kept out, the address can't join again, and the page doesn't say so.
    await page.goto('/admin/accounts');
    await page.getByLabel('Find somebody').fill(other);
    await page.getByRole('button', { name: 'Find' }).click();
    await page.locator('summary', { hasText: 'Stop and keep out' }).click();
    await page.locator('summary', { hasText: 'Lift a ban by email address' }).click();
    await shots(page, 'accounts-keep-out');
    await page.getByRole('button', { name: 'Stop and keep out' }).click();
    await expect(page.getByRole('status')).toContainText('Stopped and kept out');
    await page.getByLabel('Find somebody').fill(other);
    await page.getByRole('button', { name: 'Find' }).click();
    await expect(page.locator('tbody')).toContainText('Stopped and kept out');
    await shots(page, 'accounts-kept-out');

    const again = await (await browser.newContext({ baseURL: base })).newPage();
    await again.goto('/join');
    await again.getByLabel('13 or over').check();
    await again.getByLabel('Nickname').fill('Cross Crab');
    await again.getByLabel('Email address').fill(other);
    await again.getByLabel('New password').fill(password);
    await again.getByRole('button', { name: 'Join' }).click();
    await expect(again.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    await expect.poll(() => log.split('\n').filter(l => l.includes(`to=${other} `)).at(-1)).toContain("can't be used");

    await page.locator('summary', { hasText: 'Lift a ban by email address' }).click();
    await page.getByLabel('Email address').fill(other);
    await page.getByRole('button', { name: 'Stop keeping it out' }).click();
    await expect(page.getByRole('status')).toContainText("it isn't now");
    expect(problems).toEqual([]);
    await them.context().close();
    await again.context().close();
  });
});
