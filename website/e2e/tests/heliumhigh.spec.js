'use strict';
const { test, expect } = require('@playwright/test');

const flyer = (page, name) => page.getByRole('radio', { name });
const playing = page => expect(page.locator('#startPanel')).toBeHidden();

test.beforeEach(async ({ page }) => {
  const problems = [];
  page.on('pageerror', e => problems.push(e.message));
  page.problems = problems;
  await page.goto('/heliumhigh/');
});

test.afterEach(async ({ page }) => expect(page.problems).toEqual([]));

test('the puffer is chosen until another flyer is picked, and the choice is remembered', async ({ page }) => {
  await expect(flyer(page, /Puff the/)).toBeChecked();
  await flyer(page, /Clover/).click();
  await expect(page.getByText('Good: Floats well, mighty burps')).toBeVisible();
  await expect(page.getByText('Bad: Big and slow to steer')).toBeVisible();
  await page.reload();
  await expect(flyer(page, /Clover/)).toBeChecked();
  await page.keyboard.press('Space');
  await playing(page);
});

test('the keyboard picks a flyer and the start key plays it', async ({ page }) => {
  await page.keyboard.press('ArrowRight');
  await expect(flyer(page, /Bramble/)).toBeChecked();
  await page.keyboard.press('4');
  await expect(flyer(page, /Mallow/)).toBeChecked();
  await flyer(page, /Mallow/).focus();
  await page.keyboard.press('ArrowLeft');
  await expect(flyer(page, /Clover/)).toBeFocused();
  await page.keyboard.press('Enter');
  await playing(page);
});

test('a tap picks without starting, and Play fits on the screen', async ({ page, isMobile }) => {
  if (isMobile) await flyer(page, /Bramble/).tap();
  else await flyer(page, /Bramble/).click();
  await expect(flyer(page, /Bramble/)).toBeChecked();
  await expect(page.locator('#startPanel')).toBeVisible();
  const size = page.viewportSize();
  for (const view of [size, { width: size.height, height: size.width }]) {
    await page.setViewportSize(view);
    await expect(page.getByRole('button', { name: 'Play' })).toBeInViewport({ ratio: 1 });
    await expect(flyer(page, /Mallow/)).toBeInViewport({ ratio: 1 });
  }
});

test('each flyer keeps its own best, and the old best is the puffer\'s', async ({ page }) => {
  test.slow();
  await page.evaluate(() => {
    localStorage.setItem('heliumhigh.best', '99999');
    localStorage.setItem('heliumhigh.best.cow', '77777');
  });
  await page.reload();
  const best = page.locator('#overBest');
  for (const [name, score] of [[/Puff the/, '99999'], [/Clover/, '77777']]) {
    await flyer(page, name).click();
    await page.getByRole('button', { name: 'Play' }).click();
    await page.keyboard.down('ArrowDown'); // dive: the quickest way to end a run
    await expect(best).toBeVisible({ timeout: 45000 });
    await page.keyboard.up('ArrowDown');
    await expect(best).toHaveText(score);
    await page.getByRole('button', { name: 'Change flyer' }).click();
  }
});

test('it still plays when storage is blocked', async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(window, 'localStorage', { get() { throw new Error('blocked'); } }));
  await page.reload();
  await flyer(page, /Mallow/).click();
  await expect(flyer(page, /Mallow/)).toBeChecked();
  await page.keyboard.press('Space');
  await playing(page);
});
