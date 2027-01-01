'use strict';
// Friends (GS52) with the real web server, database and multiplayer service: two accounts making a
// link and both saying yes, two becoming friends by a game, and a parent looking after a child's
// list. Needs E2E_DATABASE_URL.
const { test, expect } = require('@playwright/test');
const { together, shoot } = require('../friends');

const password = 'purple kettle on the third';
const sizes = [['desktop', 1280, 800], ['phone', 390, 844]];

test.describe('friends', () => {
  const room = together(test, expect, 10, ['feature.friends']);
  test.describe.configure({ mode: 'serial' });

  const friends = page => page.locator('.friend');
  const named = (page, name) => page.locator('.friend', { has: page.locator('.name', { hasText: name }) });

  const makeLink = async page => {
    await page.goto('/friends');
    await page.getByRole('button', { name: 'Make a link' }).click();
    const link = await page.locator('.secret').textContent();
    expect(link).toContain('/friends/#add=');
    return link;
  };
  const remove = async (page, name, how = 'Remove') => {
    await page.goto('/friends');
    await named(page, name).locator('summary').click();
    await named(page, name).getByRole('button', { name: how, exact: true }).click();
    await expect(page.getByRole('status')).toHaveText('Removed.');
  };

  test('two people make friends by a link, and one removes the other', async ({ browser }) => {
    test.setTimeout(90_000);
    const ada = await room.signedIn(browser, 'Ada');
    const bo = await room.signedIn(browser, 'Bo');
    await ada.getByRole('link', { name: 'See your friends' }).click();
    await expect(ada.getByText('Nobody is on your list yet.')).toBeVisible();
    await shoot(ada, 'friends-none', sizes);

    const link = await makeLink(ada);
    await shoot(ada, 'friends-link', sizes);
    await bo.goto(link);
    await expect(bo.getByRole('heading', { name: 'Be friends with Ada?' })).toBeVisible();
    expect(new URL(bo.url()).hash).toBe('');
    await shoot(bo, 'friends-open', sizes);
    await bo.getByRole('button', { name: 'Yes' }).click();
    await expect(bo.getByRole('status')).toContainText('We\'ve asked them');
    await expect(friends(bo)).toHaveCount(0);

    await ada.goto('/friends');
    await expect(named(ada, 'Bo')).toContainText('New');
    await shoot(ada, 'friends-asked', sizes);
    await ada.getByRole('button', { name: 'Yes' }).click();
    await expect(ada.getByRole('status')).toHaveText('You\'re friends now.');
    await expect(named(ada, 'Bo')).toBeVisible();
    await bo.goto('/friends');
    await expect(named(bo, 'Ada')).toBeVisible();
    await named(bo, 'Ada').locator('summary').click();
    await shoot(bo, 'friends-list', sizes);

    // Somebody else opening a used link is told only that it doesn't work.
    const cy = await room.signedIn(browser, 'Cy');
    await cy.goto(link);
    await expect(cy.getByRole('alert')).toHaveText('That link doesn\'t work any more.');

    await remove(bo, 'Ada');
    await expect(friends(bo)).toHaveCount(0);
    await ada.goto('/friends');
    await expect(friends(ada)).toHaveCount(0);
    for (const page of [ada, bo, cy]) expect(page.problems).toEqual([]);
  });

  test('being let into a game makes friends, and both are told first', async ({ browser }) => {
    test.setTimeout(90_000);
    const dot = await room.signedIn(browser, 'Dot');
    const eli = await room.signedIn(browser, 'Eli');
    await dot.goto('/shedgolf/');
    await dot.getByRole('button', { name: /^Play (with|together)/ }).click();
    await dot.getByRole('button', { name: 'Make a game' }).click();
    const link = await dot.getByRole('textbox', { name: 'Link to your game' }).inputValue();

    await eli.goto(link);
    await expect(eli.getByText('If they let you in, you’ll be friends')).toBeVisible();
    await shoot(eli, 'lobby-join', sizes);
    await eli.getByRole('button', { name: 'Join and be friends' }).click();
    await expect(dot.getByText('Letting Eli in makes you friends.', { exact: true })).toBeVisible();
    await shoot(dot, 'lobby-maker', sizes);
    // Leaving the page before the server has answered would drop the letting in.
    const letIn = dot.waitForResponse(r => r.url().endsWith('/let-in'));
    await dot.getByRole('button', { name: 'Let Eli in' }).click();
    await letIn;

    await dot.goto('/friends');
    await expect(named(dot, 'Eli')).toBeVisible();
    await eli.goto('/friends');
    await expect(named(eli, 'Dot')).toBeVisible();
    for (const page of [dot, eli]) expect(page.problems).toEqual([]);
  });

  test('a parent sees a child\'s friends, and takes one away', async ({ browser }) => {
    test.setTimeout(120_000);
    const mum = await room.signedIn(browser, 'Fen');
    const gus = await room.signedIn(browser, 'Gus');
    const username = `newt-${`${Date.now()}`.slice(-9)}`;
    await mum.goto('/family');
    await mum.getByLabel('Their nickname').fill('Newt');
    await mum.getByLabel('A username for signing in').fill(username);
    await mum.getByLabel('Your own password').first().fill(password);
    await mum.getByLabel('I am 18 or over').check();
    await mum.getByRole('button', { name: 'Make the login' }).click();
    const words = await mum.locator('.secret').last().textContent();

    const newt = await (await browser.newContext({ baseURL: new URL(mum.url()).origin })).newPage();
    newt.problems = [];
    newt.on('pageerror', e => newt.problems.push(e.message));
    await newt.goto('/sign-in');
    await newt.getByLabel('Email address or username').fill(username);
    await newt.getByLabel('Password or secret words').fill(words.replaceAll('-', ' '));
    await newt.getByRole('button', { name: 'Sign in' }).click();
    await newt.goto('/friends');
    await expect(newt.getByText('Ask your grown-up if you\'d like to have friends too.')).toBeVisible();
    await expect(named(newt, 'Fen')).toContainText('Family');
    await expect(newt.getByRole('button', { name: 'Make a link' })).toHaveCount(0);
    await shoot(newt, 'friends-child-family-only', sizes);

    await mum.goto('/family');
    await mum.locator('summary', { hasText: 'Playing with friends' }).click();
    await expect(mum.getByText('Allowing friends also lets your child keep them on a list')).toBeVisible();
    await mum.locator('details[open]').getByLabel('Your own password').fill(password);
    await shoot(mum, 'family-switch', sizes);
    await mum.getByRole('button', { name: 'Allow playing with friends' }).click();
    await expect(mum.getByRole('status')).toBeVisible();

    const link = await makeLink(newt);
    await gus.goto(link);
    await gus.getByRole('button', { name: 'Yes' }).click();
    await newt.goto('/friends');
    await newt.getByRole('button', { name: 'Yes' }).click();
    await expect(named(newt, 'Gus')).toBeVisible();
    await shoot(newt, 'friends-child', sizes);
    await newt.goto('/account');
    await expect(newt.getByText('See who is on your friends list, and take somebody off it')).toBeVisible();
    await shoot(newt, 'account-child', sizes);

    await mum.goto('/family');
    await mum.locator('summary', { hasText: 'Their friends' }).click();
    await expect(mum.locator('details[open]')).toContainText('Gus');
    await shoot(mum, 'family-friends', sizes);
    await mum.locator('details[open]').getByRole('button', { name: 'Remove' }).click();
    await expect(mum.getByRole('status')).toBeVisible();
    await newt.goto('/friends');
    await expect(named(newt, 'Gus')).toHaveCount(0);
    await gus.goto('/friends');
    await expect(friends(gus)).toHaveCount(0);
    await mum.goto('/account');
    await shoot(mum, 'account', sizes);
    for (const page of [mum, gus, newt]) expect(page.problems).toEqual([]);
  });
});
