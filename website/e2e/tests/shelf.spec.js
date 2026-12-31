'use strict';
// The inside of the shed with any number of games (specs/shelf.md). Makes up its own.
const { execFileSync, spawn } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { test, expect } = require('@playwright/test');

const root = path.join(__dirname, '..', '..');
const port = Number(process.env.E2E_PORT || 8123) + 2;
const base = `http://127.0.0.1:${port}`;
const sizes = [[1280, 800], [390, 844], [320, 640]];
const counts = [1, 2, 5, 6, 7, 12, 30];
const art = fs.readFileSync(path.join(root, 'games', 'shedgolf', 'shed.svg'));
const names = ['Conker', 'The Enormously Long Adventures of a Hedgehog Who Lost His Spectacles', 'Supercalifragilisticexpialidocious', 'Frog Post'];

test.describe('the shelves', () => {
  test.describe.configure({ mode: 'serial' });
  // The sizes are set here, so one project is enough.
  test.skip(({ isMobile }) => isMobile, 'run once');

  let bin, server;
  test.beforeAll(() => {
    bin = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'shelf-')), 'gameshed');
    execFileSync('go', ['build', '-o', bin, '.'], { cwd: root });
  });
  test.afterEach(() => { if (server) server.kill(); server = undefined; });

  async function serve(count) {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'games-'));
    for (let i = 0; i < count; i++) {
      const game = path.join(dir, `game${String(i).padStart(2, '0')}`);
      fs.mkdirSync(game);
      fs.writeFileSync(path.join(game, 'index.html'), `<title>${names[i % names.length]} ${i}</title>`);
      if (i % 3 !== 1) fs.writeFileSync(path.join(game, 'shed.svg'), art);
    }
    server = spawn(bin, ['-addr', `127.0.0.1:${port}`, '-root', dir], { cwd: root, env: { ...process.env, PORT: '', DATABASE_URL: '' } });
    await expect.poll(() => fetch(base).then(r => r.status, () => 0)).toBe(200);
  }

  for (const count of counts) {
    test(`hold ${count}`, async ({ browser }) => {
      test.setTimeout(120_000);
      await serve(count);
      for (const [width, height] of sizes) {
        const at = `${count} games at ${width}x${height}`;
        const context = await browser.newContext({ viewport: { width, height }, baseURL: base });
        const page = await context.newPage();
        await page.goto('/');
        await page.getByRole('button', { name: 'Open the shed door' }).click();
        await page.mouse.move(2, 2);   // or whichever game is under the pointer leans out
        await page.waitForTimeout(2200);

        const sideways = await page.evaluate(() => [document.documentElement.scrollWidth - innerWidth,
          ...[...document.querySelectorAll('.inside, .shelves')].map(e => e.scrollWidth - e.clientWidth)]);
        expect(Math.max(...sideways), `${at} scrolls sideways`).toBeLessThanOrEqual(0);

        const slate = await page.locator('#slate').boundingBox();
        expect(slate, `${at}: the slate`).not.toBeNull();
        expect(slate.y + slate.height, `${at}: the slate is on the screen`).toBeLessThanOrEqual(height);
        expect(slate.width, `${at}: the slate can be seen`).toBeGreaterThan(60);

        // The order on screen is the order in the page: along each shelf, then down.
        const places = await page.locator('.shelves li').evaluateAll(all => all.map(li => [li.offsetTop, li.offsetLeft]));
        expect(places, at).toEqual([...places].sort((a, b) => a[0] - b[0] || a[1] - b[1]));

        // Nothing a game shows runs out of its place.
        const spills = await page.locator('.shelves li').evaluateAll(all => all.flatMap(li => {
          const room = li.getBoundingClientRect();
          return [...li.querySelectorAll('.name, img')].map(e => e.getBoundingClientRect())
            .filter(r => r.left < room.left - 4 || r.right > room.right + 4 || r.top < room.top - 8 || r.bottom > room.bottom + 2 || r.height < 12)
            .map(r => `${li.textContent.trim()}: ${Math.round(r.width)}x${Math.round(r.height)}`);
        }));
        expect(spills, at).toEqual([]);

        // The keyboard reaches every game, in order, and brings it into view.
        await page.locator('#door').focus();
        for (let i = 0; i < count; i++) {
          await page.keyboard.press('Tab');
          const seen = await page.evaluate(() => {
            const a = document.activeElement, list = document.querySelector('.shelves').getBoundingClientRect(), r = a.getBoundingClientRect();
            return { href: a.getAttribute('href'), shown: Math.min(r.bottom, list.bottom) - Math.max(r.top, list.top), height: r.height };
          });
          expect(seen.href, at).toBe(`/game${String(i).padStart(2, '0')}/`);
          expect(seen.shown, `${at}: game ${i} is out of sight when focused`).toBeGreaterThan(seen.height * 0.6);
        }
        await context.close();
      }
    });
  }
});
