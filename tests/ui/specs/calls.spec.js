const { test, expect } = require('@playwright/test');
const { login, watchErrors, axeViolations, addCallRecords } = require('./helpers');

const DAY = 86400000;

test('the dashboard tiles open the matching calls', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  addCallRecords([
    { direction: 'inbound', from: '0301234567', fromName: 'Missed Miller', to: '101', result: 'no_answer' },
    { direction: 'inbound', from: '0307654321', fromName: 'Answered Adams', to: '101', result: 'answered', seconds: 75 },
    { direction: 'inbound', from: '0900111222', fromName: 'Blocked Bob', to: '101', result: 'blocked' },
    { direction: 'inbound', from: '0305550000', fromName: 'Old Olsen', to: '101', result: 'no_answer', at: Date.now() - 3 * DAY },
    { direction: 'outbound', from: '101', fromName: 'Anna', to: '0401112233', result: 'busy' },
  ]);
  await page.goto('/#/calls');
  await page.goto('/#/dashboard');
  await expect(page.locator('#db-recent')).toContainText('Missed Miller');

  const missed = page.locator('#db-stats a[href="#/calls/missed/1"]');
  await expect(missed.locator('.n')).toHaveText('1');
  await missed.click();
  await expect(page).toHaveURL(/#\/calls\/missed\/1$/);
  await expect(page.locator('#cl-table tbody tr')).toHaveCount(1);
  await expect(page.locator('#cl-table')).toContainText('Missed Miller');
  expect(await axeViolations(page)).toEqual([]);

  await page.selectOption('#cl-days', '7');
  await expect(page.locator('#cl-table tbody tr')).toHaveCount(2);
  await expect(page.locator('#cl-table')).toContainText('Old Olsen');

  await page.goto('/#/dashboard');
  await page.locator('#db-stats a[href="#/calls/all/1"]').click();
  await expect(page.locator('#cl-table tbody tr')).toHaveCount(4);
  await page.goto('/#/dashboard');
  await page.locator('#db-stats a[href^="#/calls/active"]').click();
  await expect(page.locator('#cl-views .active')).toHaveAttribute('href', /active/);
  await expect(page.locator('#cl-table .empty')).toBeVisible();
  expect(errors).toEqual([]);
});

test('search the calls, the address keeps the filter', async ({ page }) => {
  await login(page);
  await page.goto('/#/calls');
  await page.fill('#cl-q', '030 123-45');
  await expect(page.locator('#cl-table tbody tr')).toHaveCount(1);
  await expect(page.locator('#cl-q')).toBeFocused();
  await page.reload();
  await expect(page.locator('#cl-q')).toHaveValue('030 123-45');
  await expect(page.locator('#cl-table tbody tr')).toHaveCount(1);
  await page.locator('#cl-views a[href*="/outbound/"]').click();
  await expect(page.locator('#cl-table .empty')).toBeVisible();
  await expect(page.locator('#cl-q')).toHaveValue('030 123-45');
});
