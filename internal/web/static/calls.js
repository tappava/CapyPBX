// CapyPBX – the calls page: active calls and the call log of the
// whole PBX. The dashboard shows the latest entries and links here.
// Uses the helpers from app.js and ops.js.
'use strict';

// The address holds the whole view, so every filter can be linked:
// #/calls/<view>/<days>/<search>, e.g. #/calls/missed/1 = missed today.
const CALL_VIEWS = {
  active: null, // not a filter of the log but the calls running right now
  all: '',
  missed: '&missed=true',
  answered: '&answered=true',
  inbound: '&direction=inbound',
  outbound: '&direction=outbound',
  internal: '&direction=internal',
  recorded: '&recorded=true',
};
const CALL_DAYS = [1, 7, 30, 0];
const CALLS_PAGE = 100, CALLS_MAX = 1000;
const CL = { view: 'all', days: 0, q: '', limit: CALLS_PAGE, seq: 0, timer: null };

const callsHref = (view, days = 0, q = '') => `#/calls/${view}/${days}${q ? '/' + encodeURIComponent(q) : ''}`;

function callsFromHash() {
  const [, view, days, q] = location.hash.replace(/^#\//, '').split('/');
  let text = '';
  try { text = decodeURIComponent(q || ''); } catch { /* broken address: no search */ }
  return { view: view in CALL_VIEWS && (view !== 'recorded' || isAdmin()) ? view : 'all', days: CALL_DAYS.includes(Number(days)) ? Number(days) : 0, q: text };
}

// callParty shows a name with its number, or only the number.
function callParty(name, number) {
  if (!number) return esc(name || t('calls.unknown'));
  return name && name !== number ? `${esc(name)} <small class="muted mono">${esc(number)}</small>` : `<span class="mono">${esc(number)}</span>`;
}

function activeCallsTable(calls, hangup) {
  if (!calls.length) return `<div class="empty">${esc(t('dash.no_calls'))}</div>`;
  return `<table class="t"><thead><tr><th>${esc(t('dash.col.from'))}</th><th>${esc(t('dash.col.to'))}</th><th>${esc(t('dash.col.state'))}</th><th>${esc(t('dash.col.duration'))}</th>${hangup ? `<th class="right"><span class="sr">${esc(t('common.actions'))}</span></th>` : ''}</tr></thead><tbody>
    ${calls.map((c) => `<tr><td>${callParty(c.from.name, c.from.number)}</td>
      <td>${callParty(c.to.name, c.to.number)}${c.via ? ` <span class="badge">${esc(c.via)}</span>` : ''}${c.trunk ? ` <span class="badge blue">${esc(c.trunk)}</span>` : ''}</td>
      <td>${statusBadge(c.state === 'answered' ? 'busy' : 'ringing')}${c.recording ? ` <span class="badge red" title="${esc(t('rec.badge_title'))}">● ${esc(t('rec.badge'))}</span>` : ''}</td>
      <td class="mono" data-since="${esc(c.answered_at || c.started_at)}">${fmtDuration((Date.now() - new Date(c.answered_at || c.started_at)) / 1000)}</td>
      ${hangup ? `<td class="right"><button class="btn small danger" data-hangup="${esc(c.id)}">${esc(t('ext.action.hangup'))}</button></td>` : ''}</tr>`).join('')}</tbody></table>`;
}

// callLogTable shows call records; compact leaves out the path and the actions.
function callLogTable(recs, compact) {
  const arrow = { inbound: '↙', outbound: '↗', internal: '↔' };
  return `<table class="t"><thead><tr><th>${esc(t('rec.col.time'))}</th><th>${compact ? `<span class="sr">${esc(t('calls.col.direction'))}</span>` : esc(t('calls.col.direction'))}</th><th>${esc(t('dash.col.from'))}</th><th>${esc(t('dash.col.to'))}</th>
      <th>${esc(t('calls.col.result'))}</th><th>${esc(t('dash.col.duration'))}</th>${compact ? '' : `<th>${esc(t('calls.col.path'))}</th>${isAdmin() ? `<th class="right"><span class="sr">${esc(t('common.actions'))}</span></th>` : ''}`}</tr></thead><tbody>
    ${recs.map((r) => `<tr><td class="nowrap">${esc(fmtTime(r.started_at))}</td>
      <td class="nowrap"${compact ? ` title="${esc(t('calls.dir.' + r.direction))}"` : ''}><span aria-hidden="true">${arrow[r.direction] || ''}</span> <span${compact ? ' class="sr"' : ''}>${esc(t('calls.dir.' + r.direction))}</span></td>
      <td>${callParty(r.from_name, r.from_number)}</td><td>${callParty(r.to_name, r.to_number)}</td>
      <td><span class="badge${r.result === 'answered' ? '' : ' red'}">${esc(t('result.' + r.result))}</span></td>
      <td class="mono">${r.result === 'answered' ? fmtDuration(r.duration_s) : '–'}</td>
      ${compact ? '' : `<td><small class="muted mono">${esc(r.path.split('>').join(' › '))}</small></td>${isAdmin() ? `<td class="right nowrap">${callActions(r)}</td>` : ''}`}</tr>`).join('')}</tbody></table>`;
}

function callActions(r) {
  const play = r.recorded ? `<button class="btn small ghost" data-rec="${r.id}" title="${esc(t('rec.play'))}" aria-label="${esc(t('rec.play'))}">▶</button>` : '';
  const block = r.direction === 'inbound' && r.from_number && r.result !== 'blocked'
    ? `<button class="btn small ghost" data-block-num="${esc(r.from_number)}" title="${esc(t('block.this'))}" aria-label="${esc(t('block.this'))}: ${esc(r.from_number)}">⊘</button>` : '';
  return play + block;
}

function renderCalls() {
  const next = callsFromHash();
  if (next.view !== CL.view || next.days !== CL.days || next.q !== CL.q) CL.limit = CALLS_PAGE;
  Object.assign(CL, next);
  $('#view').innerHTML = `<div id="cl-root">
    <div class="page-head"><div><h1>${esc(t('calls.title'))}</h1><p>${esc(t('calls.subtitle'))}</p></div></div>
    <div class="main-stack">
      <div class="chips" id="cl-views" role="group" aria-label="${esc(t('calls.filter'))}"></div>
      <div class="toolbar" id="cl-tools"${CL.view === 'active' ? ' hidden' : ''}>
        <label class="search"><span class="sr">${esc(t('calls.search'))}</span>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#7A8395" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
          <input id="cl-q" maxlength="100" placeholder="${esc(t('calls.search'))}" value="${esc(CL.q)}"></label>
        <label><span class="sr">${esc(t('calls.period'))}</span><select id="cl-days">${CALL_DAYS.map((d) =>
          `<option value="${d}"${d === CL.days ? ' selected' : ''}>${esc(d === 1 ? t('calls.today') : d ? t('calls.days', { n: d }) : t('calls.any_time'))}</option>`).join('')}</select></label>
      </div>
      <div class="card"><div class="table-wrap" id="cl-table"></div><div id="cl-more" class="card-pad" hidden></div></div>
    </div></div>`;
  $('#cl-views').innerHTML = Object.keys(CALL_VIEWS).filter((v) => v !== 'recorded' || isAdmin()).map((v) =>
    `<a class="chip${v === CL.view ? ' active' : ''}"${v === CL.view ? ' aria-current="true"' : ''} href="${esc(callsHref(v, CL.days, CL.q))}">${esc(t('calls.view.' + v))}</a>`).join('');
  $('#cl-days').addEventListener('change', (e) => { location.hash = callsHref(CL.view, Number(e.target.value), CL.q); });
  $('#cl-q').addEventListener('input', (e) => {
    CL.q = e.target.value.trim();
    CL.limit = CALLS_PAGE;
    // keep the field focused: change the address without rendering the page again
    history.replaceState(null, '', callsHref(CL.view, CL.days, CL.q));
    document.querySelectorAll('#cl-views a').forEach((a) => { a.href = callsHref(a.getAttribute('href').split('/')[2], CL.days, CL.q); });
    clearTimeout(CL.timer);
    CL.timer = setTimeout(loadCalls, 250);
  });
  loadCalls();
}

async function loadCalls() {
  const seq = ++CL.seq;
  const active = CL.view === 'active';
  let list;
  try {
    list = await api('GET', active ? '/calls' : `/call-records?limit=${CL.limit}&days=${CL.days}${CALL_VIEWS[CL.view]}${CL.q ? '&search=' + encodeURIComponent(CL.q) : ''}`);
  } catch (e) { toast(e.message, true); return; }
  const box = $('#cl-table');
  if (!box || seq !== CL.seq) return; // left the page or a newer request is running
  const more = $('#cl-more');
  if (active) {
    more.hidden = true;
    box.innerHTML = activeCallsTable(list || [], canCalls());
    box.querySelectorAll('[data-hangup]').forEach((b) => b.addEventListener('click', () => {
      b.disabled = true;
      api('DELETE', `/calls/${b.dataset.hangup}`).catch((e) => { toast(e.message, true); loadCalls(); });
    }));
    return;
  }
  box.innerHTML = list.length ? callLogTable(list)
    : `<div class="empty">${esc(t(CL.view !== 'all' || CL.days || CL.q ? 'calls.none_match' : 'ext.panel.no_calls'))}</div>`;
  box.querySelectorAll('[data-rec]').forEach((b) => b.addEventListener('click', () => recordingDialog(list.find((r) => String(r.id) === b.dataset.rec), loadCalls)));
  box.querySelectorAll('[data-block-num]').forEach((b) => b.addEventListener('click', () => blockDialog(null, b.dataset.blockNum)));
  more.hidden = list.length < CL.limit;
  more.innerHTML = CL.limit < CALLS_MAX ? `<button class="btn" id="cl-load">${esc(t('calls.more'))}</button>` : `<span class="muted">${esc(t('calls.limit', { n: CALLS_MAX }))}</span>`;
  if ($('#cl-load')) $('#cl-load').addEventListener('click', () => { CL.limit = Math.min(CALLS_MAX, CL.limit + CALLS_PAGE); loadCalls(); });
}

// callsEvent reloads the list when a call starts, changes or ends.
function callsEvent(type) {
  if (currentRoute() !== 'calls' || $('#dialog').open) return;
  if (CL.view !== 'active' && type !== 'call.ended' && type !== 'blocklist.hit' && type !== 'system.hello') return;
  clearTimeout(CL.timer);
  CL.timer = setTimeout(loadCalls, 300);
}
