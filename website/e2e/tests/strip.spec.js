'use strict';
// How often the strip asks whether a friend wants to play (specs/friends.md). Asking too often would
// use up what the host allows, so it is counted here against a pretend server and clock.
const { test, expect } = require('@playwright/test');
const fs = require('fs');
const path = require('path');

const script = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'usage', 'lib', 'shed.js'), 'utf8');

// shelf opens a page with the script on it. answer is what the server says to each asking.
async function shelf(page, answer, features = ['friends', 'multiplayer']) {
  const asked = { times: 0 };
  await page.clock.install();
  await page.route('**/*', route => {
    const at = new URL(route.request().url()).pathname;
    if (at === '/') return route.fulfill({ contentType: 'text/html', body: '<!doctype html><title>Shelf</title><body><script src="/lib/shed.js"></script>' });
    if (at === '/lib/shed.js') return route.fulfill({ contentType: 'text/javascript', body: script });
    if (at === '/api/player') return route.fulfill({ json: { player: { nickname: 'Bo' }, features } });
    if (at !== '/play/invitations') return route.fulfill({ status: 404 });
    asked.times++;
    return route.fulfill(answer(asked.times));
  });
  await page.goto('http://shed.test/');
  await page.evaluate(() => window.Shed.ready);
  asked.after = async seconds => {
    for (let s = 0; s < seconds; s += 5) { // in steps, so that each answer arrives before the next is due
      await page.clock.runFor(5000);
      await page.evaluate(() => new Promise(done => { const c = new MessageChannel(); c.port1.onmessage = done; c.port2.postMessage(0); }));
      await page.evaluate(() => fetch('/nothing').catch(() => {}));
    }
    return asked.times;
  };
  return asked;
}
const nobody = { json: { watch: true, invitations: [] } };
const see = (page, state) => page.evaluate(v => {
  Object.defineProperty(document, 'visibilityState', { value: v, configurable: true });
  dispatchEvent(new Event('visibilitychange'));
}, state);

test.describe('the strip', () => {
  test('asks at once, then every 15 seconds, and not while out of sight', async ({ page }) => {
    const asked = await shelf(page, () => nobody);
    await expect.poll(() => asked.times).toBe(1);
    const n = await asked.after(60);
    expect(n).toBeGreaterThanOrEqual(4);
    expect(n).toBeLessThanOrEqual(5);
    await see(page, 'hidden');
    expect(await asked.after(120)).toBe(n);
    await see(page, 'visible');
    await expect.poll(() => asked.times).toBe(n + 1);
  });

  for (const [why, answer] of [['told there is no need', { json: { watch: false, invitations: [] } }], ['friends is closed', { status: 404 }], ['signed out', { status: 401 }]]) {
    test(`never asks again once ${why}`, async ({ page }) => {
      const asked = await shelf(page, () => answer);
      await expect.poll(() => asked.times).toBe(1);
      expect(await asked.after(120)).toBe(1);
      await see(page, 'visible');
      expect(await asked.after(30)).toBe(1);
    });
  }

  test('never asks at all where friends is not open', async ({ page }) => {
    const asked = await shelf(page, () => nobody, ['multiplayer']);
    expect(await asked.after(60)).toBe(0);
  });

  test('asks less and less while the server is in trouble, and recovers', async ({ page }) => {
    const asked = await shelf(page, n => (n <= 3 ? { status: 500 } : nobody));
    await expect.poll(() => asked.times).toBe(1);
    expect(await asked.after(25)).toBe(1); // 30 seconds after the first failure
    expect(await asked.after(60)).toBe(2); // then 60
    expect(await asked.after(10)).toBe(3);
    const n = await asked.after(130); // then 120, and back to 15
    expect(n).toBeGreaterThanOrEqual(4);
    expect(await asked.after(60)).toBeGreaterThanOrEqual(n + 3);
  });

  test('a nickname is words, never a page', async ({ page }) => {
    const asked = await shelf(page, () => ({ json: { watch: true, invitations: [{ id: 'x', nickname: '<b id="bad">Ada</b>', game: 'shedgolf', title: 'Shed Golf', seconds: 90 }] } }));
    await expect.poll(() => asked.times).toBe(1);
    await page.clock.runFor(100);
    await expect(page.getByRole('status')).toHaveText('<b id="bad">Ada</b> wants to play Shed Golf.');
    await expect(page.locator('#bad')).toHaveCount(0);
    await page.clock.runFor(95_000);
  });
});
