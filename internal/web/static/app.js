// CapyPBX – web UI
// No build step, no dependencies. The UI only uses the
// public API under /api/v1 and the event stream /api/v1/events.
'use strict';

const S = {
  me: null,
  lang: localStorage.getItem('lang') || (navigator.language || 'de').slice(0, 2),
  msgs: {},
  languages: [],
  exts: new Map(),     // id -> extension
  selected: null,      // id of the selected extension
  filter: { status: '', q: '' },
  ws: null, wsRetry: 0,
};

// ---------- helpers ----------
const $ = (sel, el = document) => el.querySelector(sel);
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

function t(key, vars) {
  let s = S.msgs[key] ?? key;
  if (vars) s = s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? vars[k] : m));
  return s;
}

function translateDom(root = document) {
  root.querySelectorAll('[data-i18n]').forEach((el) => { el.textContent = t(el.dataset.i18n); });
  root.querySelectorAll('[data-i18n-placeholder]').forEach((el) => { el.placeholder = t(el.dataset.i18nPlaceholder); });
  root.querySelectorAll('[data-i18n-title]').forEach((el) => { el.title = t(el.dataset.i18nTitle); });
  root.querySelectorAll('[data-i18n-aria]').forEach((el) => { el.setAttribute('aria-label', t(el.dataset.i18nAria)); });
  document.documentElement.lang = S.lang;
}

async function api(method, path, body) {
  const opts = { method, headers: { 'Accept-Language': S.lang }, credentials: 'same-origin' };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const res = await fetch('/api/v1' + path, opts);
  if (res.status === 401 && path !== '/auth/login') {
    showLogin();
    throw new Error(t('api.error.unauthorized'));
  }
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  if (!res.ok) {
    let msg = (data && (data.detail || data.title)) || res.statusText;
    if (data && data.errors && data.errors.length) msg += ': ' + data.errors.map((e) => e.message).join(', ');
    throw new Error(msg);
  }
  return data;
}

let toastTimer;
function toast(msg, isErr) {
  const el = $('#toast');
  el.textContent = msg;
  el.className = 'toast' + (isErr ? ' err' : '');
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 4000);
}

function initials(name) {
  return (name || '?').split(/\s+/).filter(Boolean).slice(0, 2).map((p) => p[0].toUpperCase()).join('');
}

function fmtDuration(sec) {
  sec = Math.max(0, Math.floor(sec));
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60;
  const mm = String(m).padStart(2, '0'), ss = String(s).padStart(2, '0');
  return h ? `${h}:${mm}:${ss}` : `${m}:${ss}`;
}

function fmtTime(iso) {
  if (!iso) return '–';
  return new Date(iso).toLocaleString(S.lang, { dateStyle: 'short', timeStyle: 'short' });
}

// ---------- language ----------
async function loadLanguage(lang) {
  const data = await api('GET', '/i18n/' + encodeURIComponent(lang));
  S.lang = data.language;
  S.msgs = data.messages;
  localStorage.setItem('lang', S.lang);
  document.querySelectorAll('.lang-select').forEach((sel) => {
    sel.innerHTML = S.languages.map((l) => `<option value="${esc(l.code)}"${l.code === S.lang ? ' selected' : ''}>${esc(l.name)}</option>`).join('');
  });
  translateDom();
}

async function changeLanguage(lang) {
  await loadLanguage(lang);
  if (S.me && S.me.kind === 'user') {
    api('PUT', '/auth/me/language', { language: S.lang }).catch(() => {});
  }
  if (S.me) render();
}

// ---------- login ----------
function showLogin() {
  S.me = null;
  if (S.ws) { S.ws.onclose = null; S.ws.close(); S.ws = null; }
  $('#app').hidden = true;
  $('#login').hidden = false;
  $('#login-form [name=password]').focus();
}

async function afterLogin(me) {
  S.me = me;
  if (me.language && me.language !== S.lang) await loadLanguage(me.language);
  $('#login').hidden = true;
  $('#app').hidden = false;
  connectEvents();
  render();
}

$('#login-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const f = e.target;
  const err = $('#login-error');
  err.hidden = true;
  try {
    const me = await api('POST', '/auth/login', { username: f.username.value, password: f.password.value });
    f.password.value = '';
    await afterLogin(me);
  } catch (ex) {
    err.textContent = ex.message;
    err.hidden = false;
  }
});

$('#logout').addEventListener('click', async () => {
  await api('POST', '/auth/logout').catch(() => {});
  showLogin();
});

document.querySelectorAll('.lang-select').forEach((sel) => sel.addEventListener('change', (e) => changeLanguage(e.target.value)));

// ---------- live events ----------
function setLive(on) {
  $('#live').classList.toggle('off', !on);
  const lt = $('#live-text');
  lt.dataset.i18n = on ? 'live.online' : 'live.offline';
  lt.textContent = t(lt.dataset.i18n);
}

function connectEvents() {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${proto}//${location.host}/api/v1/events`);
  S.ws = ws;
  ws.onopen = () => { S.wsRetry = 0; setLive(true); };
  ws.onmessage = (m) => onEvent(JSON.parse(m.data));
  ws.onclose = () => {
    setLive(false);
    if (!S.me) return;
    const delay = Math.min(30000, 1000 * 2 ** S.wsRetry++);
    setTimeout(() => { if (S.me) connectEvents(); }, delay);
  };
}

// refreshDashboard redraws the dashboard soon, unless another page is open by then.
function refreshDashboard() {
  if (currentRoute() !== 'dashboard') return;
  clearTimeout(S.dbTimer);
  S.dbTimer = setTimeout(() => { if (currentRoute() === 'dashboard') renderDashboard(); }, 400);
}

function onEvent(ev) {
  if (ev.type.startsWith('call.') || ev.type === 'blocklist.hit' || ev.type === 'system.hello') callsEvent(ev.type);
  switch (ev.type) {
    case 'system.hello':
      // after (re)connecting, reload everything
      if (currentRoute() === 'extensions') loadExtensions();
      if (currentRoute() === 'trunks') renderTrunks();
      break;
    case 'extension.status': {
      const d = ev.data;
      for (const x of S.exts.values()) {
        if (x.number === d.number) { x.status = d.status; x.call = d.call || null; }
      }
      if (currentRoute() === 'extensions') renderExtensionRows();
      refreshDashboard();
      break;
    }
    case 'extension.changed': case 'extension.deleted': case 'call.ended':
      if (currentRoute() === 'extensions') loadExtensions();
      refreshDashboard();
      break;
    case 'backup.changed':
      if (location.hash.startsWith('#/settings/backups') && !$('#dialog').open) settingsBackups();
      break;
    case 'agent.changed':
      agentEvent(ev.data || {});
      break;
    case 'conference.changed':
      if (currentRoute() === 'conferences' && !$('#dialog').open) { clearTimeout(S.cfTimer); S.cfTimer = setTimeout(renderConferences, 300); }
      break;
    case 'call.recording':
      refreshDashboard();
      break;
    case 'park.changed':
      if (currentRoute() === 'groups') { clearTimeout(S.parkTimer); S.parkTimer = setTimeout(renderPark, 300); }
      refreshDashboard();
      break;
    case 'blocklist.changed': case 'blocklist.hit':
      if (currentRoute() === 'security' && !$('#dialog').open) { clearTimeout(S.blTimer); S.blTimer = setTimeout(renderBlocklist, 300); }
      break;
    case 'queue.status':
      if (currentRoute() === 'queues') { clearTimeout(S.qTimer); S.qTimer = setTimeout(renderQueues, 300); }
      break;
    case 'voicemail.new': case 'voicemail.changed':
      if (currentRoute() === 'voicemail') renderVoicemail();
      break;
    case 'trunk.status':
      if (currentRoute() === 'trunks' && S.routing) {
        const tr = S.routing.trunks.find((x) => x.id === ev.data.id);
        if (tr) { tr.status = ev.data; renderRoutingTables(); }
      }
      break;
    case 'device.changed':
      if (currentRoute() === 'phones' && !$('#dialog').open) { clearTimeout(S.phTimer); S.phTimer = setTimeout(renderPhones, 300); }
      break;
    case 'contacts.changed':
      if (currentRoute() === 'phonebook' && !$('#dialog').open) { clearTimeout(S.pbTimer); S.pbTimer = setTimeout(renderPhonebook, 300); }
      break;
    case 'security.ban': case 'security.unban':
      if (currentRoute() === 'security') renderSecurity();
      if (ev.type === 'security.ban') toast(t('security.toast.banned', { ip: ev.data.ip }));
      break;
  }
}

// update call durations every second
setInterval(() => {
  document.querySelectorAll('[data-since]').forEach((el) => {
    el.textContent = fmtDuration((Date.now() - new Date(el.dataset.since)) / 1000);
  });
}, 1000);

// ---------- navigation ----------
const narrow = window.matchMedia('(max-width: 900px)');
const PAGES = [
  { id: 'dashboard', key: 'nav.dashboard', section: 'overview', icon: 'M4 13h6V4H4zM14 20h6v-9h-6zM4 20h6v-3H4zM14 7h6V4h-6z' },
  { id: 'calls', key: 'nav.calls', icon: 'M12 21a9 9 0 1 0-8.5-6M3 20v-5h5M12 7v5l3 2' },
  { id: 'extensions', key: 'nav.extensions', section: 'telephony', icon: 'M7 3h10a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zM10 18h4M9 7h6v4H9z' },
  { id: 'groups', key: 'nav.groups', icon: 'M9 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM3 20a6 6 0 0 1 12 0M16 5a3 3 0 0 1 0 6M18 14a5 5 0 0 1 3 6' },
  { id: 'queues', key: 'nav.queues', icon: 'M4 6h16M4 12h10M4 18h6M18 14v6M15 17h6' },
  { id: 'conferences', key: 'nav.conferences', icon: 'M8 10a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM16 10a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM2 20a6 6 0 0 1 12 0M10 20a6 6 0 0 1 12 0' },
  { id: 'ivr', key: 'nav.ivr', icon: 'M5 4h4v4H5zM15 4h4v4h-4zM5 16h4v4H5zM15 16h4v4h-4zM7 8v8M17 8v8M9 6h6' },
  { id: 'voicemail', key: 'nav.voicemail', icon: 'M6.5 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM17.5 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM6.5 15.5h11' },
  { id: 'audio', key: 'nav.audio', icon: 'M9 18V5l11-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z' },
  { id: 'trunks', key: 'nav.trunks', icon: 'M4 12h4l3-7 4 14 3-7h2' },
  { id: 'timectl', key: 'nav.timectl', icon: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2' },
  { id: 'phones', key: 'nav.phones', icon: 'M5 4h14v10H5zM8 18h8M12 14v4M8 21h8' },
  { id: 'phonebook', key: 'nav.phonebook', icon: 'M6 3h12a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H6zM6 3v18M12 10a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM9 15a3 3 0 0 1 6 0' },
  { id: 'security', key: 'nav.security', section: 'system', icon: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6zM9 12l2 2 4-4' },
  { id: 'logs', key: 'nav.logs', admin: true, icon: 'M5 4h14v16H5zM8 8h8M8 12h8M8 16h5' },
  { id: 'settings', key: 'nav.settings', admin: true, icon: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19 12a7 7 0 0 0-.1-1.2l2-1.6-2-3.4-2.4 1a7 7 0 0 0-2-1.2L14 3h-4l-.4 2.6a7 7 0 0 0-2 1.2l-2.4-1-2 3.4 2 1.6A7 7 0 0 0 5 12a7 7 0 0 0 .1 1.2l-2 1.6 2 3.4 2.4-1a7 7 0 0 0 2 1.2L10 21h4l.4-2.6a7 7 0 0 0 2-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2z' },
  { id: 'help', key: 'nav.help', icon: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.5 9a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6V14M12 17h.01' },
];

function currentRoute() {
  const r = location.hash.replace(/^#\//, '').split('/')[0];
  if (!r) return 'dashboard';
  const p = PAGES.find((x) => x.id === r);
  return p && (!p.admin || isAdmin()) ? r : 'notfound';
}

function renderNav() {
  const cur = currentRoute();
  const collapsed = document.body.classList.contains('sb-collapsed');
  $('#nav').innerHTML = PAGES.filter((p) => !p.admin || isAdmin()).map((p) => {
    const label = esc(t(p.key));
    return `${p.section ? `<div class="sb-section"><span class="sb-label">${esc(t('nav.section.' + p.section))}</span></div>` : ''}<a href="#/${p.id}" class="${p.id === cur ? 'active' : ''}"${p.id === cur ? ' aria-current="page"' : ''}${collapsed ? ` title="${label}"` : ''}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${p.icon}"/></svg>
      <span class="sb-label">${label}</span></a>`;
  }).join('');
  const tg = $('#sb-toggle');
  const key = narrow.matches ? 'nav.close' : collapsed ? 'nav.expand' : 'nav.collapse';
  tg.setAttribute('aria-expanded', String(narrow.matches || !collapsed));
  $('#sb-toggle-text').dataset.i18n = key;
  $('#sb-toggle-text').textContent = t(key);
  tg.title = collapsed && !narrow.matches ? t(key) : '';
  $('#logout').title = collapsed ? t('nav.logout') : '';
}

// Sidebar: collapsible on wide screens (remembered), a drawer on narrow ones.
function setCollapsed(on) {
  document.body.classList.toggle('sb-collapsed', on);
  localStorage.setItem('sidebar', on ? 'collapsed' : 'open');
  renderNav();
}
function setDrawer(open) {
  document.body.classList.toggle('sb-open', open);
  $('#sb-backdrop').hidden = !open;
  $('#sb-open').setAttribute('aria-expanded', String(open));
  if (open) { const a = $('#nav a.active') || $('#nav a'); if (a) a.focus(); }
}
document.body.classList.toggle('sb-collapsed', localStorage.getItem('sidebar') === 'collapsed');
$('#sb-toggle').addEventListener('click', () => { if (narrow.matches) { setDrawer(false); $('#sb-open').focus(); } else setCollapsed(!document.body.classList.contains('sb-collapsed')); });
$('#sb-open').addEventListener('click', () => setDrawer(true));
$('#sb-backdrop').addEventListener('click', () => setDrawer(false));
$('#nav').addEventListener('click', (e) => { if (narrow.matches && e.target.closest('a')) setDrawer(false); });
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && document.body.classList.contains('sb-open')) { setDrawer(false); $('#sb-open').focus(); } });
narrow.addEventListener('change', () => { setDrawer(false); renderNav(); });

function render() {
  renderNav();
  const r = currentRoute();
  if (r === 'extensions') return renderExtensions();
  if (r === 'calls') return renderCalls();
  if (r === 'security') return renderSecurity();
  if (r === 'trunks') return renderTrunks();
  if (r === 'timectl') return renderTimeControl();
  if (r === 'groups') return renderGroups();
  if (r === 'audio') return renderAudio();
  if (r === 'voicemail') return renderVoicemail();
  if (r === 'queues') return renderQueues();
  if (r === 'conferences') return renderConferences();
  if (r === 'ivr') return renderIVR();
  if (r === 'phones') return renderPhones();
  if (r === 'phonebook') return renderPhonebook();
  if (r === 'dashboard') return renderDashboard();
  if (r === 'logs') return renderLogs();
  if (r === 'settings') return renderSettings();
  if (r === 'help') return renderHelp();
  $('#view').innerHTML = `
    <div class="card soon-box"><img src="/img/rufus-support.webp" alt="" width="200" height="200">
      <h1>${esc(t('notfound.title'))}</h1>
      <p class="muted">${esc(t('notfound.text'))}</p>
      <p><a class="btn primary" href="#/dashboard">${esc(t('notfound.back'))}</a></p></div>`;
}

window.addEventListener('hashchange', () => { if (S.me) render(); });
// The skip link must not change the hash, which is the router's.
document.querySelector('.skip').addEventListener('click', (e) => { e.preventDefault(); $('#view').focus(); });

// ---------- extensions ----------
const PERMS = ['internal', 'national', 'mobile', 'international', 'special'];
const STATUSES = ['idle', 'busy', 'ringing', 'dnd', 'offline'];

async function loadExtensions() {
  try {
    const list = await api('GET', '/extensions');
    S.exts = new Map(list.map((x) => [x.id, x]));
    renderExtensionRows();
  } catch (e) { toast(e.message, true); }
}

function renderExtensions() {
  $('#view').innerHTML = `
    <div class="page-head">
      <div><h1>${esc(t('ext.title'))}</h1><p>${esc(t('ext.subtitle'))}</p></div>
      <button class="btn primary" id="ext-new">${esc(t('ext.new'))}</button>
    </div>
    <div class="layout">
      <div class="main">
        <div class="chips" id="status-chips"></div>
        <div class="toolbar">
          <label class="search"><span class="sr">${esc(t('ext.search'))}</span>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#7A8395" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
            <input id="ext-q" placeholder="${esc(t('ext.search'))}" value="${esc(S.filter.q)}"></label>
        </div>
        <div class="card table-wrap" id="ext-table"></div>
      </div>
      <aside class="side" id="ext-panel"></aside>
    </div>`;
  $('#ext-new').addEventListener('click', () => openExtensionDialog(null));
  $('#ext-q').addEventListener('input', (e) => { S.filter.q = e.target.value; renderExtensionRows(); });
  loadExtensions();
}

function statusBadge(st) {
  return `<span class="status st-${esc(st)}"><span class="d"></span>${esc(t('status.' + st))}</span>`;
}

function activity(x) {
  const c = x.call;
  if (!c) return `<span class="muted">–</span>`;
  const other = c.from.number === x.number ? c.to : c.from;
  const dir = c.from.number === x.number ? '→' : '←';
  const label = `${dir} ${esc(other.name || other.number)} <span class="muted">(${esc(other.number)})</span>`;
  if (c.state === 'answered' && c.answered_at) {
    return `${label} · <span class="mono" data-since="${esc(c.answered_at)}">${fmtDuration((Date.now() - new Date(c.answered_at)) / 1000)}</span>`;
  }
  return `${label} · ${esc(t('call.ringing'))}`;
}

function renderExtensionRows() {
  const tbl = $('#ext-table');
  if (!tbl) return;
  const all = [...S.exts.values()];
  const counts = Object.fromEntries(STATUSES.map((s) => [s, 0]));
  all.forEach((x) => { counts[x.status] = (counts[x.status] || 0) + 1; });
  const chips = [{ id: '', label: t('ext.filter.all'), n: all.length }].concat(STATUSES.map((s) => ({ id: s, label: t('status.' + s), n: counts[s] })));
  $('#status-chips').innerHTML = chips.map((c) =>
    `<button class="chip${S.filter.status === c.id ? ' active' : ''}" data-status="${c.id}">${c.id ? `<span class="d" style="background:var(--${{ idle: 'green', busy: 'red', ringing: 'yellow', dnd: 'purple', offline: 'gray' }[c.id]})"></span>` : ''}${esc(c.label)} <span class="n">${c.n}</span></button>`).join('');
  $('#status-chips').querySelectorAll('.chip').forEach((b) => b.addEventListener('click', () => { S.filter.status = b.dataset.status; renderExtensionRows(); }));

  const q = S.filter.q.trim().toLowerCase();
  const rows = all.filter((x) => (!S.filter.status || x.status === S.filter.status) && (!q || (x.number + ' ' + x.name).toLowerCase().includes(q)));
  if (!all.length) {
    tbl.innerHTML = `<div class="empty"><img src="/img/rufus-switchboard.webp" alt="" width="120" height="120"><strong>${esc(t('ext.empty.title'))}</strong><span>${esc(t('ext.empty.text'))}</span></div>`;
  } else {
    tbl.innerHTML = `<table class="t" style="min-width:680px"><thead><tr>
      <th style="width:26%">${esc(t('ext.col.extension'))}</th><th style="width:14%">${esc(t('ext.col.status'))}</th>
      <th style="width:30%">${esc(t('ext.col.activity'))}</th><th style="width:20%">${esc(t('ext.col.device'))}</th><th class="right" style="width:10%"><span class="sr">${esc(t('common.actions'))}</span></th>
      </tr></thead><tbody>${rows.map((x) => `
      <tr class="clickable${x.id === S.selected ? ' sel' : ''}${x.status === 'ringing' ? ' ring' : ''}" data-id="${x.id}">
        <td><div class="who"><span class="avatar">${esc(initials(x.name))}</span><div><b>${esc(x.name)}</b><small>${esc(x.number)}${x.enabled ? '' : ' · ' + esc(t('ext.disabled'))}</small></div></div></td>
        <td>${statusBadge(x.status)}</td>
        <td>${activity(x)}</td>
        <td>${x.device ? `${esc(x.device.model || '?')}<br><small class="muted mono">${esc(x.device.last_ip)}</small>` : '<span class="muted">–</span>'}</td>
        <td class="right"><button class="btn small" data-edit="${x.id}">${esc(t('common.edit'))}</button></td>
      </tr>`).join('')}</tbody></table>`;
    tbl.querySelectorAll('tr[data-id]').forEach((tr) => tr.addEventListener('click', (e) => {
      if (e.target.closest('[data-edit]')) return;
      S.selected = Number(tr.dataset.id);
      renderExtensionRows();
    }));
    tbl.querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', () => openExtensionDialog(S.exts.get(Number(b.dataset.edit)))));
  }
  renderPanel();
}

function renderPanel() {
  const el = $('#ext-panel');
  if (!el) return;
  const x = S.exts.get(S.selected);
  if (!x) { el.innerHTML = `<div class="card card-pad muted">${esc(t('ext.panel.hint'))}</div>`; return; }
  const reg = x.registrations[0];
  el.innerHTML = `<div class="card panel">
    <div class="head"><span class="avatar">${esc(initials(x.name))}</span><div><h2>${esc(x.name)}</h2><span class="muted">${esc(x.number)}</span></div></div>
    <dl class="kv">
      <dt>${esc(t('ext.col.status'))}</dt><dd>${statusBadge(x.status)}</dd>
      <dt>${esc(t('ext.field.email'))}</dt><dd>${esc(x.email || '–')}</dd>
      <dt>${esc(t('ext.field.codecs'))}</dt><dd>${esc(x.codecs.map((c) => t('codec.' + c)).join(', '))}</dd>
      <dt>${esc(t('ext.col.device'))}</dt><dd>${x.device ? `${esc(x.device.model)} <span class="muted">${esc(x.device.firmware)}</span>` : '–'}</dd>
      <dt>${esc(t('ext.panel.address'))}</dt><dd class="mono">${reg ? esc(reg.source) + ' ' + esc(reg.transport) : '–'}${reg && reg.nat ? ` <span class="badge blue">NAT</span>` : ''}</dd>
      <dt>${esc(t('ext.panel.registered_until'))}</dt><dd>${reg ? esc(fmtTime(reg.expires_at)) : '–'}</dd>
    </dl>
    <h3>${esc(t('ext.panel.recent_calls'))}</h3><ul class="mini" id="recent"><li class="muted">…</li></ul>
    <p class="panel-more"><a href="${esc(callsHref('all', 0, x.number))}">${esc(t('calls.show_all'))}</a></p>
    <div class="actions">
      <button class="btn" id="p-dnd">${esc(t(x.dnd ? 'ext.action.dnd_off' : 'ext.action.dnd_on'))}</button>
      <button class="btn" id="p-cred">${esc(t('ext.action.credentials'))}</button>
      <button class="btn" id="p-blf">${esc(t('blf.button'))}</button>
      ${x.call ? `<button class="btn danger" id="p-hangup">${esc(t('ext.action.hangup'))}</button>` : ''}
    </div></div>`;
  $('#p-dnd').addEventListener('click', async () => {
    try { await api('PATCH', `/extensions/${x.id}`, { dnd: !x.dnd }); } catch (e) { toast(e.message, true); }
  });
  $('#p-cred').addEventListener('click', () => showCredentials(x));
  $('#p-blf').addEventListener('click', () => blfDialog(x));
  if (x.call) $('#p-hangup').addEventListener('click', () => api('DELETE', `/calls/${x.call.id}`).catch((e) => toast(e.message, true)));
  api('GET', `/call-records?number=${encodeURIComponent(x.number)}&limit=5`).then((recs) => {
    const ul = $('#recent');
    if (!ul) return;
    ul.innerHTML = recs.length ? recs.map((r) => {
      const out = r.from_number === x.number;
      const blockable = !out && r.direction === 'inbound' && r.from_number && isAdmin();
      const rec = r.recorded && isAdmin() ? ` <button class="btn small ghost" data-rec="${r.id}" title="${esc(t('rec.play'))}" aria-label="${esc(t('rec.play'))}">▶</button>` : '';
      return `<li><span>${out ? '→' : '←'} ${esc(out ? r.to_number : r.from_name || r.from_number)} <span class="badge${r.result === 'answered' ? '' : ' red'}">${esc(t('result.' + r.result))}</span></span><span class="muted">${esc(fmtTime(r.started_at))}${rec}${blockable ? ` <button class="btn small ghost" data-block-num="${esc(r.from_number)}" title="${esc(t('block.this'))}" aria-label="${esc(t('block.this'))}: ${esc(r.from_number)}">⊘</button>` : ''}</span></li>`;
    }).join('') : `<li class="muted">${esc(t('ext.panel.no_calls'))}</li>`;
    ul.querySelectorAll('[data-block-num]').forEach((b) => b.addEventListener('click', () => blockDialog(null, b.dataset.blockNum)));
    ul.querySelectorAll('[data-rec]').forEach((b) => b.addEventListener('click', () => recordingDialog(recs.find((r) => String(r.id) === b.dataset.rec))));
  }).catch(() => {});
}

// plays (and deletes) the recording of a logged call
function recordingDialog(r, after) {
  if (!r) return;
  const d = $('#dialog');
  d.innerHTML = `<form method="dialog">
    <h2>${esc(t('rec.title'))}</h2>
    <p class="muted">${esc(r.from_name || r.from_number)} → ${esc(r.to_name || r.to_number)} · ${esc(fmtTime(r.started_at))} · ${esc(fmtDuration(r.duration_s))}</p>
    <audio controls preload="none" src="/api/v1/call-records/${r.id}/recording" style="width:100%"></audio>
    <p class="hint">${esc(t('rec.channels'))}</p>
    <div class="buttons"><button type="button" class="btn danger" id="rec-del" style="margin-right:auto">${esc(t('common.delete'))}</button>
      <a class="btn" href="/api/v1/call-records/${r.id}/recording" download>${esc(t('rec.download'))}</a>
      <button class="btn primary" value="ok">${esc(t('common.close'))}</button></div></form>`;
  $('#rec-del', d).addEventListener('click', async () => {
    if (!confirm(t('rec.confirm_delete'))) return;
    try { await api('DELETE', `/call-records/${r.id}/recording`); d.close(); toast(t('rec.deleted')); if (after) after(); } catch (e) { toast(e.message, true); }
  });
  d.showModal();
}

async function showCredentials(x) {
  try {
    const c = await api('GET', `/extensions/${x.id}/sip-credentials`);
    credentialsDialog(x, c);
  } catch (e) { toast(e.message, true); }
}

function credentialsDialog(x, c) {
  const d = $('#dialog');
  d.innerHTML = `<form method="dialog">
    <h2>${esc(t('cred.title', { number: x.number }))}</h2>
    <p class="muted">${esc(t('cred.text'))}</p>
    <dl class="kv" style="padding:0">
      <dt>${esc(t('cred.server'))}</dt><dd class="mono">${esc(location.hostname)}</dd>
      <dt>${esc(t('cred.username'))}</dt><dd class="mono">${esc(c.username)}</dd>
      <dt>${esc(t('cred.password'))}</dt><dd><span class="secret"><code>${esc(c.password)}</code><button type="button" class="btn small" id="copy">${esc(t('common.copy'))}</button></span></dd>
      <dt>${esc(t('cred.realm'))}</dt><dd class="mono">${esc(c.realm)}</dd>
    </dl>
    <div class="buttons"><button class="btn primary" value="ok">${esc(t('common.close'))}</button></div></form>`;
  $('#copy', d).addEventListener('click', () => navigator.clipboard.writeText(c.password).then(() => toast(t('common.copied'))));
  d.showModal();
}

function openExtensionDialog(x) {
  const isNew = !x;
  const codecsOrder = x ? x.codecs.concat(['g722', 'pcma', 'pcmu', 'opus'].filter((c) => !x.codecs.includes(c))) : ['g722', 'pcma', 'pcmu', 'opus'];
  const active = new Set(x ? x.codecs : codecsOrder);
  const d = $('#dialog');
  d.innerHTML = `<form id="ext-form">
    <h2>${esc(t(isNew ? 'ext.dialog.new' : 'ext.dialog.edit'))}</h2>
    <div class="grid2">
      <label>${esc(t('ext.field.number'))}<input name="number" required pattern="[1-9][0-9]{1,5}" value="${esc(x ? x.number : '')}" inputmode="numeric"><span class="hint">${esc(t('ext.field.number_hint'))}</span></label>
      <label>${esc(t('ext.field.name'))}<input name="name" required maxlength="100" value="${esc(x ? x.name : '')}"></label>
    </div>
    <div class="grid2">
      <label>${esc(t('ext.field.email'))}<input name="email" type="email" value="${esc(x ? x.email : '')}"></label>
      <label>${esc(t('ext.field.language'))}<select name="language">${S.languages.map((l) => `<option value="${esc(l.code)}"${(x ? x.language : S.lang) === l.code ? ' selected' : ''}>${esc(l.name)}</option>`).join('')}</select></label>
    </div>
    <div><span style="font-weight:500">${esc(t('ext.field.codecs'))}</span> <span class="hint">${esc(t('ext.field.codecs_hint'))}</span>
      <div class="codecs" id="codecs" style="margin-top:6px">${codecsOrder.map((c) => `
        <div class="codec" data-codec="${c}"><input type="checkbox" ${active.has(c) ? 'checked' : ''} aria-label="${esc(t('codec.' + c))}"><span class="grow">${esc(t('codec.' + c))}</span>
        <button type="button" class="btn small ghost" data-up aria-label="${esc(t('common.up'))}">↑</button><button type="button" class="btn small ghost" data-down aria-label="${esc(t('common.down'))}">↓</button></div>`).join('')}</div></div>
    <label>${esc(t('ext.field.outbound_cid'))}<input name="outbound_cid" maxlength="32" value="${esc(x ? x.outbound_cid : '')}" inputmode="tel"><span class="hint">${esc(t('ext.field.outbound_cid_hint'))}</span></label>
    <label class="row"><input type="checkbox" name="hide_number" ${x && x.hide_number ? 'checked' : ''}>${esc(t('ext.field.hide_number'))}</label>
    <label>${esc(t('ext.field.record'))}<select name="record">${['default', 'always', 'never'].map((v) => `<option value="${v}"${(x ? x.record || 'default' : 'default') === v ? ' selected' : ''}>${esc(t('ext.record.' + v))}</option>`).join('')}</select></label>
    <div><span style="font-weight:500">${esc(t('fwd.title'))}</span> <span class="hint">${esc(t('fwd.hint'))}</span>
      <div class="grid2" style="margin-top:6px">
        <label>${esc(t('fwd.always'))}<input name="fwd_always" value="${esc(x ? x.forward.always : '')}" inputmode="tel"></label>
        <label>${esc(t('fwd.busy'))}<input name="fwd_busy" value="${esc(x ? x.forward.busy : '')}" inputmode="tel"></label>
        <label>${esc(t('fwd.no_answer'))}<span style="display:flex;gap:6px;align-items:center"><input name="fwd_no_answer" value="${esc(x ? x.forward.no_answer : '')}" inputmode="tel" style="flex:1">
          <input name="fwd_secs" type="number" min="5" max="300" value="${x ? x.forward.no_answer_seconds || 20 : 20}" style="width:72px" aria-label="${esc(t('chain.field.seconds'))}"><span class="muted">s</span></span></label>
        <label>${esc(t('fwd.offline'))}<input name="fwd_offline" value="${esc(x ? x.forward.offline : '')}" inputmode="tel"></label>
      </div></div>
    <div><span style="font-weight:500">${esc(t('perm.title'))}</span>
      <div class="perms" id="perms">${PERMS.map((p) => `<label class="row"><input type="checkbox" name="perm_${p}" ${['internal', 'national', 'mobile'].includes(p) ? 'checked' : ''}>${esc(t('perm.' + p))}</label>`).join('')}</div>
      <span class="hint">${esc(t('perm.hint'))}</span></div>
    <label class="row"><input type="checkbox" name="enabled" ${!x || x.enabled ? 'checked' : ''}>${esc(t('ext.field.enabled'))}</label>
    ${isNew ? '' : `<div class="field"><span>${esc(t('ext.field.sip_password'))}</span>
      <span class="secret"><code id="ext-pw" aria-live="polite">••••••••••••</code>
        <button type="button" class="btn small" id="ext-pw-show" aria-pressed="false">${esc(t('common.show'))}</button>
        <button type="button" class="btn small" id="ext-pw-copy">${esc(t('common.copy'))}</button></span></div>
    <label class="row"><input type="checkbox" name="newpw">${esc(t('ext.field.new_password'))}</label>`}
    <p class="error" id="ext-err" hidden></p>
    <div class="buttons">
      ${isNew ? '' : `<button type="button" class="btn danger" id="ext-del" style="margin-right:auto">${esc(t('common.delete'))}</button>`}
      <button type="button" class="btn" id="ext-cancel">${esc(t('common.cancel'))}</button>
      <button class="btn primary">${esc(t('common.save'))}</button>
    </div></form>`;
  const box = $('#codecs', d);
  box.addEventListener('click', (e) => {
    const row = e.target.closest('.codec');
    if (!row) return;
    if (e.target.matches('[data-up]') && row.previousElementSibling) box.insertBefore(row, row.previousElementSibling);
    if (e.target.matches('[data-down]') && row.nextElementSibling) box.insertBefore(row.nextElementSibling, row);
  });
  $('#ext-cancel', d).addEventListener('click', () => d.close());
  if (!isNew) {
    let pw = null;
    const loadPw = async () => { if (pw === null) pw = (await api('GET', `/extensions/${x.id}/sip-credentials`)).password; return pw; };
    $('#ext-pw-show', d).addEventListener('click', async (e) => {
      const b = e.currentTarget; const shown = b.getAttribute('aria-pressed') === 'true';
      try {
        $('#ext-pw', d).textContent = shown ? '••••••••••••' : await loadPw();
        b.setAttribute('aria-pressed', String(!shown)); b.textContent = t(shown ? 'common.show' : 'common.hide');
      } catch (err) { toast(err.message, true); }
    });
    $('#ext-pw-copy', d).addEventListener('click', async () => {
      try { await navigator.clipboard.writeText(await loadPw()); toast(t('common.copied')); } catch (err) { toast(err.message, true); }
    });
  }
  if (!isNew) {
    $('#ext-del', d).addEventListener('click', async () => {
      if (!confirm(t('ext.confirm_delete', { name: x.name, number: x.number }))) return;
      try { await api('DELETE', `/extensions/${x.id}`); d.close(); S.selected = null; toast(t('ext.deleted')); } catch (e) { toast(e.message, true); }
    });
  }
  $('#ext-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    const codecs = [...box.querySelectorAll('.codec')].filter((r) => $('input', r).checked).map((r) => r.dataset.codec);
    const body = { number: f.number.value.trim(), name: f.name.value.trim(), email: f.email.value.trim(), language: f.language.value, codecs, enabled: f.enabled.checked, outbound_cid: f.outbound_cid.value.trim(), hide_number: f.hide_number.checked, record: f.record.value,
      forward: { always: f.fwd_always.value.trim(), busy: f.fwd_busy.value.trim(), no_answer: f.fwd_no_answer.value.trim(), no_answer_seconds: Number(f.fwd_secs.value) || 20, offline: f.fwd_offline.value.trim() } };
    const perms = Object.fromEntries(PERMS.map((p) => [p, f['perm_' + p].checked]));
    perms.allowed_trunks = S.permTrunks || [];
    const err = $('#ext-err', d);
    if (!codecs.length) { err.textContent = t('ext.error.codecs'); err.hidden = false; return; }
    try {
      if (isNew) {
        const res = await api('POST', '/extensions', body);
        await api('PUT', `/extensions/${res.id}/permissions`, perms);
        d.close();
        S.selected = res.id;
        credentialsDialog(res, res.sip);
      } else {
        await api('PATCH', `/extensions/${x.id}`, body);
        await api('PUT', `/extensions/${x.id}/permissions`, perms);
        if (f.newpw.checked) {
          const c = await api('POST', `/extensions/${x.id}/sip-password`);
          d.close();
          credentialsDialog(x, c);
        } else {
          d.close();
          toast(t('common.saved'));
        }
      }
      loadExtensions();
    } catch (ex) { err.textContent = ex.message; err.hidden = false; }
  });
  d.showModal();
  $('input[name=' + (isNew ? 'number' : 'name') + ']', d).focus();
  S.permTrunks = [];
  if (!isNew) {
    api('GET', `/extensions/${x.id}/permissions`).then((p) => {
      PERMS.forEach((k) => { const el = d.querySelector(`[name=perm_${k}]`); if (el) el.checked = p[k]; });
      S.permTrunks = p.allowed_trunks;
    }).catch((e) => toast(e.message, true));
  }
}

// ---------- security & bans ----------
async function renderSecurity() {
  const view = $('#view');
  if (!view.querySelector('#sec-root')) {
    view.innerHTML = `<div id="sec-root">
      <div class="page-head"><div><h1>${esc(t('security.title'))}</h1><p>${esc(t('security.subtitle'))}</p></div>
        <button class="btn" id="ban-new">${esc(t('security.ban_manual'))}</button></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('security.bans'))}</h2>
          <label class="row" style="font-weight:400"><input type="checkbox" id="ban-all">${esc(t('security.show_all'))}</label></div>
          <div class="table-wrap" id="ban-table"></div></div>
        <div class="card" id="block-card"><div class="section-title"><h2>${esc(t('block.title'))}</h2>
          <span class="row" style="gap:8px"><button class="btn small" id="block-import">${esc(t('block.import'))}</button><button class="btn small" id="block-new">${esc(t('block.new'))}</button></span></div>
          <p class="muted" style="margin:12px 20px 0">${esc(t('block.hint'))}</p>
          <div class="table-wrap" id="block-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('security.rules'))}</h2></div><div class="table-wrap" id="rule-table"></div></div>
      </div>
      <aside class="side"><div class="card"><div class="section-title"><h2>${esc(t('security.allowlist'))}</h2></div>
        <p class="muted" style="margin:12px 20px 0">${esc(t('security.allowlist_hint'))}</p>
        <ul class="mini" id="allow-list"></ul>
        <form id="allow-form" style="display:flex;gap:8px;padding:0 20px 20px;flex-wrap:wrap">
          <input name="cidr" required placeholder="192.168.1.0/24" style="flex:1 1 140px" aria-label="${esc(t('security.allow_cidr'))}">
          <input name="note" placeholder="${esc(t('security.allow_note'))}" style="flex:1 1 120px" aria-label="${esc(t('security.allow_note'))}">
          <button class="btn">${esc(t('common.add'))}</button></form>
      </div>
      <div class="card"><div class="section-title"><h2>${esc(t('block.anon.title'))}</h2><button class="btn small" id="anon-edit">${esc(t('common.edit'))}</button></div>
        <p class="card-pad" id="anon-text" style="margin:0"></p></div></aside></div></div>`;
    $('#block-new').addEventListener('click', () => blockDialog());
    $('#block-import').addEventListener('click', blockImportDialog);
    $('#anon-edit').addEventListener('click', anonDialog);
    $('#ban-all').addEventListener('change', renderSecurity);
    $('#ban-new').addEventListener('click', manualBanDialog);
    $('#allow-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      try { await api('POST', '/security/allowlist', { cidr: e.target.cidr.value.trim(), note: e.target.note.value.trim() }); e.target.reset(); renderSecurity(); } catch (ex) { toast(ex.message, true); }
    });
  }
  try {
    const all = $('#ban-all').checked;
    const [bans, allow, rules] = await Promise.all([
      api('GET', '/security/bans' + (all ? '?all=true' : '')), api('GET', '/security/allowlist'), api('GET', '/security/rules')]);
    const bt = $('#ban-table');
    bt.innerHTML = !bans.length ? `<div class="empty">${esc(t('security.no_bans'))}</div>` : `<table class="t" style="min-width:720px"><thead><tr>
      <th>${esc(t('security.col.ip'))}</th><th>${esc(t('security.col.scope'))}</th><th>${esc(t('security.col.reason'))}</th><th>${esc(t('security.col.until'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead>
      <tbody>${bans.map((b) => `<tr>
        <td class="mono">${esc(b.ip)}${b.strikes > 1 ? ` <span class="badge red">${esc(t('security.strikes', { n: b.strikes }))}</span>` : ''}</td>
        <td>${esc(t('scope.' + b.scope))}</td>
        <td>${esc(b.reason)}${b.attempts ? ` <span class="muted">(${esc(t('security.attempts', { n: b.attempts }))})</span>` : ''}</td>
        <td>${b.permanent ? esc(t('security.permanent')) : esc(fmtTime(b.banned_until))}${b.active ? '' : ` <span class="badge">${esc(t(b.lifted_at ? 'security.lifted' : 'security.expired'))}</span>`}</td>
        <td class="right" style="white-space:nowrap">${b.active ? `<button class="btn small" data-unban="${esc(b.ip)}">${esc(t('security.unban'))}</button>
          ${b.permanent ? '' : `<button class="btn small danger" data-perm="${b.id}">${esc(t('security.make_permanent'))}</button>`}` : ''}</td>
      </tr>`).join('')}</tbody></table>`;
    bt.querySelectorAll('[data-unban]').forEach((b) => b.addEventListener('click', async () => {
      try { await api('DELETE', '/security/bans/' + encodeURIComponent(b.dataset.unban)); toast(t('security.toast.unbanned', { ip: b.dataset.unban })); renderSecurity(); } catch (e) { toast(e.message, true); }
    }));
    bt.querySelectorAll('[data-perm]').forEach((b) => b.addEventListener('click', async () => {
      try { await api('POST', `/security/bans/${b.dataset.perm}/permanent`); renderSecurity(); } catch (e) { toast(e.message, true); }
    }));

    $('#allow-list').innerHTML = allow.length ? allow.map((a) => `<li><span><span class="mono">${esc(a.cidr)}</span> <span class="muted">${esc(a.note)}</span></span><button class="btn small ghost" data-allow-del="${a.id}" aria-label="${esc(t('common.delete'))}">✕</button></li>`).join('')
      : `<li class="muted">${esc(t('security.allow_empty'))}</li>`;
    $('#allow-list').querySelectorAll('[data-allow-del]').forEach((b) => b.addEventListener('click', async () => {
      try { await api('DELETE', '/security/allowlist/' + b.dataset.allowDel); renderSecurity(); } catch (e) { toast(e.message, true); }
    }));

    $('#rule-table').innerHTML = `<table class="t"><thead><tr><th>${esc(t('security.col.scope'))}</th><th>${esc(t('security.rule.attempts'))}</th><th>${esc(t('security.rule.window'))}</th><th>${esc(t('security.rule.ban'))}</th><th>${esc(t('security.rule.enabled'))}</th></tr></thead>
      <tbody>${rules.map((r) => `<tr><td>${esc(t('scope.' + r.scope))}</td><td>${r.max_attempts}</td><td>${esc(t('common.minutes', { n: Math.round(r.window_seconds / 60) }))}</td>
      <td>${esc(t('security.rule.ban_text', { first: Math.round(r.ban_seconds / 60), max: Math.round(r.max_ban_seconds / 3600) }))}</td><td>${r.enabled ? '✓' : '–'}</td></tr>`).join('')}</tbody></table>`;
    await renderBlocklist();
  } catch (e) { toast(e.message, true); }
}

// ---------- block list ----------
async function renderBlocklist() {
  const [list, anon] = await Promise.all([api('GET', '/blocklist'), api('GET', '/blocklist/anonymous')]);
  S.blocklist = list; S.anonPolicy = anon;
  if (!S.routing && (anon.action === 'target' || list.some((b) => b.action === 'target'))) await blockTargets();
  const tb = $('#block-table');
  if (!tb) return;
  const action = (b) => b.action === 'target' ? t('block.action.target_to', { target: targetLabel(b.target_type, b.target) }) : t('block.action.' + b.action);
  tb.innerHTML = !list.length ? `<div class="empty">${esc(t('block.empty'))}</div>` : `<table class="t" style="min-width:640px"><thead><tr>
    <th>${esc(t('block.col.pattern'))}</th><th>${esc(t('block.col.action'))}</th><th>${esc(t('block.col.hits'))}</th><th>${esc(t('block.col.note'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead>
    <tbody>${list.map((b) => {
      const expired = b.expires_at && new Date(b.expires_at) < new Date();
      return `<tr${expired ? ' class="muted"' : ''}><td class="mono">${esc(b.pattern)}${b.expires_at ? ` <span class="badge">${esc(t(expired ? 'block.expired' : 'block.until', { date: fmtTime(b.expires_at) }))}</span>` : ''}</td>
      <td>${esc(action(b))}</td><td>${b.hits}${b.last_hit_at ? ` <span class="muted">(${esc(fmtTime(b.last_hit_at))})</span>` : ''}</td><td>${esc(b.note || '')}</td>
      <td class="right"><button class="btn small" data-block="${b.id}">${esc(t('common.edit'))}</button></td></tr>`; }).join('')}</tbody></table>`;
  tb.querySelectorAll('[data-block]').forEach((b) => b.addEventListener('click', () => blockDialog(list.find((x) => x.id === Number(b.dataset.block)))));
  const at = $('#anon-text');
  if (at) at.textContent = anon.action === 'target' ? t('block.action.target_to', { target: targetLabel(anon.target_type, anon.target) }) : t('block.anon.' + anon.action);
}

async function blockTargets() {
  if (!S.routing) { try { await loadRouting(); } catch { /* targets stay empty */ } }
  return targetOptions();
}

async function blockDialog(b, preset) {
  const opts = await blockTargets();
  const cur = b ? (b.action === 'target' ? 'target:' + b.target_type + ':' + b.target : b.action) : 'reject';
  formDialog({
    title: t(b ? 'block.edit' : 'block.new'),
    fields: [
      { name: 'pattern', label: t('block.col.pattern'), required: true, value: b ? b.pattern : preset || '', placeholder: '+49900*', hint: t('block.pattern_hint'), wide: true },
      { name: 'action', label: t('block.col.action'), type: 'select', value: cur, wide: true,
        options: [['reject', t('block.action.reject')], ['announce', t('block.action.announce')], ...opts.map(([v, l]) => ['target:' + v, t('block.action.target_to', { target: l })])] },
      { name: 'note', label: t('block.col.note'), value: b ? b.note : '' },
      { name: 'expires', label: t('block.expires'), type: 'date', value: b && b.expires_at ? b.expires_at.slice(0, 10) : '' },
    ],
    onSubmit: async (v) => {
      const body = { pattern: v.pattern, note: v.note, action: v.action };
      if (v.action.startsWith('target:')) { const [, type, ...rest] = v.action.split(':'); Object.assign(body, { action: 'target', target_type: type, target: rest.join(':') }); }
      if (v.expires) body.expires_at = new Date(v.expires + 'T23:59:59').toISOString();
      if (b) await api('PUT', `/blocklist/${b.id}`, body); else await api('POST', '/blocklist', body);
      toast(t('block.saved')); renderBlocklist();
    },
    onDelete: b ? async () => { await api('DELETE', `/blocklist/${b.id}`); renderBlocklist(); return true; } : null,
  });
}

function blockImportDialog() {
  const d = $('#dialog');
  d.innerHTML = `<form id="bi-form"><h2>${esc(t('block.import'))}</h2>
    <label>${esc(t('block.import_label'))}<textarea name="list" rows="8" placeholder="+49900*;${esc(t('block.col.note'))}"></textarea><span class="hint">${esc(t('block.import_hint'))}</span></label>
    <label>${esc(t('block.import_file'))}<input type="file" name="file" accept=".csv,.txt,text/csv,text/plain"></label>
    <p class="error" id="bi-err" hidden></p>
    <div class="buttons"><button type="button" class="btn" id="bi-cancel">${esc(t('common.cancel'))}</button><button class="btn primary">${esc(t('block.import'))}</button></div></form>`;
  $('#bi-cancel', d).addEventListener('click', () => d.close());
  $('[name=file]', d).addEventListener('change', async (e) => { const f = e.target.files[0]; if (f) $('[name=list]', d).value = await f.text(); });
  $('#bi-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    let ok = 0, failed = 0;
    for (const line of e.target.list.value.split(/\r?\n/)) {
      const [pattern, ...note] = line.split(/[;,\t]/);
      if (!pattern || !pattern.trim() || /^[a-z]/i.test(pattern.trim())) continue;
      try { await api('POST', '/blocklist', { pattern: pattern.trim(), note: note.join(' ').trim() }); ok++; } catch { failed++; }
    }
    d.close(); toast(t('block.imported', { n: ok, failed })); renderBlocklist();
  });
  d.showModal();
}

async function anonDialog() {
  const opts = await blockTargets();
  const p = S.anonPolicy || { action: 'allow' };
  let scheds = [];
  try { scheds = await api('GET', '/schedules'); } catch { /* none */ }
  formDialog({
    title: t('block.anon.title'),
    fields: [
      { name: 'action', label: t('block.col.action'), type: 'select', wide: true, value: p.action === 'target' ? 'target:' + p.target_type + ':' + p.target : p.action,
        options: [['allow', t('block.anon.allow')], ['reject', t('block.anon.reject')], ['announce', t('block.anon.announce')], ...opts.map(([v, l]) => ['target:' + v, t('block.action.target_to', { target: l })])] },
      { name: 'schedule', label: t('block.anon.schedule'), type: 'select', wide: true, value: p.schedule_id || '', hint: t('block.anon.schedule_hint'),
        options: [['', t('block.anon.always')], ...scheds.map((s) => [s.id, s.name])] },
    ],
    onSubmit: async (v) => {
      const body = { action: v.action, schedule_id: v.schedule ? Number(v.schedule) : 0 };
      if (v.action.startsWith('target:')) { const [, type, ...rest] = v.action.split(':'); Object.assign(body, { action: 'target', target_type: type, target: rest.join(':') }); }
      await api('PUT', '/blocklist/anonymous', body); toast(t('block.saved')); renderBlocklist();
    },
  });
}

function manualBanDialog() {
  const d = $('#dialog');
  d.innerHTML = `<form id="ban-form"><h2>${esc(t('security.ban_manual'))}</h2>
    <label>${esc(t('security.col.ip'))}<input name="ip" required placeholder="203.0.113.7"></label>
    <label>${esc(t('security.col.reason'))}<input name="reason" maxlength="200"></label>
    <p class="error" id="ban-err" hidden></p>
    <div class="buttons"><button type="button" class="btn" id="ban-cancel">${esc(t('common.cancel'))}</button><button class="btn primary">${esc(t('security.ban'))}</button></div></form>`;
  $('#ban-cancel', d).addEventListener('click', () => d.close());
  $('#ban-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    try { await api('POST', '/security/bans', { ip: e.target.ip.value.trim(), reason: e.target.reason.value.trim() }); d.close(); renderSecurity(); }
    catch (ex) { const err = $('#ban-err', d); err.textContent = ex.message; err.hidden = false; }
  });
  d.showModal();
}

// ---------- trunks & routing ----------
const TRUNK_COLOR = { ok: 'idle', static: 'idle', registering: 'ringing', failed: 'busy', disabled: 'offline' };

function trunkBadge(st) {
  return `<span class="status st-${TRUNK_COLOR[st.state] || 'offline'}"><span class="d"></span>${esc(t('trunk.state.' + st.state))}</span>`;
}

// formDialog builds a dialog from a field list.
// field: {name, label, type: text|number|password|checkbox|select, value, options:[[v,label]], hint, required, pattern, placeholder}
function formDialog({ title, fields, onSubmit, onDelete, extra }) {
  const d = $('#dialog');
  const input = (f) => {
    const attrs = `name="${f.name}"${f.required ? ' required' : ''}${f.pattern ? ` pattern="${esc(f.pattern)}"` : ''}${f.placeholder ? ` placeholder="${esc(f.placeholder)}"` : ''}`;
    if (f.type === 'checkbox') return `<label class="row"><input type="checkbox" ${attrs}${f.value ? ' checked' : ''}>${esc(f.label)}</label>`;
    let ctl;
    if (f.type === 'select') ctl = `<select ${attrs}>${f.options.map(([v, l]) => `<option value="${esc(v)}"${String(f.value ?? '') === String(v) ? ' selected' : ''}>${esc(l)}</option>`).join('')}</select>`;
    else ctl = `<input type="${f.type || 'text'}" ${attrs} value="${esc(f.value ?? '')}"${f.type === 'password' ? ' autocomplete="new-password"' : ''}>`;
    return `<label>${esc(f.label)}${ctl}${f.hint ? `<span class="hint">${esc(f.hint)}</span>` : ''}</label>`;
  };
  // fields side by side in pairs, checkboxes on their own
  let html = '';
  for (let i = 0; i < fields.length; i++) {
    const f = fields[i];
    if (f.type === 'checkbox' || f.wide) { html += input(f); continue; }
    const g = fields[i + 1];
    if (g && g.type !== 'checkbox' && !g.wide) { html += `<div class="grid2">${input(f)}${input(g)}</div>`; i++; } else html += input(f);
  }
  d.innerHTML = `<form id="fd-form"><h2>${esc(title)}</h2>${html}${extra || ''}
    <p class="error" id="fd-err" hidden></p>
    <div class="buttons">
      ${onDelete ? `<button type="button" class="btn danger" id="fd-del" style="margin-right:auto">${esc(t('common.delete'))}</button>` : ''}
      <button type="button" class="btn" id="fd-cancel">${esc(t('common.cancel'))}</button>
      <button class="btn primary">${esc(t('common.save'))}</button></div></form>`;
  const showErr = (m) => { const e = $('#fd-err', d); e.textContent = m; e.hidden = false; };
  $('#fd-cancel', d).addEventListener('click', () => d.close());
  if (onDelete) $('#fd-del', d).addEventListener('click', async () => { try { if (await onDelete()) d.close(); } catch (e) { showErr(e.message); } });
  $('#fd-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    const v = {};
    for (const f of fields) {
      const el = e.target.elements[f.name];
      v[f.name] = f.type === 'checkbox' ? el.checked : f.type === 'number' ? (el.value === '' ? null : Number(el.value)) : el.value.trim();
    }
    try { await onSubmit(v, d); d.close(); } catch (ex) { showErr(ex.message); }
  });
  d.showModal();
  const first = d.querySelector('input,select');
  if (first) first.focus();
  return d;
}

async function loadRouting() {
  const [trunks, outbound, inbound, schedules, exts, groups, chains, queues, ivrs, mailboxes, regions] = await Promise.all([
    api('GET', '/trunks'), api('GET', '/routes/outbound'), api('GET', '/routes/inbound'), api('GET', '/schedules'), api('GET', '/extensions'),
    api('GET', '/groups'), api('GET', '/ringchains'), api('GET', '/queues'), api('GET', '/ivrs'), api('GET', '/mailboxes'), api('GET', '/holidays/regions')]);
  S.regions = regions;
  S.routing = { trunks, outbound, inbound, schedules, groups, chains, queues, ivrs, mailboxes };
  S.exts = new Map(exts.map((x) => [x.id, x]));
}

async function renderTrunks() {
  const view = $('#view');
  if (!view.querySelector('#tr-root')) {
    view.innerHTML = `<div id="tr-root">
      <div class="page-head"><div><h1>${esc(t('trunk.title'))}</h1><p>${esc(t('trunk.subtitle'))}</p></div>
        <button class="btn primary" id="tr-new">${esc(t('trunk.new'))}</button></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('trunk.trunks'))}</h2></div><div class="table-wrap" id="tr-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('route.outbound'))}</h2><button class="btn small" id="ro-new">${esc(t('common.add'))}</button></div>
          <p class="muted" style="margin:12px 20px">${esc(t('route.outbound_hint'))}</p><div class="table-wrap" id="ro-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('route.inbound'))}</h2><button class="btn small" id="ri-new">${esc(t('common.add'))}</button></div>
          <p class="muted" style="margin:12px 20px">${esc(t('route.inbound_hint'))}</p><div class="table-wrap" id="ri-table"></div></div>
      </div>
      <aside class="side"><div class="card"><div class="section-title"><h2>${esc(t('schedule.title'))}</h2><a class="btn small" href="#/timectl">${esc(t('nav.timectl'))}</a></div>
        <ul class="mini" id="sc-list"></ul></div></aside></div></div>`;
    $('#tr-new').addEventListener('click', () => trunkDialog(null));
    $('#ro-new').addEventListener('click', () => outboundDialog(null));
    $('#ri-new').addEventListener('click', () => inboundDialog(null));
  }
  try { await loadRouting(); } catch (e) { toast(e.message, true); return; }
  renderRoutingTables();
}

function trunkName(id) {
  const tr = S.routing.trunks.find((x) => x.id === id);
  return tr ? tr.name : '–';
}

function renderRoutingTables() {
  if (!$('#tr-table')) return;
  const { trunks, outbound, inbound, schedules } = S.routing;
  const tt = $('#tr-table');
  tt.innerHTML = !trunks.length ? `<div class="empty"><img src="/img/rufus-forwarding.webp" alt="" width="120" height="120"><strong>${esc(t('trunk.empty.title'))}</strong><span>${esc(t('trunk.empty.text'))}</span></div>`
    : `<table class="t" style="min-width:760px"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('ext.col.status'))}</th><th>${esc(t('trunk.col.server'))}</th>
      <th>${esc(t('trunk.col.calls'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>${trunks.map((x) => `<tr>
      <td><b>${esc(x.name)}</b><br><small class="muted">${esc(x.username || '–')}${x.base_number ? ' · ' + esc(x.base_number) : ''}</small></td>
      <td>${trunkBadge(x.status)}${x.status.detail ? `<br><small class="muted">${esc(x.status.detail)}</small>` : ''}</td>
      <td class="mono">${esc(x.host)}:${x.port} <span class="badge">${esc(x.transport.toUpperCase())}</span></td>
      <td>${x.status.active_calls}${x.channels ? ' / ' + x.channels : ''}</td>
      <td class="right" style="white-space:nowrap"><button class="btn small" data-test="${x.id}">${esc(t('trunk.test'))}</button>
        <button class="btn small" data-edit="${x.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  tt.querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', () => trunkDialog(trunks.find((x) => x.id === Number(b.dataset.edit)))));
  tt.querySelectorAll('[data-test]').forEach((b) => b.addEventListener('click', async () => {
    b.disabled = true;
    try {
      const st = await api('POST', `/trunks/${b.dataset.test}/test`);
      toast(st.state === 'failed' || (st.detail && !st.last_code) ? t('trunk.test_failed', { detail: st.detail }) : t('trunk.test_ok', { detail: st.detail || st.last_code }), st.state === 'failed');
      renderTrunks();
    } catch (e) { toast(e.message, true); } finally { b.disabled = false; }
  }));

  const ro = $('#ro-table');
  ro.innerHTML = !outbound.length ? `<div class="empty">${esc(t('route.none'))}</div>`
    : `<table class="t"><thead><tr><th>${esc(t('route.col.prefix'))}</th><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('route.col.trunk'))}</th><th>${esc(t('route.col.fallback'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead>
      <tbody>${outbound.map((r) => `<tr><td class="mono">${esc(r.prefix)}${r.strip_prefix ? '' : ' <span class="badge">' + esc(t('route.keep')) + '</span>'}</td>
      <td>${esc(r.name)}${r.enabled ? '' : ' <span class="badge">' + esc(t('ext.disabled')) + '</span>'}</td><td>${esc(trunkName(r.trunk_id))}</td>
      <td>${r.fallback_trunk_id ? esc(trunkName(r.fallback_trunk_id)) : '<span class="muted">–</span>'}</td>
      <td class="right"><button class="btn small" data-ro="${r.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  ro.querySelectorAll('[data-ro]').forEach((b) => b.addEventListener('click', () => outboundDialog(outbound.find((x) => x.id === Number(b.dataset.ro)))));

  const ri = $('#ri-table');
  const schedName = (id) => (schedules.find((s) => s.id === id) || {}).name || '–';
  ri.innerHTML = !inbound.length ? `<div class="empty">${esc(t('route.none_inbound'))}</div>`
    : `<table class="t"><thead><tr><th>${esc(t('route.col.number'))}</th><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('route.col.target'))}</th><th>${esc(t('route.col.offhours'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead>
      <tbody>${inbound.map((r) => `<tr><td><span class="mono">${r.number === '*' ? esc(t('route.any')) : esc(r.number)}</span><br><small class="muted">${r.trunk_id ? esc(trunkName(r.trunk_id)) : esc(t('route.all_trunks'))}</small></td>
      <td>${esc(r.name)}${r.enabled ? '' : ' <span class="badge">' + esc(t('ext.disabled')) + '</span>'}</td><td>${esc(targetLabel(r.target_type, r.target))}</td>
      <td>${r.offhours_target ? `${esc(targetLabel(r.offhours_target_type, r.offhours_target))}<br><small class="muted">${esc(schedName(r.schedule_id))}</small>` : '<span class="muted">–</span>'}</td>
      <td class="right"><button class="btn small" data-ri="${r.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  ri.querySelectorAll('[data-ri]').forEach((b) => b.addEventListener('click', () => inboundDialog(inbound.find((x) => x.id === Number(b.dataset.ri)))));

  renderScheduleList();
}

function scheduleSummary(s) {
  const parts = [s.windows.map((w) => w.days.map((d) => t('schedule.day.' + d)).join(', ') + ' ' + w.from + '–' + w.to).join(' · ') || t('schedule.never')];
  if (s.holiday_region) parts.push(t('schedule.holidays_of', { region: regionName(s.holiday_region) }));
  if (s.holidays.length) parts.push(t('schedule.closed_days', { n: s.holidays.length }));
  return parts.join(' · ');
}

function regionName(code) {
  const r = (S.regions || []).find((x) => x.code === code);
  return r ? r.name : code;
}

function renderScheduleList() {
  const sl = $('#sc-list');
  if (!sl) return;
  const { schedules } = S.routing;
  sl.innerHTML = schedules.length ? schedules.map((s) => `<li><span><b>${esc(s.name)}</b> <span class="badge ${s.open_now ? 'blue' : ''}">${esc(t(s.open_now ? 'schedule.open' : 'schedule.closed'))}</span><br>
      <small class="muted">${esc(scheduleSummary(s))}</small></span>
      ${isAdmin() ? `<button class="btn small ghost" data-sc="${s.id}">${esc(t('common.edit'))}</button>` : ''}</li>`).join('') : `<li class="muted">${esc(t('schedule.none'))}</li>`;
  sl.querySelectorAll('[data-sc]').forEach((b) => b.addEventListener('click', () => scheduleDialog(schedules.find((x) => x.id === Number(b.dataset.sc)))));
}

// targets for routes: "extension:101", "group:3", "chain:2"
function targetOptions() {
  const o = [...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number)).map((x) => ['extension:' + x.number, `${x.number} ${x.name}`]);
  (S.routing.groups || []).forEach((g) => o.push(['group:' + g.id, t('group.label', { name: g.name })]));
  (S.routing.chains || []).forEach((c) => o.push(['chain:' + c.id, t('chain.label', { name: c.name })]));
  (S.routing.queues || []).forEach((q) => o.push(['queue:' + q.id, t('queue.label', { name: q.name })]));
  (S.routing.ivrs || []).forEach((v) => o.push(['ivr:' + v.id, t('ivr.label', { name: v.name })]));
  (S.routing.mailboxes || []).forEach((m) => o.push(['voicemail:' + m.id, t('vm.label', { name: m.name || m.number })]));
  return o;
}
function splitTarget(v) {
  if (!v) return ['', ''];
  const i = v.indexOf(':');
  return [v.slice(0, i), v.slice(i + 1)];
}
function targetLabel(type, target) {
  if (type === 'group') { const g = (S.routing.groups || []).find((x) => String(x.id) === target); return t('group.label', { name: g ? g.name : target }); }
  if (type === 'chain') { const c = (S.routing.chains || []).find((x) => String(x.id) === target); return t('chain.label', { name: c ? c.name : target }); }
  if (['queue', 'ivr', 'voicemail', 'external'].includes(type)) return targetLabelAll(type, target);
  return extLabel(target);
}

function extLabel(num) {
  for (const x of S.exts.values()) if (x.number === num) return `${num} ${x.name}`;
  return num;
}

function trunkDialog(x) {
  const isNew = !x;
  x = x || { port: 5060, transport: 'udp', register: true, register_expiry: 600, country_code: '49', number_format: 'e164', cid_prefix: '0', enabled: true, channels: 0, codecs: [] };
  formDialog({
    title: t(isNew ? 'trunk.dialog.new' : 'trunk.dialog.edit'),
    fields: [
      { name: 'name', label: t('trunk.field.name'), value: x.name, required: true, placeholder: 'Telekom' },
      { name: 'host', label: t('trunk.field.host'), value: x.host, required: true, placeholder: 'tel.t-online.de' },
      { name: 'port', label: t('trunk.field.port'), type: 'number', value: x.port },
      { name: 'transport', label: t('trunk.field.transport'), type: 'select', value: x.transport, options: [['udp', 'UDP'], ['tcp', 'TCP'], ['tls', 'TLS']] },
      { name: 'username', label: t('trunk.field.username'), value: x.username, hint: t('trunk.field.username_hint') },
      { name: 'auth_username', label: t('trunk.field.auth_username'), value: x.auth_username, hint: t('trunk.field.auth_username_hint') },
      { name: 'password', label: t('trunk.field.password'), type: 'password', value: '', hint: isNew ? '' : t('trunk.field.password_keep') },
      { name: 'from_domain', label: t('trunk.field.from_domain'), value: x.from_domain, hint: t('trunk.field.from_domain_hint') },
      { name: 'base_number', label: t('trunk.field.base_number'), value: x.base_number, hint: t('trunk.field.base_number_hint') },
      { name: 'default_cid', label: t('trunk.field.default_cid'), value: x.default_cid, hint: t('trunk.field.default_cid_hint') },
      { name: 'country_code', label: t('trunk.field.country_code'), value: x.country_code, pattern: '[0-9]{1,3}' },
      { name: 'area_code', label: t('trunk.field.area_code'), value: x.area_code, pattern: '[0-9]{0,6}', hint: t('trunk.field.area_code_hint') },
      { name: 'number_format', label: t('trunk.field.number_format'), type: 'select', value: x.number_format,
        options: [['e164', '+4930123456'], ['e164_noplus', '4930123456'], ['national', '030123456']] },
      { name: 'cid_prefix', label: t('trunk.field.cid_prefix'), value: x.cid_prefix, pattern: '[0-9]{0,4}', hint: t('trunk.field.cid_prefix_hint') },
      { name: 'channels', label: t('trunk.field.channels'), type: 'number', value: x.channels, hint: t('trunk.field.channels_hint') },
      { name: 'register_expiry', label: t('trunk.field.register_expiry'), type: 'number', value: x.register_expiry },
      { name: 'register', label: t('trunk.field.register'), type: 'checkbox', value: x.register },
      { name: 'enabled', label: t('trunk.field.enabled'), type: 'checkbox', value: x.enabled },
    ],
    onSubmit: async (v) => {
      if (!v.password) delete v.password;
      if (v.port === null) delete v.port;
      if (isNew) await api('POST', '/trunks', v); else await api('PATCH', `/trunks/${x.id}`, v);
      toast(t('common.saved'));
      renderTrunks();
    },
    onDelete: isNew ? null : async () => {
      if (!confirm(t('trunk.confirm_delete', { name: x.name }))) return false;
      await api('DELETE', `/trunks/${x.id}`);
      renderTrunks();
      return true;
    },
  });
}

function trunkOptions(withNone) {
  const o = S.routing.trunks.map((x) => [x.id, x.name]);
  return withNone ? [['', t('route.none_option')]].concat(o) : o;
}

function outboundDialog(r) {
  const isNew = !r;
  if (isNew && !S.routing.trunks.length) { toast(t('route.need_trunk'), true); return; }
  r = r || { prefix: '0', strip_prefix: true, enabled: true, trunk_id: S.routing.trunks[0].id, position: 0 };
  formDialog({
    title: t(isNew ? 'route.dialog.new_out' : 'route.dialog.edit_out'),
    fields: [
      { name: 'name', label: t('route.field.name'), value: r.name || t('route.default_name'), required: true },
      { name: 'prefix', label: t('route.field.prefix'), value: r.prefix, required: true, pattern: '[0-9*#]{1,8}', hint: t('route.field.prefix_hint') },
      { name: 'trunk_id', label: t('route.col.trunk'), type: 'select', value: r.trunk_id, options: trunkOptions(false) },
      { name: 'fallback_trunk_id', label: t('route.col.fallback'), type: 'select', value: r.fallback_trunk_id || '', options: trunkOptions(true) },
      { name: 'strip_prefix', label: t('route.field.strip'), type: 'checkbox', value: r.strip_prefix },
      { name: 'enabled', label: t('trunk.field.enabled'), type: 'checkbox', value: r.enabled },
    ],
    onSubmit: async (v) => {
      v.trunk_id = Number(v.trunk_id);
      v.fallback_trunk_id = v.fallback_trunk_id ? Number(v.fallback_trunk_id) : undefined;
      v.position = r.position || 0;
      if (isNew) await api('POST', '/routes/outbound', v); else await api('PUT', `/routes/outbound/${r.id}`, v);
      renderTrunks();
    },
    onDelete: isNew ? null : async () => { await api('DELETE', `/routes/outbound/${r.id}`); renderTrunks(); return true; },
  });
}

function inboundDialog(r) {
  const isNew = !r;
  r = r || { number: '*', enabled: true };
  const exts = targetOptions();
  if (!exts.length) { toast(t('route.need_extension'), true); return; }
  formDialog({
    title: t(isNew ? 'route.dialog.new_in' : 'route.dialog.edit_in'),
    fields: [
      { name: 'name', label: t('route.field.name'), value: r.name || '', required: true, placeholder: t('route.placeholder_in') },
      { name: 'number', label: t('route.col.number'), value: r.number, required: true, hint: t('route.field.number_hint') },
      { name: 'trunk_id', label: t('route.field.only_trunk'), type: 'select', value: r.trunk_id || '', options: [['', t('route.all_trunks')]].concat(S.routing.trunks.map((x) => [x.id, x.name])) },
      { name: 'target', label: t('route.col.target'), type: 'select', value: r.target_type ? r.target_type + ':' + r.target : '', options: exts },
      { name: 'schedule_id', label: t('route.field.schedule'), type: 'select', value: r.schedule_id || '', options: [['', t('route.always')]].concat(S.routing.schedules.map((s) => [s.id, s.name])) },
      { name: 'offhours_target', label: t('route.col.offhours'), type: 'select', value: r.offhours_target ? r.offhours_target_type + ':' + r.offhours_target : '', options: [['', t('route.none_option')]].concat(exts) },
      { name: 'enabled', label: t('trunk.field.enabled'), type: 'checkbox', value: r.enabled },
    ],
    onSubmit: async (v) => {
      v.trunk_id = v.trunk_id ? Number(v.trunk_id) : undefined;
      v.schedule_id = v.schedule_id ? Number(v.schedule_id) : undefined;
      if (!v.schedule_id) v.offhours_target = '';
      [v.target_type, v.target] = splitTarget(v.target);
      [v.offhours_target_type, v.offhours_target] = splitTarget(v.offhours_target);
      if (isNew) await api('POST', '/routes/inbound', v); else await api('PUT', `/routes/inbound/${r.id}`, v);
      renderTrunks();
    },
    onDelete: isNew ? null : async () => { await api('DELETE', `/routes/inbound/${r.id}`); renderTrunks(); return true; },
  });
}

// time windows as text: "1-5 08:00-17:00; 6 09:00-12:00"
function windowsToText(ws) {
  return ws.map((w) => `${w.days.join(',')} ${w.from}-${w.to}`).join('; ');
}
function textToWindows(s) {
  return s.split(';').map((p) => p.trim()).filter(Boolean).map((p) => {
    const m = p.match(/^([0-6](?:[,-][0-6])*)\s+(\d{1,2}:\d{2})\s*-\s*(\d{1,2}:\d{2})$/);
    if (!m) throw new Error(t('schedule.parse_error', { part: p }));
    const days = new Set();
    m[1].split(',').forEach((d) => {
      const [a, b] = d.split('-').map(Number);
      for (let i = a; i <= (b ?? a); i++) days.add(i);
    });
    const pad = (x) => x.padStart(5, '0');
    return { days: [...days], from: pad(m[2]), to: pad(m[3]) };
  });
}

function scheduleDialog(s) {
  const isNew = !s;
  s = s || { name: '', windows: [{ days: [1, 2, 3, 4, 5], from: '08:00', to: '17:00' }], holidays: [], timezone: 'Europe/Berlin', holiday_region: '' };
  formDialog({
    title: t(isNew ? 'schedule.dialog.new' : 'schedule.dialog.edit'),
    fields: [
      { name: 'name', label: t('schedule.field.name'), value: s.name, required: true, placeholder: t('schedule.placeholder') },
      { name: 'timezone', label: t('schedule.field.timezone'), value: s.timezone },
      { name: 'windows', label: t('schedule.field.windows'), value: windowsToText(s.windows), wide: true, hint: t('schedule.field.windows_hint') },
      { name: 'holiday_region', label: t('schedule.field.region'), type: 'select', value: s.holiday_region || '', wide: true, hint: t('schedule.field.region_hint'),
        options: [['', t('schedule.region_none')]].concat((S.regions || []).map((r) => [r.code, r.name])) },
      { name: 'holidays', label: t('schedule.field.holidays'), value: s.holidays.join(', '), wide: true, hint: t('schedule.field.holidays_hint') },
    ],
    onSubmit: async (v) => {
      const body = { name: v.name, timezone: v.timezone, holiday_region: v.holiday_region, windows: textToWindows(v.windows), holidays: v.holidays.split(/[,;\s]+/).filter(Boolean) };
      if (isNew) await api('POST', '/schedules', body); else await api('PUT', `/schedules/${s.id}`, body);
      render();
    },
    onDelete: isNew ? null : async () => { await api('DELETE', `/schedules/${s.id}`); render(); return true; },
  });
}

// ---------- time control ----------
async function renderTimeControl() {
  const view = $('#view');
  if (!view.querySelector('#tc-root')) {
    view.innerHTML = `<div id="tc-root">
      <div class="page-head"><div><h1>${esc(t('timectl.title'))}</h1><p>${esc(t('timectl.subtitle'))}</p></div>
        ${isAdmin() ? `<button class="btn primary" id="tc-new">${esc(t('timectl.new'))}</button>` : ''}</div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('timectl.rules'))}</h2></div>
          <p class="muted" style="margin:12px 20px">${esc(t('timectl.rules_hint'))}</p><div class="table-wrap" id="tc-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('timectl.holidays'))}</h2>
          <span class="row"><select id="tc-region" aria-label="${esc(t('timectl.region'))}"></select>
          <input id="tc-year" type="number" min="1970" max="2200" style="width:6em" aria-label="${esc(t('timectl.year'))}"></span></div>
          <ul class="mini" id="tc-holidays"></ul></div>
      </div>
      <aside class="side"><div class="card"><div class="section-title"><h2>${esc(t('schedule.title'))}</h2>
        ${isAdmin() ? `<button class="btn small" id="sc-new">${esc(t('common.add'))}</button>` : ''}</div>
        <ul class="mini" id="sc-list"></ul></div></aside></div></div>`;
    if (isAdmin()) {
      $('#tc-new').addEventListener('click', () => timeRuleDialog(null));
      $('#sc-new').addEventListener('click', () => scheduleDialog(null));
    }
    $('#tc-year').value = new Date().getFullYear();
    $('#tc-region').addEventListener('change', loadHolidayPreview);
    $('#tc-year').addEventListener('change', loadHolidayPreview);
  }
  try {
    await loadRouting();
    S.timeRules = await api('GET', '/time-rules');
  } catch (e) { toast(e.message, true); return; }
  renderTimeRules();
  renderScheduleList();
  const sel = $('#tc-region');
  if (!sel.options.length) {
    const used = S.routing.schedules.map((x) => x.holiday_region).find(Boolean);
    sel.innerHTML = S.regions.map((r) => `<option value="${esc(r.code)}">${esc(r.name)}</option>`).join('');
    sel.value = used || 'DE';
    loadHolidayPreview();
  }
}

async function loadHolidayPreview() {
  const list = $('#tc-holidays');
  try {
    const days = await api('GET', `/holidays?region=${encodeURIComponent($('#tc-region').value)}&year=${Number($('#tc-year').value) || new Date().getFullYear()}`);
    const fmt = new Intl.DateTimeFormat(S.lang, { weekday: 'short', day: '2-digit', month: '2-digit', year: 'numeric' });
    list.innerHTML = days.length ? days.map((d) => `<li><span>${esc(d.name)}</span><small class="muted">${esc(fmt.format(new Date(d.date + 'T12:00:00')))}</small></li>`).join('')
      : `<li class="muted">${esc(t('timectl.no_holidays'))}</li>`;
  } catch (e) { list.innerHTML = `<li class="error">${esc(e.message)}</li>`; }
}

function ownerOptions() {
  const o = [];
  S.routing.inbound.forEach((r) => o.push(['route:' + r.id, t('timectl.owner.route', { name: r.name })]));
  S.routing.groups.forEach((g) => o.push(['group:' + g.id, t('group.label', { name: g.name })]));
  S.routing.chains.forEach((c) => o.push(['chain:' + c.id, t('chain.label', { name: c.name })]));
  return o;
}

function ownerLabel(type, id) {
  const o = ownerOptions().find(([v]) => v === type + ':' + id);
  return o ? o[1] : type + ' ' + id;
}

function renderTimeRules() {
  const tt = $('#tc-table');
  const rules = S.timeRules;
  const sched = (id) => S.routing.schedules.find((x) => x.id === id);
  tt.innerHTML = !rules.length ? `<div class="empty"><img src="/img/rufus-forwarding.webp" alt="" width="120" height="120"><strong>${esc(t('timectl.empty.title'))}</strong><span>${esc(t('timectl.empty.text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('timectl.col.owner'))}</th><th>${esc(t('timectl.col.when'))}</th><th>${esc(t('timectl.col.target'))}</th><th>${esc(t('timectl.col.status'))}</th>
      <th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>${rules.map((r) => `<tr>
      <td><b>${esc(ownerLabel(r.owner_type, r.owner_id))}</b>${r.note ? `<br><small class="muted">${esc(r.note)}</small>` : ''}</td>
      <td>${esc(t('timectl.when.' + r.active_when, { schedule: (sched(r.schedule_id) || {}).name || '–' }))}</td>
      <td>${esc(targetLabel(r.target_type, r.target))}</td>
      <td>${!r.enabled ? `<span class="badge">${esc(t('ext.disabled'))}</span>` : r.active_now ? `<span class="badge blue">${esc(t('timectl.active_now'))}</span>` : `<span class="badge">${esc(t('timectl.inactive'))}</span>`}</td>
      <td class="right">${isAdmin() ? `<button class="btn small" data-tc="${r.id}">${esc(t('common.edit'))}</button>` : ''}</td></tr>`).join('')}</tbody></table>`;
  tt.querySelectorAll('[data-tc]').forEach((b) => b.addEventListener('click', () => timeRuleDialog(rules.find((x) => x.id === Number(b.dataset.tc)))));
}

function timeRuleDialog(r) {
  const isNew = !r;
  if (!S.routing.schedules.length) { toast(t('timectl.need_schedule'), true); return; }
  const owners = ownerOptions();
  if (!owners.length) { toast(t('timectl.need_owner'), true); return; }
  r = r || { active_when: 'closed', enabled: true, position: 0 };
  formDialog({
    title: t(isNew ? 'timectl.dialog.new' : 'timectl.dialog.edit'),
    fields: [
      { name: 'owner', label: t('timectl.field.owner'), type: 'select', value: r.owner_type ? r.owner_type + ':' + r.owner_id : '', options: owners, wide: true },
      { name: 'schedule_id', label: t('timectl.field.schedule'), type: 'select', value: r.schedule_id || '', options: S.routing.schedules.map((s) => [s.id, s.name]) },
      { name: 'active_when', label: t('timectl.field.when'), type: 'select', value: r.active_when, options: [['closed', t('timectl.field.when_closed')], ['open', t('timectl.field.when_open')]] },
      { name: 'target', label: t('timectl.field.target'), type: 'select', value: r.target_type ? r.target_type + ':' + r.target : '', options: targetOptions(), wide: true },
      { name: 'position', label: t('timectl.field.position'), type: 'number', value: r.position, hint: t('timectl.field.position_hint') },
      { name: 'note', label: t('timectl.field.note'), value: r.note || '', placeholder: t('timectl.field.note_placeholder') },
      { name: 'enabled', label: t('trunk.field.enabled'), type: 'checkbox', value: r.enabled },
    ],
    onSubmit: async (v) => {
      const [ot, oid] = splitTarget(v.owner);
      const [tt, tg] = splitTarget(v.target);
      const body = { owner_type: ot, owner_id: Number(oid), schedule_id: Number(v.schedule_id), active_when: v.active_when, target_type: tt, target: tg,
        position: v.position || 0, note: v.note, enabled: v.enabled };
      if (isNew) await api('POST', '/time-rules', body); else await api('PUT', `/time-rules/${r.id}`, body);
      renderTimeControl();
    },
    onDelete: isNew ? null : async () => { await api('DELETE', `/time-rules/${r.id}`); renderTimeControl(); return true; },
  });
}

// ---------- groups & chains ----------
const STRATEGIES = ['simultaneous', 'sequential', 'longest_idle', 'round_robin'];

async function renderGroups() {
  const view = $('#view');
  if (!view.querySelector('#gr-root')) {
    view.innerHTML = `<div id="gr-root">
      <div class="page-head"><div><h1>${esc(t('group.title'))}</h1><p>${esc(t('group.subtitle'))}</p></div>
        <div style="display:flex;gap:8px"><button class="btn" id="gr-new">${esc(t('group.new'))}</button><button class="btn primary" id="ch-new">${esc(t('chain.new'))}</button></div></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('chain.title'))}</h2></div><div class="table-wrap" id="ch-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('group.groups'))}</h2></div><div class="table-wrap" id="gr-table"></div></div>
      </div>
      <aside class="side"><div class="card card-pad"><h2 style="margin-top:0">${esc(t('group.codes_title'))}</h2>
        <p class="muted">${esc(t('group.codes_text'))}</p>
        <ul class="mini codes" style="padding:0" id="gr-codes"></ul>
        <p class="muted">${esc(t('group.transfer_text'))}</p></div>
        <div class="card"><div class="section-title"><h2>${esc(t('park.title'))}</h2>${isAdmin() ? `<button class="btn small" id="park-edit">${esc(t('common.edit'))}</button>` : ''}</div>
          <p class="muted" style="margin:12px 20px 0" id="park-text"></p><ul class="mini" id="park-list"></ul></div></aside></div></div>`;
    if (isAdmin()) $('#park-edit').addEventListener('click', parkDialog);
    $('#gr-new').addEventListener('click', () => groupDialog(null));
    $('#ch-new').addEventListener('click', () => chainDialog(null));
  }
  try { await loadRouting(); } catch (e) { toast(e.message, true); return; }
  renderPark();
  api('GET', '/feature-codes').then((codes) => {
    const c = Object.fromEntries(codes.filter((x) => x.enabled).map((x) => [x.feature, x.code]));
    const ul = $('#gr-codes');
    if (ul) ul.innerHTML = [[c.group_pickup, 'group.code_pickup'], [c.directed_pickup && c.directed_pickup + '101', 'group.code_directed']]
      .filter(([code]) => code).map(([code, key]) => `<li><span class="mono">${esc(code)}</span><span>${esc(t(key))}</span></li>`).join('');
  }).catch(() => {});
  const { groups, chains } = S.routing;
  const gt = $('#gr-table');
  gt.innerHTML = !groups.length ? `<div class="empty">${esc(t('group.none'))}</div>` : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th>
    <th>${esc(t('group.col.number'))}</th><th>${esc(t('group.col.strategy'))}</th><th>${esc(t('group.col.members'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead>
    <tbody>${groups.map((g) => `<tr><td><b>${esc(g.name)}</b></td><td class="mono">${esc(g.number || '–')}</td>
      <td>${esc(t('group.strategy.' + g.strategy))}${g.strategy === 'simultaneous' ? '' : ` <small class="muted">(${esc(t('common.seconds', { n: g.ring_seconds }))})</small>`}</td>
      <td>${g.members.map((m) => `<span class="badge">${esc(extLabel(m))}</span>`).join(' ') || '<span class="muted">–</span>'}</td>
      <td class="right"><button class="btn small" data-g="${g.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  gt.querySelectorAll('[data-g]').forEach((b) => b.addEventListener('click', () => groupDialog(groups.find((x) => x.id === Number(b.dataset.g)))));
  const ct = $('#ch-table');
  ct.innerHTML = !chains.length ? `<div class="empty"><img src="/img/rufus-forwarding.webp" alt="" width="120" height="120"><strong>${esc(t('chain.empty.title'))}</strong><span>${esc(t('chain.empty.text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('group.col.number'))}</th><th>${esc(t('chain.col.steps'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead>
    <tbody>${chains.map((c) => `<tr><td><b>${esc(c.name)}</b></td><td class="mono">${esc(c.number || '–')}</td>
      <td><ol class="preview">${chainPreview(c.steps).map((l) => `<li>${esc(l)}</li>`).join('')}</ol></td>
      <td class="right"><button class="btn small" data-c="${c.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  ct.querySelectorAll('[data-c]').forEach((b) => b.addEventListener('click', () => chainDialog(chains.find((x) => x.id === Number(b.dataset.c)))));
}

// ---------- call parking ----------
async function renderPark() {
  try {
    const [ps, parked] = await Promise.all([api('GET', '/park/settings'), api('GET', '/park')]);
    S.park = ps;
    const txt = $('#park-text');
    if (!txt) return;
    txt.textContent = ps.enabled ? t('park.text', { number: ps.number, first: ps.first_slot, last: ps.first_slot + ps.slots - 1, secs: ps.timeout_seconds }) : t('park.off');
    const byNum = Object.fromEntries(parked.map((p) => [p.slot, p]));
    $('#park-list').innerHTML = !ps.enabled ? '' : Array.from({ length: ps.slots }, (_, i) => String(ps.first_slot + i)).map((slot) => {
      const p = byNum[slot];
      return `<li><span><span class="mono">${esc(slot)}</span> ${p ? `${esc(p.caller.name || p.caller.number)} <span class="muted">${esc(t('park.by', { ext: extLabel(p.parked_by) }))}</span>` : `<span class="muted">${esc(t('park.free'))}</span>`}</span>
        ${p ? `<span class="status st-busy mono" data-since="${esc(p.since)}">${fmtDuration((Date.now() - new Date(p.since)) / 1000)}</span>` : ''}</li>`;
    }).join('');
  } catch (e) { toast(e.message, true); }
}

function parkDialog() {
  const ps = S.park || {};
  formDialog({
    title: t('park.title'),
    fields: [
      { name: 'enabled', type: 'checkbox', label: t('park.enabled'), value: ps.enabled },
      { name: 'number', label: t('park.number'), value: ps.number, required: true, pattern: '[1-9][0-9]{1,5}', hint: t('park.number_hint') },
      { name: 'timeout', label: t('park.timeout'), type: 'number', value: ps.timeout_seconds },
      { name: 'first', label: t('park.first_slot'), type: 'number', value: ps.first_slot, required: true },
      { name: 'slots', label: t('park.slots'), type: 'number', value: ps.slots, required: true },
      { name: 'fallback', label: t('park.fallback'), type: 'select', wide: true, value: ps.fallback ? ps.fallback_type + ':' + ps.fallback : '', hint: t('park.fallback_hint'),
        options: [['', t('park.no_fallback')], ...targetOptions()] },
    ],
    onSubmit: async (v) => {
      const [ft, fv] = splitTarget(v.fallback);
      await api('PUT', '/park/settings', { enabled: v.enabled, number: v.number, timeout_seconds: v.timeout || 120, first_slot: v.first, slots: v.slots, fallback_type: ft, fallback: fv });
      toast(t('park.saved')); renderPark();
    },
  });
}

function stepTargetText(st) {
  if (st.target_type === 'group') {
    const g = S.routing.groups.find((x) => String(x.id) === String(st.target));
    return g ? t('chain.preview.group', { name: g.name, strategy: t('group.strategy.' + g.strategy) }) : '?';
  }
  if (st.target_type === 'external') return t('chain.preview.external', { number: st.target });
  if (['queue', 'ivr', 'voicemail'].includes(st.target_type)) return t('chain.preview.local', { name: targetLabelAll(st.target_type, st.target) });
  return t('chain.preview.extension', { name: extLabel(st.target) });
}

// plain text preview of a chain
function chainPreview(steps) {
  if (!steps.length) return [t('chain.preview.empty')];
  return steps.map((st, i) => {
    let s = stepTargetText(st);
    if (st.continue_ringing && i > 0) s += ' ' + t('chain.preview.continue');
    s += ' ' + (i < steps.length - 1 ? t('chain.preview.next', { n: st.seconds }) : t('chain.preview.last', { n: st.seconds }));
    return s;
  });
}

// sortable list: drag with the mouse or use the arrows
function makeSortable(box, onChange) {
  let drag = null;
  box.addEventListener('dragstart', (e) => { drag = e.target.closest('[draggable]'); e.dataTransfer.effectAllowed = 'move'; });
  box.addEventListener('dragover', (e) => {
    e.preventDefault();
    const over = e.target.closest('[draggable]');
    if (!drag || !over || over === drag) return;
    const r = over.getBoundingClientRect();
    box.insertBefore(drag, e.clientY > r.top + r.height / 2 ? over.nextSibling : over);
  });
  box.addEventListener('drop', (e) => { e.preventDefault(); drag = null; onChange(); });
  box.addEventListener('click', (e) => {
    const row = e.target.closest('[draggable]');
    if (!row) return;
    if (e.target.matches('[data-up]') && row.previousElementSibling) box.insertBefore(row, row.previousElementSibling);
    else if (e.target.matches('[data-down]') && row.nextElementSibling) box.insertBefore(row.nextElementSibling, row);
    else if (e.target.matches('[data-remove]')) row.remove();
    else return;
    onChange();
  });
}

const arrows = () => `<button type="button" class="btn small ghost" data-up aria-label="${esc(t('common.up'))}">↑</button><button type="button" class="btn small ghost" data-down aria-label="${esc(t('common.down'))}">↓</button>`;

function groupDialog(g) {
  const isNew = !g;
  g = g || { name: '', number: '', strategy: 'simultaneous', ring_seconds: 20, members: [] };
  const all = [...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number));
  const order = g.members.concat(all.map((x) => x.number).filter((n) => !g.members.includes(n)));
  const d = $('#dialog');
  d.innerHTML = `<form id="g-form"><h2>${esc(t(isNew ? 'group.dialog.new' : 'group.dialog.edit'))}</h2>
    <div class="grid2"><label>${esc(t('route.field.name'))}<input name="name" required maxlength="100" value="${esc(g.name)}" placeholder="${esc(t('group.placeholder'))}"></label>
      <label>${esc(t('group.col.number'))}<input name="number" pattern="[1-9][0-9]{1,5}" value="${esc(g.number)}" inputmode="numeric"><span class="hint">${esc(t('group.number_hint'))}</span></label></div>
    <div class="grid2"><label>${esc(t('group.col.strategy'))}<select name="strategy">${STRATEGIES.map((s) => `<option value="${s}"${g.strategy === s ? ' selected' : ''}>${esc(t('group.strategy.' + s))}</option>`).join('')}</select></label>
      <label>${esc(t('group.field.ring_seconds'))}<input name="ring_seconds" type="number" min="5" max="300" value="${g.ring_seconds}"><span class="hint">${esc(t('group.field.ring_seconds_hint'))}</span></label></div>
    <div><span style="font-weight:500">${esc(t('group.col.members'))}</span> <span class="hint">${esc(t('group.members_hint'))}</span>
      <div class="codecs" id="g-members" style="margin-top:6px;max-height:280px;overflow:auto">${order.map((n) => `
        <div class="codec" draggable="true" data-n="${esc(n)}"><input type="checkbox" ${g.members.includes(n) ? 'checked' : ''} aria-label="${esc(extLabel(n))}"><span class="grow">${esc(extLabel(n))}</span>${arrows()}</div>`).join('')}</div></div>
    <p class="error" id="g-err" hidden></p>
    <div class="buttons">${isNew ? '' : `<button type="button" class="btn danger" id="g-del" style="margin-right:auto">${esc(t('common.delete'))}</button>`}
      <button type="button" class="btn" id="g-cancel">${esc(t('common.cancel'))}</button><button class="btn primary">${esc(t('common.save'))}</button></div></form>`;
  const box = $('#g-members', d);
  makeSortable(box, () => {});
  const err = (m) => { const e = $('#g-err', d); e.textContent = m; e.hidden = false; };
  $('#g-cancel', d).addEventListener('click', () => d.close());
  if (!isNew) $('#g-del', d).addEventListener('click', async () => {
    if (!confirm(t('group.confirm_delete', { name: g.name }))) return;
    try { await api('DELETE', `/groups/${g.id}`); d.close(); renderGroups(); } catch (e) { err(e.message); }
  });
  $('#g-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    const body = { name: f.name.value.trim(), number: f.number.value.trim(), strategy: f.strategy.value, ring_seconds: Number(f.ring_seconds.value) || 20,
      members: [...box.children].filter((r) => $('input', r).checked).map((r) => r.dataset.n) };
    try {
      if (isNew) await api('POST', '/groups', body); else await api('PUT', `/groups/${g.id}`, body);
      d.close(); toast(t('common.saved')); renderGroups();
    } catch (ex) { err(ex.message); }
  });
  d.showModal();
}

function chainDialog(c) {
  const isNew = !c;
  c = c || { name: '', number: '', steps: [] };
  const d = $('#dialog');
  const stepRow = (st) => {
    const extOpts = [...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number)).map((x) => [x.number, `${x.number} ${x.name}`]);
    const grpOpts = S.routing.groups.map((g) => [String(g.id), g.name]);
    const sel = (opts, v) => opts.map(([k, l]) => `<option value="${esc(k)}"${String(v) === k ? ' selected' : ''}>${esc(l)}</option>`).join('');
    return `<div class="codec step" draggable="true">
      <span class="handle" aria-hidden="true">⋮⋮</span>
      <select data-f="type" aria-label="${esc(t('chain.field.type'))}">${['extension', 'group', 'external', 'queue', 'ivr', 'voicemail'].map((k) => `<option value="${k}"${st.target_type === k ? ' selected' : ''}>${esc(t('chain.type.' + k))}</option>`).join('')}</select>
      <select data-f="ext" ${st.target_type === 'extension' ? '' : 'hidden'} aria-label="${esc(t('chain.type.extension'))}">${sel(extOpts, st.target)}</select>
      <select data-f="group" ${st.target_type === 'group' ? '' : 'hidden'} aria-label="${esc(t('chain.type.group'))}">${sel(grpOpts, st.target)}</select>
      ${['queue', 'ivr', 'voicemail'].map((k) => `<select data-f="${k}" ${st.target_type === k ? '' : 'hidden'} aria-label="${esc(t('chain.type.' + k))}">${sel((S.routing[k === 'voicemail' ? 'mailboxes' : k + 's'] || []).map((x) => [String(x.id), x.name || x.number]), st.target)}</select>`).join('')}
      <input data-f="external" ${st.target_type === 'external' ? '' : 'hidden'} value="${st.target_type === 'external' ? esc(st.target) : ''}" placeholder="00301234567" inputmode="tel" aria-label="${esc(t('chain.type.external'))}">
      <input data-f="seconds" type="number" min="5" max="600" value="${st.seconds || 20}" style="width:76px" aria-label="${esc(t('chain.field.seconds'))}"><span class="muted">s</span>
      <label class="row" style="font-weight:400;white-space:nowrap"><input type="checkbox" data-f="cont" ${st.continue_ringing ? 'checked' : ''}>${esc(t('chain.field.continue'))}</label>
      <span class="grow"></span>${arrows()}<button type="button" class="btn small ghost" data-remove aria-label="${esc(t('common.delete'))}">✕</button></div>`;
  };
  d.classList.add('wide');
  d.addEventListener('close', () => d.classList.remove('wide'), { once: true });
  d.innerHTML = `<form id="c-form"><h2>${esc(t(isNew ? 'chain.dialog.new' : 'chain.dialog.edit'))}</h2>
    <div class="grid2"><label>${esc(t('route.field.name'))}<input name="name" required maxlength="100" value="${esc(c.name)}" placeholder="${esc(t('route.placeholder_in'))}"></label>
      <label>${esc(t('group.col.number'))}<input name="number" pattern="[1-9][0-9]{1,5}" value="${esc(c.number)}" inputmode="numeric"><span class="hint">${esc(t('chain.number_hint'))}</span></label></div>
    <div><span style="font-weight:500">${esc(t('chain.col.steps'))}</span> <span class="hint">${esc(t('chain.steps_hint'))}</span>
      <div class="codecs" id="c-steps" style="margin-top:6px">${c.steps.map(stepRow).join('')}</div>
      <button type="button" class="btn small" id="c-add" style="margin-top:8px">${esc(t('chain.add_step'))}</button></div>
    <div class="preview-box"><b>${esc(t('chain.preview.title'))}</b><ol class="preview" id="c-preview"></ol></div>
    <p class="error" id="c-err" hidden></p>
    <div class="buttons">${isNew ? '' : `<button type="button" class="btn danger" id="c-del" style="margin-right:auto">${esc(t('common.delete'))}</button>`}
      <button type="button" class="btn" id="c-cancel">${esc(t('common.cancel'))}</button><button class="btn primary">${esc(t('common.save'))}</button></div></form>`;
  const box = $('#c-steps', d);
  const read = () => [...box.children].map((r) => {
    const type = $('[data-f=type]', r).value;
    const target = type === 'extension' ? $('[data-f=ext]', r).value : type === 'external' ? $('[data-f=external]', r).value.trim() : $(`[data-f=${type}]`, r).value;
    return { target_type: type, target, seconds: Number($('[data-f=seconds]', r).value) || 20, continue_ringing: $('[data-f=cont]', r).checked };
  });
  const update = () => { $('#c-preview', d).innerHTML = chainPreview(read()).map((l) => `<li>${esc(l)}</li>`).join(''); };
  box.addEventListener('change', (e) => {
    if (e.target.matches('[data-f=type]')) {
      const r = e.target.closest('.step');
      ['ext', 'group', 'external', 'queue', 'ivr', 'voicemail'].forEach((k) => { $(`[data-f=${k}]`, r).hidden = !((k === 'ext' ? 'extension' : k) === e.target.value); });
    }
    update();
  });
  box.addEventListener('input', update);
  makeSortable(box, update);
  $('#c-add', d).addEventListener('click', () => {
    const first = [...S.exts.values()][0];
    box.insertAdjacentHTML('beforeend', stepRow({ target_type: 'extension', target: first ? first.number : '', seconds: 20, continue_ringing: false }));
    update();
  });
  update();
  const err = (m) => { const e = $('#c-err', d); e.textContent = m; e.hidden = false; };
  $('#c-cancel', d).addEventListener('click', () => d.close());
  if (!isNew) $('#c-del', d).addEventListener('click', async () => {
    if (!confirm(t('chain.confirm_delete', { name: c.name }))) return;
    try { await api('DELETE', `/ringchains/${c.id}`); d.close(); renderGroups(); } catch (e) { err(e.message); }
  });
  $('#c-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    const body = { name: e.target.name.value.trim(), number: e.target.number.value.trim(), steps: read() };
    try {
      if (isNew) await api('POST', '/ringchains', body); else await api('PUT', `/ringchains/${c.id}`, body);
      d.close(); toast(t('common.saved')); renderGroups();
    } catch (ex) { err(ex.message); }
  });
  d.showModal();
}

// ---------- start ----------
(async function start() {
  try {
    const info = await api('GET', '/system/info');
    S.languages = info.languages;
    if (!S.languages.some((l) => l.code === S.lang)) S.lang = info.default_language;
    await loadLanguage(S.lang);
    const me = await fetch('/api/v1/auth/me', { credentials: 'same-origin' });
    if (me.ok) await afterLogin(await me.json());
    else showLogin();
  } catch (e) {
    document.body.textContent = 'CapyPBX: ' + e.message;
  }
})();
