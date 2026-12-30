const { test, expect } = require('@playwright/test');
const { login, watchErrors } = require('./helpers');

test.describe.configure({ mode: 'serial' });

test('create, show and delete an extension', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  await page.goto('/#/extensions');
  await page.locator('#ext-new').first().click();
  const d = page.locator('#dialog');
  await d.locator('[name=number]').fill('271');
  await d.locator('[name=name]').fill('UI Test');
  await d.locator('button.primary').click();
  // The new extension's SIP credentials are shown once.
  await expect(d).toContainText('271');
  await page.keyboard.press('Escape');
  await expect(page.locator('#view')).toContainText('UI Test');

  await page.locator('#view tr', { hasText: 'UI Test' }).locator('[data-edit]').click();
  page.once('dialog', (dlg) => dlg.accept());
  await d.locator('#ext-del').click();
  await expect(page.locator('#view')).not.toContainText('UI Test');
  expect(errors).toEqual([]);
});

test('add a contact to the phonebook', async ({ page }) => {
  await login(page);
  await page.goto('/#/phonebook');
  await page.click('#pb-new');
  const d = page.locator('#dialog');
  await d.locator('[name=name]').fill('Erika Muster');
  await d.locator('[name=phone]').fill('+49 30 1234567');
  await d.locator('button.primary').click();
  await expect(page.locator('#pb-table')).toContainText('Erika Muster');
});

test('a viewer sees no settings and cannot change anything', async ({ page, browser }) => {
  await login(page);
  await page.goto('/#/settings/users');
  await page.click('#us-new');
  const d = page.locator('#dialog');
  await d.locator('[name=username]').fill('viewer1');
  await d.locator('[name=role]').selectOption('viewer');
  await d.locator('[name=password]').fill('viewer-password-1');
  await d.locator('button.primary').click();
  await expect(page.locator('#st-body')).toContainText('viewer1');

  const ctx = await browser.newContext();
  const v = await ctx.newPage();
  await login(v, 'en', 'viewer1', 'viewer-password-1');
  await expect(v.locator('#nav a[href="#/extensions"]')).toBeVisible();
  await expect(v.locator('#nav a[href="#/settings"]')).toHaveCount(0);
  const res = await v.request.post('/api/v1/extensions', { data: { number: '272', name: 'x' } });
  expect(res.status()).toBe(403);
  await ctx.close();
});

test('run a backup by hand', async ({ page }) => {
  await login(page);
  await page.goto('/#/settings/backups');
  await page.click('#bk-run');
  await expect(page.locator('#st-body table').first()).toBeVisible({ timeout: 15_000 });
  await expect(page.locator('#st-body table .badge').first()).not.toHaveClass(/red/);
});

test('the SIP password of an extension can be shown and copied', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await login(page);
  await page.goto('/#/extensions');
  await page.locator('#ext-new').first().click();
  const d = page.locator('#dialog');
  await d.locator('[name=number]').fill('281');
  await d.locator('[name=name]').fill('Password Test');
  await d.locator('button.primary').click();
  await expect(d).toContainText('281');
  await page.keyboard.press('Escape');
  await page.locator('#view tr', { hasText: 'Password Test' }).locator('[data-edit]').click();
  await expect(d.locator('#ext-pw')).toHaveText(/•+/);
  await d.locator('#ext-pw-show').click();
  await expect(d.locator('#ext-pw')).not.toHaveText(/•/);
  const pw = await d.locator('#ext-pw').innerText();
  expect(pw.length).toBeGreaterThanOrEqual(12);
  await d.locator('#ext-pw-copy').click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(pw);
});

test('time control: schedule with holidays and a rule for a group', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  // a group to redirect (via the API, the UI flow is covered elsewhere)
  await page.request.post('/api/v1/extensions', { data: { number: '281', name: 'Night Desk' } });
  const g = await (await page.request.post('/api/v1/groups', { data: { name: 'TC Sales', number: '681', members: ['281'] } })).json();
  expect(g.id).toBeTruthy();

  await page.goto('/#/timectl');
  await expect(page.locator('#tc-holidays li').first()).toBeVisible();
  await page.click('#sc-new');
  const d = page.locator('#dialog');
  await d.locator('[name=name]').fill('TC Office');
  await d.locator('[name=holiday_region]').selectOption('DE-BY');
  await d.locator('[name=holidays]').fill('12-24..12-31');
  await d.locator('button.primary').click();
  await expect(page.locator('#sc-list')).toContainText('TC Office');

  await page.click('#tc-new');
  await d.locator('[name=owner]').selectOption(`group:${g.id}`);
  await d.locator('[name=target]').selectOption('extension:281');
  await d.locator('[name=note]').fill('after hours');
  await d.locator('button.primary').click();
  await expect(page.locator('#tc-table')).toContainText('after hours');
  await expect(page.locator('#tc-table')).toContainText('281');

  await page.locator('#tc-table [data-tc]').first().click();
  page.once('dialog', (dlg) => dlg.accept());
  await d.locator('#fd-del').click();
  await expect(page.locator('#tc-table')).not.toContainText('after hours');
  expect(errors).toEqual([]);
});

test('lay out the keys of a template and see them in the preview', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  // a phone for the preview and a colleague for a status key
  await page.request.post('/api/v1/extensions', { data: { number: '291', name: 'Key Colleague' } });
  const owner = await (await page.request.post('/api/v1/extensions', { data: { number: '292', name: 'Key Owner' } })).json();
  await page.request.post('/api/v1/devices', { data: { mac: '805ec0aabb01', model: 'T46U', extension_id: owner.id } });
  await page.goto('/#/phones');
  await page.click('#tp-new');
  const d = page.locator('#dialog');
  await d.locator('#ce-name').fill('UI keys');
  await d.locator('.pk-key[data-pos="2"]').click();
  await d.locator('#pk-edit [data-k=type]').selectOption('blf');
  await d.locator('#pk-edit [data-k=ext]').selectOption('291');
  await expect(d.locator('.pk-key[data-pos="2"]')).toContainText('Key Colleague');
  await expect(d.locator('#ce-prev')).toContainText('linekey.2.type = 16');
  await d.locator('.pk-key[data-pos="3"]').click();
  await d.locator('#pk-edit [data-k=type]').selectOption('voicemail');
  await expect(d.locator('#ce-prev')).toContainText('linekey.3.type = 12');
  await d.locator('button.primary').click();
  await expect(page.locator('#tp-table')).toContainText('UI keys');
  const list = await (await page.request.get('/api/v1/provisioning/templates')).json();
  const tpl = list.find((x) => x.name === 'UI keys');
  expect(tpl.keys.map((k) => k.type)).toEqual(['line', 'blf', 'voicemail']);
  expect(errors).toEqual([]);
});

test('create a conference room and change the recording settings', async ({ page }) => {
  const errors = watchErrors(page);
  await login(page);
  await page.goto('/#/conferences');
  await page.click('#cf-new');
  const d = page.locator('#dialog');
  await d.locator('[name=name]').fill('Team meeting');
  await d.locator('[name=number]').fill('850');
  await d.locator('[name=pin]').fill('1234');
  await d.locator('button.primary').click();
  await expect(page.locator('#cf-list')).toContainText('Team meeting');
  await expect(page.locator('#cf-list')).toContainText('850');

  await page.goto('/#/settings/recording');
  await page.locator('#rec-form [name=mode]').selectOption('external');
  await page.locator('#rec-form [name=retention_days]').fill('14');
  await page.locator('#rec-form button.primary').click();
  await page.goto('/#/settings/system');
  await page.goto('/#/settings/recording');
  await expect(page.locator('#rec-form [name=mode]')).toHaveValue('external');
  await expect(page.locator('#rec-form [name=retention_days]')).toHaveValue('14');

  await page.locator('#view').waitFor();
  await page.goto('/#/conferences');
  await page.locator('[data-cf]').first().click();
  page.once('dialog', (dlg) => dlg.accept());
  await d.locator('#fd-del').click();
  await expect(page.locator('#cf-list')).not.toContainText('Team meeting');
  expect(errors).toEqual([]);
});
