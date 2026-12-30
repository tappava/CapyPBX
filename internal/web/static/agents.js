// Settings tab "AI agents": access through MCP in the local network, agents
// with their levels, requests waiting for approval and the change log.
// Uses the helpers from app.js (S, $, esc, t, api, toast) and phones.js (copyText).
'use strict';

const AGENT_FIELDS = ['dnd', 'hide_number', 'always', 'busy', 'no_answer', 'no_answer_seconds', 'offline', 'name', 'template'];

function agentFieldName(f) {
  if (f.startsWith('key ')) return t('agents.field.key', { n: f.slice(4) });
  return AGENT_FIELDS.includes(f) ? t('agents.field.' + f) : f;
}

function agentValue(field, v) {
  if (field === 'dnd' || field === 'hide_number') return t(v === 'on' ? 'agents.on' : 'agents.off');
  return v === '' ? '–' : v;
}

// what a change is about, with old and new values
function agentChangeHTML(c) {
  const v = c.vars || {};
  return `<b>${esc(t('agents.kind.' + c.kind))}</b> <span class="mono">${esc(v.number || '')}</span> ${esc(v.name || '')}
    ${(v.changes || []).map((x) => `<br><small>${esc(agentFieldName(x.field))}: <span class="muted">${esc(agentValue(x.field, x.old))}</span> → <b>${esc(agentValue(x.field, x.new))}</b></small>`).join('')}
    ${c.error ? `<br><small class="error">${esc(c.error)}</small>` : ''}`;
}

async function agentAct(id, what) {
  try {
    const c = await api('POST', `/agents/changes/${id}/${what}`);
    if (c.status === 'failed') toast(c.error, true); else toast(t('agents.status.' + c.status));
  } catch (e) { toast(e.message, true); }
  settingsAgents();
}

function agentFormFields(a) {
  return [
    { name: 'name', label: t('trunk.col.name'), required: true, placeholder: t('agents.name_placeholder'), value: a ? a.name : '', wide: true },
    { name: 'can_change', type: 'checkbox', label: t('agents.level.change'), value: a && a.can_change },
    { name: 'can_propose', type: 'checkbox', label: t('agents.level.propose'), value: a && a.can_propose },
  ];
}

function agentSnippets(url, key) {
  return {
    'Claude Code': `claude mcp add --transport http capypbx ${url} --header "Authorization: Bearer ${key}"`,
    'Codex (~/.codex/config.toml)': `[mcp_servers.capypbx]\nurl = "${url}"\nhttp_headers = { "Authorization" = "Bearer ${key}" }`,
    'VS Code (.vscode/mcp.json)': JSON.stringify({ servers: { capypbx: { type: 'http', url, headers: { Authorization: 'Bearer ' + key } } } }, null, 2),
  };
}

function agentKeyDialog(key, url) {
  const d = $('#dialog');
  const snippets = Object.entries(agentSnippets(url, key));
  d.innerHTML = `<form method="dialog"><h2>${esc(t('agents.created'))}</h2><p class="muted">${esc(t('key.created_hint'))}</p>
    <div class="secret"><code style="word-break:break-all" id="ag-key">${esc(key)}</code><button type="button" class="btn small" data-copy="-1">${esc(t('common.copy'))}</button></div>
    <h3>${esc(t('agents.connect'))}</h3>
    ${snippets.map(([name, text], i) => `<p style="margin:10px 0 4px"><b>${esc(name)}</b></p><div class="secret"><code class="pre" style="word-break:break-all">${esc(text)}</code><button type="button" class="btn small" data-copy="${i}" aria-label="${esc(t('common.copy'))}: ${esc(name)}">${esc(t('common.copy'))}</button></div>`).join('')}
    <p style="margin:10px 0 4px"><b>Claude Desktop</b></p><p class="muted">${esc(t('agents.desktop_hint'))}</p>
    <div class="buttons"><button class="btn primary">${esc(t('common.close'))}</button></div></form>`;
  d.querySelectorAll('[data-copy]').forEach((b) => b.addEventListener('click', () => copyText(b.dataset.copy === '-1' ? key : snippets[b.dataset.copy][1])));
  d.showModal();
}

async function settingsAgents() {
  const [set, agents, changes] = await Promise.all([api('GET', '/agents/settings'), api('GET', '/agents'), api('GET', '/agents/changes?limit=50')]);
  if (!$('#st-body') || !location.hash.startsWith('#/settings/agents')) return;
  const pending = changes.filter((c) => c.status === 'pending');
  const log = changes.filter((c) => c.status !== 'pending');
  const active = agents.filter((a) => !a.revoked_at);
  const platform = { windows: 'Windows', darwin: 'macOS', linux: 'Linux' }[set.platform] || set.platform;
  $('#st-body').innerHTML = `<div class="layout"><div class="main">
    ${pending.length ? `<div class="card"><div class="section-title"><h2>${esc(t('agents.pending'))}</h2></div>
      <p class="muted" style="margin:12px 20px">${esc(t('agents.pending_hint'))}</p>
      <div class="table-wrap"><table class="t"><tbody>${pending.map((c) => `<tr><td>${agentChangeHTML(c)}<br><small class="muted">${esc(c.agent_name)} · ${esc(t('agents.expires', { time: fmtTime(c.expires_at) }))}</small></td>
        <td class="right" style="white-space:nowrap"><button class="btn small" data-act="reject" data-id="${c.id}">${esc(t('agents.reject'))}</button> <button class="btn small primary" data-act="approve" data-id="${c.id}">${esc(t('agents.approve'))}</button></td></tr>`).join('')}</tbody></table></div></div>` : ''}
    <div class="card"><div class="section-title"><h2>${esc(t('set.tab.agents'))}</h2><button class="btn small" id="ag-new">${esc(t('agents.new'))}</button></div>
      <p class="muted" style="margin:12px 20px">${esc(t('agents.hint'))}</p>
      <div class="table-wrap">${!active.length ? `<div class="empty">${esc(t('agents.none'))}</div>` : `<table class="t"><thead><tr><th>${esc(t('trunk.col.name'))}</th><th>${esc(t('key.scopes'))}</th><th>${esc(t('key.last_used'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
        ${active.map((a) => `<tr><td><b>${esc(a.name)}</b><br><small class="mono muted">tfm_${esc(a.prefix)}_…</small></td>
          <td><span class="badge">${esc(t('agents.badge.read'))}</span>${a.can_change ? ` <span class="badge">${esc(t('agents.badge.change'))}</span>` : ''}${a.can_propose ? ` <span class="badge">${esc(t('agents.badge.propose'))}</span>` : ''}</td>
          <td>${esc(fmtTime(a.last_used_at))}</td>
          <td class="right" style="white-space:nowrap"><button class="btn small" data-edit="${a.id}">${esc(t('common.edit'))}</button> <button class="btn small danger" data-revoke="${a.id}">${esc(t('key.revoke'))}</button></td></tr>`).join('')}</tbody></table>`}</div></div>
    <div class="card"><div class="section-title"><h2>${esc(t('agents.log'))}</h2></div>
      <div class="table-wrap">${!log.length ? `<div class="empty">${esc(t('agents.log_none'))}</div>` : `<table class="t"><thead><tr><th>${esc(t('agents.col.time'))}</th><th>${esc(t('agents.col.change'))}</th><th>${esc(t('agents.col.status'))}</th><th class="right"><span class="sr">${esc(t('common.actions'))}</span></th></tr></thead><tbody>
        ${log.map((c) => `<tr><td>${esc(fmtTime(c.created_at))}<br><small class="muted">${esc(c.agent_name)}</small></td><td>${agentChangeHTML(c)}</td>
          <td><span class="badge${c.status === 'done' ? ' blue' : c.status === 'failed' ? ' red' : ''}">${esc(t('agents.status.' + c.status))}</span>${c.decided_by ? `<br><small class="muted">${esc(c.decided_by)}</small>` : ''}</td>
          <td class="right">${c.can_undo ? `<button class="btn small" data-act="undo" data-id="${c.id}">${esc(t('agents.undo'))}</button>` : ''}</td></tr>`).join('')}</tbody></table>`}</div></div></div>
    <aside class="side"><div class="card card-pad"><form id="ag-form" class="form"><h2 style="margin-top:0">${esc(t('agents.access'))}</h2>
        <label class="row"><input type="checkbox" name="enabled"${set.enabled ? ' checked' : ''}> ${esc(t('agents.enabled'))}</label>
        <p class="hint">${esc(t('agents.local_only'))}</p>
        <label class="row"><input type="checkbox" name="mask"${set.mask_numbers ? ' checked' : ''}> ${esc(t('agents.mask'))}</label>
        <label>${esc(t('agents.limit'))}<input type="number" name="limit" min="1" max="1000" required value="${set.changes_per_hour}"></label>
        <div class="buttons"><button class="btn primary">${esc(t('common.save'))}</button></div></form></div>
      <div class="card card-pad" style="margin-top:16px"><h2 style="margin-top:0">${esc(t('agents.connect'))}</h2><p class="muted">${esc(t('agents.connect_hint'))}</p>
        <div class="secret"><code style="word-break:break-all">${esc(set.url)}</code><button type="button" class="btn small" id="ag-url">${esc(t('common.copy'))}</button></div>
        <p class="muted">${esc(t('agents.bundle_hint', { platform }))}</p>
        <a class="btn small" href="/api/v1/agents/bundle" download>${esc(t('agents.bundle'))}</a></div></aside></div>`;

  $('#ag-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const f = e.target;
    try {
      await api('PUT', '/agents/settings', { enabled: f.enabled.checked, mask_numbers: f.mask.checked, changes_per_hour: Number(f.limit.value) });
      toast(t('common.saved')); settingsAgents();
    } catch (ex) { toast(ex.message, true); }
  });
  $('#ag-url').addEventListener('click', () => copyText(set.url));
  $('#ag-new').addEventListener('click', () => formDialog({
    title: t('agents.new'), fields: agentFormFields(), extra: `<p class="hint">${esc(t('agents.level_hint'))}</p>`,
    onSubmit: async (v) => {
      const a = await api('POST', '/agents', v);
      setTimeout(() => agentKeyDialog(a.key, set.url), 50); settingsAgents();
    },
  }));
  document.querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', () => {
    const a = agents.find((x) => x.id === Number(b.dataset.edit));
    formDialog({ title: t('common.edit'), fields: agentFormFields(a), extra: `<p class="hint">${esc(t('agents.level_hint'))}</p>`,
      onSubmit: async (v) => { await api('PUT', `/agents/${a.id}`, v); toast(t('common.saved')); settingsAgents(); } });
  }));
  document.querySelectorAll('[data-revoke]').forEach((b) => b.addEventListener('click', async () => {
    if (!confirm(t('agents.confirm_revoke'))) return;
    try { await api('DELETE', `/agents/${b.dataset.revoke}`); settingsAgents(); } catch (e) { toast(e.message, true); }
  }));
  document.querySelectorAll('[data-act]').forEach((b) => b.addEventListener('click', () => { b.disabled = true; agentAct(b.dataset.id, b.dataset.act); }));
}

// event agent.changed: update the open tab, or tell admins that something waits
function agentEvent(d) {
  if (!isAdmin()) return;
  if (location.hash.startsWith('#/settings/agents')) {
    if (!$('#dialog').open && !$('#ag-form:focus-within')) { clearTimeout(S.agTimer); S.agTimer = setTimeout(settingsAgents, 300); } else if (d.status === 'pending') toast(t('agents.waiting'));
    return;
  }
  if (d.status === 'pending') toast(t('agents.waiting'));
}
