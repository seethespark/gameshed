// Two in one sky, in a real page: the game's own buttons and drawing, over the pretend network.
// The page's player makes the room; the friend is a second copy of the game's Duet with no pictures.
'use strict';
const path = require('path');
const { test, expect } = require('@playwright/test');

const lib = name => path.join(process.env.MULTIPLAYER_LIB || path.join(__dirname, '..', '..', 'internal', 'multiplayer', 'lib'), name);
const shot = (page, testInfo, name) => page.screenshot({ path: testInfo.outputPath(`${name}.png`) });

async function table(page) {
  const errors = [];
  // A game makes no requests to other hosts.
  page.on('request', r => { if (new URL(r.url()).hostname !== '127.0.0.1') errors.push(`asked ${r.url()}`); });
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  await page.goto('/heliumhigh/');
  await page.addScriptTag({ path: lib('multiplayer.js') });
  await page.addScriptTag({ path: lib('pretend.js') });
  await page.evaluate(() => {
    const net = window.net = window.pretend({ players: 2, seed: 2, delay: [30, 50], lose: 0, nicknames: ['Ada', 'Bo'] });
    window.Shed = net.player(0).shed;
    let then = performance.now();
    setInterval(() => {
      const now = performance.now();
      net.tick(Math.min(100, now - then));
      then = now;
    }, 8);
    // The friend flies by holding a steady height.
    window.join = () => {
      const friend = window.friend = Duet.create({ shed: net.player(1).shed, flyer: 'jellyfish' });
      friend.open();
      let last = performance.now(), owed = 0;
      window.hold = 0;
      setInterval(() => {
        const now = performance.now();
        owed = Math.min(6, owed + (now - last) / (1000 / 60));
        last = now;
        for (; owed >= 1; owed--) {
          const g = friend.view(), p = g && g.players[friend.status().seat];
          const y = p ? Math.max(-1, Math.min(1, (330 - p.y - p.vy * 0.45) / 35)) : 0;
          friend.step({ x: 0, y: window.hold || y, burp: !!p && p.buoyancy > 0.85 });
        }
      }, 16);
    };
    // As the page's own load would have, had the server added the library.
    document.getElementById('friendsBtn').hidden = false;
  });
  return errors;
}

// Hold our own flyer at about a middle height, as well as keys pressed from outside can.
async function steer(page) {
  const low = await page.evaluate(() => { const p = window.friend.view().players[0]; return p.y + p.vy * 0.8 > 380; });
  await page.keyboard[low ? 'down' : 'up']('ArrowUp');
}

test('two friends can fly a match in one sky', async ({ page }, testInfo) => {
  test.setTimeout(300_000);
  const errors = await table(page);
  await shot(page, testInfo, '1-start');
  await page.getByRole('button', { name: 'Play with a friend' }).click();
  // The pretend network presses the lobby's buttons itself, so the lobby is the library's own tests' to show.
  await expect(page.locator('#startPanel')).toBeHidden();
  await page.evaluate(() => window.join());
  await expect(page.locator('#quit')).toBeVisible({ timeout: 15_000 });
  await page.waitForTimeout(1200);
  await shot(page, testInfo, '3-countdown');
  // Keep our own flyer in the air while the pictures are taken.
  await page.waitForTimeout(2000);
  for (let i = 0; i < 20; i++) {
    await steer(page);
    await page.waitForTimeout(100);
  }
  await shot(page, testInfo, '4-round');
  await page.evaluate(() => window.net.drop(1));
  await page.waitForTimeout(1500);
  await shot(page, testInfo, '2-waiting');
  await page.evaluate(() => window.net.back(1));
  // The friend steers for the ground: they are out, and we have won the round.
  await page.evaluate(() => { window.hold = 1; });
  await expect.poll(async () => {
    await steer(page);
    return page.evaluate(() => window.friend.view().mode);
  }, { timeout: 60_000, intervals: [100] }).not.toBe('playing');
  await page.keyboard.up('ArrowUp');
  await page.waitForTimeout(600);
  await shot(page, testInfo, '5-winner');
  // Then we come down ourselves in the next round, to see being out from the inside.
  await expect.poll(() => page.evaluate(() => window.friend.status().round), { timeout: 30_000 }).toBe(2);
  await page.evaluate(() => { window.hold = 0; });
  await page.keyboard.down('ArrowDown');
  await expect.poll(() => page.evaluate(() => window.friend.view().mode), { timeout: 60_000, intervals: [50] }).toBe('won');
  await page.keyboard.up('ArrowDown');
  await page.waitForTimeout(500);
  await shot(page, testInfo, '6-out');
  // And on to the end of the match, coming down each time. Who wins depends on the birds.
  await page.evaluate(() => { window.hold = 0; });
  await expect.poll(async () => {
    await page.keyboard.down('ArrowDown');
    return page.locator('#duelPanel').isVisible();
  }, { timeout: 150_000, intervals: [500] }).toBe(true);
  await page.keyboard.up('ArrowDown');
  await expect(page.locator('#duelTitle')).toHaveText(/stayed up!|draw/);
  await shot(page, testInfo, '7-end');
  await page.getByRole('button', { name: 'Play again' }).click();
  await expect(page.locator('#duelNote')).toHaveText('Waiting for Bo…');
  await page.evaluate(() => window.friend.again());
  await expect(page.locator('#duelPanel')).toBeHidden({ timeout: 10_000 });
  // Leaving goes back to the start.
  await page.locator('#quit').click();
  await page.getByRole('button', { name: 'Leave', exact: true }).click();
  await expect(page.locator('#startPanel')).toBeVisible();
  expect(errors).toEqual([]);
});
