// AI agents: switch on, create an agent, use MCP, approve and undo in the web UI.
const { test, expect } = require('@playwright/test');
const { login, axeViolations } = require('./helpers');

async function mcp(request, key, name, args) {
  const res = await request.post('/mcp', {
    headers: { Authorization: 'Bearer ' + key, Accept: 'application/json, text/event-stream' },
    data: { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } },
  });
  expect(res.status()).toBe(200);
  const { result } = await res.json();
  expect(result.isError, JSON.stringify(result)).toBeFalsy();
  return result.structuredContent;
}

test('an agent asks, a person approves and undoes', async ({ page, playwright, baseURL }) => {
  await login(page);
  const ext = await page.request.post('/api/v1/extensions', { data: { number: '377', name: 'Agent Test' } });
  expect(ext.ok()).toBeTruthy();
  await page.goto('/#/settings/agents');
  await page.locator('#ag-form [name=enabled]').check();
  await page.locator('#ag-form button.primary').click();
  await expect(page.locator('#toast')).toBeVisible();

  await page.locator('#ag-new').click();
  await page.locator('#dialog [name=name]').fill('Browser test');
  await page.locator('#dialog [name=can_propose]').check();
  await page.locator('#dialog button.primary').click();
  const key = await page.locator('#ag-key').textContent();
  expect(key).toMatch(/^tfm_/);
  await expect(page.locator('#dialog')).toContainText('claude mcp add');
  expect(await axeViolations(page)).toEqual([]);
  await page.locator('#dialog button.primary').click();
  await expect(page.locator('#dialog')).toBeHidden();

  const client = await playwright.request.newContext({ baseURL });
  await mcp(client, key, 'propose_rename_extension', { number: '377', name: 'Renamed' });
  const approve = page.locator('[data-act=approve]');
  await expect(approve).toHaveCount(1); // through the live event
  expect(await axeViolations(page)).toEqual([]);
  if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT, fullPage: true });
  const name = async () => (await (await page.request.get('/api/v1/extensions?q=377')).json())[0].name;
  expect(await name()).toBe('Agent Test');
  await approve.click();
  await expect(page.locator('[data-act=undo]')).toHaveCount(1);
  expect(await name()).toBe('Renamed');
  await page.locator('[data-act=undo]').click();
  await expect(page.locator('[data-act=undo]')).toHaveCount(0);
  expect(await name()).toBe('Agent Test');

  // on another page admins get a notice
  await page.goto('/#/phonebook');
  await mcp(client, key, 'propose_rename_extension', { number: '377', name: 'Again' });
  await expect(page.locator('#toast')).toBeVisible();

  await page.request.put('/api/v1/agents/settings', { data: { enabled: false, mask_numbers: false, changes_per_hour: 20 } });
  await client.dispose();
});
