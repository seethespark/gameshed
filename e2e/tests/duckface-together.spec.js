'use strict';
// Duck Face with friends (duckface/SPEC.md §8): the real game, each player in a browser of their own,
// through the real web server and the real multiplayer service. SHOTS=folder also saves pictures.
const { test, expect } = require('@playwright/test');
const { together, shoot } = require('../friends');

const state = page => page.evaluate(() => duckface.together());

/* Lays a plain side-on duck from the pile, then fiddles until the judge likes it enough. */
const makeDuck = page => page.evaluate(() => {
  const p = duckface.peek(), set = p.items.map(i => i.scrap), r = Scraps.rng(5);
  const box = s => ({ l: Math.min(...s.points.map(q => q[0])), r: Math.max(...s.points.map(q => q[0])), t: Math.min(...s.points.map(q => q[1])), b: Math.max(...s.points.map(q => q[1])) });
  const by = role => set.find(s => s.role === role);
  const body = by('body'), head = by('head'), beak = by('beak'), eye = by('eye');
  const B = box(body), H = box(head), K = box(beak);
  let best = null, score = -1;
  for (const flip of [false, true]) {
    for (const hx of [0.55, 0.8]) {
      for (const lift of [0.2, 0.45]) {
        const x = 265 + B.r * hx, y = 375 + B.t - H.b * (lift * 2 - 0.3);
        const t = [
          { scrap: body, x: 265, y: 375, angle: 0, flipped: flip },
          { scrap: head, x, y, angle: 0, flipped: false },
          { scrap: beak, x: x + H.r * 0.9 - K.l * 0.75, y: y + H.b * 0.15, angle: 0.1, flipped: false },
          { scrap: eye, x: x + H.r * 0.25, y: y + H.t * 0.3, angle: 0, flipped: false },
        ];
        const d = Judge.look(t).duck;
        if (d > score) { best = t; score = d; }
      }
    }
  }
  for (let i = 0; i < 1500 && score < 0.93; i++) {
    const n = Math.floor(r() * 4), it = { ...best[n] };
    it.x += (r() - 0.5) * 40; it.y += (r() - 0.5) * 40; it.angle += (r() - 0.5) * 0.5;
    const next = best.slice(); next[n] = it;
    const d = Judge.look(next).duck;
    if (d > score) { best = next; score = d; }
  }
  duckface.arrange(best);
  return score;
});

test.describe('Duck Face with friends', () => {
  const room = together(test, expect, 6);

  test('the same pile, a first duck, a card and a second round; nothing about any scrap is sent', async ({ browser }) => {
    test.setTimeout(240_000);
    const { pages: [sam, bo], code } = await room.gather(browser, '/duckface/', ['Otter', 'Heron']);
    for (const page of [sam, bo]) await expect.poll(async () => (await state(page))?.game.round, { timeout: 20_000 }).toBe(1);
    const piles = await Promise.all([sam, bo].map(p => p.evaluate(() => duckface.peek().items.map(i => i.scrap))));
    expect(piles[0].map(s => [s.id, s.colour])).toEqual(piles[1].map(s => [s.id, s.colour]));
    await expect(sam.locator('#mates')).toContainText('Heron');

    // Bo leaves a muddle on the mat; Sam makes a duck.
    await bo.evaluate(() => duckface.arrange(duckface.peek().items.slice(0, 3).map((i, n) => ({ scrap: i.scrap, x: 80 + n * 210, y: 90, angle: 1, flipped: false }))));
    await sam.waitForTimeout(1500);
    await shoot(sam, 'duck-1-playing');
    expect(await makeDuck(sam)).toBeGreaterThan(0.75);
    await expect(sam.locator('#waitingText')).toContainText('Still making: Heron.', { timeout: 20_000 });
    await expect(bo.locator('#sayText')).toContainText('Otter', { timeout: 10_000 });
    expect((await state(bo)).left).toBeLessThanOrEqual(20);
    await shoot(bo, 'duck-2-friend-first');
    await shoot(sam, 'duck-3-waiting');
    await sam.getByRole('button', { name: 'Quack!' }).click();
    await expect(bo.locator('#live2')).toContainText('Otter quacked!');

    // The bell: a card for both, then the next round by itself.
    for (const page of [sam, bo]) await expect(page.getByRole('heading', { name: 'Round 1 done' })).toBeVisible({ timeout: 40_000 });
    await expect(bo.locator('#cardLine')).toHaveText('First duck: Otter.');
    await expect(sam.locator('#cardDuck')).toBeVisible();
    await expect(bo.locator('#cardDuck')).toBeHidden();
    await shoot(sam, 'duck-4-card');
    for (const page of [sam, bo]) await expect.poll(async () => (await state(page)).game.round, { timeout: 20_000 }).toBe(2);
    await expect(sam.locator('#card')).toBeHidden();

    // Opened again in mid-round: the same pile and much the same clock.
    await bo.goto('/duckface/');
    await bo.getByRole('button', { name: 'Play with friends' }).click();
    await bo.getByRole('button', { name: 'Game with Otter' }).click();
    await expect.poll(async () => (await state(bo))?.game.round, { timeout: 20_000 }).toBe(2);
    await expect.poll(async () => Math.abs((await state(bo)).left - (await state(sam)).left), { timeout: 10_000 }).toBeLessThanOrEqual(2);

    // Every message to the service was short, and held a kind and the round: nowhere for a place.
    // Byte 0 is the type: 2 is an action (an id, then ours), 3 is a cast (ours).
    const mine = [sam, bo].flatMap(p => p.sent).filter(f => [2, 3].includes(f[0] >> 4));
    expect(mine.length).toBeGreaterThan(10);
    for (const f of mine) {
      const own = f.subarray(f[0] >> 4 === 2 ? 2 : 1); // the ids here are under 128, so one byte
      expect([1, 2, 3, 6, 7]).toContain(own[0]);
      expect(own.length).toBeLessThanOrEqual(own[0] === 1 ? 8 : 4);
    }

    // Leaving asks first.
    await bo.getByRole('button', { name: 'Leave the game' }).click();
    await bo.getByRole('button', { name: 'Yes, leave the game' }).click();
    await expect(bo.getByRole('button', { name: 'Play', exact: true })).toBeVisible();
    await expect(sam.getByRole('heading', { name: 'Everyone else has gone' })).toBeVisible({ timeout: 20_000 });
    await shoot(sam, 'duck-5-alone');

    expect([...sam.problems, ...bo.problems]).toEqual([]);
    for (const text of [room.log.web, room.log.service]) {
      expect(text).not.toContain(code);
      expect(text).not.toMatch(/Otter|Heron/);
    }
    for (const page of [sam, bo]) await page.context().close();
  });

  test('pictures of four', async ({ browser }) => {
    test.skip(!process.env.SHOTS, 'SHOTS is not set');
    test.setTimeout(600_000);
    const phone = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };
    const { pages } = await room.gather(browser, '/duckface/', ['Otter', 'Heron', 'Marmalade12', 'Vole'], [phone]);
    const [me, ...rest] = pages;
    await expect.poll(async () => (await state(me))?.game.round, { timeout: 20_000 }).toBe(1);
    await me.waitForTimeout(1500);
    const sizes = [['phone', 390, 844], ['side', 844, 390], ['desktop', 1280, 800]];
    await shoot(me, 'duck-6-four', sizes);
    for (const p of rest) await makeDuck(p);
    await me.waitForTimeout(2500);
    await makeDuck(me);
    await expect(me.getByRole('heading', { name: 'Round 1 done' })).toBeVisible({ timeout: 40_000 });
    await shoot(me, 'duck-7-four-card', sizes);
    for (let n = 2; n <= 5; n++) {
      // an order may refuse the test's plain duck ("exactly three scraps"), and then the whole clock runs
      for (const p of pages) await expect.poll(async () => (await state(p)).game.round, { timeout: 150_000 }).toBe(n);
      await me.waitForTimeout(1200);
      if (n === 3) await shoot(me, 'duck-8-order', sizes);
      for (const p of n === 5 ? [rest[0]] : pages) await makeDuck(p);
      if (n === 5) await me.evaluate(() => duckface.hasten(0));
      await me.waitForTimeout(3000);
    }
    await expect(me.locator('#bMatch')).toBeVisible({ timeout: 100_000 });
    await shoot(me, 'duck-9-over', sizes);
    for (const p of pages) await p.context().close();
  });
});
