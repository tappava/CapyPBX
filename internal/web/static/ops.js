// CapyPBX – stage 6 pages: dashboard, logs, settings (system, users,
// API keys, certificate, backups).
// Uses the helpers from app.js, media.js and phones.js.
'use strict';

const isAdmin = () => !!(S.me && (S.me.scopes || []).includes('admin'));
const canCalls = () => !!(S.me && (S.me.scopes || []).some((x) => x === 'admin' || x === 'calls'));
const fmtBytes = (n) => (n >= 1 << 30 ? (n / (1 << 30)).toFixed(1) + ' GB' : n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + ' MB' : n >= 1024 ? Math.round(n / 1024) + ' KB' : (n || 0) + ' B');
const LEVELS = ['debug', 'info', 'warn', 'error'];

function tabs(id, list, current) {
  return `<div class="tabs" role="tablist" id="${id}">${list.map(([k, label]) =>
    `<button type="button" role="tab" class="tab${k === current ? ' active' : ''}" aria-selected="${k === current}" data-tab="${k}">${esc(label)}</button>`).join('')}</div>`;
}

// ---------- dashboard ----------
async function renderDashboard() {
  const view = $('#view');
  if (!view.querySelector('#db-root')) {
    view.innerHTML = `<div id="db-root">
      <div class="page-head"><div><h1>${esc(t('dash.title'))}</h1><p id="db-sub"></p></div></div>
      <div id="db-update"></div>
      <div class="stats" id="db-stats"></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('dash.active_calls'))}</h2></div><div class="table-wrap" id="db-calls"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('ext.panel.recent_calls'))}</h2><a class="btn small" href="${callsHref('all')}">${esc(t('calls.show_all'))}</a></div><div class="table-wrap" id="db-recent"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('dash.calls_per_hour'))}</h2></div><div id="db-hours" class="card-pad"></div></div>
      </div>
      <aside class="side">
        <div class="card"><div class="section-title"><h2>${esc(t('dash.trunks'))}</h2></div><ul class="mini" id="db-trunks"></ul></div>
        <div class="card" id="db-audit-card"><div class="section-title"><h2>${esc(t('dash.recent_changes'))}</h2></div><ul class="mini" id="db-audit"></ul></div>
      </aside></div></div>`;
  }
  let d, recent;
  try { [d, recent] = await Promise.all([api('GET', '/dashboard'), api('GET', '/call-records?limit=8')]); } catch (e) { toast(e.message, true); return; }
  if (currentRoute() !== 'dashboard') return;
  const s = d.stats;
  $('#db-sub').textContent = t('dash.subtitle', { version: d.version, uptime: fmtDuration(d.uptime_seconds) });
  api('GET', '/system/update').then((u) => {
    $('#db-update').innerHTML = u.available ? `<div class="notice" role="status">${esc(t('upd.available', { version: u.latest }))} <a href="${esc(u.url)}" target="_blank" rel="noopener">${esc(t('upd.open'))}</a></div>` : '';
  }).catch(() => {});
  const tile = (n, label, extra, href) => `<a class="stat card" href="${href}"><span class="n">${esc(n)}</span><span class="l">${esc(label)}</span>${extra ? `<small class="muted">${esc(extra)}</small>` : ''}</a>`;
  $('#db-stats').innerHTML = [
    tile(d.calls.length, t('dash.stat.active'), '', callsHref('active')),
    tile(`${d.registered}/${s.extensions}`, t('dash.stat.registered'), '', '#/extensions'),
    tile(s.calls_today, t('dash.stat.calls_today'), t('dash.stat.answered', { n: s.answered_today }), callsHref('all', 1)),
    tile(s.missed_today, t('dash.stat.missed'), s.avg_talk_seconds ? t('dash.stat.avg', { d: fmtDuration(Math.round(s.avg_talk_seconds)) }) : '', callsHref('missed', 1)),
    tile(s.new_voicemails, t('dash.stat.voicemail'), '', '#/voicemail'),
    tile(s.active_bans, t('dash.stat.bans'), '', '#/security'),
  ].join('');
  $('#db-calls').innerHTML = activeCallsTable(d.calls);
  $('#db-recent').innerHTML = recent.length ? callLogTable(recent, true) : `<div class="empty">${esc(t('ext.panel.no_calls'))}</div>`;
  const max = Math.max(1, ...s.hourly);
  const nowH = new Date().getHours();
  $('#db-hours').innerHTML = `<div class="bars" role="img" aria-label="${esc(t('dash.calls_per_hour'))}">${s.hourly.map((n, h) =>
    `<div class="bar${h === nowH ? ' now' : ''}" title="${h}:00 – ${n}"><span style="height:${Math.round((n / max) * 100)}%"></span><small>${h % 3 === 0 ? h : ''}</small></div>`).join('')}</div>`;
  $('#db-trunks').innerHTML = d.trunks.length ? d.trunks.map((tr) => `<li><span>${esc(tr.name)}</span><span class="badge${tr.state === 'ok' || tr.state === 'static' ? ' blue' : tr.state === 'failed' ? ' red' : ''}">${esc(t('trunk.state.' + tr.state))}</span></li>`).join('')
    : `<li class="muted">${esc(t('dash.no_trunks'))}</li>`;
  $('#db-audit-card').hidden = !isAdmin();
  $('#db-audit').innerHTML = d.audit.length ? d.audit.map((a) => `<li><span><b>${esc(a.actor)}</b> ${esc(a.action)} ${esc(a.entity)} <span class="muted">${esc(a.entity_id)}</span></span><span class="muted">${esc(fmtTime(a.created_at))}</span></li>`).join('')
    : `<li class="muted">–</li>`;
  clearTimeout(S.dbTimer);
  S.dbTimer = setTimeout(() => { if (currentRoute() === 'dashboard') renderDashboard(); }, 15000);
}

// ---------- logs ----------
async function renderLogs() {
  const view = $('#view');
  if (!view.querySelector('#lg-root')) {
    let areas = [];
    try { areas = await api('GET', '/logs/areas'); } catch (e) { toast(e.message, true); return; }
    view.innerHTML = `<div id="lg-root">
      <div class="page-head"><div><h1>${esc(t('logs.title'))}</h1><p>${esc(t('logs.subtitle'))}</p></div>
        <div style="display:flex;gap:8px"><button class="btn" id="lg-levels">${esc(t('logs.levels'))}</button><button class="btn" id="lg-files">${esc(t('logs.files'))}</button></div></div>
      <div class="toolbar" style="margin-bottom:16px">
        <label class="search"><span class="sr">${esc(t('logs.search'))}</span><input type="search" id="lg-q" placeholder="${esc(t('logs.search'))}"></label>
        <select id="lg-level" style="width:auto" aria-label="${esc(t('logs.level'))}">${LEVELS.map((l) => `<option value="${l}"${l === 'info' ? ' selected' : ''}>${esc(t('logs.level.' + l))}</option>`).join('')}</select>
        <select id="lg-area" style="width:auto" aria-label="${esc(t('logs.area'))}"><option value="">${esc(t('logs.all_areas'))}</option>${areas.map((a) => `<option value="${esc(a)}">${esc(a)}</option>`).join('')}</select>
        <label class="row"><input type="checkbox" id="lg-live" checked>${esc(t('logs.live'))}</label>
        <button class="btn" id="lg-export">${esc(t('logs.export'))}</button></div>
      <div class="card"><div class="logview" id="lg-list" role="log" aria-live="off" tabindex="0" aria-label="${esc(t('logs.title'))}"></div></div></div>`;
    const reload = () => { S.logSeq = 0; $('#lg-list').innerHTML = ''; pollLogs(); };
    let timer;
    $('#lg-q').addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(reload, 300); });
    $('#lg-level').addEventListener('change', reload);
    $('#lg-area').addEventListener('change', reload);
    $('#lg-export').addEventListener('click', exportLogs);
    $('#lg-files').addEventListener('click', logFilesDialog);
    $('#lg-levels').addEventListener('click', logLevelsDialog);
    S.logSeq = 0;
  }
  pollLogs();
}

function logQuery(after, limit) {
  return `/logs?after=${after}&limit=${limit}&level=${$('#lg-level').value}&area=${encodeURIComponent($('#lg-area').value)}&q=${encodeURIComponent($('#lg-q').value.trim())}`;
}

const logLine = (e) => `<div class="logline lv-${esc(e.level)}"><span class="mono muted">${esc(new Date(e.time).toLocaleTimeString(S.lang))}</span>
  <span class="badge lv">${esc(e.level)}</span><span class="badge">${esc(e.area || '–')}</span><span class="msg">${esc(e.msg)}${e.attrs ? ' ' + Object.entries(e.attrs).map(([k, v]) => `<span class="muted">${esc(k)}=</span>${esc(v)}`).join(' ') : ''}</span></div>`;

async function pollLogs() {
  clearTimeout(S.logTimer);
  if (currentRoute() !== 'logs' || !$('#lg-list')) return;
  try {
    const list = await api('GET', logQuery(S.logSeq || 0, 500));
    const box = $('#lg-list');
    if (!box) return;
    if (list.length) {
      const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
      box.insertAdjacentHTML('beforeend', list.map(logLine).join(''));
      S.logSeq = list[list.length - 1].seq;
      while (box.children.length > 2000) box.firstElementChild.remove();
      if (atBottom || list.length === box.children.length) box.scrollTop = box.scrollHeight;
    } else if (!box.children.length) box.innerHTML = `<div class="empty">${esc(t('logs.empty'))}</div>`;
  } catch (e) { toast(e.message, true); }
  if ($('#lg-live') && $('#lg-live').checked) S.logTimer = setTimeout(pollLogs, 2000);
  else S.logTimer = setTimeout(() => { if ($('#lg-live') && $('#lg-live').checked) pollLogs(); else S.logTimer = setTimeout(pollLogs, 2000); }, 2000);
}

async function exportLogs() {
  try {
    const list = await api('GET', logQuery(0, 5000));
    const text = list.map((e) => `${e.time} ${e.level.toUpperCase()} [${e.area}] ${e.msg}${e.attrs ? ' ' + Object.entries(e.attrs).map(([k, v]) => `${k}=${v}`).join(' ') : ''}`).join('\n');
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([text + '\n'], { type: 'text/plain' }));
    a.download = `capypbx-log-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')}.txt`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  } catch (e) { toast(e.message, true); }
}

async function logFilesDialog() {
  let files;
  try { files = await api('GET', '/logs/files'); } catch (e) { toast(e.message, true); return; }
  const d = $('#dialog');
  d.innerHTML = `<form method="dialog"><h2>${esc(t('logs.files'))}</h2><p class="muted">${esc(t('logs.files_hint'))}</p>
    ${files.length ? `<ul class="mini" style="padding:0">${files.map((f) => `<li><a href="/api/v1/logs/files/${encodeURIComponent(f.name)}" download class="mono">${esc(f.name)}</a><span class="muted">${esc(fmtBytes(f.size))} · ${esc(fmtTime(f.modified))}</span></li>`).join('')}</ul>` : `<p class="muted">–</p>`}
    <div class="buttons"><button class="btn primary">${esc(t('common.close'))}</button></div></form>`;
  d.showModal();
}

async function logLevelsDialog() {
  let lv, areas;
  try { [lv, areas] = await Promise.all([api('GET', '/logs/levels'), api('GET', '/logs/areas')]); } catch (e) { toast(e.message, true); return; }
  const opts = (none) => [...(none ? [['', t('logs.level_default')]] : []), ...LEVELS.map((l) => [l, t('logs.level.' + l)])];
  formDialog({
    title: t('logs.levels'),
    fields: [{ name: 'default', type: 'select', label: t('logs.level_all'), options: opts(false), value: lv.default || 'info', wide: true },
      ...areas.map((a) => ({ name: a, type: 'select', label: a, options: opts(true), value: lv[a] || '' }))],
    extra: `<p class="hint">${esc(t('logs.levels_hint'))}</p>`,
    onSubmit: async (v) => {
      const body = {};
      for (const [k, x] of Object.entries(v)) body[k] = x || v.default;
      await api('PUT', '/logs/levels', body); toast(t('common.saved'));
    },
  });
}

// ---------- settings ----------
async function renderSettings() {
  const tab = (location.hash.split('/')[2]) || 'system';
  const list = [['system', t('set.tab.system')], ['users', t('set.tab.users')], ['keys', t('set.tab.keys')], ['agents', t('set.tab.agents')], ['codes', t('set.tab.codes')], ['recording', t('set.tab.recording')], ['certificate', t('set.tab.certificate')], ['backups', t('set.tab.backups')]];
  $('#view').innerHTML = `<div id="st-root">
    <div class="page-head"><div><h1>${esc(t('set.title'))}</h1><p>${esc(t('set.subtitle'))}</p></div></div>
    ${tabs('st-tabs', list, tab)}<div id="st-body"></div></div>`;
  $('#st-tabs').addEventListener('click', (e) => { const b = e.target.closest('[data-tab]'); if (b) location.hash = '#/settings/' + b.dataset.tab; });
  tabKeys($('#st-tabs'));
  if (!isAdmin()) { $('#st-body').innerHTML = `<div class="card card-pad muted">${esc(t('set.admin_only'))}</div>`; return; }
  try {
    if (tab === 'users') await settingsUsers();
    else if (tab === 'keys') await settingsKeys();
    else if (tab === 'agents') await settingsAgents();
    else if (tab === 'codes') await settingsCodes();
    else if (tab === 'recording') await settingsRecording();
    else if (tab === 'certificate') await settingsCert();
    else if (tab === 'backups') await settingsBackups();
    else await settingsSystem();
  } catch (e) { toast(e.message, true); }
}

// arrow keys move between tabs (WAI-ARIA tabs pattern)
function tabKeys(el) {
  el.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
    const all = [...el.querySelectorAll('[data-tab]')];
    const i = all.indexOf(document.activeElement);
    if (i < 0) return;
    const n = all[(i + (e.key === 'ArrowRight' ? 1 : all.length - 1)) % all.length];
    n.focus(); n.click();
  });
}

async function renderUpdateCard(u) {
  const box = $('#upd-card');
  if (!box) return;
  if (!u) { try { u = await api('GET', '/system/update'); } catch (e) { return; } }
  let state = '';
  if (u.available) state = `<div class="notice">${esc(t('upd.available', { version: u.latest }))} <a href="${esc(u.url)}" target="_blank" rel="noopener">${esc(t('upd.open'))}</a></div>`;
  else if (u.no_release) state = `<p class="muted">${esc(t('upd.no_release', { version: u.current }))}</p>`;
  else if (u.error) state = `<p class="muted">${esc(t('upd.failed', { error: u.error }))}</p>`;
  else if (u.checked_at) state = `<p class="muted">${esc(t('upd.current', { version: u.current }))}</p>`;
  box.innerHTML = `<h2 style="margin-top:0">${esc(t('upd.title'))}</h2>${state}
    ${u.checked_at ? `<p class="muted"><small>${esc(t('upd.last_check', { time: fmtTime(u.checked_at) }))}</small></p>` : ''}
    <label class="row"><input type="checkbox" id="upd-on"${u.enabled ? ' checked' : ''}> ${esc(t('upd.enabled'))}</label>
    <p class="hint">${esc(t('upd.hint'))}</p>
    <button type="button" class="btn small" id="upd-check">${esc(t('upd.check_now'))}</button>`;
  if (!box.isConnected) return;
  $('#upd-on', box).addEventListener('change', async (e) => {
    try { renderUpdateCard(await api('PUT', '/settings/update', { enabled: e.target.checked })); toast(t('common.saved')); } catch (err) { toast(err.message, true); }
  });
  $('#upd-check', box).addEventListener('click', async (e) => {
    e.target.disabled = true;
    try { renderUpdateCard(await api('POST', '/system/update/check')); } catch (err) { toast(err.message, true); e.target.disabled = false; }
  });
}

async function settingsSystem() {
  const s = await api('GET', '/settings/system');
  const body = $('#st-body');
  body.innerHTML = `<div class="layout"><div class="main"><form class="card card-pad form" id="sys-form">
      ${s.restart_required ? `<div class="notice">${esc(t('set.restart_required'))} <button type="button" class="btn small" id="sys-restart2">${esc(t('set.restart'))}</button></div>` : ''}
      <h2>${esc(t('set.network'))}</h2>
      <div class="grid2"><label>${esc(t('set.http_listen'))}<input name="http_listen" required value="${esc(s.http_listen)}"><span class="hint">${esc(t('set.listen_hint'))}</span></label>
        <label>${esc(t('set.external_ip'))}<input name="external_ip" value="${esc(s.external_ip)}" placeholder="${esc(t('set.automatic'))}"><span class="hint">${esc(t('set.external_ip_hint'))}</span></label></div>
      <div class="grid2"><label>${esc(t('set.sip_listen'))}<input name="sip_listen" required value="${esc(s.sip_listen)}"></label>
        <label>${esc(t('set.sip_tls_listen'))}<input name="sip_tls_listen" value="${esc(s.sip_tls_listen)}" placeholder="${esc(t('set.off'))}"></label></div>
      <div class="grid2"><label>${esc(t('set.rtp_min'))}<input name="rtp_port_min" type="number" min="1024" max="65534" value="${s.rtp_port_min}"></label>
        <label>${esc(t('set.rtp_max'))}<input name="rtp_port_max" type="number" min="1025" max="65535" value="${s.rtp_port_max}"><span class="hint">${esc(t('set.rtp_hint'))}</span></label></div>
      <h2>${esc(t('set.general'))}</h2>
      <div class="grid2"><label>${esc(t('set.default_language'))}<select name="default_language">${S.languages.map((l) => `<option value="${esc(l.code)}"${s.default_language === l.code ? ' selected' : ''}>${esc(l.name)}</option>`).join('')}</select></label>
        <label>${esc(t('set.log_retention'))}<input name="log_retention_days" type="number" min="1" max="3650" value="${s.log_retention_days}"></label></div>
      <label class="row"><input type="checkbox" name="log_console"${s.log_console ? ' checked' : ''}>${esc(t('set.log_console'))}</label>
      <p class="error" id="sys-err" hidden></p>
      <div class="buttons"><button type="button" class="btn danger" id="sys-restart" style="margin-right:auto">${esc(t('set.restart'))}</button><button class="btn primary">${esc(t('common.save'))}</button></div></form></div>
    <aside class="side"><div class="card card-pad"><h2 style="margin-top:0">${esc(t('set.ports_title'))}</h2><p class="muted">${esc(t('set.ports_text'))}</p></div>
      <div class="card card-pad" id="upd-card"></div></aside></div>`;
  renderUpdateCard();
  const restart = async () => {
    if (!confirm(t('set.confirm_restart'))) return;
    try { await api('POST', '/system/restart'); toast(t('set.restarting')); setTimeout(() => location.reload(), 4000); } catch (e) { toast(e.message, true); }
  };
  $('#sys-restart').addEventListener('click', restart);
  if ($('#sys-restart2')) $('#sys-restart2').addEventListener('click', restart);
  $('#sys-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    const v = { http_listen: f.http_listen.value.trim(), sip_listen: f.sip_listen.value.trim(), sip_tls_listen: f.sip_tls_listen.value.trim(), external_ip: f.external_ip.value.trim(),
      rtp_port_min: Number(f.rtp_port_min.value), rtp_port_max: Number(f.rtp_port_max.value), default_language: f.default_language.value,
      log_retention_days: Number(f.log_retention_days.value), log_console: f.log_console.checked };
    try { const r = await api('PUT', '/settings/system', v); toast(t(r.restart_required ? 'set.saved_restart' : 'common.saved')); settingsSystem(); } catch (ex) { const el = $('#sys-err'); el.textContent = ex.message; el.hidden = false; }
  });
}

const ROLES = ['admin', 'operator', 'viewer'];

async function settingsUsers() {
  const users = await api('GET', '/users');
  $('#st-body').innerHTML = `<div class="card"><div class="section-title"><h2>${esc(t('set.tab.users'))}</h2><button class="btn small" id="us-new">${esc(t('user.new'))}</button></div>
    <p class="muted" style="margin:12px 20px">${esc(t('user.roles_hint'))}</p>
    <div class="table-wrap"><table class="t"><thead><tr><th>${esc(t('user.username'))}</th><th>${esc(t('user.role'))}</th><th>${esc(t('ext.field.language'))}</th><th>${esc(t('user.last_login'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${users.map((u) => `<tr><td><b>${esc(u.username)}</b>${u.display_name ? `<br><small class="muted">${esc(u.display_name)}</small>` : ''}${S.me && S.me.id === u.id ? ` <span class="badge blue">${esc(t('user.you'))}</span>` : ''}</td>
      <td>${esc(t('user.role.' + u.role))}</td><td>${esc((S.languages.find((l) => l.code === u.language) || {}).name || u.language)}</td><td>${esc(fmtTime(u.last_login_at))}</td>
      <td class="right"><button class="btn small" data-u="${u.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table></div></div>`;
  $('#us-new').addEventListener('click', () => userDialog(null));
  document.querySelectorAll('[data-u]').forEach((b) => b.addEventListener('click', () => userDialog(users.find((x) => x.id === Number(b.dataset.u)))));
}

function userDialog(u) {
  formDialog({
    title: t(u ? 'user.dialog.edit' : 'user.dialog.new'),
    fields: [
      { name: 'username', label: t('user.username'), required: !u, value: u && u.username, pattern: '[A-Za-z0-9._@\\-]{2,64}' },
      { name: 'display_name', label: t('user.display_name'), value: u && u.display_name },
      { name: 'role', type: 'select', label: t('user.role'), options: ROLES.map((r) => [r, t('user.role.' + r)]), value: u ? u.role : 'operator' },
      { name: 'language', type: 'select', label: t('ext.field.language'), options: S.languages.map((l) => [l.code, l.name]), value: u ? u.language : S.lang },
      { name: 'password', type: 'password', label: t(u ? 'user.new_password' : 'user.password'), required: !u, hint: t('user.password_hint'), wide: true }],
    onSubmit: async (v) => {
      const body = { display_name: v.display_name, role: v.role, language: v.language };
      if (v.password) body.password = v.password;
      if (u) await api('PUT', `/users/${u.id}`, body); else await api('POST', '/users', { ...body, username: v.username });
      toast(t('common.saved')); settingsUsers();
    },
    onDelete: u && (async () => { if (!confirm(t('user.confirm_delete', { name: u.username }))) return false; await api('DELETE', `/users/${u.id}`); settingsUsers(); return true; }),
  });
  if (u) $('#dialog [name=username]').readOnly = true;
}

async function settingsKeys() {
  const keys = await api('GET', '/api-keys');
  $('#st-body').innerHTML = `<div class="card"><div class="section-title"><h2>${esc(t('set.tab.keys'))}</h2><button class="btn small" id="ak-new">${esc(t('key.new'))}</button></div>
    <p class="muted" style="margin:12px 20px">${esc(t('key.hint'))} <a href="/api/docs" target="_blank" rel="noopener">${esc(t('key.docs'))}</a></p>
    <div class="table-wrap">${!keys.length ? `<div class="empty">${esc(t('key.none'))}</div>` : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('key.scopes'))}</th><th>${esc(t('key.last_used'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${keys.map((k) => `<tr${k.revoked_at ? ' class="muted"' : ''}><td><b>${esc(k.name)}</b><br><small class="mono muted">tfa_${esc(k.prefix)}_…</small></td>
      <td>${k.scopes.map((s) => `<span class="badge">${esc(t('keyscope.' + s))}</span>`).join(' ')}</td>
      <td>${k.revoked_at ? esc(t('key.revoked', { date: fmtTime(k.revoked_at) })) : esc(fmtTime(k.last_used_at))}</td>
      <td class="right">${k.revoked_at ? '' : `<button class="btn small danger" data-k="${k.id}">${esc(t('key.revoke'))}</button>`}</td></tr>`).join('')}</tbody></table>`}</div></div>`;
  $('#ak-new').addEventListener('click', () => formDialog({
    title: t('key.new'),
    fields: [{ name: 'name', label: t('trunk.col.name'), required: true, placeholder: t('key.name_placeholder'), wide: true },
      ...['read', 'calls', 'admin'].map((s) => ({ name: 'scope_' + s, type: 'checkbox', label: t('keyscope.' + s), value: s === 'read' }))],
    onSubmit: async (v) => {
      const scopes = ['read', 'calls', 'admin'].filter((s) => v['scope_' + s]);
      const k = await api('POST', '/api-keys', { name: v.name, scopes });
      setTimeout(() => keyShownDialog(k.key), 50); settingsKeys();
    },
  }));
  document.querySelectorAll('[data-k]').forEach((b) => b.addEventListener('click', async () => {
    if (!confirm(t('key.confirm_revoke'))) return;
    try { await api('DELETE', `/api-keys/${b.dataset.k}`); settingsKeys(); } catch (e) { toast(e.message, true); }
  }));
}

// feature codes: every code can be changed or switched off
async function settingsCodes() {
  const codes = await api('GET', '/feature-codes');
  $('#st-body').innerHTML = `<div class="card"><div class="section-title"><h2>${esc(t('set.tab.codes'))}</h2>
      <button class="btn small" id="fc-reset">${esc(t('fc.reset'))}</button></div>
    <p class="muted" style="margin:12px 20px">${esc(t('fc.hint'))}</p>
    <form id="fc-form"><div class="table-wrap"><table class="t"><thead><tr><th>${esc(t('fc.col.feature'))}</th><th>${esc(t('fc.col.code'))}</th><th>${esc(t('fc.col.enabled'))}</th><th>${esc(t('fc.col.default'))}</th></tr></thead><tbody>
    ${codes.map((c) => `<tr><td><b>${esc(t('fc.' + c.feature))}</b><br><small class="muted">${esc(t('fc.desc.' + c.feature))}</small></td>
      <td><input name="code_${esc(c.feature)}" value="${esc(c.code)}" required pattern="[*#][0-9*#]{1,5}" maxlength="6" style="width:90px" class="mono" aria-label="${esc(t('fc.col.code'))}: ${esc(t('fc.' + c.feature))}"></td>
      <td><input type="checkbox" name="on_${esc(c.feature)}" ${c.enabled ? 'checked' : ''} aria-label="${esc(t('fc.col.enabled'))}: ${esc(t('fc.' + c.feature))}"></td>
      <td class="mono muted">${esc(c.default)}${c.arg !== 'none' ? ` <span class="muted">${esc(t('fc.arg.' + c.arg))}</span>` : ''}</td></tr>`).join('')}
    </tbody></table></div>
    <p class="error" id="fc-err" hidden style="margin:12px 20px"></p>
    <div class="buttons" style="padding:12px 20px 20px"><button class="btn primary">${esc(t('common.save'))}</button></div></form></div>`;
  $('#fc-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    const body = codes.map((c) => ({ feature: c.feature, code: f['code_' + c.feature].value.trim(), enabled: f['on_' + c.feature].checked }));
    const err = $('#fc-err'); err.hidden = true;
    try { await api('PUT', '/feature-codes', body); toast(t('fc.saved')); settingsCodes(); } catch (ex) { err.textContent = ex.message; err.hidden = false; }
  });
  $('#fc-reset').addEventListener('click', async () => {
    if (!confirm(t('fc.confirm_reset'))) return;
    try { await api('POST', '/feature-codes/reset'); toast(t('fc.saved')); settingsCodes(); } catch (e) { toast(e.message, true); }
  });
}

// call recording: automatic mode, code during the call, notice, retention, recorded calls
async function settingsRecording() {
  const [r, codes, recs] = await Promise.all([api('GET', '/recording/settings'), api('GET', '/feature-codes'), api('GET', '/call-records?recorded=true&limit=200')]);
  const code = (codes.find((c) => c.feature === 'record_toggle') || {});
  const codeText = code.enabled ? code.code : t('rec.code_off');
  $('#st-body').innerHTML = `<div class="card"><div class="section-title"><h2>${esc(t('set.tab.recording'))}</h2></div>
    <form id="rec-form" class="form" style="padding:12px 20px 20px">
      <p class="muted">${esc(t('rec.hint'))}</p>
      <label>${esc(t('rec.mode'))}<select name="mode">${['off', 'external', 'all'].map((m) => `<option value="${m}"${r.mode === m ? ' selected' : ''}>${esc(t('rec.mode.' + m))}</option>`).join('')}</select>
        <span class="hint">${esc(t('rec.mode_hint'))}</span></label>
      <label class="row"><input type="checkbox" name="on_demand" ${r.on_demand ? 'checked' : ''}>${esc(t('rec.on_demand', { code: codeText }))}</label>
      <label class="row"><input type="checkbox" name="notice" ${r.notice ? 'checked' : ''}>${esc(t('rec.notice'))}</label>
      <label>${esc(t('rec.retention'))}<input name="retention_days" type="number" min="0" max="3650" value="${r.retention_days}" style="width:110px"><span class="hint">${esc(t('rec.retention_hint'))}</span></label>
      <p class="hint">${esc(t('rec.legal'))}</p>
      <div class="buttons"><button class="btn primary">${esc(t('common.save'))}</button></div>
    </form></div>
    <div class="card" style="margin-top:16px"><div class="section-title"><h2>${esc(t('rec.list'))}</h2></div>
      ${recs.length ? `<div class="table-wrap"><table class="t"><thead><tr><th>${esc(t('rec.col.time'))}</th><th>${esc(t('rec.col.from'))}</th><th>${esc(t('rec.col.to'))}</th><th>${esc(t('rec.col.duration'))}</th><th></th></tr></thead><tbody>
      ${recs.map((c) => `<tr><td>${esc(fmtTime(c.started_at))}</td><td>${esc(c.from_name || c.from_number)} <span class="muted mono">${esc(c.from_name ? c.from_number : '')}</span></td>
        <td>${esc(c.to_name || c.to_number)} <span class="muted mono">${esc(c.to_name ? c.to_number : '')}</span></td><td>${esc(fmtDuration(c.duration_s))}</td>
        <td><button class="btn small" data-rec="${c.id}">${esc(t('rec.play'))}</button></td></tr>`).join('')}
      </tbody></table></div>` : `<p class="muted" style="margin:12px 20px 20px">${esc(t('rec.none'))}</p>`}</div>`;
  $('#rec-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    const body = { mode: f.mode.value, on_demand: f.on_demand.checked, notice: f.notice.checked, retention_days: Number(f.retention_days.value) || 0 };
    try { await api('PUT', '/recording/settings', body); toast(t('rec.saved')); } catch (ex) { toast(ex.message, true); }
  });
  $('#st-body').querySelectorAll('[data-rec]').forEach((b) => b.addEventListener('click', () => recordingDialog(recs.find((c) => String(c.id) === b.dataset.rec), settingsRecording)));
}

function keyShownDialog(key) {
  const d = $('#dialog');
  d.innerHTML = `<form method="dialog"><h2>${esc(t('key.created'))}</h2><p class="muted">${esc(t('key.created_hint'))}</p>
    <div class="secret"><code style="word-break:break-all">${esc(key)}</code><button type="button" class="btn small" id="kc">${esc(t('common.copy'))}</button></div>
    <div class="buttons"><button class="btn primary">${esc(t('common.close'))}</button></div></form>`;
  $('#kc', d).addEventListener('click', () => copyText(key));
  d.showModal();
}

async function settingsCert() {
  let c = null;
  try { c = await api('GET', '/settings/certificate'); } catch { /* none yet */ }
  const days = c ? Math.round((new Date(c.not_after) - Date.now()) / 86400000) : 0;
  $('#st-body').innerHTML = `<div class="layout"><div class="main"><div class="card card-pad">
    <h2 style="margin-top:0">${esc(t('cert.current'))}</h2>
    ${c ? `<dl class="kv" style="padding:0"><dt>${esc(t('cert.subject'))}</dt><dd>${esc(c.subject)}</dd><dt>${esc(t('cert.issuer'))}</dt><dd>${esc(c.self_signed ? t('cert.self_signed') : c.issuer)}</dd>
      <dt>${esc(t('cert.names'))}</dt><dd class="mono">${esc([...c.dns_names, ...c.ips].join(', ') || '–')}</dd>
      <dt>${esc(t('cert.valid_until'))}</dt><dd>${esc(fmtTime(c.not_after))} <span class="badge${days < 30 ? ' red' : ''}">${esc(t('cert.days_left', { n: days }))}</span></dd></dl>` : `<p class="muted">${esc(t('cert.none'))}</p>`}
    <h2>${esc(t('cert.upload'))}</h2><p class="muted">${esc(t('cert.upload_hint'))}</p>
    <form id="cert-form" class="form"><label>${esc(t('cert.certificate'))}<textarea name="certificate" rows="6" class="mono" required placeholder="-----BEGIN CERTIFICATE-----"></textarea></label>
      <label>${esc(t('cert.key'))}<textarea name="private_key" rows="5" class="mono" required placeholder="-----BEGIN PRIVATE KEY-----"></textarea></label>
      <p class="error" id="cert-err" hidden></p>
      <div class="buttons">${c && c.custom ? `<button type="button" class="btn" id="cert-reset" style="margin-right:auto">${esc(t('cert.reset'))}</button>` : ''}<button class="btn primary">${esc(t('cert.install'))}</button></div></form></div></div>
    <aside class="side"><div class="card card-pad"><h2 style="margin-top:0">${esc(t('cert.why_title'))}</h2><p class="muted">${esc(t('cert.why_text'))}</p></div></aside></div>`;
  $('#cert-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    try { await api('PUT', '/settings/certificate', { certificate: e.target.certificate.value, private_key: e.target.private_key.value }); toast(t('set.saved_restart')); settingsCert(); } catch (ex) { const el = $('#cert-err'); el.textContent = ex.message; el.hidden = false; }
  });
  if ($('#cert-reset')) $('#cert-reset').addEventListener('click', async () => { try { await api('DELETE', '/settings/certificate'); toast(t('set.saved_restart')); settingsCert(); } catch (ex) { toast(ex.message, true); } });
}

// ---------- backups ----------
async function settingsBackups() {
  const [set, targets, runs] = await Promise.all([api('GET', '/backups/settings'), api('GET', '/backups/targets'), api('GET', '/backups/runs?limit=15')]);
  S.backup = { set, targets, runs };
  const tName = (x) => (x.default ? t('backup.default_target') : x.name);
  $('#st-body').innerHTML = `<div class="layout"><div class="main">
    <div class="card"><div class="section-title"><h2>${esc(t('backup.runs'))}</h2><button class="btn small primary" id="bk-run">${esc(t('backup.run_now'))}</button></div>
      <div class="table-wrap">${!runs.length ? `<div class="empty">${esc(t('backup.no_runs'))}</div>` : `<table class="t"><thead><tr><th>${esc(t('backup.col.time'))}</th><th>${esc(t('backup.col.status'))}</th><th>${esc(t('backup.col.size'))}</th><th>${esc(t('backup.col.details'))}</th></tr></thead><tbody>
      ${runs.map((r) => `<tr><td>${esc(fmtTime(r.started_at))}<br><small class="muted">${esc(t('backup.trigger.' + r.trigger))}</small></td>
        <td><span class="badge${r.status === 'ok' ? ' blue' : r.status === 'failed' ? ' red' : ''}">${esc(t('backup.status.' + r.status))}</span>${r.encrypted ? ' 🔒' : ''}</td>
        <td>${r.size ? esc(fmtBytes(r.size)) : '–'}</td><td><small class="pre">${esc(r.error || r.details)}</small></td></tr>`).join('')}</tbody></table>`}</div></div>
    <div class="card"><div class="section-title"><h2>${esc(t('backup.targets'))}</h2><button class="btn small" id="bk-tnew">${esc(t('backup.target_new'))}</button></div>
      <div class="table-wrap"><table class="t"><tbody>${targets.map((x) => `<tr><td><b>${esc(tName(x))}</b>${x.enabled ? '' : ` <span class="badge">${esc(t('backup.disabled'))}</span>`}<br>
        <small class="muted mono">${esc(t('backup.type.' + x.config.type))}: ${esc(x.config.path || (x.config.host ? `${x.config.user}@${x.config.host}:${x.config.dir || '.'}` : `${x.config.bucket}/${x.config.prefix || ''}`))}</small></td>
        <td class="right" style="white-space:nowrap"><button class="btn small" data-files="${x.id}">${esc(t('backup.files'))}</button> <button class="btn small" data-test="${x.id}">${esc(t('backup.test'))}</button>
        ${x.default ? '' : ` <button class="btn small" data-te="${x.id}">${esc(t('common.edit'))}</button>`}</td></tr>`).join('')}</tbody></table></div></div></div>
    <aside class="side"><div class="card card-pad">
      <h2 style="margin-top:0">${esc(t('backup.schedule'))}</h2>
      <p>${set.enabled ? esc(t('backup.schedule_on', { time: set.time })) : esc(t('backup.schedule_off'))}</p>
      <p class="muted">${esc(t('backup.retention_text', { d: set.retention.daily, w: set.retention.weekly, m: set.retention.monthly }))}</p>
      <p>${set.encrypted ? '🔒 ' + esc(t('backup.encrypted_on')) : `<span class="badge red">${esc(t('backup.encrypted_off'))}</span>`}</p>
      <button class="btn" id="bk-set">${esc(t('backup.settings'))}</button>
      <h2>${esc(t('backup.restore'))}</h2><p class="muted">${esc(t('backup.restore_hint'))}</p>
      <button class="btn" id="bk-upload">${esc(t('backup.restore_upload'))}</button></div></aside></div>`;
  $('#bk-run').addEventListener('click', async (e) => {
    e.target.disabled = true; toast(t('backup.running'));
    try { const r = await api('POST', '/backups/run'); toast(t('backup.status.' + r.status) + (r.error ? ': ' + r.error : ''), r.status === 'failed'); } catch (ex) { toast(ex.message, true); }
    settingsBackups();
  });
  $('#bk-set').addEventListener('click', backupSettingsDialog);
  $('#bk-tnew').addEventListener('click', () => targetDialog(null));
  $('#bk-upload').addEventListener('click', () => pickFile('.tfabak,application/octet-stream', (file) => restoreFlow({ file, name: file.name })));
  document.querySelectorAll('[data-te]').forEach((b) => b.addEventListener('click', () => targetDialog(targets.find((x) => x.id === Number(b.dataset.te)))));
  document.querySelectorAll('[data-test]').forEach((b) => b.addEventListener('click', async () => {
    try { const r = await api('POST', `/backups/targets/${b.dataset.test}/test`); toast(t('backup.test_ok', { n: r.files })); } catch (e) { toast(e.message, true); }
  }));
  document.querySelectorAll('[data-files]').forEach((b) => b.addEventListener('click', () => backupFilesDialog(targets.find((x) => x.id === Number(b.dataset.files)))));
}

function backupSettingsDialog() {
  const s = S.backup.set;
  formDialog({
    title: t('backup.settings'),
    fields: [
      { name: 'enabled', type: 'checkbox', label: t('backup.field.enabled'), value: s.enabled },
      { name: 'time', type: 'time', label: t('backup.field.time'), value: s.time, required: true },
      { name: 'with_firmware', type: 'checkbox', label: t('backup.field.firmware'), value: s.with_firmware },
      { name: 'daily', type: 'number', label: t('backup.field.daily'), value: s.retention.daily },
      { name: 'weekly', type: 'number', label: t('backup.field.weekly'), value: s.retention.weekly },
      { name: 'monthly', type: 'number', label: t('backup.field.monthly'), value: s.retention.monthly },
      { name: 'password', type: 'password', label: t('backup.field.password'), hint: t(s.encrypted ? 'backup.field.password_keep' : 'backup.field.password_hint'), wide: true },
      ...(s.encrypted ? [{ name: 'no_password', type: 'checkbox', label: t('backup.field.no_password') }] : [])],
    extra: `<p class="hint">${esc(t('backup.password_warning'))}</p>`,
    onSubmit: async (v) => {
      const body = { enabled: v.enabled, time: v.time, with_firmware: v.with_firmware, retention: { daily: v.daily || 0, weekly: v.weekly || 0, monthly: v.monthly || 0 } };
      if (v.no_password) body.password = ''; else if (v.password) body.password = v.password;
      await api('PUT', '/backups/settings', body); toast(t('common.saved')); settingsBackups();
    },
  });
}

function targetDialog(x) {
  const c = x ? x.config : { type: 'local' };
  formDialog({
    title: t(x ? 'backup.target_edit' : 'backup.target_new'),
    fields: [
      { name: 'name', label: t('trunk.col.name'), required: true, value: x && x.name, placeholder: 'NAS' },
      { name: 'type', type: 'select', label: t('backup.field.type'), options: ['local', 'sftp', 's3'].map((k) => [k, t('backup.type.' + k)]), value: c.type },
      { name: 'path', label: t('backup.field.path'), value: c.path, placeholder: 'D:\\Backups  /  \\\\nas\\backup', wide: true, hint: t('backup.field.path_hint') },
      { name: 'host', label: t('backup.field.host'), value: c.host }, { name: 'port', type: 'number', label: t('backup.field.port'), value: c.port || 22 },
      { name: 'user', label: t('backup.field.user'), value: c.user }, { name: 'password', type: 'password', label: t('backup.field.sftp_password'), value: c.password },
      { name: 'private_key', label: t('backup.field.private_key'), value: c.private_key, wide: true, hint: t('backup.field.private_key_hint') },
      { name: 'dir', label: t('backup.field.dir'), value: c.dir, placeholder: '/backup/capypbx' },
      { name: 'host_key', label: t('backup.field.host_key'), value: c.host_key, hint: t('backup.field.host_key_hint') },
      { name: 'endpoint', label: t('backup.field.endpoint'), value: c.endpoint, placeholder: 'https://s3.eu-central-1.amazonaws.com', wide: true },
      { name: 'region', label: t('backup.field.region'), value: c.region, placeholder: 'eu-central-1' }, { name: 'bucket', label: t('backup.field.bucket'), value: c.bucket },
      { name: 'prefix', label: t('backup.field.prefix'), value: c.prefix, placeholder: 'capypbx/' }, { name: 'access_key', label: t('backup.field.access_key'), value: c.access_key },
      { name: 'secret_key', type: 'password', label: t('backup.field.secret_key'), value: c.secret_key }, { name: 'path_style', type: 'checkbox', label: t('backup.field.path_style'), value: c.path_style },
      { name: 'enabled', type: 'checkbox', label: t('backup.field.target_enabled'), value: x ? x.enabled : true }],
    onSubmit: async (v) => {
      const cfg = { type: v.type };
      const pick = { local: ['path'], sftp: ['host', 'port', 'user', 'password', 'private_key', 'dir', 'host_key'], s3: ['endpoint', 'region', 'bucket', 'prefix', 'access_key', 'secret_key', 'path_style'] }[v.type];
      pick.forEach((k) => { if (v[k] !== '' && v[k] != null) cfg[k] = v[k]; });
      const body = { name: v.name, enabled: v.enabled, config: cfg };
      if (x) await api('PUT', `/backups/targets/${x.id}`, body); else await api('POST', '/backups/targets', body);
      toast(t('common.saved')); settingsBackups();
    },
    onDelete: x && (async () => { if (!confirm(t('backup.confirm_target_delete', { name: x.name }))) return false; await api('DELETE', `/backups/targets/${x.id}`); settingsBackups(); return true; }),
  });
  const d = $('#dialog');
  const groups = { local: ['path'], sftp: ['host', 'port', 'user', 'password', 'private_key', 'dir', 'host_key'], s3: ['endpoint', 'region', 'bucket', 'prefix', 'access_key', 'secret_key', 'path_style'] };
  const pk = d.querySelector('[name=private_key]');
  if (pk) { const ta = document.createElement('textarea'); ta.name = 'private_key'; ta.rows = 3; ta.className = 'mono'; ta.value = pk.value; pk.replaceWith(ta); }
  const sync = () => {
    const type = d.querySelector('[name=type]').value;
    Object.entries(groups).forEach(([k, names]) => names.forEach((n) => {
      const el = d.querySelector(`[name=${n}]`);
      if (el) el.closest('label').hidden = k !== type;
    }));
  };
  d.querySelector('[name=type]').addEventListener('change', sync);
  sync();
}

async function backupFilesDialog(x) {
  let files;
  try { files = await api('GET', `/backups/targets/${x.id}/files`); } catch (e) { toast(e.message, true); return; }
  const d = $('#dialog');
  d.classList.add('wide');
  d.innerHTML = `<form method="dialog"><h2>${esc(t('backup.files_of', { name: x.default ? t('backup.default_target') : x.name }))}</h2>
    ${files.length ? `<div class="table-wrap"><table class="t"><tbody>${files.map((f) => `<tr><td class="mono">${esc(f.name)}</td><td>${esc(fmtTime(f.time))}</td><td>${esc(fmtBytes(f.size))}</td>
      <td class="right" style="white-space:nowrap"><a class="btn small" href="/api/v1/backups/targets/${x.id}/files/${encodeURIComponent(f.name)}" download>${esc(t('backup.download'))}</a>
      <button type="button" class="btn small" data-r="${esc(f.name)}">${esc(t('backup.restore'))}</button></td></tr>`).join('')}</tbody></table></div>` : `<p class="muted">${esc(t('backup.no_files'))}</p>`}
    <div class="buttons"><button class="btn primary">${esc(t('common.close'))}</button></div></form>`;
  d.addEventListener('close', () => d.classList.remove('wide'), { once: true });
  d.querySelectorAll('[data-r]').forEach((b) => b.addEventListener('click', () => { d.close(); restoreFlow({ target: x.id, name: b.dataset.r }); }));
  d.showModal();
}

// restoreFlow shows what is in a backup, asks for the password if needed and restores.
async function restoreFlow(src, password = '') {
  const call = async (apply) => {
    const q = `?apply=${apply}&password=${encodeURIComponent(password)}`;
    const url = src.file ? `/api/v1/backups/restore${q}` : `/api/v1/backups/targets/${src.target}/files/${encodeURIComponent(src.name)}/restore${q}`;
    const res = await fetch(url, { method: 'POST', credentials: 'same-origin', headers: { 'Accept-Language': S.lang, 'Content-Type': 'application/octet-stream' }, body: src.file || null });
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new Error((data && (data.detail || data.title)) || res.statusText);
    return data;
  };
  let m;
  try { m = await call(false); } catch (e) {
    if (/password|Passwort/i.test(e.message)) {
      const pw = prompt(t('backup.ask_password'));
      if (pw) restoreFlow(src, pw);
      return;
    }
    toast(e.message, true); return;
  }
  const d = $('#dialog');
  d.innerHTML = `<form method="dialog"><h2>${esc(t('backup.restore_title'))}</h2>
    <dl class="kv" style="padding:0"><dt>${esc(t('backup.file'))}</dt><dd class="mono">${esc(src.name)}</dd>
      <dt>${esc(t('backup.created'))}</dt><dd>${esc(fmtTime(m.created_at))}</dd><dt>${esc(t('backup.version'))}</dt><dd>${esc(m.version)} · ${esc(m.host)}</dd>
      <dt>${esc(t('backup.contents'))}</dt><dd>${Object.entries(m.counts).filter(([, n]) => n).map(([k, n]) => `<span class="badge">${esc(t('backup.count.' + k))}: ${n}</span>`).join(' ') || '–'}</dd></dl>
    <p class="notice">${esc(t('backup.restore_warning'))}</p>
    <div class="buttons"><button class="btn" value="cancel">${esc(t('common.cancel'))}</button><button type="button" class="btn danger" id="rs-go">${esc(t('backup.restore_now'))}</button></div></form>`;
  $('#rs-go', d).addEventListener('click', async () => {
    try { await call(true); d.close(); toast(t('backup.restoring')); setTimeout(() => location.reload(), 6000); } catch (e) { toast(e.message, true); }
  });
  d.showModal();
}

// ---------- conference rooms ----------
async function renderConferences() {
  const view = $('#view');
  if (!view.querySelector('#cf-root')) {
    view.innerHTML = `<div id="cf-root">
      <div class="page-head"><div><h1>${esc(t('conf.title'))}</h1><p>${esc(t('conf.subtitle'))}</p></div>
        ${isAdmin() ? `<button class="btn primary" id="cf-new">${esc(t('conf.new'))}</button>` : ''}</div>
      <div id="cf-list"></div></div>`;
    if (isAdmin()) $('#cf-new').addEventListener('click', () => conferenceDialog(null));
  }
  let rooms;
  try { rooms = await api('GET', '/conferences'); } catch (e) { toast(e.message, true); return; }
  const list = $('#cf-list');
  if (!list) return;
  if (!rooms.length) {
    list.innerHTML = `<div class="card"><div class="empty"><img src="/img/rufus-hold.webp" alt="" width="120" height="120"><strong>${esc(t('conf.empty.title'))}</strong><span>${esc(t('conf.empty.text'))}</span></div></div>`;
    return;
  }
  list.innerHTML = rooms.map((r) => {
    const facts = [r.has_pin ? t('conf.fact.pin') : t('conf.fact.open'), r.has_host_pin ? t('conf.fact.host') : '', r.wait_for_host ? t('conf.fact.wait') : '', r.end_with_host ? t('conf.fact.end') : '', t('conf.fact.max', { n: r.max_members })].filter(Boolean);
    return `<div class="card"><div class="section-title"><h2>${esc(r.name)} <span class="badge mono">${esc(r.number)}</span> ${r.members.length ? `<span class="badge blue">${esc(t('conf.in_room', { n: r.members.length }))}</span>` : ''}</h2>
      ${isAdmin() ? `<button class="btn small" data-cf="${r.id}">${esc(t('common.edit'))}</button>` : ''}</div>
      <div class="card-pad" style="padding-bottom:8px"><small class="muted">${esc(facts.join(' · '))}</small></div>
      ${r.members.length ? `<table class="t"><thead><tr><th>${esc(t('conf.col.member'))}</th><th>${esc(t('conf.col.since'))}</th><th>${esc(t('ext.col.status'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
      ${r.members.map((m) => `<tr><td>${esc(m.name || m.number || '?')} <small class="muted mono">${esc(m.name ? m.number : '')}</small>${m.host ? ` <span class="badge">${esc(t('conf.host'))}</span>` : ''}</td>
        <td class="mono" data-since="${esc(m.joined_at)}">${fmtDuration((Date.now() - new Date(m.joined_at)) / 1000)}</td>
        <td>${m.waiting ? esc(t('conf.waiting')) : m.muted ? `<span class="badge red">${esc(t('conf.muted'))}</span>` : esc(t('conf.talking'))}</td>
        <td class="right" style="white-space:nowrap">${canCalls() ? `<button class="btn small" data-mute="${r.id}" data-m="${m.id}" data-on="${m.muted ? 0 : 1}">${esc(t(m.muted ? 'conf.unmute' : 'conf.mute'))}</button>
          <button class="btn small danger" data-kick="${r.id}" data-m="${m.id}">${esc(t('conf.kick'))}</button>` : ''}</td></tr>`).join('')}</tbody></table>`
      : `<p class="muted" style="margin:0 20px 16px">${esc(t('conf.nobody', { number: r.number }))}</p>`}</div>`;
  }).join('');
  list.querySelectorAll('[data-cf]').forEach((b) => b.addEventListener('click', () => conferenceDialog(rooms.find((x) => x.id === Number(b.dataset.cf)))));
  list.querySelectorAll('[data-mute]').forEach((b) => b.addEventListener('click', async () => {
    try { await api('PUT', `/conferences/${b.dataset.mute}/members/${b.dataset.m}`, { muted: b.dataset.on === '1' }); } catch (e) { toast(e.message, true); }
  }));
  list.querySelectorAll('[data-kick]').forEach((b) => b.addEventListener('click', async () => {
    if (!confirm(t('conf.confirm_kick'))) return;
    try { await api('DELETE', `/conferences/${b.dataset.kick}/members/${b.dataset.m}`); } catch (e) { toast(e.message, true); }
  }));
}

function conferenceDialog(r) {
  formDialog({
    title: r ? t('conf.edit', { name: r.name }) : t('conf.new'),
    fields: [
      { name: 'name', label: t('conf.field.name'), value: r ? r.name : '', required: true },
      { name: 'number', label: t('conf.field.number'), value: r ? r.number : '', required: true, pattern: '[1-9][0-9]{1,5}', placeholder: '850' },
      { name: 'pin', label: t('conf.field.pin'), value: r ? r.pin : '', pattern: '[0-9]{0,12}', hint: t('conf.field.pin_hint') },
      { name: 'host_pin', label: t('conf.field.host_pin'), value: r ? r.host_pin : '', pattern: '[0-9]{0,12}', hint: t('conf.field.host_pin_hint') },
      { name: 'max_members', label: t('conf.field.max'), type: 'number', value: r ? r.max_members : 10 },
      { name: 'announce_count', label: t('conf.field.announce'), type: 'checkbox', value: r ? r.announce_count : true },
      { name: 'wait_for_host', label: t('conf.field.wait'), type: 'checkbox', value: r ? r.wait_for_host : false },
      { name: 'end_with_host', label: t('conf.field.end'), type: 'checkbox', value: r ? r.end_with_host : false },
    ],
    extra: `<p class="hint">${esc(t('conf.keys_hint'))}</p>`,
    onSubmit: async (v) => {
      const body = { ...v, max_members: v.max_members || 10 };
      if (r) await api('PUT', `/conferences/${r.id}`, body); else await api('POST', '/conferences', body);
      toast(t('common.saved'));
      renderConferences();
    },
    onDelete: r ? async () => {
      if (!confirm(t('conf.confirm_delete', { name: r.name }))) return false;
      await api('DELETE', `/conferences/${r.id}`);
      renderConferences();
      return true;
    } : null,
  });
}
