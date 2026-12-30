const { test, expect } = require('@playwright/test');
const fs = require('fs');
const path = require('path');
const { login, watchErrors, axeViolations } = require('./helpers');

// setLang switches the interface (and the user's saved language) like the sidebar does.
async function setLang(page, lang) {
  await page.locator('.lang-select:visible').selectOption(lang);
  await page.waitForFunction((l) => S.lang === l, lang);
}

const topics = JSON.parse(fs.readFileSync(path.join(__dirname, '../../../internal/web/static/help/topics.json'), 'utf8')).topics.map((t) => t.id);

for (const lang of ['en', 'de']) {
  test(`every help topic renders in ${lang}, links point to existing sections`, async ({ page }) => {
    test.setTimeout(120_000);
    const errors = watchErrors(page);
    await login(page, lang);
    await setLang(page, lang);
    await page.goto('/#/help');
    await expect(page.locator('.help-cards').first()).toBeVisible();
    expect(await axeViolations(page), 'help home').toEqual([]);
    for (const id of topics) {
      await page.goto(`/#/help/${id}`);
      await expect(page.locator('#help-article h1')).toBeVisible();
      // every image exists (they load lazily, so ask the server)
      const srcs = await page.locator('#help-article img').evaluateAll((imgs) => imgs.map((i) => i.src));
      for (const src of srcs) expect((await page.request.get(src)).status(), `${id}: ${src}`).toBe(200);
      // every link into the help names a known topic
      const hrefs = await page.locator('#help-article a[href^="#/help/"]').evaluateAll((as) => as.map((a) => a.getAttribute('href')));
      for (const h of hrefs) expect(topics, `${id}: ${h}`).toContain(h.split('/')[2]);
      if (['start', 'extensions', 'phones', 'backups'].includes(id)) expect(await axeViolations(page), id).toEqual([]);
    }
    expect(await axeViolations(page), 'help article').toEqual([]);
    expect(errors).toEqual([]);
  });
}

test('help search finds sections and highlights the terms', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page, 'de');
  await setLang(page, 'de');
  await page.goto('/#/help');
  await page.fill('#help-q', '*97');
  await expect(page.locator('.help-results li').first()).toBeVisible();
  await expect(page.locator('.help-results')).toContainText('Anrufbeantworter');
  // umlauts may be typed as ue
  await page.fill('#help-q', 'Weiterleitung handy');
  await expect(page.locator('.help-results li').first()).toBeVisible();
  await page.fill('#help-q', 'Schluessel');
  await expect(page.locator('.help-results')).toContainText('API-Schlüssel');
  await page.locator('.help-results a').first().click();
  await expect(page.locator('#help-article mark').first()).toBeVisible();
  expect(await axeViolations(page)).toEqual([]);
  await page.fill('#help-q', 'xyzzyqwerty');
  await expect(page.locator('.help-results')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('the Help button and "?" open the chapter for the current page', async ({ page }) => {
  await login(page);
  await setLang(page, 'en');
  await page.goto('/#/queues');
  await page.locator('#view .help-link').click();
  await expect(page).toHaveURL(/#\/help\/queues$/);
  await expect(page.locator('#help-article h1')).toHaveText('Queues');
  await page.goto('/#/settings/backups');
  await expect(page.locator('#view h1').first()).toBeVisible();
  await page.keyboard.press('?');
  await expect(page).toHaveURL(/#\/help\/backups$/);
});

test('anchors scroll to the section and screenshots open large', async ({ page }) => {
  await login(page);
  await setLang(page, 'en');
  await page.goto('/#/help/start');
  await page.locator('#help-article a[href="#/help/start/suche"]').first().click();
  await expect(page.locator('#help-suche')).toBeInViewport();
  await page.goto('/#/help/extensions/weiterleiten');
  await expect(page.locator('#help-weiterleiten')).toBeInViewport();
  await page.locator('#help-article [data-zoom]').first().click();
  await expect(page.locator('#dialog.zoom img')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('#dialog')).not.toBeVisible();
});

test('other interface languages get the English help with a notice', async ({ page }) => {
  await login(page, 'fr');
  await setLang(page, 'fr');
  await page.goto('/#/help/extensions');
  await expect(page.locator('#help-article h1')).toHaveText('Extensions');
  await expect(page.locator('.help-lang-note')).toBeVisible();
  await setLang(page, 'en');
});
