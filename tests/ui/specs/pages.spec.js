const { test, expect } = require('@playwright/test');
const { login, watchErrors, axeViolations } = require('./helpers');

const pages = ['dashboard', 'calls', 'calls/active', 'extensions', 'groups', 'queues', 'conferences', 'ivr', 'audio', 'trunks', 'timectl', 'voicemail',
  'phones', 'phonebook', 'security', 'logs',
  'settings/system', 'settings/users', 'settings/keys', 'settings/agents', 'settings/codes', 'settings/recording', 'settings/certificate', 'settings/backups'];

test('every page renders without errors and passes axe', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  for (const p of pages) {
    await page.goto('/#/' + p);
    await expect(page.locator('#view h1').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    expect(await axeViolations(page), p).toEqual([]);
  }
  expect(errors).toEqual([]);
});

test('skip link moves focus to the content', async ({ page }) => {
  await login(page);
  await page.keyboard.press('Tab');
  await expect(page.locator('.skip')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.locator('#view')).toBeFocused();
  await expect(page).not.toHaveURL(/#view/);
});

test('unknown pages show Rufus instead of an error', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  await page.goto('/#/does-not-exist');
  await expect(page.locator('#view img[src*="rufus-support"]')).toBeVisible();
  await page.locator('#view a.btn.primary').click();
  await expect(page).toHaveURL(/#\/dashboard$/);
  expect(errors).toEqual([]);
});

test('the sidebar collapses, remembers it and works as a drawer on phones', async ({ page }) => {
  await login(page);
  const toggle = page.locator('#sb-toggle');
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(page.locator('#nav a[href="#/extensions"] .sb-label')).toBeHidden();
  await page.reload();
  await expect(page.locator('#sb-toggle')).toHaveAttribute('aria-expanded', 'false');
  await page.locator('#sb-toggle').click();

  await page.setViewportSize({ width: 390, height: 800 });
  await expect(page.locator('#nav')).toBeHidden();
  await page.click('#sb-open');
  await page.click('#nav a[href="#/groups"]');
  await expect(page).toHaveURL(/#\/groups$/);
  await expect(page.locator('#nav')).toBeHidden();
});
