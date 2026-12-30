const { test, expect } = require('@playwright/test');
const { login, watchErrors, axeViolations } = require('./helpers');

test('the API docs work offline and send requests', async ({ page, baseURL }) => {
  await login(page);
  const errors = watchErrors(page);
  const outside = [];
  page.on('request', (r) => { if (!r.url().startsWith(baseURL)) outside.push(r.url()); });
  await page.goto('/api/docs');
  await page.fill('#filter', 'live status');
  await page.click('#toc a[href="#list-extensions"]');
  await page.click('text=Send request');
  await expect(page.locator('main [aria-live]')).toContainText('200');

  // Every endpoint renders.
  await page.fill('#filter', '');
  for (const id of await page.$$eval('#toc a', (all) => all.map((a) => a.hash))) {
    await page.evaluate((h) => { location.hash = h; }, id);
    await expect(page.locator(`#toc a[href="${id}"]`)).toHaveAttribute('aria-current', 'page');
    await expect(page.locator('main .path')).toBeVisible();
  }
  expect(await axeViolations(page)).toEqual([]);
  expect(outside).toEqual([]);
  expect(errors).toEqual([]);
});
