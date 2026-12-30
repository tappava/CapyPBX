// CapyPBX – stage 4 pages: prompts & music, voicemail, queues, voice menus.
// Uses the helpers from app.js (S, $, esc, t, api, toast, formDialog, ...).
'use strict';

const LANGS = ['de', 'en'];
const TARGET_TYPES = ['extension', 'group', 'chain', 'queue', 'ivr', 'voicemail', 'external'];

// Loads everything the stage 4 pages need for target pickers.
async function loadMedia() {
  const [prompts, playlists, mailboxes, queues, ivrs, info] = await Promise.all([
    api('GET', '/prompts'), api('GET', '/playlists'), api('GET', '/mailboxes'), api('GET', '/queues'), api('GET', '/ivrs'), api('GET', '/media/info')]);
  S.media = { prompts, playlists, mailboxes, queues, ivrs, info };
  if (!S.routing) await loadRouting();
  Object.assign(S.routing, { queues, ivrs, mailboxes });
}

// Uploads a file as raw body.
async function upload(path, file, method = 'PUT') {
  const res = await fetch('/api/v1' + path, { method, credentials: 'same-origin', headers: { 'Accept-Language': S.lang, 'Content-Type': 'application/octet-stream' }, body: file });
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new Error((data && (data.detail || data.title)) || res.statusText);
  return data;
}

function pickFile(accept, onPick) {
  const inp = document.createElement('input');
  inp.type = 'file';
  inp.accept = accept;
  inp.addEventListener('change', () => { if (inp.files[0]) onPick(inp.files[0]); });
  inp.click();
}

const player = (src) => `<audio controls preload="none" src="${esc(src)}"></audio>`;
const fmtMS = (ms) => fmtDuration(Math.round((ms || 0) / 1000));
const promptName = (id) => { const p = (S.media.prompts || []).find((x) => x.id === id); return p ? p.name : ''; };
const promptOptions = (none) => [['', none || t('media.default_prompt')], ...S.media.prompts.map((p) => [String(p.id), `${p.name} (#${p.id})`])];
const idOrNull = (v) => (v === '' || v == null ? null : Number(v));

function targetOptionsAll(withNone) {
  const o = withNone ? [['', withNone]] : [];
  o.push(...targetOptions());
  (S.routing.queues || []).forEach((q) => o.push(['queue:' + q.id, t('queue.label', { name: q.name })]));
  (S.routing.ivrs || []).forEach((v) => o.push(['ivr:' + v.id, t('ivr.label', { name: v.name })]));
  (S.routing.mailboxes || []).forEach((m) => o.push(['voicemail:' + m.id, t('vm.label', { name: m.name || m.number })]));
  return o;
}

// ---------- Prompts & music ----------
async function renderAudio() {
  const view = $('#view');
  if (!view.querySelector('#au-root')) {
    view.innerHTML = `<div id="au-root">
      <div class="page-head"><div><h1>${esc(t('media.title'))}</h1><p>${esc(t('media.subtitle'))}</p></div>
        <div style="display:flex;gap:8px"><button class="btn" id="pl-new">${esc(t('playlist.new'))}</button><button class="btn primary" id="pr-new">${esc(t('prompt.new'))}</button></div></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('prompt.title'))}</h2></div><p class="muted" style="margin:12px 20px">${esc(t('prompt.hint'))}</p><div class="table-wrap" id="pr-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('playlist.title'))}</h2></div><div class="table-wrap" id="pl-table"></div></div>
        <div class="card"><details><summary class="section-title" style="cursor:pointer"><h2>${esc(t('media.system_prompts'))}</h2></summary><div class="table-wrap" id="sp-table"></div></details></div>
      </div>
      <aside class="side"><div class="card card-pad"><h2 style="margin-top:0">${esc(t('media.hold_title'))}</h2>
        <label>${esc(t('media.hold_label'))}<select id="hold-pl"></select></label>
        <p class="muted">${esc(t('media.hold_hint'))}</p>
        <h2>${esc(t('media.codes_title'))}</h2><ul class="mini codes" style="padding:0">
        <li><span class="mono">*97</span><span>${esc(t('media.code_vm'))}</span></li>
        <li><span class="mono">*98</span><span>${esc(t('media.code_record'))}</span></li>
        <li><span class="mono">*45 / *46</span><span>${esc(t('media.code_agent'))}</span></li>
        <li><span class="mono">*47</span><span>${esc(t('media.code_pause'))}</span></li></ul>
        <p class="muted" id="tts-state"></p></div></aside></div></div>`;
    $('#pr-new').addEventListener('click', () => promptDialog(null));
    $('#pl-new').addEventListener('click', () => playlistDialog(null));
    $('#hold-pl').addEventListener('change', async (e) => {
      try { await api('PUT', '/media/settings', { hold_playlist_id: idOrNull(e.target.value) }); toast(t('common.saved')); } catch (ex) { toast(ex.message, true); }
    });
  }
  try { await loadMedia(); } catch (e) { toast(e.message, true); return; }
  const { prompts, playlists, info } = S.media;
  $('#tts-state').textContent = t(info.tts_available ? 'media.tts_on' : 'media.tts_off');
  $('#hold-pl').innerHTML = [['', t('media.builtin_music')], ...playlists.map((p) => [String(p.id), p.name])]
    .map(([v, l]) => `<option value="${v}"${String(info.hold_playlist_id || '') === v ? ' selected' : ''}>${esc(l)}</option>`).join('');

  const pt = $('#pr-table');
  pt.innerHTML = !prompts.length ? `<div class="empty"><img src="/img/rufus-switchboard.webp" alt="" width="120" height="120"><strong>${esc(t('prompt.empty.title'))}</strong><span>${esc(t('prompt.empty.text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th>${LANGS.map((l) => `<th>${esc(t('lang.' + l))}</th>`).join('')}<th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${prompts.map((p) => `<tr><td><b>${esc(p.name)}</b> <span class="badge mono">#${p.id}</span>${p.usage ? `<br><small class="muted">${esc(p.usage)}</small>` : ''}</td>
      ${LANGS.map((l) => { const f = p.files.find((x) => x.language === l); return `<td>${f ? `${player(`/api/v1/prompts/${p.id}/files/${l}?v=${encodeURIComponent(f.updated_at)}`)}<br><small class="muted">${esc(t('prompt.source.' + f.source))} · ${fmtMS(f.duration_ms)}</small>` : `<span class="muted">${esc(t('prompt.missing'))}</span>`}
        <div style="margin-top:4px;display:flex;gap:4px;flex-wrap:wrap"><button class="btn small" data-up="${p.id}" data-lang="${l}">${esc(t('prompt.upload'))}</button>
        <button class="btn small" data-tts="${p.id}" data-lang="${l}"${info.tts_available ? '' : ' disabled'}>${esc(t('prompt.tts'))}</button>
        ${f ? `<button class="btn small ghost" data-rm="${p.id}" data-lang="${l}" aria-label="${esc(t('common.delete'))}">✕</button>` : ''}</div></td>`; }).join('')}
      <td class="right"><button class="btn small" data-ed="${p.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  pt.querySelectorAll('[data-up]').forEach((b) => b.addEventListener('click', () => pickFile('.wav,.mp3,audio/*', async (file) => {
    try { await upload(`/prompts/${b.dataset.up}/files/${b.dataset.lang}`, file); toast(t('common.saved')); renderAudio(); } catch (e) { toast(e.message, true); }
  })));
  pt.querySelectorAll('[data-tts]').forEach((b) => b.addEventListener('click', () => {
    const p = prompts.find((x) => x.id === Number(b.dataset.tts));
    const f = p.files.find((x) => x.language === b.dataset.lang);
    formDialog({ title: t('prompt.tts_title', { name: p.name, lang: t('lang.' + b.dataset.lang) }),
      fields: [{ name: 'text', label: t('prompt.tts_text'), required: true, wide: true, value: f && f.tts_text }],
      onSubmit: async (v) => { await api('POST', `/prompts/${p.id}/files/${b.dataset.lang}/tts`, { text: v.text }); toast(t('common.saved')); renderAudio(); } });
  }));
  pt.querySelectorAll('[data-rm]').forEach((b) => b.addEventListener('click', async () => {
    if (!confirm(t('prompt.confirm_remove'))) return;
    try { await api('DELETE', `/prompts/${b.dataset.rm}/files/${b.dataset.lang}`); renderAudio(); } catch (e) { toast(e.message, true); }
  }));
  pt.querySelectorAll('[data-ed]').forEach((b) => b.addEventListener('click', () => promptDialog(prompts.find((x) => x.id === Number(b.dataset.ed)))));

  const plt = $('#pl-table');
  plt.innerHTML = !playlists.length ? `<div class="empty">${esc(t('playlist.none'))}</div>`
    : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('playlist.col.items'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${playlists.map((p) => `<tr><td><b>${esc(p.name)}</b><br><small class="muted">${esc(t(p.shuffle ? 'playlist.shuffle_on' : 'playlist.shuffle_off'))}${p.interject_prompt_id ? ' · ' + esc(t('playlist.interject_every', { name: promptName(p.interject_prompt_id), n: p.interject_seconds })) : ''}</small></td>
      <td>${p.items.map((it) => `<div style="display:flex;gap:6px;align-items:center"><span class="grow">${esc(it.name)} <small class="muted">${fmtMS(it.duration_ms)}</small></span>${player(`/api/v1/playlists/${p.id}/items/${it.id}`)}</div>`).join('') || `<span class="muted">${esc(t('playlist.no_items'))}</span>`}</td>
      <td class="right" style="white-space:nowrap"><button class="btn small" data-add="${p.id}">${esc(t('playlist.add'))}</button> <button class="btn small" data-pe="${p.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  plt.querySelectorAll('[data-add]').forEach((b) => b.addEventListener('click', () => pickFile('.wav,.mp3,audio/*', async (file) => {
    toast(t('playlist.uploading'));
    try { await upload(`/playlists/${b.dataset.add}/items?name=${encodeURIComponent(file.name.replace(/\.[^.]+$/, ''))}`, file, 'POST'); toast(t('common.saved')); renderAudio(); } catch (e) { toast(e.message, true); }
  })));
  plt.querySelectorAll('[data-pe]').forEach((b) => b.addEventListener('click', () => playlistDialog(playlists.find((x) => x.id === Number(b.dataset.pe)))));

  $('#sp-table').innerHTML = `<table class="t"><thead><tr><th>${esc(t('media.key'))}</th><th>${esc(t('media.text'))}</th><th><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${info.system_prompts.map((p) => `<tr><td class="mono">${esc(p.key)}</td><td>${esc(S.lang === 'en' ? p.en : p.de)}</td><td>${player(`/api/v1/media/system-prompts/${S.lang === 'en' ? 'en' : 'de'}/${p.key}`)}</td></tr>`).join('')}</tbody></table>`;
}

function promptDialog(p) {
  formDialog({
    title: t(p ? 'prompt.dialog.edit' : 'prompt.dialog.new'),
    fields: [{ name: 'name', label: t('route.field.name'), required: true, value: p && p.name, placeholder: t('prompt.placeholder') },
      { name: 'usage', label: t('prompt.usage'), value: p && p.usage, placeholder: t('prompt.usage_placeholder') }],
    onSubmit: async (v) => { if (p) await api('PUT', `/prompts/${p.id}`, v); else await api('POST', '/prompts', v); toast(t('common.saved')); renderAudio(); },
    onDelete: p && (async () => { if (!confirm(t('prompt.confirm_delete', { name: p.name }))) return false; await api('DELETE', `/prompts/${p.id}`); renderAudio(); return true; }),
  });
}

function playlistDialog(p) {
  formDialog({
    title: t(p ? 'playlist.dialog.edit' : 'playlist.dialog.new'),
    fields: [{ name: 'name', label: t('route.field.name'), required: true, value: p && p.name, wide: true },
      { name: 'shuffle', type: 'checkbox', label: t('playlist.shuffle'), value: p ? p.shuffle : true },
      { name: 'interject_prompt_id', type: 'select', label: t('playlist.interject'), options: promptOptions(t('playlist.no_interject')), value: p && p.interject_prompt_id },
      { name: 'interject_seconds', type: 'number', label: t('playlist.interject_seconds'), value: p ? p.interject_seconds : 60 }],
    extra: p && p.items.length ? `<p class="hint">${esc(t('playlist.items_hint'))}</p>` : '',
    onSubmit: async (v) => {
      const body = { name: v.name, shuffle: v.shuffle, interject_prompt_id: idOrNull(v.interject_prompt_id), interject_seconds: v.interject_seconds || 60 };
      if (p) await api('PUT', `/playlists/${p.id}`, body); else await api('POST', '/playlists', body);
      toast(t('common.saved')); renderAudio();
    },
    onDelete: p && (async () => { if (!confirm(t('playlist.confirm_delete', { name: p.name }))) return false; await api('DELETE', `/playlists/${p.id}`); renderAudio(); return true; }),
  });
}

// ---------- Voicemail ----------
async function renderVoicemail() {
  const view = $('#view');
  if (!view.querySelector('#vm-root')) {
    view.innerHTML = `<div id="vm-root">
      <div class="page-head"><div><h1>${esc(t('vm.title'))}</h1><p>${esc(t('vm.subtitle'))}</p></div>
        <button class="btn primary" id="mb-new">${esc(t('vm.new'))}</button></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('vm.messages'))}</h2></div><div class="table-wrap" id="msg-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('vm.mailboxes'))}</h2></div><div class="table-wrap" id="mb-table"></div></div>
      </div>
      <aside class="side"><div class="card card-pad"><h2 style="margin-top:0">${esc(t('mail.title'))}</h2><p class="muted">${esc(t('mail.hint'))}</p>
        <div id="mail-box"></div></div></aside></div></div>`;
    $('#mb-new').addEventListener('click', () => mailboxDialog(null));
  }
  let msgs;
  try { await loadMedia(); msgs = await api('GET', '/voicemails'); } catch (e) { toast(e.message, true); return; }
  const { mailboxes } = S.media;
  const mbName = (id) => { const m = mailboxes.find((x) => x.id === id); return m ? `${m.number} ${m.name}` : '?'; };
  const mt = $('#msg-table');
  mt.innerHTML = !msgs.length ? `<div class="empty"><img src="/img/rufus-voicemail.webp" alt="" width="120" height="120"><strong>${esc(t('vm.no_messages'))}</strong><span>${esc(t('vm.no_messages_text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('vm.col.from'))}</th><th>${esc(t('vm.col.mailbox'))}</th><th>${esc(t('vm.col.time'))}</th><th><span class="sr">${esc(t('common.actions'))}</span></th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${msgs.map((m) => `<tr${m.read ? '' : ' style="font-weight:600"'}><td>${esc(m.caller_name || m.caller_number || t('vm.unknown'))}${m.caller_name && m.caller_number ? `<br><small class="muted mono">${esc(m.caller_number)}</small>` : ''}</td>
      <td>${esc(mbName(m.mailbox_id))}</td><td>${esc(fmtTime(m.created_at))}<br><small class="muted">${fmtDuration(m.duration_s)}${m.emailed ? ' · ' + esc(t('vm.emailed')) : ''}</small></td>
      <td>${player(`/api/v1/voicemails/${m.id}/audio`)}</td>
      <td class="right" style="white-space:nowrap"><button class="btn small" data-read="${m.id}" data-v="${m.read ? '0' : '1'}">${esc(t(m.read ? 'vm.mark_unread' : 'vm.mark_read'))}</button>
        <button class="btn small ghost" data-del="${m.id}" aria-label="${esc(t('common.delete'))}">✕</button></td></tr>`).join('')}</tbody></table>`;
  mt.querySelectorAll('[data-read]').forEach((b) => b.addEventListener('click', async () => {
    try { await api('PATCH', `/voicemails/${b.dataset.read}`, { read: b.dataset.v === '1' }); renderVoicemail(); } catch (e) { toast(e.message, true); }
  }));
  mt.querySelectorAll('[data-del]').forEach((b) => b.addEventListener('click', async () => {
    if (!confirm(t('vm.confirm_delete_msg'))) return;
    try { await api('DELETE', `/voicemails/${b.dataset.del}`); renderVoicemail(); } catch (e) { toast(e.message, true); }
  }));
  const bt = $('#mb-table');
  bt.innerHTML = !mailboxes.length ? `<div class="empty">${esc(t('vm.none'))}</div>`
    : `<table class="t"><thead><tr><th>${esc(t('group.col.number'))}</th><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('vm.col.email'))}</th><th>${esc(t('vm.col.messages'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${mailboxes.map((m) => `<tr><td class="mono">${esc(m.number)}</td><td>${esc(m.name)} ${m.extension_id ? `<span class="badge">${esc(t('vm.of_extension'))}</span>` : `<span class="badge blue">${esc(t('vm.standalone'))}</span>`}${m.enabled ? '' : ` <span class="badge">${esc(t('ext.disabled'))}</span>`}</td>
      <td>${esc(m.email || '–')}</td><td>${m.new ? `<span class="badge blue">${esc(t('vm.new_count', { n: m.new }))}</span> ` : ''}${m.total}</td>
      <td class="right"><button class="btn small" data-mb="${m.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  bt.querySelectorAll('[data-mb]').forEach((b) => b.addEventListener('click', () => mailboxDialog(mailboxes.find((x) => x.id === Number(b.dataset.mb)))));
  renderMailSettings();
}

async function renderMailSettings() {
  const box = $('#mail-box');
  if (!box) return;
  let s;
  try { s = await api('GET', '/settings/mail'); } catch (e) { box.innerHTML = `<p class="muted">${esc(e.message)}</p>`; return; }
  box.innerHTML = `<form id="mail-form">
    <label>${esc(t('mail.host'))}<input name="host" value="${esc(s.host)}" placeholder="smtp.example.com"></label>
    <div class="grid2"><label>${esc(t('mail.port'))}<input name="port" type="number" min="0" max="65535" value="${s.port || ''}" placeholder="587"></label>
    <label>${esc(t('mail.security'))}<select name="security">${['starttls', 'tls', 'none'].map((x) => `<option value="${x}"${s.security === x ? ' selected' : ''}>${esc(t('mail.sec.' + x))}</option>`).join('')}</select></label></div>
    <label>${esc(t('mail.username'))}<input name="username" value="${esc(s.username)}" autocomplete="off"></label>
    <label>${esc(t('mail.password'))}<input name="password" type="password" autocomplete="new-password" placeholder="${esc(s.has_password ? t('mail.password_set') : '')}"></label>
    <label>${esc(t('mail.from'))}<input name="from" type="email" value="${esc(s.from)}" placeholder="capypbx@example.com"></label>
    <div class="buttons" style="justify-content:flex-start"><button class="btn primary">${esc(t('common.save'))}</button><button type="button" class="btn" id="mail-test">${esc(t('mail.test'))}</button></div></form>`;
  $('#mail-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    const body = { host: f.host.value.trim(), port: Number(f.port.value) || 0, security: f.security.value, username: f.username.value.trim(), from: f.from.value.trim() };
    if (f.password.value) body.password = f.password.value;
    try { await api('PUT', '/settings/mail', body); toast(t('common.saved')); renderMailSettings(); } catch (ex) { toast(ex.message, true); }
  });
  $('#mail-test').addEventListener('click', () => formDialog({ title: t('mail.test'), fields: [{ name: 'to', type: 'email', label: t('mail.test_to'), required: true, value: S.me && S.me.email }],
    onSubmit: async (v) => { await api('POST', '/settings/mail/test', { to: v.to }); toast(t('mail.test_ok')); } }));
}

function mailboxDialog(m) {
  const exts = [...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number));
  const fields = [];
  if (!m) fields.push({ name: 'extension', type: 'select', label: t('vm.field.owner'), options: [['', t('vm.standalone_option')], ...exts.map((x) => [x.number, `${x.number} ${x.name}`])], wide: true });
  if (!m || !m.extension_id) fields.push({ name: 'number', label: t('vm.field.number'), value: m && m.number, pattern: '[1-9][0-9]{1,5}', hint: t('vm.field.number_hint') });
  fields.push({ name: 'name', label: t('route.field.name'), value: m && m.name },
    { name: 'email', type: 'email', label: t('vm.col.email'), value: m && m.email },
    { name: 'pin', type: 'password', label: t('vm.field.pin'), pattern: '[0-9]{4,12}', placeholder: m && m.has_pin ? t('mail.password_set') : '', hint: t('vm.field.pin_hint') },
    { name: 'greeting_prompt_id', type: 'select', label: t('vm.field.greeting'), options: promptOptions(t('vm.default_greeting')), value: m && m.greeting_prompt_id },
    { name: 'max_seconds', type: 'number', label: t('vm.field.max_seconds'), value: m ? m.max_seconds : 120 },
    { name: 'enabled', type: 'checkbox', label: t('vm.field.enabled'), value: m ? m.enabled : true },
    { name: 'attach_audio', type: 'checkbox', label: t('vm.field.attach'), value: m ? m.attach_audio : true },
    { name: 'delete_after_email', type: 'checkbox', label: t('vm.field.delete_after'), value: m && m.delete_after_email });
  formDialog({
    title: t(m ? 'vm.dialog.edit' : 'vm.dialog.new'), fields,
    onSubmit: async (v) => {
      const body = { ...v, greeting_prompt_id: idOrNull(v.greeting_prompt_id), max_seconds: v.max_seconds || 120 };
      if (!body.pin) delete body.pin;
      if (m) await api('PUT', `/mailboxes/${m.id}`, body); else await api('POST', '/mailboxes', body);
      toast(t('common.saved')); renderVoicemail();
    },
    onDelete: m && (async () => { if (!confirm(t('vm.confirm_delete', { name: m.number }))) return false; await api('DELETE', `/mailboxes/${m.id}`); renderVoicemail(); return true; }),
  });
}

// ---------- Queues ----------
const AGENT_COLOR = { available: 'idle', busy: 'busy', ringing: 'ringing', wrapup: 'ringing', paused: 'dnd', logged_out: 'offline', offline: 'offline' };

async function renderQueues() {
  const view = $('#view');
  if (!view.querySelector('#q-root')) {
    view.innerHTML = `<div id="q-root">
      <div class="page-head"><div><h1>${esc(t('queue.title'))}</h1><p>${esc(t('queue.subtitle'))}</p></div>
        <button class="btn primary" id="q-new">${esc(t('queue.new'))}</button></div>
      <div id="q-list"></div></div>`;
    $('#q-new').addEventListener('click', () => queueDialog(null));
  }
  let lives, stats;
  try {
    await loadMedia();
    lives = await Promise.all(S.media.queues.map((q) => api('GET', `/queues/${q.id}/live`)));
    stats = await Promise.all(S.media.queues.map((q) => api('GET', `/queues/${q.id}/stats?hours=24`)));
  } catch (e) { toast(e.message, true); return; }
  const list = $('#q-list');
  const qs = S.media.queues;
  if (!qs.length) { list.innerHTML = `<div class="card"><div class="empty"><img src="/img/rufus-hold.webp" alt="" width="120" height="120"><strong>${esc(t('queue.empty.title'))}</strong><span>${esc(t('queue.empty.text'))}</span></div></div>`; return; }
  list.innerHTML = qs.map((q, i) => {
    const live = lives[i], st = stats[i];
    const sl = st.calls ? Math.round(st.service_level * 100) + ' %' : '–';
    return `<div class="card"><div class="section-title"><h2>${esc(q.name)} ${q.number ? `<span class="badge mono">${esc(q.number)}</span>` : ''}</h2>
      <button class="btn small" data-q="${q.id}">${esc(t('common.edit'))}</button></div>
      <div class="card-pad" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px">
        <div><small class="muted">${esc(t('queue.waiting'))}</small><div style="font-size:24px">${live.waiting.length}</div></div>
        <div><small class="muted">${esc(t('queue.stat.calls'))}</small><div style="font-size:24px">${st.calls}</div></div>
        <div><small class="muted">${esc(t('queue.stat.sl', { n: st.service_level_seconds }))}</small><div style="font-size:24px">${sl}</div></div>
        <div><small class="muted">${esc(t('queue.stat.wait'))}</small><div style="font-size:24px">${fmtDuration(st.avg_wait_s)}</div></div>
        <div><small class="muted">${esc(t('queue.stat.lost'))}</small><div style="font-size:24px">${st.overflow + st.abandoned}</div></div></div>
      <div class="card-pad" style="padding-top:0"><small class="muted">${esc(t('group.strategy.' + q.strategy))} · ${esc(t('queue.max_wait', { n: q.max_wait_seconds }))} · ${esc(t('queue.overflow_to', { target: q.overflow_type ? targetLabelAll(q.overflow_type, q.overflow_target) : t('queue.overflow_hangup') }))}</small>
      ${live.waiting.length ? `<ol class="preview">${live.waiting.map((w) => `<li>${esc(w.caller.name || w.caller.number || '?')} <small class="muted">${fmtDuration(w.wait_s)}</small></li>`).join('')}</ol>` : ''}</div>
      <table class="t"><thead><tr><th>${esc(t('queue.agent'))}</th><th>${esc(t('ext.col.status'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
      ${live.agents.map((a) => `<tr><td>${esc(extLabel(a.number))}</td><td><span class="status st-${AGENT_COLOR[a.status] || 'offline'}"><span class="d"></span>${esc(t('queue.agent_status.' + a.status))}</span></td>
        <td class="right" style="white-space:nowrap"><button class="btn small" data-ag="${q.id}" data-n="${esc(a.number)}" data-login="${a.logged_in ? 0 : 1}">${esc(t(a.logged_in ? 'queue.logout' : 'queue.login'))}</button>
        ${a.logged_in ? `<button class="btn small" data-ag="${q.id}" data-n="${esc(a.number)}" data-pause="${a.paused ? 0 : 1}">${esc(t(a.paused ? 'queue.unpause' : 'queue.pause'))}</button>` : ''}</td></tr>`).join('') || `<tr><td colspan="3" class="muted">${esc(t('queue.no_agents'))}</td></tr>`}</tbody></table></div>`;
  }).join('');
  list.querySelectorAll('[data-q]').forEach((b) => b.addEventListener('click', () => queueDialog(qs.find((x) => x.id === Number(b.dataset.q)))));
  list.querySelectorAll('[data-ag]').forEach((b) => b.addEventListener('click', async () => {
    const body = b.dataset.login !== undefined ? { logged_in: b.dataset.login === '1' } : { paused: b.dataset.pause === '1' };
    try { await api('PUT', `/queues/${b.dataset.ag}/agents/${b.dataset.n}`, body); renderQueues(); } catch (e) { toast(e.message, true); }
  }));
}

function targetLabelAll(type, target) {
  const find = (arr) => (arr || []).find((x) => String(x.id) === String(target));
  if (type === 'queue') { const q = find(S.routing.queues); return t('queue.label', { name: q ? q.name : target }); }
  if (type === 'ivr') { const v = find(S.routing.ivrs); return t('ivr.label', { name: v ? v.name : target }); }
  if (type === 'voicemail') { const m = find(S.routing.mailboxes); return t('vm.label', { name: m ? (m.name || m.number) : target }); }
  if (type === 'external') return t('chain.preview.external', { number: target });
  return targetLabel(type, target);
}

function queueDialog(q) {
  const exts = [...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number));
  q = q || { name: '', number: '', strategy: 'longest_idle', ring_seconds: 20, max_wait_seconds: 300, overflow_type: '', overflow_target: '', overflow_no_agents: true,
    announce_position: true, announce_seconds: 30, service_level_seconds: 20, wrapup_seconds: 5, agents: [] };
  const isNew = !q.id;
  const agents = q.agents.map((a) => a.number);
  const d = formDialog({
    title: t(isNew ? 'queue.dialog.new' : 'queue.dialog.edit'),
    fields: [{ name: 'name', label: t('route.field.name'), required: true, value: q.name },
      { name: 'number', label: t('group.col.number'), value: q.number, pattern: '[1-9][0-9]{1,5}' },
      { name: 'strategy', type: 'select', label: t('group.col.strategy'), options: STRATEGIES.map((s) => [s, t('group.strategy.' + s)]), value: q.strategy },
      { name: 'ring_seconds', type: 'number', label: t('group.field.ring_seconds'), value: q.ring_seconds },
      { name: 'max_wait_seconds', type: 'number', label: t('queue.field.max_wait'), value: q.max_wait_seconds },
      { name: 'overflow', type: 'select', label: t('queue.field.overflow'), options: targetOptionsAll(t('queue.overflow_hangup')), value: q.overflow_type ? q.overflow_type + ':' + q.overflow_target : '' },
      { name: 'welcome_prompt_id', type: 'select', label: t('queue.field.welcome'), options: promptOptions(), value: q.welcome_prompt_id },
      { name: 'playlist_id', type: 'select', label: t('queue.field.music'), options: [['', t('media.builtin_music')], ...S.media.playlists.map((p) => [String(p.id), p.name])], value: q.playlist_id },
      { name: 'announce_seconds', type: 'number', label: t('queue.field.announce_seconds'), value: q.announce_seconds },
      { name: 'service_level_seconds', type: 'number', label: t('queue.field.sl'), value: q.service_level_seconds },
      { name: 'wrapup_seconds', type: 'number', label: t('queue.field.wrapup'), value: q.wrapup_seconds },
      { name: 'announce_position', type: 'checkbox', label: t('queue.field.announce'), value: q.announce_position },
      { name: 'overflow_no_agents', type: 'checkbox', label: t('queue.field.no_agents'), value: q.overflow_no_agents }],
    extra: `<div><span style="font-weight:500">${esc(t('queue.agents'))}</span> <span class="hint">${esc(t('group.members_hint'))}</span>
      <div class="codecs" id="q-agents" style="margin-top:6px;max-height:220px;overflow:auto">${agents.concat(exts.map((x) => x.number).filter((n) => !agents.includes(n))).map((n) => `
      <div class="codec" draggable="true" data-n="${esc(n)}"><input type="checkbox" ${agents.includes(n) ? 'checked' : ''} aria-label="${esc(extLabel(n))}"><span class="grow">${esc(extLabel(n))}</span>${arrows()}</div>`).join('')}</div></div>`,
    onSubmit: async (v, dlg) => {
      const [ot, otg] = splitTarget(v.overflow);
      const body = { ...v, overflow_type: ot, overflow_target: otg, welcome_prompt_id: idOrNull(v.welcome_prompt_id), playlist_id: idOrNull(v.playlist_id),
        agents: [...$('#q-agents', dlg).children].filter((r) => $('input', r).checked).map((r) => r.dataset.n) };
      delete body.overflow;
      for (const k of ['ring_seconds', 'max_wait_seconds', 'announce_seconds', 'service_level_seconds']) if (!body[k]) delete body[k];
      body.wrapup_seconds = body.wrapup_seconds || 0;
      if (isNew) await api('POST', '/queues', body); else await api('PUT', `/queues/${q.id}`, body);
      toast(t('common.saved')); renderQueues();
    },
    onDelete: !isNew && (async () => { if (!confirm(t('queue.confirm_delete', { name: q.name }))) return false; await api('DELETE', `/queues/${q.id}`); renderQueues(); return true; }),
  });
  makeSortable($('#q-agents', d), () => {});
}

// ---------- Voice menus ----------
const IVR_ACTIONS = ['extension', 'group', 'chain', 'queue', 'ivr', 'voicemail', 'external', 'language', 'repeat', 'back', 'hangup'];
const DIGITS = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0', '*', '#'];

async function renderIVR() {
  const view = $('#view');
  if (!view.querySelector('#ivr-root')) {
    view.innerHTML = `<div id="ivr-root">
      <div class="page-head"><div><h1>${esc(t('ivr.title'))}</h1><p>${esc(t('ivr.subtitle'))}</p></div>
        <button class="btn primary" id="ivr-new">${esc(t('ivr.new'))}</button></div>
      <div class="layout"><div class="main"><div class="card"><div class="table-wrap" id="ivr-table"></div></div></div>
      <aside class="side"><div class="card card-pad"><h2 style="margin-top:0">${esc(t('ivr.sim.title'))}</h2><p class="muted">${esc(t('ivr.sim.hint'))}</p>
        <form id="sim-form"><label>${esc(t('ivr.sim.menu'))}<select name="menu" id="sim-menu"></select></label>
        <div class="grid2"><label>${esc(t('ivr.sim.inputs'))}<input name="inputs" placeholder="9, 2"></label>
        <label>${esc(t('common.language'))}<select name="lang">${LANGS.map((l) => `<option value="${l}"${S.lang === l ? ' selected' : ''}>${esc(t('lang.' + l))}</option>`).join('')}</select></label></div>
        <button class="btn primary">${esc(t('ivr.sim.run'))}</button></form><ol class="preview" id="sim-out"></ol></div></aside></div></div>`;
    $('#ivr-new').addEventListener('click', () => ivrDialog(null));
    $('#sim-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const f = e.target;
      const inputs = f.inputs.value.split(',').map((s) => s.trim());
      try {
        const r = await api('POST', `/ivrs/${f.menu.value}/simulate`, { language: f.lang.value, inputs });
        const steps = r.steps.slice();
        const last = steps[steps.length - 1];
        if (!last || !['goto', 'direct_dial', 'hangup'].includes(last.type)) steps.push(r.result);
        $('#sim-out').innerHTML = steps.map((s) => `<li>${esc(simText(s))}</li>`).join('');
      } catch (ex) { toast(ex.message, true); }
    });
  }
  try { await loadMedia(); } catch (e) { toast(e.message, true); return; }
  const ivrs = S.media.ivrs;
  $('#sim-menu').innerHTML = ivrs.map((v) => `<option value="${v.id}">${esc(v.name)}</option>`).join('');
  const tb = $('#ivr-table');
  tb.innerHTML = !ivrs.length ? `<div class="empty"><img src="/img/rufus-forwarding.webp" alt="" width="120" height="120"><strong>${esc(t('ivr.empty.title'))}</strong><span>${esc(t('ivr.empty.text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('ivr.col.keys'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${ivrs.map((v) => `<tr><td><b>${esc(v.name)}</b> ${v.number ? `<span class="badge mono">${esc(v.number)}</span>` : ''}<br><small class="muted">${esc(v.prompt_id ? promptName(v.prompt_id) : t('ivr.no_prompt'))}${v.direct_dial ? ' · ' + esc(t('ivr.direct_dial')) : ''}</small></td>
      <td><ul class="mini codes" style="padding:0">${v.options.map((o) => `<li><span class="mono">${esc(o.digit)}</span><span>${esc(optionText(o))}</span></li>`).join('')}
        <li><span class="mono">⏱</span><span>${esc(v.timeout_type ? targetLabelAll(v.timeout_type, v.timeout_target) : t('ivr.action.hangup'))}</span></li></ul></td>
      <td class="right"><button class="btn small" data-ivr="${v.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  tb.querySelectorAll('[data-ivr]').forEach((b) => b.addEventListener('click', () => ivrDialog(ivrs.find((x) => x.id === Number(b.dataset.ivr)))));
}

function optionText(o) {
  if (['repeat', 'back', 'hangup'].includes(o.action_type)) return t('ivr.action.' + o.action_type);
  if (o.action_type === 'language') return t('ivr.action.language') + ': ' + t('lang.' + o.target);
  return targetLabelAll(o.action_type, o.target);
}

function simText(s) {
  switch (s.type) {
    case 'menu': return t('ivr.sim.menu_step', { name: s.menu });
    case 'play': return t('ivr.sim.play', { name: s.prompt });
    case 'input': return t('ivr.sim.input', { digits: s.digits });
    case 'timeout': return t('ivr.sim.timeout');
    case 'invalid': return t('ivr.sim.invalid', { digits: s.digits || '' });
    case 'language': return t('ivr.sim.language', { lang: t('lang.' + s.language) });
    case 'back': return t('ivr.action.back');
    case 'direct_dial': case 'goto': return t('ivr.sim.goto', { name: s.name || s.target });
    default: return t('ivr.sim.hangup');
  }
}

function ivrDialog(v) {
  v = v || { name: '', number: '', prompt_id: null, language: '', timeout_seconds: 5, retries: 2, direct_dial: false, invalid_prompt_id: null, timeout_type: '', timeout_target: '', options: [] };
  const isNew = !v.id;
  const targets = targetOptionsAll();
  const optRow = (o) => {
    const val = o.action_type + ':' + (o.target || '');
    return `<div class="codec step"><select data-f="digit" aria-label="${esc(t('ivr.field.digit'))}" style="width:70px">${DIGITS.map((x) => `<option${o.digit === x ? ' selected' : ''}>${x}</option>`).join('')}</select>
      <select data-f="action" class="grow">${targets.map(([k, l]) => `<option value="${esc(k)}"${val === k ? ' selected' : ''}>${esc(l)}</option>`).join('')}
        ${LANGS.map((l) => `<option value="language:${l}"${val === 'language:' + l ? ' selected' : ''}>${esc(t('ivr.action.language') + ': ' + t('lang.' + l))}</option>`).join('')}
        ${['repeat', 'back', 'hangup'].map((a) => `<option value="${a}:"${val === a + ':' ? ' selected' : ''}>${esc(t('ivr.action.' + a))}</option>`).join('')}</select>
      <button type="button" class="btn small ghost" data-remove aria-label="${esc(t('common.delete'))}">✕</button></div>`;
  };
  const d = formDialog({
    title: t(isNew ? 'ivr.dialog.new' : 'ivr.dialog.edit'),
    fields: [{ name: 'name', label: t('route.field.name'), required: true, value: v.name },
      { name: 'number', label: t('group.col.number'), value: v.number, pattern: '[1-9][0-9]{1,5}' },
      { name: 'prompt_id', type: 'select', label: t('ivr.field.prompt'), options: promptOptions(t('ivr.no_prompt')), value: v.prompt_id },
      { name: 'language', type: 'select', label: t('ivr.field.language'), options: [['', t('ivr.lang_keep')], ...LANGS.map((l) => [l, t('lang.' + l)])], value: v.language },
      { name: 'timeout_seconds', type: 'number', label: t('ivr.field.timeout'), value: v.timeout_seconds },
      { name: 'retries', type: 'number', label: t('ivr.field.retries'), value: v.retries },
      { name: 'invalid_prompt_id', type: 'select', label: t('ivr.field.invalid_prompt'), options: promptOptions(), value: v.invalid_prompt_id },
      { name: 'timeout', type: 'select', label: t('ivr.field.timeout_target'), options: targetOptionsAll(t('ivr.action.hangup')), value: v.timeout_type ? v.timeout_type + ':' + v.timeout_target : '' },
      { name: 'direct_dial', type: 'checkbox', label: t('ivr.field.direct_dial'), value: v.direct_dial }],
    extra: `<div><span style="font-weight:500">${esc(t('ivr.col.keys'))}</span>
      <div class="codecs" id="ivr-opts" style="margin-top:6px">${v.options.map(optRow).join('')}</div>
      <button type="button" class="btn small" id="ivr-add" style="margin-top:8px">${esc(t('ivr.add_key'))}</button></div>`,
    onSubmit: async (f, dlg) => {
      const [tt, tg] = splitTarget(f.timeout);
      const options = [...$('#ivr-opts', dlg).children].map((r) => { const [a, tgt] = splitTarget($('[data-f=action]', r).value); return { digit: $('[data-f=digit]', r).value, action_type: a, target: tgt }; });
      const body = { name: f.name, number: f.number, prompt_id: idOrNull(f.prompt_id), language: f.language, timeout_seconds: f.timeout_seconds || 5, retries: f.retries ?? 2,
        invalid_prompt_id: idOrNull(f.invalid_prompt_id), timeout_type: tt, timeout_target: tg, direct_dial: f.direct_dial, options };
      if (isNew) await api('POST', '/ivrs', body); else await api('PUT', `/ivrs/${v.id}`, body);
      toast(t('common.saved')); renderIVR();
    },
    onDelete: !isNew && (async () => { if (!confirm(t('ivr.confirm_delete', { name: v.name }))) return false; await api('DELETE', `/ivrs/${v.id}`); renderIVR(); return true; }),
  });
  d.classList.add('wide');
  d.addEventListener('close', () => d.classList.remove('wide'), { once: true });
  const box = $('#ivr-opts', d);
  box.addEventListener('click', (e) => { if (e.target.matches('[data-remove]')) e.target.closest('.step').remove(); });
  $('#ivr-add', d).addEventListener('click', () => {
    const used = [...box.querySelectorAll('[data-f=digit]')].map((s) => s.value);
    box.insertAdjacentHTML('beforeend', optRow({ digit: DIGITS.find((x) => !used.includes(x)) || '1', action_type: 'repeat', target: '' }));
  });
}
