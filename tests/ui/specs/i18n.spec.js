const { test, expect } = require('@playwright/test');
const { login, watchErrors } = require('./helpers');

test('all languages load and no raw keys are shown', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  const langs = await page.evaluate(() => Array.from(document.querySelectorAll('#sidebar .lang-select option')).map((o) => o.value));
  expect(langs.length).toBeGreaterThanOrEqual(10);
  for (const l of langs) {
    await page.selectOption('#sidebar .lang-select', l);
    await expect(page.locator('html')).toHaveAttribute('lang', l);
    for (const p of ['dashboard', 'calls', 'extensions', 'settings/backups']) {
      await page.goto('/#/' + p);
      await page.waitForLoadState('networkidle');
      // A missing translation shows up as its key, e.g. "nav.dashboard".
      const text = await page.locator('#app').innerText();
      expect(text, `${l} ${p}`).not.toMatch(/\b(nav|ext|dash|calls|backup|common|set|status|live)\.[a-z_]+/);
    }
  }
  await page.selectOption('#sidebar .lang-select', 'en');
  expect(errors).toEqual([]);
});
