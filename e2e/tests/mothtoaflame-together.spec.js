'use strict';
// Moth to a Flame for two (mothtoaflame/SPEC.md §8): the real game, each player in a browser of
// their own, through the real web server and the real multiplayer service. SHOTS=folder also saves
// pictures.
const { test, expect } = require('@playwright/test');
const { together, shoot } = require('../friends');

const thing = (page, id) => page.locator(`.obj[data-id="${id}"]`);
const press = (page, id) => thing(page, id).dispatchEvent('pointerdown', { button: 0 });
const label = (page, id) => thing(page, id).getAttribute('aria-label');

test.describe('Moth to a Flame for two', () => {
  const room = together(test, expect, 8);

  test('half the lights each, pointing, one hides, a room won, and one leaves', async ({ browser }) => {
    test.setTimeout(240_000);
    const phone = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };
    const { pages: [sam, bo], code } = await room.gather(browser, '/mothtoaflame/', ['Otter', 'Heron'], [{}, phone]);
    for (const page of [sam, bo]) await expect(page.locator('#levelName')).toHaveText('1. Your turn, my turn', { timeout: 20_000 });
    await expect(sam.locator('#stats')).toContainText('You are ▲ · Heron is ●');
    await expect(bo.locator('#stats')).toContainText('You are ● · Otter is ▲');
    await expect.poll(() => label(sam, 'L0')).toBe('Lamp 1, off, yours');
    await expect.poll(() => label(sam, 'L1')).toBe('Lamp 2, off, Heron’s. Point at it');
    await expect(sam.locator('#tip')).toContainText('Flit waits for the first tap.');
    await shoot(sam, 'moth-1-start');
    await shoot(bo, 'moth-2-start-guest', [['phone', 390, 844], ['side', 844, 390]]);

    // Pointing switches nothing, and rings on the friend's screen.
    await press(sam, 'L1');
    await expect(thing(bo, 'L1')).toHaveClass(/ping/);
    await expect(bo.locator('#tip')).toContainText('Otter is pointing at your lamp');
    expect(await label(bo, 'L1')).toContain(', off');
    await shoot(bo, 'moth-3-pointed', [['phone', 390, 844]]);

    // The guest's tap goes to the host and comes back as a lit lamp.
    await press(bo, 'L1');
    for (const page of [sam, bo]) await expect.poll(() => label(page, 'L1')).toContain(', on');
    await press(bo, 'L1');
    for (const page of [sam, bo]) await expect.poll(() => label(page, 'L1')).toContain(', off');

    // Started again by the guest, and the host is told.
    await bo.getByRole('button', { name: 'Restart level (R)' }).click();
    await expect(sam.locator('#tip')).toContainText('Heron started the room again.');

    // Flit is flying, and one hides: the house holds still and says so, then counts.
    await press(sam, 'L0');
    await expect.poll(() => label(bo, 'L0')).toContain(', on');
    await sam.waitForFunction(() => window.mothPair().t > 0.3);
    // One hides: the house holds still and says so, then counts.
    await bo.evaluate(() => { Object.defineProperty(document, 'hidden', { get: () => true, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); });
    await expect(sam.locator('#tip')).toContainText('Waiting for Heron. Flit is holding still.', { timeout: 10_000 });
    await shoot(sam, 'moth-5-waiting', [['desktop', 1280, 800], ['side', 844, 390]]);
    await bo.evaluate(() => { delete document.hidden; document.dispatchEvent(new Event('visibilitychange')); });
    await expect(sam.locator('#tip')).toContainText('Carrying on in', { timeout: 10_000 });
    await expect(sam.locator('#tip')).not.toContainText('Carrying on', { timeout: 10_000 });
    await shoot(sam, 'moth-4-flying', [['desktop', 1280, 800]]);

    // The room from the start again, and the proof's taps (test/duet.js) by the game's own clock.
    await sam.getByRole('button', { name: 'Restart level (R)' }).click();
    for (const page of [sam, bo]) await expect.poll(() => page.evaluate(() => window.mothPair().t)).toBe(0);
    const at = async (page, t, id) => {
      await page.waitForFunction(from => window.mothPair().t >= from, t, { polling: 'raf', timeout: 30_000 });
      await press(page, id);
    };
    await press(sam, 'L0');
    await at(bo, 0.4, 'L1');
    await at(sam, 0.75, 'L0');
    await at(bo, 6.6, 'L1');
    for (const page of [sam, bo]) await expect(page.getByRole('heading', { name: 'Out to the moon, together!' })).toBeVisible({ timeout: 40_000 });
    await shoot(bo, 'moth-6-won', [['phone', 390, 844], ['side', 844, 390]]);

    // Either may move on, and both go.
    await bo.getByRole('button', { name: 'Next' }).click();
    for (const page of [sam, bo]) await expect(page.locator('#levelName')).toHaveText('2. The doorman');
    await shoot(sam, 'moth-7-doorman');
    await sam.getByRole('button', { name: 'Level list (Escape)' }).click();
    await shoot(sam, 'moth-8-rooms');
    await sam.getByRole('button', { name: 'Room 10, The long gallery, together' }).click();
    for (const page of [sam, bo]) await expect(page.locator('#levelName')).toContainText('10.');
    await shoot(bo, 'moth-9-gallery', [['phone', 390, 844], ['side', 844, 390]]);
    await shoot(sam, 'moth-9-gallery-host');

    // Every message was short. Byte 0 is the type: 2 an action, 3 a cast.
    const sizes = [sam, bo].flatMap(p => p.sent).filter(f => [2, 3].includes(f[0] >> 4)).map(f => [f[0] >> 4, f.length]);
    expect(Math.max(...sizes.filter(x => x[0] === 2).map(x => x[1]))).toBeLessThanOrEqual(32);
    expect(Math.max(...sizes.filter(x => x[0] === 3).map(x => x[1]))).toBeLessThanOrEqual(64);

    await bo.getByRole('button', { name: 'Leave the game' }).click();
    await bo.getByRole('button', { name: 'Yes, leave the game' }).click();
    await expect(bo.getByRole('button', { name: 'Play', exact: true })).toBeVisible();
    await expect(sam.getByRole('heading', { name: 'Heron has left' })).toBeVisible({ timeout: 20_000 });
    await shoot(sam, 'moth-10-left');
    await sam.getByRole('button', { name: 'Back to the start' }).click();
    await expect(sam.getByRole('button', { name: 'Play', exact: true })).toBeVisible();
    // Playing together changed nothing of their own.
    expect(await sam.evaluate(() => JSON.parse(localStorage.getItem('mothtoaflame.progress')).open)).toBe(1);

    expect([...sam.problems, ...bo.problems]).toEqual([]);
    for (const text of [room.log.web, room.log.service]) {
      expect(text).not.toContain(code);
      expect(text).not.toMatch(/Otter|Heron/);
    }
    for (const page of [sam, bo]) await page.context().close();
  });
});
