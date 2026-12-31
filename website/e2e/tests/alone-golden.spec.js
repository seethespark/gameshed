'use strict';
// Duck Face and Moth to a Flame, opened from disk and played alone with a clock and dice of the
// test's own, must show exactly what they did before playing together was added. The traces in
// ../golden were recorded from the pages as they were. GOLDEN=record records again, only after a
// change to the solo game that is meant.
const fs = require('fs');
const path = require('path');
const { pathToFileURL } = require('url');
const { test, expect } = require('@playwright/test');

const root = path.join(__dirname, '..', '..', 'games');

// The page's clock and dice. frames(n) draws n frames, a sixtieth of a second apart.
function steady() {
  let now = 1000, seed = 7, queue = [], timers = [];
  Date.now = () => 1700000000000 + now;
  performance.now = () => now;
  Math.random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  window.requestAnimationFrame = f => queue.push(f);
  window.setTimeout = (f, ms) => timers.push([now + (ms || 0), f]);
  window.frames_ = n => {
    for (let i = 0; i < n; i++) {
      now += 1000 / 60;
      const due = timers.filter(t => t[0] <= now);
      timers = timers.filter(t => t[0] > now);
      due.forEach(t => t[1]());
      queue.splice(0).forEach(f => f(now));
    }
  };
}

async function open(browser, game) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, reducedMotion: 'reduce' });
  const page = await context.newPage();
  await page.addInitScript(steady);
  const problems = [];
  page.on('pageerror', e => problems.push(e.message));
  await page.goto(pathToFileURL(path.join(root, game, 'index.html')).href);
  return { context, page, problems };
}

function compare(name, trace) {
  const file = path.join(__dirname, '..', 'golden', name + '.json');
  const got = JSON.stringify(trace, null, 1) + '\n';
  if (process.env.GOLDEN === 'record') fs.writeFileSync(file, got);
  expect(JSON.parse(got)).toEqual(JSON.parse(fs.readFileSync(file, 'utf8')));
}

test.describe('played alone, from disk', () => {
  test.skip(({ isMobile }) => isMobile, 'once is enough');

  test('Duck Face', async ({ browser }) => {
    const { context, page, problems } = await open(browser, 'duckface');
    const trace = [];
    const note = async what => trace.push(await page.evaluate(what => {
      const p = duckface.peek();
      const r = x => Math.round(x * 100) / 100;
      return {
        what, screen: p.screen, round: p.round, time: r(p.timeLeft || 0), score: p.score, needle: r(p.needle), said: p.said, order: p.order,
        items: p.items.map(i => [i.id, i.on, r(i.x), r(i.y), r(i.angle), i.flipped]),
        shown: [...document.querySelectorAll('button, #time, #round, h1, h2, p, li, #slip')].filter(e => e.offsetParent).map(e => e.textContent.trim()),
      };
    }, what));
    const frames = n => page.evaluate(x => frames_(x), n);
    await frames(5);
    await note('front page');
    await page.click('#bPlay');
    await frames(90);
    await note('dealt');
    // drag three scraps onto the mat, turn and flip one
    for (let i = 0; i < 3; i++) {
      const { from, to } = await page.evaluate(i => {
        const p = duckface.peek(), it = p.items[p.items.length - 1 - i];
        return { from: [it.px, it.py], to: [p.mat.x + p.mat.s * (0.3 + 0.2 * i), p.mat.y + p.mat.s * 0.5] };
      }, i);
      await page.mouse.move(from[0], from[1]);
      await page.mouse.down();
      await page.mouse.move(to[0], to[1], { steps: 4 });
      await page.mouse.up();
      await frames(40);
      await page.keyboard.press('e');
      await page.keyboard.press('f');
      await frames(20);
      await note('placed ' + i);
    }
    await page.keyboard.press('Escape');
    await frames(120);
    await note('paused');
    await page.click('#bResume');
    await page.evaluate(() => duckface.hasten(2));
    await frames(360);
    await note('time up');
    await page.click('#bJust2');
    await frames(120);
    await note('just ducks');
    expect(problems).toEqual([]);
    compare('duckface-alone', trace);
    await context.close();
  });

  test('Moth to a Flame', async ({ browser }) => {
    const { context, page, problems } = await open(browser, 'mothtoaflame');
    const trace = [];
    const frames = n => page.evaluate(x => frames_(x), n);
    const note = async what => trace.push(await page.evaluate(what => ({
      what,
      shown: [...document.querySelectorAll('button, #levelName, #stats, #tip, h1, h2, p, li, #stars')].filter(e => e.offsetParent).map(e => e.textContent.trim()),
      things: [...document.querySelectorAll('.obj')].map(b => [b.getAttribute('aria-label'), b.style.left, b.style.top, b.style.width]),
      saved: localStorage.getItem('mothtoaflame.progress'),
    }), what));
    const use = id => page.locator(`.obj[data-id="${id}"]`).dispatchEvent('pointerdown', { button: 0 });
    await frames(5);
    await note('front page');
    await page.click('#btnPlay');
    await frames(30);
    await note('level 1');
    await use('L0');
    await frames(315);
    await note('level 1 on');
    await use('L0');
    await frames(600);
    await note('level 1 won');
    await page.click('#btnNext');
    await frames(30);
    await use('L1');
    await frames(400);
    await note('level 2 singed or flying');
    await page.click('#btnRestart');
    await page.click('#btnLevels');
    await frames(30);
    await note('rooms');
    expect(problems).toEqual([]);
    compare('mothtoaflame-alone', trace);
    await context.close();
  });
});
