'use strict';
const { test, expect } = require('@playwright/test');

const today = () => new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/London' }).format(new Date());
const todayButton = page => page.getByRole('button', { name: /^Today's sky/ });
const stored = page => page.evaluate(() => localStorage.getItem('heliumhigh.today'));

async function dive(page) {
  await page.keyboard.down('ArrowDown');
  await expect(page.locator('#overPanel')).toBeVisible({ timeout: 45000 });
  await page.keyboard.up('ArrowDown');
}

test.beforeEach(async ({ page }) => {
  page.problems = [];
  page.on('pageerror', e => page.problems.push(e.message));
  await page.goto('/heliumhigh/');
});
test.afterEach(async ({ page }) => expect(page.problems).toEqual([]));

test('today\'s sky keeps its own best, only for today, and copies one line', async ({ context, page }) => {
  test.slow();
  await context.grantPermissions(['clipboard-read', 'clipboard-write']); // to read it back
  await expect(todayButton(page)).toHaveText('Today\'s sky ');
  await todayButton(page).click();
  await dive(page);
  await expect(page.locator('#overNote')).toContainText('Today\'s sky');
  const score = await page.locator('#overScore').textContent();
  expect(await stored(page)).toBe(`${today()} ${score}`);
  // The ordinary best is left alone.
  expect(await page.evaluate(() => localStorage.getItem('heliumhigh.best'))).toBeNull();

  await page.getByRole('button', { name: 'Copy result' }).click();
  await expect(page.getByRole('button', { name: 'Copied' })).toBeVisible();
  const line = await page.evaluate(() => navigator.clipboard.readText());
  expect(line).toMatch(new RegExp(`^Helium High, the sky of \\d{1,2} \\w+: ${score} with Puff$`));

  await page.getByRole('button', { name: 'Restart' }).click();
  await dive(page);
  await expect(page.locator('#overNote')).toContainText('Today\'s sky');
  await page.getByRole('button', { name: 'Change flyer' }).click();
  await expect(todayButton(page)).toContainText('best');

  // The ordinary game is still the ordinary game.
  await page.getByRole('button', { name: 'Play' }).click();
  await dive(page);
  await expect(page.locator('#overNote')).not.toContainText('Today');
  await expect(page.getByRole('button', { name: 'Copy result' })).toBeHidden();
});

test('an earlier day\'s best is dropped', async ({ page }) => {
  await page.evaluate(() => localStorage.setItem('heliumhigh.today', '2020-01-01 999'));
  await page.reload();
  await expect(todayButton(page)).toHaveText('Today\'s sky ');
  expect(await stored(page)).toBeNull();
});

test('the whole screen steers, and both buttons fit however the phone is held', async ({ page, isMobile }) => {
  const size = page.viewportSize();
  for (const view of [size, { width: size.height, height: size.width }, { width: 667, height: 340 }]) {
    await page.setViewportSize(view);
    await expect(page.getByRole('button', { name: 'Play' })).toBeInViewport({ ratio: 1 });
    await expect(todayButton(page)).toBeInViewport({ ratio: 1 });
  }
  if (!isMobile) return;
  // Held sideways, today's narrower picture has bars at the sides, where thumbs are.
  await page.setViewportSize({ width: 844, height: 390 });
  await todayButton(page).tap();
  const box = await page.locator('#game').boundingBox();
  expect(box.x).toBeGreaterThan(100);
  // A thumb put down in a bar gets a joystick there, so it steers from there too.
  const touch = await page.context().newCDPSession(page);
  const finger = (type, x, y) => touch.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] });
  await finger('touchStart', 60, 300);
  await finger('touchMove', 90, 280);
  const ring = page.locator('#stick');
  await expect(ring).toBeVisible();
  expect((await ring.boundingBox()).x).toBeLessThan(box.x);
  await finger('touchEnd');
  await expect(ring).toBeHidden();
});
