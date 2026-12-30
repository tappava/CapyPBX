// Makes the screenshots for the built-in help (internal/web/static/help/img).
//
// For every help language it starts a fresh PBX with an empty data folder,
// fills it with demo data through the public API, registers a few simulated
// phones (tools/helpshots/fakephones) and photographs the web UI with
// Playwright. The images are written as WebP.
//
// Usage (needs Go and Node.js; Playwright from tests/ui):
//
//	cd tests/ui && npm install && npx playwright install chromium
//	node ../../tools/helpshots/shoot.mjs            # all languages
//	node ../../tools/helpshots/shoot.mjs de          # only German
import { spawn, execFileSync } from 'node:child_process';
import { mkdtempSync, writeFileSync, readFileSync, mkdirSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
const outDir = join(root, 'internal', 'web', 'static', 'help', 'img');
const require = createRequire(join(root, 'tests', 'ui', 'package.json'));
let chromium;
try { ({ chromium } = require('playwright')); } catch { ({ chromium } = require('@playwright/test')); }

const HTTP = 28480, SIP = 25460;
const base = `http://127.0.0.1:${HTTP}`;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// ---------- demo data per language ----------
const L = {
  de: {
    reception: 'Empfang', sales: 'Vertrieb', support: 'Support', warehouse: 'Lager', meeting: 'Besprechungsraum',
    mainline: 'Zentrale', supportBox: 'Support-Mailbox', mainMenu: 'Hauptmenü', office: 'Bürozeiten',
    greeting: 'Begrüßung Hauptmenü', greetingUsage: 'Sprachmenü 500', queueWelcome: 'Willkommen Support',
    playlist: 'Wartemusik Frühling', track1: 'Frühlingsmelodie', track2: 'Klavier ruhig',
    holidays: 'Betriebsurlaub', trunk: 'sipgate Trunk', outLine: 'Amtsleitung', inbound: 'Hauptnummer',
    tpl: 'Empfangstelefone', tplDesc: 'Große Schrift, deutsches Menü', officeLan: 'Büro-Netz', vpn: 'VPN Homeoffice',
    operator: 'Petra Pfeiffer', viewer: 'Azubi Lukas', agent: 'Claude Code auf Annas PC', agent2: 'Codex am Empfang', key: 'CRM-Anbindung', nas: 'NAS im Keller',
    cats: ['Kunde', 'Lieferant', 'Dienstleister'], banReason: 'Scanner aus dem Internet',
    contacts: [['Müller Haustechnik GmbH', 'Hans Müller'], ['Bäckerei Sonnenschein', 'Maria Klein'], ['Steuerbüro Wagner', 'Thomas Wagner'],
      ['Stadtwerke', 'Störungsstelle'], ['IT-Service Krause', 'Jan Krause'], ['Chef mobil', 'Robert Becker']],
  },
  en: {
    reception: 'Reception', sales: 'Sales', support: 'Support', warehouse: 'Warehouse', meeting: 'Meeting room',
    mainline: 'Main line', supportBox: 'Support mailbox', mainMenu: 'Main menu', office: 'Office hours',
    greeting: 'Main menu greeting', greetingUsage: 'Voice menu 500', queueWelcome: 'Support welcome',
    playlist: 'Spring hold music', track1: 'Spring melody', track2: 'Calm piano',
    holidays: 'Company holidays', trunk: 'SIP trunk', outLine: 'Outside line', inbound: 'Main number',
    tpl: 'Reception phones', tplDesc: 'Bigger font, English menus', officeLan: 'Office network', vpn: 'VPN home office',
    operator: 'Peter Parker', viewer: 'Trainee Luke', agent: "Claude Code on Anna's PC", agent2: 'Codex at reception', key: 'CRM integration', nas: 'NAS in the basement',
    cats: ['Customer', 'Supplier', 'Service'], banReason: 'Scanner from the internet',
    contacts: [['Miller Facilities Ltd', 'Harry Miller'], ['Sunshine Bakery', 'Mary Small'], ['Wagner Tax Advisors', 'Tom Wagner'],
      ['City utilities', 'Fault hotline'], ['Krause IT Services', 'John Krause'], ['Boss mobile', 'Robert Baker']],
  },
};

const PEOPLE = [['101', 'Anna Becker'], ['102', 'Ben Wagner'], ['103', 'Clara Hoffmann'], ['104', 'David Schulz'],
  ['105', 'Eva Richter'], ['106', 'Felix Neumann'], ['201', null], ['202', null]];

// ---------- API client ----------
let cookie = '';
async function api(method, path, body, raw) {
  const headers = { Cookie: cookie, 'Accept-Language': 'en' };
  let payload;
  if (raw) { headers['Content-Type'] = raw.type; payload = raw.data; } else if (body !== undefined) { headers['Content-Type'] = 'application/json'; payload = JSON.stringify(body); }
  const res = await fetch(base + '/api/v1' + path, { method, headers, body: payload });
  const sc = res.headers.get('set-cookie');
  if (sc) cookie = sc.split(';')[0];
  const text = await res.text();
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text}`);
  return text ? JSON.parse(text) : null;
}

async function seed(lang, password) {
  const t = L[lang];
  await api('POST', '/auth/login', { username: 'admin', password });
  await api('PUT', '/auth/me/language', { language: lang });
  const ext = {};
  for (const [n, name] of PEOPLE) {
    const x = await api('POST', '/extensions', { number: n, name: name || (n === '201' ? t.warehouse : t.meeting), language: lang,
      email: name ? name.toLowerCase().replace(/ /g, '.') + '@example.com' : '', enabled: true });
    ext[n] = x;
  }
  const creds = {};
  for (const [n] of PEOPLE) creds[n] = (await api('GET', `/extensions/${ext[n].id}/sip-credentials`)).password;
  await api('PATCH', `/extensions/${ext['101'].id}`, { forward: { always: '', busy: '', no_answer: '800', no_answer_seconds: 25, offline: '800' }, outbound_cid: '030 1234567-0' });
  await api('PUT', `/extensions/${ext['201'].id}/permissions`, { internal: true, national: false, mobile: false, international: false, special: false, allowed_trunks: [] });

  const sales = await api('POST', '/groups', { name: t.sales, number: '600', strategy: 'simultaneous', ring_seconds: 20, members: ['102', '103', '104'] });
  const support = await api('POST', '/groups', { name: t.support, number: '610', strategy: 'longest_idle', ring_seconds: 15, members: ['105', '106'] });
  await api('POST', '/groups', { name: t.reception, number: '620', strategy: 'sequential', ring_seconds: 15, members: ['101', '102'] });

  // prompts and music
  const mp3 = readFileSync(join(root, 'internal', 'media', 'testdata', 'ton.mp3'));
  const greet = await api('POST', '/prompts', { name: t.greeting, usage: t.greetingUsage });
  await api('PUT', `/prompts/${greet.id}/files/de`, undefined, { type: 'application/octet-stream', data: mp3 });
  await api('PUT', `/prompts/${greet.id}/files/en`, undefined, { type: 'application/octet-stream', data: mp3 });
  const qw = await api('POST', '/prompts', { name: t.queueWelcome, usage: t.support });
  await api('PUT', `/prompts/${qw.id}/files/${lang}`, undefined, { type: 'application/octet-stream', data: mp3 });
  const pl = await api('POST', '/playlists', { name: t.playlist, shuffle: true, interject_prompt_id: qw.id, interject_seconds: 45, items: [] });
  await api('POST', `/playlists/${pl.id}/items?name=${encodeURIComponent(t.track1)}`, undefined, { type: 'application/octet-stream', data: mp3 });
  await api('POST', `/playlists/${pl.id}/items?name=${encodeURIComponent(t.track2)}`, undefined, { type: 'application/octet-stream', data: mp3 });
  await api('PUT', '/media/settings', { hold_playlist_id: pl.id });

  // voicemail
  const mbAnna = await api('POST', '/mailboxes', { name: 'Anna Becker', extension: '101', email: 'anna.becker@example.com', enabled: true, attach_audio: true, max_seconds: 120, pin: '1234' });
  const mbSup = await api('POST', '/mailboxes', { name: t.supportBox, number: '800', email: 'support@example.com', enabled: true, attach_audio: true, max_seconds: 180 });
  await api('PUT', '/settings/mail', { host: 'smtp.example.com', port: 587, security: 'starttls', username: 'pbx@example.com', password: 'secret-demo', from: 'pbx@example.com' });

  const vm = String(mbSup.id);
  const chain = await api('POST', '/ringchains', { name: t.mainline, number: '700', steps: [
    { target_type: 'extension', target: '101', seconds: 15, continue_ringing: false },
    { target_type: 'group', target: String(sales.id), seconds: 20, continue_ringing: true },
    { target_type: 'voicemail', target: vm, seconds: 30, continue_ringing: false }] });

  const queue = await api('POST', '/queues', { name: t.support, number: '650', strategy: 'longest_idle', ring_seconds: 20, max_wait_seconds: 180,
    agents: ['105', '106'], announce_position: true, announce_seconds: 60, welcome_prompt_id: qw.id, playlist_id: pl.id,
    overflow_type: 'voicemail', overflow_target: vm, overflow_no_agents: true, service_level_seconds: 30, wrapup_seconds: 10 });
  await api('PUT', `/queues/${queue.id}/agents/105`, { logged_in: true, paused: false });
  await api('PUT', `/queues/${queue.id}/agents/106`, { logged_in: true, paused: true });

  const ivr = await api('POST', '/ivrs', { name: t.mainMenu, number: '500', prompt_id: greet.id, language: '', direct_dial: true, retries: 2, timeout_seconds: 6,
    timeout_type: 'chain', timeout_target: String(chain.id), options: [
      { digit: '1', action_type: 'group', target: String(sales.id) },
      { digit: '2', action_type: 'queue', target: String(queue.id) },
      { digit: '3', action_type: 'voicemail', target: vm },
      { digit: '9', action_type: 'language', target: lang === 'de' ? 'en' : 'de' },
      { digit: '0', action_type: 'extension', target: '101' },
      { digit: '*', action_type: 'repeat', target: '' }] });

  // trunks and routing
  const trunk = await api('POST', '/trunks', { name: t.trunk, host: 'sipconnect.example.net', port: 5060, transport: 'udp', username: '1234567t0', password: 'demo-password',
    register: false, base_number: '+49 30 1234567', country_code: '49', area_code: '30', number_format: 'e164', channels: 4, enabled: true, default_cid: '030 1234567-0' });
  await api('POST', '/routes/outbound', { name: t.outLine, prefix: '0', trunk_id: trunk.id, strip_prefix: true, enabled: true, position: 1 });
  const office = await api('POST', '/schedules', { name: t.office, timezone: 'Europe/Berlin', holiday_region: 'DE-BY', holidays: ['12-24..01-01'],
    windows: [{ days: [1, 2, 3, 4], from: '08:00', to: '17:00' }, { days: [5], from: '08:00', to: '13:00' }] });
  const vac = await api('POST', '/schedules', { name: t.holidays, timezone: 'Europe/Berlin', holiday_region: '', holidays: ['08-03..08-21'],
    windows: [{ days: [0, 1, 2, 3, 4, 5, 6], from: '00:00', to: '23:59' }] });
  const route = await api('POST', '/routes/inbound', { name: t.inbound, number: '*', target_type: 'ivr', target: String(ivr.id), schedule_id: office.id,
    offhours_target_type: 'voicemail', offhours_target: vm, enabled: true });
  await api('POST', '/routes/inbound', { name: t.support, number: '+49 30 1234567-50', target_type: 'queue', target: String(queue.id), enabled: true });
  await api('POST', '/time-rules', { owner_type: 'group', owner_id: sales.id, schedule_id: office.id, active_when: 'closed', target_type: 'voicemail', target: vm, position: 1, enabled: true, note: t.office });
  if (vac) await api('POST', '/time-rules', { owner_type: 'route', owner_id: route.id, schedule_id: vac.id, active_when: 'closed', target_type: 'external', target: '01701234567', position: 1, enabled: true, note: t.holidays });
  await api('POST', '/time-rules', { owner_type: 'group', owner_id: support.id, schedule_id: office.id, active_when: 'closed', target_type: 'queue', target: String(queue.id), position: 2, enabled: false, note: '' });

  // phones
  const tpl = await api('POST', '/provisioning/templates', { name: t.tpl, description: t.tplDesc, model: 'T46U',
    extra: `# ${t.tplDesc}\nlang.gui = ${lang === 'de' ? 'German' : 'English'}\nphone_setting.font_size = 1\nphone_setting.backlight_time = 0\n`,
    keys: [{ position: 1, type: 'line' }, { position: 2, type: 'blf', value: '102' }, { position: 3, type: 'blf', value: '103' },
      { position: 4, type: 'blf', value: '104' }, { position: 5, type: 'blf', value: '105' }, { position: 6, type: 'voicemail' },
      { position: 7, type: 'dnd' }, { position: 8, type: 'group_pickup' }, { position: 9, type: 'speed_dial', value: '0171 2345678', label: t.contacts[5][0] },
      { position: 10, type: 'directory' }] });
  // the template follows Anna and Ben to every phone; Anna has two keys of her own
  await api('PATCH', `/extensions/${ext['101'].id}`, { template_id: tpl.id });
  await api('PATCH', `/extensions/${ext['102'].id}`, { template_id: tpl.id });
  await api('PUT', `/extensions/${ext['101'].id}/blf-keys`, [{ position: 2, type: 'blf', value: '106' }, { position: 10, type: 'forward', value: '0170 9998887' }]);
  await api('PUT', '/provisioning/models/*/config', { extra: 'phone_setting.backlight_time = 60\nfeatures.dnd.enable = 1\n' });
  await api('PUT', '/provisioning/models/T46U/config', { extra: 'phone_setting.contrast = 6\n' });
  await api('POST', '/devices', { mac: '805EC0A1B2C6', model: 'T31P', extension_id: 0, template_id: 0, label: '' });

  // phonebook
  const cs = t.contacts;
  const nums = ['089 1234560', '0171 2345678', '030 9876543', '0800 1112223', '040 5554443', '0170 9998887'];
  for (let i = 0; i < cs.length; i++) {
    await api('POST', '/contacts', { company: cs[i][0], name: cs[i][1], phone: nums[i], mobile: i % 2 ? '0151 ' + (1000000 + i * 1111) : '', category: t.cats[i % 3],
      speed_dial: i < 4 ? String(10 + i) : '', email: '', vip_type: i === 5 ? 'extension' : '', vip_target: i === 5 ? '101' : '' });
  }

  // security, users, keys, backup
  await api('POST', '/security/allowlist', { cidr: '192.168.1.0/24', note: t.officeLan });
  await api('POST', '/security/allowlist', { cidr: '10.8.0.0/24', note: t.vpn });
  await api('POST', '/security/bans', { ip: '203.0.113.45', reason: t.banReason });
  await api('POST', '/users', { username: 'petra', display_name: t.operator, password: 'demo-password-1', role: 'operator', language: lang });
  await api('POST', '/users', { username: 'lukas', display_name: t.viewer, password: 'demo-password-2', role: 'viewer', language: lang });
  await api('POST', '/api-keys', { name: t.key, scopes: ['read', 'calls'] });
  await api('PUT', '/agents/settings', { enabled: true, mask_numbers: false, changes_per_hour: 20 });
  const agent = await api('POST', '/agents', { name: t.agent, can_change: true, can_propose: true });
  const agent2 = await api('POST', '/agents', { name: t.agent2, can_change: false, can_propose: false });
  await mcpCall(agent2.key, 'list_extensions', {});
  await mcpCall(agent.key, 'set_forwarding', { extension: '103', no_answer: '102' });
  await mcpCall(agent.key, 'set_do_not_disturb', { extension: '104', on: true });
  await mcpCall(agent.key, 'set_do_not_disturb', { extension: '104', on: false });
  await mcpCall(agent.key, 'propose_create_extension', { number: '107', name: 'Greta Lang' });
  await api('PUT', '/backups/settings', { enabled: true, time: '02:30', encrypted: false, password: '', with_firmware: false, retention: { daily: 7, weekly: 4, monthly: 6 } });
  await api('POST', '/backups/run', {});
  return { ext, creds, tpl };
}

// mcpCall uses the PBX like an AI agent does.
async function mcpCall(key, name, args) {
  const r = await fetch(base + '/mcp', { method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', Authorization: 'Bearer ' + key },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }) });
  const b = await r.text();
  if (!r.ok || JSON.parse(b).error || JSON.parse(b).result.isError) throw new Error(`${name}: ${r.status} ${b}`);
}

// seedOutsideCalls adds calls with outside parties to the call log: the simulated
// phones only call each other. Needs Node.js 22.5 or newer (node:sqlite).
async function seedOutsideCalls(data, lang) {
  const { DatabaseSync } = await import('node:sqlite');
  const db = new DatabaseSync(join(data, 'capypbx.db'));
  db.exec('PRAGMA busy_timeout = 5000');
  const t = L[lang], c = t.contacts;
  const ins = db.prepare(`INSERT INTO call_records(call_id, direction, from_number, from_name, to_number, to_name, path, result, started_at, duration_s, created_at, updated_at)
    VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`);
  [['inbound', '00891234560', c[0][1], '101', 'Anna Becker', `500>101 (${t.trunk})`, 'answered', 4, 187],
    ['inbound', '00309876543', c[2][1], '600', t.sales, `500>600 (${t.trunk})`, 'no_answer', 9, 0],
    ['outbound', '102', 'Ben Wagner', '01712345678', c[1][1], `102>01712345678 (${t.trunk})`, 'answered', 15, 342],
    ['inbound', '00405554443', c[4][1], '650', t.support, `650>105 (${t.trunk})`, 'answered', 22, 611],
    ['inbound', '01609998877', '', '600', t.sales, `500>600 (${t.trunk})`, 'cancelled', 31, 0],
    ['outbound', '104', 'David Schulz', '08001112223', c[3][1], `104>08001112223 (${t.trunk})`, 'busy', 38, 0],
  ].forEach(([dir, from, fromName, to, toName, path, result, ago, secs], i) => {
    const at = new Date(Date.now() - ago * 60000).toISOString().replace('T', ' ').replace('Z', ' +0000 UTC');
    ins.run(`demo-${i}`, dir, from, fromName, to, toName, path, result, at, secs, at, at);
  });
  db.close();
}

async function waitHealth() {
  for (let i = 0; i < 300; i++) {
    try { const r = await fetch(base + '/api/v1/health'); if (r.ok) return; } catch { /* not yet */ }
    await sleep(500);
  }
  throw new Error('pbx did not start');
}

// ---------- screenshots ----------
async function toWebp(browser, png, quality = 0.86) {
  const p = await browser.newPage();
  const data = await p.evaluate(async ({ b64, q }) => {
    const img = new Image();
    img.src = 'data:image/png;base64,' + b64;
    await img.decode();
    const c = document.createElement('canvas');
    c.width = img.naturalWidth; c.height = img.naturalHeight;
    c.getContext('2d').drawImage(img, 0, 0);
    return c.toDataURL('image/webp', q).split(',')[1];
  }, { b64: png.toString('base64'), q: quality });
  await p.close();
  return Buffer.from(data, 'base64');
}

async function shoot(lang, password) {
  const browser = await chromium.launch(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {});
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 960 }, deviceScaleFactor: 1, locale: lang });
  const page = await ctx.newPage();
  await page.addInitScript((l) => { localStorage.setItem('lang', l); localStorage.setItem('sidebar', 'open'); }, lang);
  const save = async (name, buf) => {
    writeFileSync(join(outDir, `${lang}-${name}.webp`), await toWebp(browser, buf));
    console.log(`  ${lang}-${name}.webp`);
  };
  const shot = async (name) => { await page.evaluate(() => { document.querySelector('#toast').hidden = true; }); await sleep(400); await save(name, await page.screenshot()); };
  const dialog = async (name) => {
    const d = page.locator('dialog[open]');
    await d.waitFor();
    await sleep(400);
    await save(name, await d.screenshot());
    await page.keyboard.press('Escape');
    await sleep(200);
  };
  // shotDialog photographs the open dialog and leaves it open.
  const shotDialog = async (name) => {
    const d = page.locator('dialog[open]');
    await d.waitFor();
    await sleep(400);
    await save(name, await d.screenshot());
  };
  const go = async (route, wait = '#view h1') => {
    await page.goto(base + '/#/' + route);
    await page.locator(wait).first().waitFor();
    await page.waitForLoadState('networkidle');
    await sleep(300);
  };

  // login page
  await page.goto(base + '/');
  await page.locator('#login-form').waitFor();
  await sleep(300);
  await shot('login');
  await page.fill('input[name=password]', password);
  await page.click('#login-form button[type=submit]');
  await page.locator('#app').waitFor();

  await go('dashboard', '#db-stats'); await shot('dashboard');
  await go('calls', '#cl-table table'); await shot('calls');

  await go('extensions', '#ext-table tr[data-id]');
  await page.locator('#ext-table tr[data-id]').nth(2).click();
  await page.locator('#recent li').first().waitFor();
  await sleep(500);
  await shot('extensions');
  await page.locator('#ext-table [data-edit]').first().click(); await dialog('ext-dialog');
  await page.locator('#ext-table tr[data-id]').first().click();
  await page.click('#p-cred'); await dialog('ext-credentials');
  await page.click('#p-blf');
  await page.locator('dialog[open] .pk-key').nth(1).click().catch(() => {});
  await dialog('ext-linekeys');

  await go('groups', '#gr-table'); await shot('groups');
  await page.locator('#gr-table [data-g]').first().click().catch(() => {}); await dialog('group-dialog').catch(() => {});
  await page.locator('#ch-table [data-c]').first().click().catch(() => {}); await dialog('chain-dialog').catch(() => {});

  await go('queues', '#q-list'); await shot('queues');
  await page.locator('[data-q]').first().click().catch(() => {}); await dialog('queue-dialog').catch(() => {});

  await go('ivr', '#ivr-table');
  await page.fill('#sim-form input[name=inputs]', '7, 2').catch(() => {});
  await page.locator('#sim-form button').last().click().catch(() => {});
  await sleep(600);
  await shot('ivr');
  await page.locator('#ivr-table [data-ivr]').first().click().catch(() => {}); await dialog('ivr-dialog').catch(() => {});

  await go('voicemail', '#mb-table'); await shot('voicemail');
  await page.locator('#mb-table [data-mb]').first().click().catch(() => {}); await dialog('mailbox-dialog').catch(() => {});

  await go('audio', '#pr-table'); await shot('audio');

  await go('trunks', '#tr-table'); await shot('trunks');
  await page.locator('#tr-table button:not([data-test])').first().click().catch(() => {}); await dialog('trunk-dialog').catch(() => {});
  await page.locator('#ri-table [data-ri]').first().click().catch(() => {}); await dialog('inbound-dialog').catch(() => {});
  await page.locator('#ro-table [data-ro]').first().click().catch(() => {}); await dialog('outbound-dialog').catch(() => {});

  await go('timectl', '#tc-table'); await shot('timectl');
  await page.locator('#sc-list [data-sc]').first().click().catch(() => {}); await dialog('schedule-dialog').catch(() => {});
  await page.locator('#tc-table [data-tc]').first().click().catch(() => {}); await dialog('timerule-dialog').catch(() => {});

  await go('phones', '#ph-table'); await shot('phones');
  await page.locator('#ph-table [data-ed]').first().click().catch(() => {}); await dialog('phone-dialog').catch(() => {});
  await page.setViewportSize({ width: 1440, height: 1080 });
  await page.locator('#tp-table [data-tedit]').first().click().catch(() => {});
  await page.locator('dialog[open]').waitFor().catch(() => {});
  await page.locator('dialog[open] .pk-key').nth(2).click().catch(() => {});
  await sleep(800);
  await shotDialog('phone-template-keys');
  await page.locator('dialog[open] [data-tab=lines]').click().catch(() => {});
  await sleep(800);
  await dialog('phone-config').catch(() => {});
  await page.setViewportSize({ width: 1440, height: 960 });

  await go('phonebook', '#pb-table'); await shot('phonebook');
  await page.locator('#pb-table [data-c]').first().click().catch(() => {}); await dialog('contact-dialog').catch(() => {});

  await go('security', '#ban-table'); await shot('security');
  await go('logs', '#lg-list'); await sleep(800); await shot('logs');
  for (const tab of ['system', 'users', 'keys', 'agents', 'certificate', 'backups']) {
    await go('settings/' + tab, '#st-body'); await sleep(500); await shot('settings-' + tab);
  }
  await page.locator('#bk-tnew').click().catch(() => {}); await dialog('backup-target').catch(() => {});

  // the dialog with the key of a new agent
  await go('settings/agents', '#ag-new');
  await page.click('#ag-new');
  await page.fill('dialog[open] [name=name]', L[lang].agent2);
  await page.click('dialog[open] .btn.primary');
  await page.locator('#ag-key').waitFor(); await dialog('agent-key');

  // sidebar collapsed and the phone layout
  await go('dashboard', '#db-stats');
  await page.click('#sb-toggle'); await shot('sidebar-collapsed'); await page.click('#sb-toggle');
  await page.setViewportSize({ width: 390, height: 780 });
  await go('extensions', '#ext-table');
  await page.click('#sb-open'); await sleep(400); await shot('sidebar-phone');
  await browser.close();
}

async function run(lang) {
  const data = mkdtempSync(join(tmpdir(), 'tfa-help-'));
  writeFileSync(join(data, 'capypbx.json'), JSON.stringify({
    http: { listen: `127.0.0.1:${HTTP}` }, sip: { listen: `127.0.0.1:${SIP}`, tls_listen: `127.0.0.1:${SIP + 1}` },
    rtp: { port_min: 42000, port_max: 42199 }, log: { levels: { default: 'info' }, console: false }, default_language: lang,
  }));
  const bin = join(data, process.platform === 'win32' ? 'tfa.exe' : 'tfa');
  execFileSync('go', ['build', '-o', bin, './cmd/capypbx'], { cwd: root, stdio: 'inherit' });
  const phonesBin = join(data, process.platform === 'win32' ? 'fakephones.exe' : 'fakephones');
  execFileSync('go', ['build', '-o', phonesBin, './tools/helpshots/fakephones'], { cwd: root, stdio: 'inherit' });
  const pbx = spawn(bin, ['-data', data], { stdio: 'ignore' });
  let phones;
  try {
    await waitHealth();
    const pw = readFileSync(join(data, 'ADMIN-PASSWORD.txt'), 'utf8').match(/[A-Za-z0-9]{10,}/g).pop();
    const { ext, creds, tpl } = await seed(lang, pw);
    const plan = { pbx: `127.0.0.1:${SIP}`, phones: [], calls: [
      { from: '102', to: '103', answer: true, seconds: 2 }, { from: '104', to: '101', answer: false, seconds: 3 },
      { from: '105', to: '106', answer: true, seconds: 1 }, { from: '101', to: '102', answer: true, seconds: 2 },
      { from: '106', to: '104', answer: false, seconds: 2 }, { from: '103', to: '101', answer: true, seconds: 3 }],
    keep: [{ from: '103', to: '104' }] };
    let port = 26100;
    for (const n of ['101', '102', '103', '104', '105', '106']) {
      plan.phones.push({ number: n, password: creds[n], mac: '805ec0a1b2' + n.slice(1), port: port++, model: ['Yealink SIP-T46U 108.86.0.20', 'Yealink SIP-T54W 96.86.0.30', 'Yealink SIP-T33G 124.86.0.40'][Number(n) % 3] });
    }
    phones = spawn(phonesBin, [], { stdio: ['pipe', 'pipe', 'inherit'] });
    phones.stdin.end(JSON.stringify(plan));
    await new Promise((resolve, reject) => {
      phones.stdout.on('data', (d) => { if (String(d).includes('ready')) resolve(); });
      phones.on('exit', () => reject(new Error('fakephones exited')));
    });
    await api('PATCH', `/extensions/${ext['105'].id}`, { dnd: true });
    const d101 = (await api('GET', '/devices')).find((d) => d.extension_id === ext['101'].id);
    if (d101) await api('PUT', `/devices/${d101.id}`, { mac: d101.mac || '', model: d101.model, extension_id: ext['101'].id, template_id: tpl.id, label: L[lang].reception });
    await seedOutsideCalls(data, lang);
    await sleep(800);
    await shoot(lang, pw);
  } finally {
    if (phones) phones.kill();
    pbx.kill();
    await sleep(500);
    rmSync(data, { recursive: true, force: true });
  }
}

mkdirSync(outDir, { recursive: true });
const langs = process.argv.slice(2).length ? process.argv.slice(2) : ['de', 'en'];
for (const l of langs) {
  console.log('screenshots for', l);
  await run(l);
}
