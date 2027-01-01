'use strict';
// Asking a friend to play (GS53) with the real web server, database and multiplayer service: asked
// from the lobby, the strip on the shelf and inside another game, Not now and Join. Needs
// E2E_DATABASE_URL.
const { test, expect } = require('@playwright/test');
const { together } = require('../friends');

test.describe('invitations', () => {
  const room = together(test, expect, 20, ['feature.friends']);

  test('a friend is asked from the lobby, says not now, and then joins', async ({ browser }) => {
    test.setTimeout(90_000);
    const ada = await room.signedIn(browser, 'Ada');
    const bo = await room.signedIn(browser, 'Bo');

    await ada.goto('/friends');
    await ada.getByRole('button', { name: 'Make a link' }).click();
    await bo.goto(await ada.locator('.secret').textContent());
    await bo.getByRole('button', { name: 'Yes' }).click();
    await expect(bo.getByRole('status')).toContainText('We\'ve asked them');
    await ada.goto('/friends');
    await ada.getByRole('button', { name: 'Yes' }).click();
    await expect(ada.getByRole('status')).toHaveText('You\'re friends now.');

    await bo.goto('/');
    await ada.goto('/shedgolf/');
    await ada.getByRole('button', { name: /^Play (with|together)/ }).click();
    await ada.getByRole('button', { name: 'Make a game' }).click();
    const tick = ada.getByRole('checkbox', { name: 'Bo' });
    const askThem = ada.getByRole('button', { name: 'Ask them' });
    const weAsked = ada.getByText('We’ve asked Bo.');
    await tick.check();
    await askThem.click();
    await expect(weAsked).toBeVisible();
    await expect(tick).not.toBeChecked();

    // The strip asks again when the page comes back into view, so the test needn't wait.
    const strip = bo.locator('[data-shed-invitation]');
    const look = () => expect.poll(async () => {
      await bo.evaluate(() => dispatchEvent(new Event('visibilitychange')));
      return strip.count();
    }).toBe(1);
    await look();
    await expect(strip.getByRole('status')).toHaveText('Ada wants to play Shed Golf.');
    const before = await ada.getByRole('dialog', { name: 'Waiting for your friends' }).innerText();
    await strip.getByRole('button', { name: 'Not now' }).click();
    await expect(strip).toHaveCount(0);
    expect(await ada.getByRole('dialog', { name: 'Waiting for your friends' }).innerText(), 'the asker is told nothing').toBe(before);

    await tick.check();
    await askThem.click();
    await expect(tick).not.toBeChecked();
    await bo.goto('/heliumhigh/');
    await look();
    await expect(strip.getByRole('status')).toHaveText('Ada wants to play Shed Golf.');
    // Joining from the same game's page changes only what is after the #, and must still load the room.
    await bo.goto('/shedgolf/');
    await look();
    await strip.getByRole('button', { name: 'Join' }).click();
    await expect(strip.getByRole('status')).toHaveText('Leave this game?');
    await strip.getByRole('button', { name: 'Leave and join' }).click();
    await expect(bo).toHaveURL(/\/shedgolf\//);
    // Seated at once, with nothing more to press: both are there, so the game starts.
    for (const page of [ada, bo]) await expect(page.getByRole('dialog', { name: 'Waiting for your friends' })).toHaveCount(0);
    await expect(bo.getByRole('button', { name: 'Ask to join' })).toHaveCount(0);
    for (const page of [ada, bo]) expect(page.problems).toEqual([]);
  });
});
