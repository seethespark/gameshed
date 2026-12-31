'use strict';
const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

// The same rule the server uses: a folder in games with an index.html is a game.
const root = path.join(__dirname, '..', '..', 'games');
const games = fs.readdirSync(root, { withFileTypes: true })
  .filter(e => e.isDirectory() && !e.name.startsWith('.') && fs.existsSync(path.join(root, e.name, 'index.html')))
  .map(e => e.name);

// Records everything that goes wrong on the page, and blocks requests to other hosts.
async function watch(context, page, baseURL) {
  const problems = [];
  const home = new URL(baseURL).host;
  const elsewhere = url => /^(https?|wss?):$/.test(url.protocol) && url.host !== home;
  await context.route(elsewhere, route => route.abort());
  context.on('request', r => {
    if (elsewhere(new URL(r.url()))) problems.push(`request to another host: ${r.url()}`);
  });
  page.on('websocket', ws => {
    if (elsewhere(new URL(ws.url()))) problems.push(`websocket to another host: ${ws.url()}`);
  });
  page.on('console', m => {
    if (m.type() === 'error') problems.push(`console error: ${m.text()}`);
  });
  page.on('pageerror', e => problems.push(`uncaught exception: ${e.message}`));
  return problems;
}

async function openShed(page) {
  await page.goto('/');
  await page.getByRole('button', { name: 'Open the shed door' }).click();
}

test('the shed holds every game', async ({ context, page, baseURL }) => {
  const problems = await watch(context, page, baseURL);
  expect(games.length).toBeGreaterThan(0);
  await openShed(page);
  const links = await page.locator('.shelves a').evaluateAll(as => as.map(a => a.getAttribute('href')));
  expect(links.sort()).toEqual(games.map(g => `/${g}/`).sort());
  expect(problems).toEqual([]);
});

for (const game of games) {
  test(`${game} opens from the shed`, async ({ context, page, baseURL }) => {
    const problems = await watch(context, page, baseURL);
    await openShed(page);
    await page.locator(`.shelves a[href="/${game}/"]`).click();
    await page.waitForURL(`/${game}/`, { waitUntil: 'load' });
    // long enough for the game's first frames and timers to run
    await page.waitForTimeout(1500);
    expect(problems).toEqual([]);
  });
}

test('nothing is collected: no cookies, nothing sent, and the shed says so', async ({ context, page, baseURL }) => {
  const problems = await watch(context, page, baseURL);
  const sent = [];
  page.on('request', r => { if (r.method() !== 'GET') sent.push(`${r.method()} ${r.url()}`); });
  await page.goto('/');
  await page.getByRole('link', { name: 'Privacy' }).click();
  await expect(page.getByText('We collect nothing about you.')).toBeVisible();
  for (const game of games) await page.goto(`/${game}/`);
  expect(await context.cookies()).toEqual([]);
  expect(sent).toEqual([]);
  expect(problems).toEqual([]);

  // Even a page that tries to send something can't.
  const blocked = await page.evaluate(() => fetch('/privacy').then(() => false, () => true));
  expect(blocked).toBe(true);
});
