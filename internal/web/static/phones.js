// CapyPBX – stage 5 pages: phones (provisioning, config editor,
// templates, firmware), phonebook and line keys.
// Uses the helpers from app.js and media.js (S, $, esc, t, api, toast, formDialog, upload, pickFile, ...).
'use strict';

const KEY_TYPES = ['line', 'blf', 'speed_dial', 'voicemail', 'dnd', 'group_pickup', 'transfer', 'hold', 'conference', 'forward', 'park', 'directory', 'history'];
const keyNeedsNumber = (type) => type === 'speed_dial' || type === 'forward' || type === 'park';
const KEYS_PER_PAGE = 10;

async function loadPhones() {
  const [devices, settings, models, templates, exts] = await Promise.all([
    api('GET', '/devices'), api('GET', '/provisioning/settings'), api('GET', '/provisioning/models'),
    api('GET', '/provisioning/templates'), api('GET', '/extensions')]);
  S.exts = new Map(exts.map((x) => [x.id, x]));
  S.phones = { devices, settings, models, templates };
}

const macFmt = (m) => (m || '').toUpperCase().replace(/(..)(?!$)/g, '$1:');
const tplName = (id) => { const x = (S.phones.templates || []).find((p) => p.id === id); return x ? x.name : ''; };
const extOptions = (none) => [['0', none], ...[...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number)).map((x) => [String(x.id), `${x.number} ${x.name}`])];
const tplOptions = (none) => [['0', none], ...S.phones.templates.map((p) => [String(p.id), p.name])];

function copyText(text) {
  navigator.clipboard.writeText(text).then(() => toast(t('common.copied')), () => toast(text));
}

// ---------- phones page ----------
async function renderPhones() {
  const view = $('#view');
  if (!view.querySelector('#ph-root')) {
    view.innerHTML = `<div id="ph-root">
      <div class="page-head"><div><h1>${esc(t('prov.title'))}</h1><p>${esc(t('prov.subtitle'))}</p></div>
        <div style="display:flex;gap:8px"><button class="btn" id="ph-settings">${esc(t('prov.settings'))}</button><button class="btn primary" id="ph-new">${esc(t('prov.add_device'))}</button></div></div>
      <div class="layout"><div class="main">
        <div class="card"><div class="section-title"><h2>${esc(t('prov.devices'))}</h2></div><div class="table-wrap" id="ph-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('prov.templates'))}</h2><button class="btn small" id="tp-new">${esc(t('prov.template.new'))}</button></div>
          <p class="muted" style="margin:12px 20px">${esc(t('prov.templates_hint'))}</p><div class="table-wrap" id="tp-table"></div></div>
        <div class="card"><div class="section-title"><h2>${esc(t('prov.models'))}</h2></div><div class="table-wrap" id="md-table"></div></div>
      </div>
      <aside class="side"><div class="card card-pad" id="ph-side"></div></aside></div></div>`;
    $('#ph-new').addEventListener('click', () => deviceDialog(null));
    $('#ph-settings').addEventListener('click', () => provSettingsDialog());
    $('#tp-new').addEventListener('click', () => templateEditor(null));
  }
  try { await loadPhones(); } catch (e) { toast(e.message, true); return; }
  const { devices, settings, models, templates } = S.phones;

  $('#ph-side').innerHTML = `<h2 style="margin-top:0">${esc(t('prov.url_title'))}</h2>
    <p class="muted">${esc(t('prov.url_hint'))}</p>
    <div class="secret"><code style="word-break:break-all">${esc(settings.url)}</code><button type="button" class="btn small" id="ph-copy">${esc(t('common.copy'))}</button></div>
    <ul class="mini codes">
      <li><span class="mono">66</span><span>${esc(t('prov.dhcp66'))}</span></li>
      <li><span class="mono">PnP</span><span>${esc(t(settings.pnp ? 'prov.pnp_on' : 'prov.pnp_off'))}</span></li>
      <li><span class="mono">LAN</span><span>${esc(t(settings.lan_only ? 'prov.lan_only_on' : 'prov.lan_only_off'))}</span></li></ul>
    <h2>${esc(t('prov.admin_title'))}</h2><p class="muted">${esc(t('prov.admin_hint'))}</p>
    <div class="secret"><code id="ph-admin">••••••••</code><button type="button" class="btn small" id="ph-show">${esc(t('prov.show'))}</button></div>
    <h2>${esc(t('prov.codes_title'))}</h2><ul class="mini codes">
      <li><span class="mono">**101</span><span>${esc(t('prov.code_blf'))}</span></li>
      <li><span class="mono">*0nn</span><span>${esc(t('prov.code_speed'))}</span></li></ul>`;
  $('#ph-copy').addEventListener('click', () => copyText(settings.url));
  $('#ph-show').addEventListener('click', () => { $('#ph-admin').textContent = settings.admin_password; });

  const pt = $('#ph-table');
  pt.innerHTML = !devices.length ? `<div class="empty"><img src="/img/rufus-support.webp" alt="" width="120" height="120"><strong>${esc(t('prov.empty.title'))}</strong><span>${esc(t('prov.empty.text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('prov.col.device'))}</th><th>${esc(t('prov.col.extension'))}</th><th>${esc(t('prov.col.template'))}</th><th>${esc(t('prov.col.seen'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${devices.map((d) => `<tr><td><b>${esc(d.model || t('prov.unknown_model'))}</b>${d.label ? ` · ${esc(d.label)}` : ''}<br><small class="muted mono">${esc(macFmt(d.mac) || d.user_agent)}</small>${d.firmware ? ` <small class="muted">${esc(d.firmware)}</small>` : ''}</td>
      <td>${d.extension ? `<span class="badge blue">${esc(extLabel(d.extension))}</span>` : `<span class="badge red">${esc(t('prov.unassigned'))}</span>`}</td>
      <td>${deviceTemplates(d)}</td>
      <td><small>${esc(t('prov.provisioned'))}: ${esc(fmtTime(d.provisioned_at))}${d.provision_ip ? ` <span class="mono muted">${esc(d.provision_ip)}</span>` : ''}<br>${esc(t('prov.registered'))}: ${esc(fmtTime(d.last_seen_at))}</small></td>
      <td class="right" style="white-space:nowrap"><button class="btn small" data-cfg="${d.id}">${esc(t('prov.config'))}</button>
        <button class="btn small" data-ed="${d.id}">${esc(t('common.edit'))}</button>
        ${d.extension ? `<button class="btn small ghost" data-sync="${d.id}" title="${esc(t('prov.resync'))}" aria-label="${esc(t('prov.resync'))}">⟳</button><button class="btn small ghost" data-boot="${d.id}" title="${esc(t('prov.reboot'))}" aria-label="${esc(t('prov.reboot'))}">⏻</button>` : ''}</td></tr>`).join('')}</tbody></table>`;
  const dev = (id) => devices.find((x) => x.id === Number(id));
  pt.querySelectorAll('[data-ed]').forEach((b) => b.addEventListener('click', () => deviceDialog(dev(b.dataset.ed))));
  pt.querySelectorAll('[data-cfg]').forEach((b) => b.addEventListener('click', () => deviceEditor(dev(b.dataset.cfg))));
  pt.querySelectorAll('[data-sync],[data-boot]').forEach((b) => b.addEventListener('click', async () => {
    const reboot = !!b.dataset.boot;
    if (reboot && !confirm(t('prov.confirm_reboot'))) return;
    try { await api('POST', `/devices/${b.dataset.boot || b.dataset.sync}/${reboot ? 'reboot' : 'resync'}`); toast(t(reboot ? 'prov.rebooting' : 'prov.resyncing')); } catch (e) { toast(e.message, true); }
  }));

  const tt = $('#tp-table');
  tt.innerHTML = !templates.length ? `<div class="empty">${esc(t('prov.template.none'))}</div>`
    : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('prov.col.keys'))}</th><th>${esc(t('prov.col.lines'))}</th><th>${esc(t('prov.col.used_by'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${templates.map((p) => `<tr><td><b>${esc(p.name)}</b>${p.description ? `<br><small class="muted">${esc(p.description)}</small>` : ''}</td>
      <td>${p.keys.length || '<span class="muted">–</span>'}</td><td>${countLines(p.extra)}</td><td><small>${esc(t('prov.used_by', { devices: p.devices, extensions: p.extensions }))}</small></td>
      <td class="right" style="white-space:nowrap"><button class="btn small" data-tcopy="${p.id}">${esc(t('prov.copy'))}</button> <button class="btn small" data-tedit="${p.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  tt.querySelectorAll('[data-tedit]').forEach((b) => b.addEventListener('click', () => templateEditor(templates.find((x) => x.id === Number(b.dataset.tedit)))));
  tt.querySelectorAll('[data-tcopy]').forEach((b) => b.addEventListener('click', async () => {
    try { const c = await api('POST', `/provisioning/templates/${b.dataset.tcopy}/copy`, {}); toast(t('prov.copied', { name: c.name })); await renderPhones(); templateEditor(S.phones.templates.find((x) => x.id === c.id)); } catch (e) { toast(e.message, true); }
  }));

  const mt = $('#md-table');
  mt.innerHTML = `<table class="t"><thead><tr><th>${esc(t('prov.col.model'))}</th><th>${esc(t('prov.col.keys'))}</th><th>${esc(t('prov.col.firmware'))}</th><th>${esc(t('prov.col.lines'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${models.map((m) => `<tr><td><b>${esc(m.name === '*' ? t('prov.all_models') : m.name)}</b>${m.devices ? ` <span class="badge">${esc(t('prov.n_devices', { n: m.devices }))}</span>` : ''}</td>
      <td>${m.name === '*' ? '' : m.line_keys}</td>
      <td>${m.name === '*' ? '' : m.firmware ? `<span class="mono">${esc(m.firmware.version || m.firmware.file_name)}</span> <button class="btn small ghost" data-fwrm="${esc(m.name)}" aria-label="${esc(t('common.delete'))}">✕</button>` : `<button class="btn small" data-fw="${esc(m.name)}">${esc(t('prov.firmware_upload'))}</button>`}</td>
      <td>${countLines(m.extra)}</td>
      <td class="right"><button class="btn small" data-medit="${esc(m.name)}">${esc(t('prov.config'))}</button></td></tr>`).join('')}</tbody></table>`;
  mt.querySelectorAll('[data-medit]').forEach((b) => b.addEventListener('click', () => modelEditor(models.find((x) => x.name === b.dataset.medit))));
  mt.querySelectorAll('[data-fw]').forEach((b) => b.addEventListener('click', () => pickFile('.rom,.bin,.zip', async (file) => {
    toast(t('prov.firmware_uploading'));
    try { await upload(`/provisioning/models/${encodeURIComponent(b.dataset.fw)}/firmware?file_name=${encodeURIComponent(file.name)}`, file); toast(t('common.saved')); renderPhones(); } catch (e) { toast(e.message, true); }
  })));
  mt.querySelectorAll('[data-fwrm]').forEach((b) => b.addEventListener('click', async () => {
    if (!confirm(t('prov.confirm_firmware_delete', { model: b.dataset.fwrm }))) return;
    try { await api('DELETE', `/provisioning/models/${encodeURIComponent(b.dataset.fwrm)}/firmware`); renderPhones(); } catch (e) { toast(e.message, true); }
  }));
}

// deviceTemplates shows the templates a phone gets: its own and the one of its extension.
function deviceTemplates(d) {
  const x = d.extension_id && S.exts.get(d.extension_id);
  const out = [];
  if (x && x.template_id && x.template_id !== d.template_id) out.push(`${esc(tplName(x.template_id))}<br><small class="muted">${esc(t('prov.via_extension'))}</small>`);
  if (d.template_id) out.push(esc(tplName(d.template_id)));
  return out.join('<br>') || '<span class="muted">–</span>';
}

function countLines(text) {
  const n = (text || '').split('\n').filter((l) => /^\s*[^#;\s][^=]*=/.test(l)).length;
  return n ? String(n) : '<span class="muted">–</span>';
}

function deviceDialog(d) {
  formDialog({
    title: t(d ? 'prov.dialog.edit' : 'prov.dialog.new'),
    fields: [
      { name: 'mac', label: t('prov.field.mac'), required: true, value: d ? macFmt(d.mac) : '', placeholder: '80:5E:C0:12:34:56', pattern: '^([0-9A-Fa-f]{2}[:\\-.]?){5}[0-9A-Fa-f]{2}$' },
      { name: 'model', label: t('prov.field.model'), value: d && d.model, placeholder: 'T46U' },
      { name: 'extension_id', type: 'select', label: t('prov.field.extension'), options: extOptions(t('prov.unassigned')), value: d && d.extension_id ? d.extension_id : '0' },
      { name: 'template_id', type: 'select', label: t('prov.field.template'), options: tplOptions(t('prov.no_template')), value: d && d.template_id ? d.template_id : '0' },
      { name: 'label', label: t('prov.field.label'), value: d && d.label, placeholder: t('prov.field.label_placeholder'), wide: true }],
    extra: `<p class="hint">${esc(t('prov.dialog.hint'))}</p>`,
    onSubmit: async (v) => {
      const body = { model: v.model, label: v.label, extension_id: Number(v.extension_id), template_id: Number(v.template_id) };
      if (d) await api('PUT', `/devices/${d.id}`, body); else await api('POST', '/devices', { ...body, mac: v.mac });
      toast(t('common.saved')); renderPhones();
    },
    onDelete: d && (async () => { if (!confirm(t('prov.confirm_delete'))) return false; await api('DELETE', `/devices/${d.id}`); renderPhones(); return true; }),
  });
  if (d) $('#dialog [name=mac]').readOnly = true;
}

function provSettingsDialog() {
  const s = S.phones.settings;
  formDialog({
    title: t('prov.settings'),
    fields: [
      { name: 'pnp', type: 'checkbox', label: t('prov.field.pnp'), value: s.pnp },
      { name: 'lan_only', type: 'checkbox', label: t('prov.field.lan_only'), value: s.lan_only },
      { name: 'sip_host', label: t('prov.field.sip_host'), value: s.sip_host, hint: t('prov.field.sip_host_hint') },
      { name: 'transport', type: 'select', label: t('prov.field.transport'), options: [['udp', 'UDP'], ['tcp', 'TCP'], ['tls', 'TLS']], value: s.transport },
      { name: 'time_zone', label: t('prov.field.time_zone'), value: s.time_zone },
      { name: 'time_zone_name', label: t('prov.field.time_zone_name'), value: s.time_zone_name },
      { name: 'ntp_server', label: t('prov.field.ntp'), value: s.ntp_server },
      { name: 'dial_prefix', label: t('prov.field.dial_prefix'), value: s.dial_prefix, hint: t('prov.field.dial_prefix_hint') },
      { name: 'country_code', label: t('prov.field.country_code'), value: s.country_code }],
    extra: `<button type="button" class="btn" id="ps-token">${esc(t('prov.new_token'))}</button><span class="hint">${esc(t('prov.new_token_hint'))}</span>`,
    onSubmit: async (v) => { await api('PUT', '/provisioning/settings', v); toast(t('common.saved')); renderPhones(); },
  });
  $('#ps-token').addEventListener('click', async () => {
    if (!confirm(t('prov.confirm_token'))) return;
    try { await api('POST', '/provisioning/token'); $('#dialog').close(); toast(t('common.saved')); renderPhones(); } catch (e) { toast(e.message, true); }
  });
}


// ---------- key layout editor ----------
// Draws the programmable keys of a phone like the phone shows them (pages of
// ten keys, left and right of the display). keys are the keys being edited,
// inherited the keys of a template underneath (shown dashed). A click selects
// a key for editing, dragging swaps two keys.
function keyLayout(host, { count, keys, inherited, inheritedName, ownNumber, onChange, onSelect }) {
  const own = new Map((keys || []).map((k) => [k.position, { ...k }]));
  let inh = new Map((inherited || []).map((k) => [k.position, k]));
  let inhName = inheritedName || '';
  let size = count || 0;
  let page = 0;
  let sel = null;
  const exts = () => [...S.exts.values()].filter((e) => e.number !== ownNumber).sort((a, b) => a.number.localeCompare(b.number));
  const total = () => Math.max(size, ...own.keys(), ...inh.keys(), 1);
  const pages = () => Math.ceil(total() / KEYS_PER_PAGE);
  const caption = (k) => {
    if (k.label) return k.label;
    if (k.type === 'blf') { const e = exts().find((x) => x.number === k.value); return e ? e.name : k.value; }
    if (k.type === 'line') return ownNumber || t('blf.type.line');
    if (k.value) return k.value;
    return t('blf.type.' + k.type);
  };
  const changed = () => { if (onChange) onChange(); };
  host.innerHTML = `<div class="pk"><div class="pk-top"><span class="muted" id="pk-count"></span><div class="pk-pages" id="pk-pages"></div></div>
    <div class="pk-phone" id="pk-grid"></div>
    <div class="pk-legend"><span><i class="pk-sw own"></i>${esc(t('keys.legend_own'))}</span><span id="pk-leg-inh"><i class="pk-sw inherited"></i>${esc(t('keys.legend_inherited'))}</span></div>
    <div class="pk-edit" id="pk-edit"></div></div>`;
  const grid = $('#pk-grid', host);
  const edit = $('#pk-edit', host);

  const cell = (pos) => {
    const k = own.get(pos);
    const i = inh.get(pos);
    const eff = k || i;
    const blank = !eff || eff.type === 'none';
    const cls = ['pk-key', k ? 'own' : i ? 'inherited' : 'empty'];
    if (blank) cls.push('blank');
    if (sel === pos) cls.push('sel');
    if (size && pos > size) cls.push('beyond');
    const typeName = blank ? '' : t('blf.type.' + eff.type);
    const parts = blank ? [k && i ? t('keys.hidden') : ''] : [caption(eff) === typeName ? '' : typeName, !k && i ? t('keys.from_template') : ''];
    const sub = parts.filter(Boolean).join(' · ');
    return `<button type="button" class="${cls.join(' ')}" data-pos="${pos}" draggable="${k ? 'true' : 'false'}" aria-pressed="${sel === pos}"
      title="${esc(size && pos > size ? t('keys.beyond') : t('keys.key', { n: pos }))}">
      <span class="pk-led${blank ? '' : ' t-' + esc(eff.type)}"></span><span class="pk-num">${pos}</span>
      <span class="pk-text"><b>${esc(blank ? t('keys.free') : caption(eff))}</b>${sub ? `<small>${esc(sub)}</small>` : ''}</span></button>`;
  };

  const drawGrid = () => {
    if (page >= pages()) page = pages() - 1;
    const first = page * KEYS_PER_PAGE + 1;
    const last = Math.min(first + KEYS_PER_PAGE - 1, Math.max(total(), first));
    const pos = [];
    for (let p = first; p <= last; p++) pos.push(p);
    const half = Math.ceil(pos.length / 2);
    grid.innerHTML = `<div class="pk-col">${pos.slice(0, half).map(cell).join('')}</div>
      <div class="pk-screen" aria-hidden="true"><span>${esc(ownNumber || '')}</span><small>${esc(t('keys.page', { n: page + 1 }))}</small></div>
      <div class="pk-col">${pos.slice(half).map(cell).join('')}</div>`;
    $('#pk-pages', host).innerHTML = pages() > 1 ? [...Array(pages()).keys()].map((n) =>
      `<button type="button" class="chip${n === page ? ' active' : ''}" data-page="${n}">${esc(t('keys.page', { n: n + 1 }))}</button>`).join('') : '';
    $('#pk-count', host).textContent = size ? t('keys.count', { n: size }) : '';
    $('#pk-leg-inh', host).hidden = !inh.size;
  };

  const drawEdit = () => {
    if (sel == null) { edit.innerHTML = `<p class="muted">${esc(t('keys.select_hint'))}</p>`; return; }
    const k = own.get(sel);
    const i = inh.get(sel);
    const type = k ? k.type : '';
    const base = i && i.type !== 'none' ? t('keys.inherit', { name: caption(i) + ' (' + t('blf.type.' + i.type) + ')' }) : t('keys.unset');
    const opts = [['', base], ...KEY_TYPES.map((v) => [v, t('blf.type.' + v)])];
    if (i) opts.push(['none', t('blf.type.none')]);
    const others = exts();
    edit.innerHTML = `<div class="pk-edit-head"><b>${esc(t('keys.key', { n: sel }))}</b>${size && sel > size ? ` <span class="badge red">${esc(t('keys.beyond'))}</span>` : ''}</div>
      <div class="pk-fields">
        <label>${esc(t('blf.type'))}<select data-k="type">${opts.map(([v, l]) => `<option value="${v}"${v === type ? ' selected' : ''}>${esc(l)}</option>`).join('')}</select></label>
        ${type === 'blf' ? `<label>${esc(t('blf.value'))}<select data-k="ext">${others.map((e) => `<option value="${esc(e.number)}"${k.value === e.number ? ' selected' : ''}>${esc(e.number + ' ' + e.name)}</option>`).join('')}</select></label>` : ''}
        ${keyNeedsNumber(type) ? `<label>${esc(t('blf.number'))}<input data-k="num" inputmode="tel" value="${esc(k.value || '')}" placeholder="${type === 'park' ? '71' : '01712345678'}"></label>` : ''}
        ${type && type !== 'none' ? `<label>${esc(t('blf.label'))}<input data-k="label" maxlength="40" value="${esc(k.label || '')}" placeholder="${esc(caption({ ...k, label: '' }))}"></label>` : ''}
      </div>`;
  };

  const draw = () => { drawGrid(); drawEdit(); };

  grid.addEventListener('click', (e) => {
    const b = e.target.closest('[data-pos]');
    if (!b) return;
    sel = Number(b.dataset.pos);
    draw();
    const f = edit.querySelector('select');
    if (f) f.focus();
    if (onSelect) onSelect(sel);
  });
  $('#pk-pages', host).addEventListener('click', (e) => {
    const b = e.target.closest('[data-page]');
    if (b) { page = Number(b.dataset.page); drawGrid(); }
  });
  const field = (e) => {
    const k = own.get(sel);
    if (!k) return;
    if (e.target.dataset.k === 'ext') k.value = e.target.value;
    else if (e.target.dataset.k === 'num') k.value = e.target.value.trim();
    else if (e.target.dataset.k === 'label') k.label = e.target.value;
    else return;
    drawGrid();
    changed();
  };
  edit.addEventListener('input', field);
  edit.addEventListener('change', (e) => {
    if (e.target.dataset.k !== 'type') { field(e); return; }
    const v = e.target.value;
    if (!v) own.delete(sel);
    else {
      const old = own.get(sel) || { position: sel, label: '' };
      let value = '';
      if (v === 'blf') value = old.type === 'blf' ? old.value : (exts()[0] || {}).number || '';
      if (keyNeedsNumber(v) && keyNeedsNumber(old.type) && (v === 'park') === (old.type === 'park')) value = old.value;
      own.set(sel, { position: sel, type: v, value, label: v === 'none' ? '' : old.label || '' });
    }
    draw();
    changed();
  });
  // drag and drop swaps two keys
  let from = null;
  grid.addEventListener('dragstart', (e) => {
    const b = e.target.closest('[data-pos]');
    if (!b) return;
    from = Number(b.dataset.pos);
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', String(from));
  });
  grid.addEventListener('dragover', (e) => { if (from != null && e.target.closest('[data-pos]')) { e.preventDefault(); e.target.closest('[data-pos]').classList.add('drop'); } });
  grid.addEventListener('dragleave', (e) => { const b = e.target.closest('[data-pos]'); if (b) b.classList.remove('drop'); });
  grid.addEventListener('drop', (e) => {
    const b = e.target.closest('[data-pos]');
    if (!b || from == null) return;
    e.preventDefault();
    const to = Number(b.dataset.pos);
    const a = own.get(from);
    const c = own.get(to);
    own.delete(from); own.delete(to);
    if (a) own.set(to, { ...a, position: to });
    if (c) own.set(from, { ...c, position: from });
    from = null;
    sel = to;
    draw();
    changed();
  });
  grid.addEventListener('dragend', () => { from = null; });
  draw();
  return {
    keys: () => [...own.values()].sort((a, b) => a.position - b.position),
    positions: () => [...own.keys()],
    setKeys: (list) => { own.clear(); (list || []).forEach((k) => own.set(k.position, { ...k })); sel = null; page = 0; draw(); changed(); },
    setCount: (n) => { size = n || 0; draw(); },
    setInherited: (list, name) => { inh = new Map((list || []).map((k) => [k.position, k])); inhName = name || ''; draw(); changed(); },
    inheritedName: () => inhName,
    selected: () => sel,
  };
}

// lineKeysOf returns the number of keys of a model (0 = unknown).
function lineKeysOf(models, name) {
  const m = (models || []).find((x) => x.name !== '*' && x.name.toLowerCase() === (name || '').toLowerCase());
  return m ? m.line_keys : 0;
}

// ---------- config editor ----------
// Edits one layer of extra lines (all models, a model, a named template or
// one phone) with a live preview of the file a chosen phone downloads.
function configEditor({ title, intro, layer, text, head, devices, onSave, onDelete, onCopy, keys }) {
  const d = $('#dialog');
  d.classList.add('wide');
  const lines = `<label>${esc(t('prov.editor.lines'))}<textarea id="ce-text" class="mono" spellcheck="false" wrap="off" rows="18" placeholder="${esc(t('prov.editor.placeholder'))}">${esc(text || '')}</textarea>
        <span class="hint">${esc(t('prov.editor.hint'))}</span></label>`;
  const left = !keys ? lines : `<div class="ce-left">
      <div class="tabs" role="tablist"><button type="button" class="tab active" data-tab="keys" role="tab">${esc(t('prov.template.keys'))}</button><button type="button" class="tab" data-tab="lines" role="tab">${esc(t('keys.advanced'))}</button></div>
      <div data-pane="keys"><label class="row" style="gap:8px;margin-bottom:10px">${esc(t('keys.model'))}<select id="ce-model" style="width:auto">${keys.models.map((m) => `<option value="${esc(m.name)}"${m.name === keys.model ? ' selected' : ''}>${esc(m.name + ' · ' + t('keys.count', { n: m.line_keys }))}</option>`).join('')}</select></label>
        <div id="ce-keys"></div></div>
      <div data-pane="lines" hidden>${lines}</div></div>`;
  d.innerHTML = `<form id="ce-form"><h2>${esc(title)}</h2>${intro ? `<p class="muted" style="margin:0">${esc(intro)}</p>` : ''}${head || ''}
    <div class="editor${keys ? ' with-keys' : ''}">
      ${left}
      <div><div class="editor-head"><span>${esc(t('prov.editor.preview'))}</span>
        ${devices.length ? `<select id="ce-dev" aria-label="${esc(t('prov.editor.preview_for'))}">${devices.map((x) => `<option value="${x.id}">${esc((x.model || '?') + ' · ' + (x.extension ? extLabel(x.extension) : macFmt(x.mac)))}</option>`).join('')}</select>` : ''}</div>
        <pre id="ce-prev" class="config-preview">${esc(devices.length ? '…' : t('prov.editor.no_device'))}</pre></div>
    </div>
    <p class="error" id="ce-err" hidden></p>
    <div class="buttons">
      ${onDelete ? `<button type="button" class="btn danger" id="ce-del" style="margin-right:auto">${esc(t('common.delete'))}</button>` : ''}
      ${onCopy ? `<button type="button" class="btn" id="ce-copy"${onDelete ? '' : ' style="margin-right:auto"'}>${esc(t('prov.copy'))}</button>` : ''}
      <button type="button" class="btn" id="ce-cancel">${esc(t('common.cancel'))}</button>
      <button class="btn primary">${esc(t('common.save'))}</button></div></form>`;
  const ta = $('#ce-text', d);
  const err = (m) => { const e = $('#ce-err', d); e.textContent = m; e.hidden = !m; };
  let timer;
  let kl = null;
  let last = '';
  const show = () => renderPreview($('#ce-prev', d), last, ta.value, kl ? kl.positions().map((p) => `linekey.${p}.`) : [], kl && kl.selected() ? `linekey.${kl.selected()}.` : '');
  const preview = async () => {
    const sel = $('#ce-dev', d);
    if (!sel) return;
    const draft = { layer, extra: ta.value };
    if (kl) { draft.keys = kl.keys(); draft.template_id = keys.templateID || 0; }
    try {
      const res = await fetch(`/api/v1/devices/${sel.value}/config/preview`, { method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'Accept-Language': S.lang }, body: JSON.stringify(draft) });
      const body = await res.text();
      if (!res.ok) throw new Error((JSON.parse(body || '{}').detail) || res.statusText);
      last = body;
      show();
    } catch (e) { $('#ce-prev', d).textContent = e.message; }
  };
  const later = () => { clearTimeout(timer); timer = setTimeout(preview, 300); };
  ta.addEventListener('input', later);
  if (keys) {
    const model = $('#ce-model', d);
    kl = keyLayout($('#ce-keys', d), { count: lineKeysOf(keys.models, model.value), keys: keys.keys, onChange: later, onSelect: () => { if (last) show(); } });
    model.addEventListener('change', () => kl.setCount(lineKeysOf(keys.models, model.value)));
    d.querySelectorAll('[data-tab]').forEach((b) => b.addEventListener('click', () => {
      d.querySelectorAll('[data-tab]').forEach((x) => x.classList.toggle('active', x === b));
      d.querySelectorAll('[data-pane]').forEach((x) => { x.hidden = x.dataset.pane !== b.dataset.tab; });
    }));
  }
  if ($('#ce-dev', d)) $('#ce-dev', d).addEventListener('change', preview);
  $('#ce-cancel', d).addEventListener('click', () => d.close());
  d.addEventListener('close', () => d.classList.remove('wide'), { once: true });
  if (onDelete) $('#ce-del', d).addEventListener('click', async () => { try { if (await onDelete()) d.close(); } catch (e) { err(e.message); } });
  if (onCopy) $('#ce-copy', d).addEventListener('click', async () => { try { await onCopy(ta.value); } catch (e) { err(e.message); } });
  $('#ce-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    try { await onSave(ta.value, kl ? { keys: kl.keys(), model: $('#ce-model', d).value } : null); d.close(); } catch (ex) { err(ex.message); }
  });
  d.showModal();
  if (!keys) ta.focus();
  preview();
}

// renderPreview shows the generated file and marks the lines that come from the editor.
// prefixes marks whole groups of keys, e.g. linekey.3. for an edited key;
// the preview scrolls to focus (a key prefix) or else to the first mark.
function renderPreview(pre, body, draft, prefixes = [], focus = '') {
  const keys = new Set(draft.split('\n').map((l) => l.split('=')[0].trim()).filter((k) => k && !k.startsWith('#')));
  pre.innerHTML = body.split('\n').map((l) => {
    const k = l.split('=')[0].trim();
    return l.includes('=') && (keys.has(k) || prefixes.some((p) => k.startsWith(p))) ? `<mark>${esc(l)}</mark>` : esc(l);
  }).join('\n');
  const marks = [...pre.querySelectorAll('mark')];
  const m = (focus && marks.find((x) => x.textContent.startsWith(focus))) || marks[0];
  if (m) pre.scrollTop = Math.max(0, m.offsetTop - pre.offsetTop - 40);
}

// devicesFor returns the phones for a preview: those matching pred, else all;
// phones with an extension first (only they get keys).
function devicesFor(pred) {
  const all = S.phones.devices;
  const hit = all.filter(pred);
  return (hit.length ? hit : all).slice().sort((a, b) => (b.extension_id ? 1 : 0) - (a.extension_id ? 1 : 0));
}

function deviceEditor(dev) {
  api('GET', `/devices/${dev.id}/extra`).then((x) => configEditor({
    title: t('prov.editor.device_title', { name: (dev.model || '?') + ' ' + macFmt(dev.mac) }),
    intro: t('prov.editor.device_intro'),
    layer: 'device', text: x.extra, devices: [dev],
    head: `<label class="row" style="gap:8px">${esc(t('prov.field.template'))}<select id="ce-tpl" style="width:auto">${tplOptions(t('prov.no_template')).map(([v, l]) => `<option value="${v}"${String(dev.template_id || 0) === v ? ' selected' : ''}>${esc(l)}</option>`).join('')}</select></label>`,
    onSave: async (text) => {
      const tpl = Number($('#ce-tpl').value);
      if (tpl !== (dev.template_id || 0)) await api('PUT', `/devices/${dev.id}`, { template_id: tpl });
      await api('PUT', `/devices/${dev.id}/extra`, { extra: text });
      if (dev.extension) api('POST', `/devices/${dev.id}/resync`).catch(() => {});
      toast(t('common.saved')); renderPhones();
    },
  })).catch((e) => toast(e.message, true));
}

function modelEditor(m) {
  const all = m.name === '*';
  configEditor({
    title: all ? t('prov.editor.all_title') : t('prov.editor.model_title', { model: m.name }),
    intro: t(all ? 'prov.editor.all_intro' : 'prov.editor.model_intro'),
    layer: all ? 'all' : 'model', text: m.extra,
    devices: all ? S.phones.devices : devicesFor((x) => (x.model || '').toLowerCase() === m.name.toLowerCase()),
    onSave: async (text) => { await api('PUT', `/provisioning/models/${encodeURIComponent(m.name)}/config`, { extra: text }); toast(t('common.saved')); renderPhones(); },
    onCopy: async (text) => {
      const name = prompt(t('prov.template.copy_name'), all ? t('prov.all_models') : m.name);
      if (!name) return;
      const c = await api('POST', '/provisioning/templates', { name, extra: text });
      $('#dialog').close(); toast(t('prov.copied', { name: c.name })); renderPhones();
    },
  });
}

function templateEditor(p) {
  const models = S.phones.models.filter((m) => m.name !== '*' && m.line_keys > 0);
  const assigned = p ? S.phones.devices.filter((x) => x.template_id === p.id) : [];
  const common = assigned.map((x) => x.model).find((m) => lineKeysOf(models, m));
  const model = (p && lineKeysOf(models, p.model) && p.model) || common || (models.find((m) => m.name === 'T46U') || models[0] || { name: '' }).name;
  const extsOf = p ? [...S.exts.values()].filter((x) => x.template_id === p.id) : [];
  const devLabel = (x) => (x.model || '?') + ' · ' + (x.extension ? extLabel(x.extension) : macFmt(x.mac));
  configEditor({
    title: t(p ? 'prov.template.edit' : 'prov.template.new'),
    intro: t('prov.template.intro'),
    layer: 'template', text: p ? p.extra : '',
    keys: { models, model, keys: p ? p.keys : [{ position: 1, type: 'line', value: '', label: '' }], templateID: p ? p.id : 0 },
    head: `<div class="grid2"><label>${esc(t('route.field.name'))}<input id="ce-name" required maxlength="100" value="${esc(p ? p.name : '')}"></label>
      <label>${esc(t('prov.template.description'))}<input id="ce-desc" maxlength="500" value="${esc(p ? p.description : '')}"></label></div>
      <details class="ce-assign"${p && (p.devices || p.extensions) ? '' : ' open'}><summary>${esc(t('prov.template.assign_summary', { devices: assigned.length, extensions: extsOf.length }))}</summary>
        <div><span style="font-weight:500">${esc(t('prov.template.assigned_exts'))}</span> <span class="hint">${esc(t('prov.template.assigned_exts_hint'))}</span>
          <div class="chips" id="ce-assign-ext" style="margin-top:6px">${[...S.exts.values()].sort((a, b) => a.number.localeCompare(b.number)).map((x) =>
            `<label class="chip"><input type="checkbox" value="${x.id}"${p && x.template_id === p.id ? ' checked' : ''}>${esc(x.number + ' ' + x.name)}</label>`).join('') || `<span class="muted">–</span>`}</div></div>
        <div style="margin-top:10px"><span style="font-weight:500">${esc(t('prov.template.assigned'))}</span>
          <div class="chips" id="ce-assign" style="margin-top:6px">${S.phones.devices.map((x) =>
            `<label class="chip"><input type="checkbox" value="${x.id}"${p && x.template_id === p.id ? ' checked' : ''}>${esc(devLabel(x))}</label>`).join('') || `<span class="muted">${esc(t('prov.empty.title'))}</span>`}</div></div>
      </details>`,
    devices: devicesFor((x) => !!p && (x.template_id === p.id || extsOf.some((e) => e.id === x.extension_id))),
    onSave: async (text, k) => {
      const body = { name: $('#ce-name').value.trim(), description: $('#ce-desc').value.trim(), extra: text, keys: k.keys, model: k.model };
      const saved = p ? await api('PUT', `/provisioning/templates/${p.id}`, body) : await api('POST', '/provisioning/templates', body);
      for (const box of document.querySelectorAll('#ce-assign input')) {
        const dev = S.phones.devices.find((x) => x.id === Number(box.value));
        const has = dev.template_id === saved.id;
        if (box.checked && !has) await api('PUT', `/devices/${dev.id}`, { template_id: saved.id });
        if (!box.checked && has) await api('PUT', `/devices/${dev.id}`, { template_id: 0 });
      }
      for (const box of document.querySelectorAll('#ce-assign-ext input')) {
        const x = S.exts.get(Number(box.value));
        const has = x.template_id === saved.id;
        if (box.checked && !has) await api('PATCH', `/extensions/${x.id}`, { template_id: saved.id });
        if (!box.checked && has) await api('PATCH', `/extensions/${x.id}`, { template_id: 0 });
      }
      toast(t('common.saved')); renderPhones();
    },
    onCopy: p && (async () => {
      const c = await api('POST', `/provisioning/templates/${p.id}/copy`, {});
      $('#dialog').close(); toast(t('prov.copied', { name: c.name })); await renderPhones();
      templateEditor(S.phones.templates.find((x) => x.id === c.id));
    }),
    onDelete: p && (async () => {
      if (!confirm(t('prov.template.confirm_delete', { name: p.name }))) return false;
      await api('DELETE', `/provisioning/templates/${p.id}`); renderPhones(); return true;
    }),
  });
}

// ---------- line keys (BLF) ----------
async function blfDialog(x) {
  let keys, inherited, templates, models;
  try {
    [keys, inherited, templates, models] = await Promise.all([api('GET', `/extensions/${x.id}/blf-keys`), api('GET', `/extensions/${x.id}/inherited-keys`),
      api('GET', '/provisioning/templates'), api('GET', '/provisioning/models')]);
  } catch (e) { toast(e.message, true); return; }
  if (!keys.length && !inherited.keys.length) keys = [{ position: 1, type: 'line', value: '', label: '' }];
  const count = (tpl) => inherited.line_keys || lineKeysOf(models, tpl && tpl.model) || 10;
  const d = $('#dialog');
  d.classList.add('wide');
  d.innerHTML = `<form id="blf-form"><h2>${esc(t('blf.title', { number: x.number, name: x.name }))}</h2>
    <p class="muted" style="margin:0">${esc(t('blf.intro'))}</p>
    <label>${esc(t('keys.template'))}<select id="blf-tpl">${[['0', t('prov.no_template')], ...templates.map((p) => [String(p.id), p.name])].map(([v, l]) =>
      `<option value="${v}"${String(inherited.template_id) === v ? ' selected' : ''}>${esc(l)}</option>`).join('')}</select><span class="hint">${esc(t('keys.template_hint'))}</span></label>
    <div id="blf-keys"></div>
    <div style="display:flex;gap:8px"><button type="button" class="btn small" id="blf-groups">${esc(t('blf.from_groups'))}</button>
      <button type="button" class="btn small" id="blf-clear">${esc(t('keys.reset_all'))}</button></div>
    <p class="error" id="blf-err" hidden></p>
    <div class="buttons"><button type="button" class="btn" id="blf-cancel">${esc(t('common.cancel'))}</button><button class="btn primary">${esc(t('common.save'))}</button></div></form>`;
  const tplOf = (id) => templates.find((p) => p.id === Number(id));
  const kl = keyLayout($('#blf-keys', d), { count: count(tplOf(inherited.template_id)), keys, inherited: inherited.keys, inheritedName: inherited.template_name, ownNumber: x.number });
  $('#blf-tpl', d).addEventListener('change', (e) => {
    const p = tplOf(e.target.value);
    kl.setInherited(p ? p.keys : [], p ? p.name : '');
    kl.setCount(count(p));
  });
  $('#blf-groups', d).addEventListener('click', async () => {
    try { kl.setKeys(await api('POST', `/extensions/${x.id}/blf-keys/from-groups`)); toast(t('blf.suggested')); } catch (e) { toast(e.message, true); }
  });
  $('#blf-clear', d).addEventListener('click', () => kl.setKeys([]));
  $('#blf-cancel', d).addEventListener('click', () => d.close());
  d.addEventListener('close', () => d.classList.remove('wide'), { once: true });
  $('#blf-form', d).addEventListener('submit', async (e) => {
    e.preventDefault();
    try {
      const tpl = Number($('#blf-tpl', d).value);
      if (tpl !== inherited.template_id) await api('PATCH', `/extensions/${x.id}`, { template_id: tpl });
      await api('PUT', `/extensions/${x.id}/blf-keys`, kl.keys());
      d.close(); toast(t('blf.saved'));
    } catch (ex) { const el = $('#blf-err', d); el.textContent = ex.message; el.hidden = false; }
  });
  d.showModal();
}

// ---------- phonebook ----------
async function renderPhonebook() {
  const view = $('#view');
  if (!view.querySelector('#pb-root')) {
    view.innerHTML = `<div id="pb-root">
      <div class="page-head"><div><h1>${esc(t('pb.title'))}</h1><p>${esc(t('pb.subtitle'))}</p></div>
        <div style="display:flex;gap:8px"><button class="btn" id="pb-import">${esc(t('pb.import'))}</button>
          <a class="btn" href="/api/v1/contacts/export?format=csv" download>${esc(t('pb.export_csv'))}</a>
          <a class="btn" href="/api/v1/contacts/export?format=vcard" download>${esc(t('pb.export_vcard'))}</a>
          <button class="btn primary" id="pb-new">${esc(t('pb.new'))}</button></div></div>
      <div class="toolbar"><label class="search"><span class="sr">${esc(t('pb.search'))}</span><input type="search" id="pb-q" placeholder="${esc(t('pb.search'))}"></label><select id="pb-cat" style="width:auto" aria-label="${esc(t('pb.col.category'))}"></select></div>
      <div class="card"><div class="table-wrap" id="pb-table"></div></div></div>`;
    $('#pb-new').addEventListener('click', () => contactDialog(null));
    $('#pb-import').addEventListener('click', () => pickFile('.csv,.vcf,.txt,text/csv,text/vcard', importContacts));
    let timer;
    $('#pb-q').addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(renderPhonebook, 250); });
    $('#pb-cat').addEventListener('change', renderPhonebook);
  }
  const q = $('#pb-q').value.trim();
  const cat = $('#pb-cat').value || '';
  let list, cats;
  try {
    [list, cats] = await Promise.all([api('GET', `/contacts?q=${encodeURIComponent(q)}&category=${encodeURIComponent(cat)}`), api('GET', '/contacts/categories')]);
    if (!S.routing) await loadRouting();
  } catch (e) { toast(e.message, true); return; }
  S.contacts = list;
  $('#pb-cat').innerHTML = [['', t('pb.all_categories')], ...cats.map((c) => [c, c])].map(([v, l]) => `<option value="${esc(v)}"${v === cat ? ' selected' : ''}>${esc(l)}</option>`).join('');
  const tb = $('#pb-table');
  tb.innerHTML = !list.length ? `<div class="empty"><img src="/img/rufus-switchboard.webp" alt="" width="120" height="120"><strong>${esc(t(q || cat ? 'pb.no_match' : 'pb.empty.title'))}</strong><span>${esc(t('pb.empty.text'))}</span></div>`
    : `<table class="t"><thead><tr><th>${esc(t('pb.col.name'))}</th><th>${esc(t('pb.col.numbers'))}</th><th>${esc(t('pb.col.category'))}</th><th>${esc(t('pb.col.speed'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
    ${list.map((c) => `<tr><td><b>${esc(c.name)}</b>${c.company && c.company !== c.name ? `<br><small class="muted">${esc(c.company)}</small>` : ''}${c.vip_type ? ` <span class="badge blue">VIP</span>` : ''}</td>
      <td class="mono"><small>${[['pb.phone', c.phone], ['pb.mobile', c.mobile], ['pb.other', c.other]].filter(([, n]) => n).map(([k, n]) => `${esc(t(k))}: ${esc(n)}`).join('<br>')}</small></td>
      <td>${c.category ? `<span class="badge">${esc(c.category)}</span>` : ''}</td>
      <td class="mono">${c.speed_dial ? '*0' + esc(c.speed_dial) : ''}</td>
      <td class="right"><button class="btn small" data-c="${c.id}">${esc(t('common.edit'))}</button></td></tr>`).join('')}</tbody></table>`;
  tb.querySelectorAll('[data-c]').forEach((b) => b.addEventListener('click', () => contactDialog(list.find((x) => x.id === Number(b.dataset.c)))));
}

function contactDialog(c) {
  const vip = c && c.vip_type ? (c.vip_type === 'external' ? 'external' : c.vip_type + ':' + c.vip_target) : '';
  formDialog({
    title: t(c ? 'pb.dialog.edit' : 'pb.dialog.new'),
    fields: [
      { name: 'name', label: t('pb.col.name'), required: true, value: c && c.name },
      { name: 'company', label: t('pb.company'), value: c && c.company },
      { name: 'phone', label: t('pb.phone'), value: c && c.phone, type: 'tel' },
      { name: 'mobile', label: t('pb.mobile'), value: c && c.mobile, type: 'tel' },
      { name: 'other', label: t('pb.other'), value: c && c.other, type: 'tel' },
      { name: 'email', label: t('ext.field.email'), value: c && c.email, type: 'email' },
      { name: 'category', label: t('pb.col.category'), value: c && c.category },
      { name: 'speed_dial', label: t('pb.speed_dial'), value: c && c.speed_dial, pattern: '[0-9]{1,3}', hint: t('pb.speed_dial_hint') },
      { name: 'vip', type: 'select', label: t('pb.vip'), options: [...targetOptionsAll(t('pb.vip_none')), ['external', t('pb.vip_external')]], value: vip, wide: true, hint: t('pb.vip_hint') },
      { name: 'vip_number', label: t('pb.vip_number'), value: c && c.vip_type === 'external' ? c.vip_target : '', type: 'tel', wide: true }],
    onSubmit: async (v) => {
      let vipType = '', vipTarget = '';
      if (v.vip === 'external') { vipType = 'external'; vipTarget = v.vip_number; } else if (v.vip) [vipType, vipTarget] = splitTarget(v.vip);
      const body = { name: v.name, company: v.company, phone: v.phone, mobile: v.mobile, other: v.other, email: v.email, category: v.category, speed_dial: v.speed_dial, vip_type: vipType, vip_target: vipTarget };
      if (c) await api('PUT', `/contacts/${c.id}`, body); else await api('POST', '/contacts', body);
      toast(t('common.saved')); renderPhonebook();
    },
    onDelete: c && (async () => { if (!confirm(t('pb.confirm_delete', { name: c.name }))) return false; await api('DELETE', `/contacts/${c.id}`); renderPhonebook(); return true; }),
  });
  const d = $('#dialog');
  const sync = () => { d.querySelector('[name=vip_number]').closest('label').hidden = d.querySelector('[name=vip]').value !== 'external'; };
  d.querySelector('[name=vip]').addEventListener('change', sync);
  sync();
}

async function importContacts(file) {
  const replace = (S.contacts || []).length > 0 && confirm(t('pb.import_replace'));
  try {
    const res = await fetch(`/api/v1/contacts/import?replace=${replace}`, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'text/plain', 'Accept-Language': S.lang }, body: file });
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new Error((data && (data.detail || data.title)) || res.statusText);
    toast(t('pb.imported', { n: data.imported, skipped: data.skipped }));
    renderPhonebook();
  } catch (e) { toast(e.message, true); }
}
