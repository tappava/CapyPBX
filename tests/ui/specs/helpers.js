const { expect } = require('@playwright/test');
const fs = require('fs');
const path = require('path');

const dataDir = path.join(__dirname, '..', '.data');

// adminPassword reads the password the PBX wrote on its first start.
function adminPassword() {
  const txt = fs.readFileSync(path.join(dataDir, 'ADMIN-PASSWORD.txt'), 'utf8');
  return txt.match(/[A-Za-z0-9]{10,}/g).pop();
}

// watchErrors collects script errors so a test can assert there were none.
function watchErrors(page) {
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error' && !/40[13]/.test(m.text())) errors.push(m.text()); });
  return errors;
}

async function login(page, lang = 'en', user = 'admin', password = adminPassword()) {
  await page.addInitScript((l) => localStorage.setItem('lang', l), lang);
  await page.goto('/');
  await page.fill('input[name=username]', user);
  await page.fill('input[name=password]', password);
  await page.click('#login-form button[type=submit]');
  await expect(page.locator('#app')).toBeVisible();
}

// axeViolations runs axe-core (WCAG 2 A/AA) on the current page.
async function axeViolations(page) {
  // evaluate() is not subject to the page's CSP, unlike a script tag.
  await page.evaluate(fs.readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8'));
  const r = await page.evaluate(() => window.axe.run(document, { runOnly: ['wcag2a', 'wcag2aa'] }));
  return r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ')}`);
}

// addCallRecords writes finished calls straight into the call log, because the
// API has no way to invent calls. Needs Node.js 22.5 or newer (node:sqlite).
function addCallRecords(records) {
  const { DatabaseSync } = require('node:sqlite');
  const db = new DatabaseSync(path.join(dataDir, 'capypbx.db'));
  db.exec('PRAGMA busy_timeout = 5000');
  const time = (ms) => new Date(ms).toISOString().replace('T', ' ').replace('Z', ' +0000 UTC');
  const ins = db.prepare(`INSERT INTO call_records(call_id, direction, from_number, from_name, to_number, to_name, path, result, started_at, duration_s, created_at, updated_at)
    VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`);
  records.forEach((r, i) => {
    const at = time(r.at ?? Date.now());
    ins.run(`test-${Date.now()}-${i}`, r.direction, r.from, r.fromName || '', r.to, r.toName || '', `${r.from}>${r.to}`, r.result, at, r.seconds || 0, at, at);
  });
  db.close();
}

module.exports = { addCallRecords, adminPassword, watchErrors, login, axeViolations };
