'use strict';
// While collecting is on, a game may talk to this site and the multiplayer service, and nobody else
// (specs/usage.md). "Somewhere else" is a server made here, which must hear nothing at all. The real
// web server and database are needed, as for the games played together (friends.js).
const http = require('http');
const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');
const { together } = require('../friends');
const { watch, refused } = require('../policy');

const games = fs.readdirSync(path.join(__dirname, '..', '..', 'games'), { withFileTypes: true }).filter(d => d.isDirectory()).map(d => d.name);

test.describe('the content security policy', () => {
  const { signedIn } = together(test, expect, 30, ['feature.feedback', 'feature.friends']);
  const port = Number(process.env.E2E_PORT || 8123) + 32;
  const elsewhere = `127.0.0.1:${port}`;
  const heard = [];
  let other;

  test.beforeAll(async () => {
    other = http.createServer((req, res) => { heard.push(`${req.method} ${req.url}`); res.end('hello'); });
    other.on('upgrade', (req, socket) => { heard.push(`socket ${req.url}`); socket.destroy(); });
    await new Promise(done => other.listen(port, '127.0.0.1', done));
  });
  test.afterAll(() => new Promise(done => (other?.listening ? other.close(done) : done())));

  for (const address of ['/', '/heliumhigh/']) {
    test(`nothing from ${address} reaches another host`, async ({ browser }) => {
      const page = await signedIn(browser, 'Stoat');
      await page.goto(address);
      heard.length = 0;
      const tried = await page.evaluate(async where => {
        const refusals = [];
        addEventListener('securitypolicyviolation', e => refusals.push(e.effectiveDirective));
        const fetched = await fetch(`http://${where}/fetch`, { mode: 'no-cors' }).then(() => 'sent', () => 'refused');
        try { navigator.sendBeacon(`http://${where}/beacon`, 'name'); } catch {}
        try { new WebSocket(`ws://${where}/socket`); } catch {}
        const image = new Image();
        image.src = `http://${where}/image`;
        const form = Object.assign(document.createElement('form'), { method: 'post', action: `http://${where}/form` });
        const frame = Object.assign(document.createElement('iframe'), { src: `http://${where}/frame` });
        document.body.append(form, frame);
        form.submit();
        await new Promise(done => setTimeout(done, 1500));
        return { fetched, refusals: refusals.sort() };
      }, elsewhere);
      expect(tried).toEqual({ fetched: 'refused', refusals: ['connect-src', 'connect-src', 'connect-src', 'form-action', 'frame-src', 'img-src'] });
      expect(heard).toEqual([]);
      expect(new URL(page.url()).pathname).toBe(address);
      // The watcher the other specs use does see a refusal. These ones were meant.
      expect(refused.length).toBeGreaterThan(0);
      refused.length = 0;
      await page.context().close();
    });
  }

  test('the shelf, every game and feedback are refused nothing', async ({ browser }) => {
    test.setTimeout(120_000);
    const page = await signedIn(browser, 'Vole');
    watch(page.context());
    refused.length = 0;
    await page.goto('/');
    for (const game of games) {
      const visit = page.waitForRequest(r => r.url().endsWith('/api/visit'));
      await page.goto(`/${game}/`);
      await page.waitForTimeout(1500);
      await page.goto('/'); // leaving is when usage is sent
      await visit;
    }
    await page.goto('/heliumhigh/');
    await page.getByRole('button', { name: 'Tell us what you think' }).click();
    await expect(page.frameLocator('[data-shed-dialog] iframe').getByRole('heading').first()).toBeVisible();
    expect(refused).toEqual([]);
    expect(page.problems).toEqual([]);
    await page.context().close();
  });
});
