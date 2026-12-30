// Interactive API docs: reads /api/openapi.json, lists every endpoint with its
// fields and sends test requests. No dependencies, nothing from the internet.
'use strict';

const $ = (s) => document.querySelector(s);
let spec;
let ops = []; // {id, method, path, op}

// h builds an element: h('a', {href}, 'text', child, ...). Text is never parsed as HTML.
function h(tag, props, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (v !== undefined && v !== false && v !== null) el.setAttribute(k, v === true ? '' : v);
  }
  el.append(...children.flat().filter((c) => c !== null && c !== undefined && c !== ''));
  return el;
}

// rich turns the few Markdown marks used in descriptions into elements.
function rich(text) {
  return String(text || '').split(/\n\n+/).map((p) => h('p', {}, p.split(/(`[^`]+`|\*\*[^*]+\*\*)/).map((s) => {
    if (s.startsWith('`')) return h('code', {}, s.slice(1, -1));
    if (s.startsWith('**')) return h('strong', {}, s.slice(2, -2));
    return s;
  })));
}

const resolve = (s) => (s && s.$ref ? { ...spec.components.schemas[s.$ref.split('/').pop()], refName: s.$ref.split('/').pop() } : s || {});
const typesOf = (s) => [].concat(s.type || []).filter((t) => t !== 'null');

function typeName(raw) {
  const s = resolve(raw);
  const t = typesOf(s)[0] || (s.properties ? 'object' : 'any');
  if (t === 'array') return `${typeName(s.items)}[]`;
  if (s.format === 'binary') return 'file';
  return t + (s.format ? ` (${s.format})` : '');
}

// example builds a sample value for a schema.
function example(raw, depth = 0) {
  const s = resolve(raw);
  if (s.examples && s.examples.length) return s.examples[0];
  if (s.default !== undefined) return s.default;
  if (s.enum) return s.enum[0];
  const t = typesOf(s)[0] || (s.properties ? 'object' : '');
  if (t === 'object') {
    const out = {};
    if (depth < 5) {
      for (const [k, v] of Object.entries(s.properties || {})) {
        const value = example(v, depth + 1);
        // An empty optional field would only fail the length check.
        if (!v.readOnly && (value !== '' || !v.minLength || (s.required || []).includes(k))) out[k] = value;
      }
    }
    return out;
  }
  if (t === 'array') return depth < 5 && typesOf(resolve(s.items))[0] === 'object' ? [example(s.items, depth + 1)] : [];
  if (t === 'integer' || t === 'number') return s.minimum || 0;
  if (t === 'boolean') return false;
  return t === 'string' ? '' : null;
}

function limits(s) {
  const out = [];
  if (s.enum) out.push(`one of: ${s.enum.map((v) => (v === '' ? '(empty)' : v)).join(', ')}`);
  if (s.default !== undefined) out.push(`default: ${JSON.stringify(s.default)}`);
  if (s.minimum !== undefined) out.push(`from ${s.minimum}`);
  if (s.maximum !== undefined) out.push(`up to ${s.maximum}`);
  if (s.minLength) out.push(`at least ${s.minLength} characters`);
  if (s.maxLength) out.push(`at most ${s.maxLength} characters`);
  if (s.pattern) out.push(`pattern ${s.pattern}`);
  if (s.examples && s.examples.length) out.push(`e.g. ${JSON.stringify(s.examples[0])}`);
  return out.join('; ');
}

// fields renders the properties of an object schema; nested objects unfold on demand.
function fields(raw, seen = []) {
  let s = resolve(raw);
  while (typesOf(s)[0] === 'array') s = resolve(s.items);
  const props = Object.entries(s.properties || {});
  if (!props.length) return null;
  const path = seen.concat(s.refName || []);
  return h('table', {}, h('thead', {}, h('tr', {}, ['Field', 'Type', 'Meaning'].map((x) => h('th', { scope: 'col' }, x)))),
    h('tbody', {}, props.map(([name, p]) => {
      const r = resolve(p);
      const inner = resolve(typesOf(r)[0] === 'array' ? r.items : r);
      const cell = h('td', {}, p.description || r.description || '', h('div', { class: 'muted' }, limits(r)));
      if (inner.properties && !path.includes(inner.refName)) {
        const d = h('details', { ontoggle: () => { if (d.open && d.children.length === 1) d.append(fields(inner, path)); } },
          h('summary', {}, inner.refName || 'Fields'));
        cell.append(d);
      }
      return h('tr', {}, h('td', {}, h('code', {}, name), (s.required || []).includes(name) ? h('span', { class: 'req' }, ' required') : null),
        h('td', {}, typeName(p)), cell);
    })));
}

function paramInput(p) {
  const s = resolve(p.schema);
  const props = { 'data-param': p.name, 'data-in': p.in, 'aria-label': p.name };
  const choices = s.enum || (typesOf(s)[0] === 'boolean' ? ['true', 'false'] : null);
  if (choices) return h('select', props, [p.required ? null : h('option', { value: '' }, '–')].concat(choices.filter((v) => v !== '').map((v) => h('option', {}, String(v)))));
  return h('input', { ...props, placeholder: s.examples ? String(s.examples[0]) : '' });
}

function show(id) {
  const main = $('#main');
  document.querySelectorAll('#toc a').forEach((a) => (a.hash === `#${id}` ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current')));
  const o = ops.find((x) => x.id === id);
  if (!o) {
    main.replaceChildren(h('h1', {}, spec.info.title), ...rich(spec.info.description), h('p', {}, `${ops.length} endpoints. Pick one on the left.`));
    return;
  }
  const params = (o.op.parameters || []).filter((p) => p.in === 'path' || p.in === 'query');
  const body = Object.entries((o.op.requestBody || {}).content || {})[0];
  const file = body && body[0] !== 'application/json';
  const out = h('div', { 'aria-live': 'polite' });
  const input = !body ? null : file
    ? h('input', { type: 'file', 'aria-label': 'Request body' })
    : h('textarea', { spellcheck: 'false', 'aria-label': 'Request body' }, JSON.stringify(example(body[1].schema), null, 2));

  main.replaceChildren(...[
    h('h1', {}, o.op.summary || id),
    h('div', { class: 'path' }, h('span', { class: `method ${o.method}` }, o.method), o.path),
    ...rich(o.op.description),
    params.length ? h('h2', {}, 'Parameters') : null,
    params.length ? h('table', {}, h('tbody', {}, params.map((p) => h('tr', {},
      h('td', {}, h('code', {}, p.name), p.required ? h('span', { class: 'req' }, ' required') : null),
      h('td', {}, paramInput(p)),
      h('td', {}, p.description || '', h('div', { class: 'muted' }, [typeName(p.schema), limits(resolve(p.schema))].filter(Boolean).join('; '))))))) : null,
    body ? h('h2', {}, 'Request body ', h('span', { class: 'muted' }, body[0])) : null,
    input,
    body && !file ? h('details', {}, h('summary', {}, 'Fields'), fields(body[1].schema)) : null,
    h('button', { class: 'go', type: 'button', onclick: () => send(o, file, input, out) }, 'Send request'),
    out,
    h('h2', {}, 'Responses'),
    ...Object.entries(o.op.responses || {}).map(([code, r]) => {
      const c = Object.entries(r.content || {})[0];
      const f = c && fields(c[1].schema);
      return h('details', { open: code < '300' }, h('summary', {}, h('strong', {}, code), ` ${r.description || ''}`, c ? h('span', { class: 'muted' }, ` ${typeName(c[1].schema)}`) : ''), f);
    }),
  ].filter(Boolean));
  main.focus({ preventScroll: true });
  window.scrollTo(0, 0);
}

const quote = (s) => `'${String(s).replace(/'/g, "'\\''")}'`;

async function send(o, file, input, out) {
  let url = o.path;
  const query = new URLSearchParams();
  for (const el of document.querySelectorAll('[data-param]')) {
    if (el.dataset.in === 'path') {
      if (!el.value) { el.focus(); out.replaceChildren(h('p', { class: 'req' }, `Fill in "${el.dataset.param}".`)); return; }
      url = url.replace(`{${el.dataset.param}}`, encodeURIComponent(el.value));
    } else if (el.value) query.set(el.dataset.param, el.value);
  }
  if ([...query].length) url += `?${query}`;
  const key = $('#key').value.trim();
  const opts = { method: o.method, headers: {}, credentials: key ? 'omit' : 'same-origin' };
  const curl = ['curl', '-X', o.method, quote(location.origin + url), '-H', quote(`Authorization: Bearer ${key ? 'YOUR_KEY' : 'tfa_...'}`)];
  if (key) opts.headers.Authorization = `Bearer ${key}`;
  if (input) {
    opts.headers['Content-Type'] = file ? 'application/octet-stream' : 'application/json';
    opts.body = file ? input.files[0] : input.value;
    curl.push('-H', quote(`Content-Type: ${opts.headers['Content-Type']}`), file ? '--data-binary @file' : `-d ${quote(input.value)}`);
  }
  out.replaceChildren(h('p', {}, 'Sending …'));
  try {
    const started = performance.now();
    const res = await fetch(url, opts);
    const type = res.headers.get('Content-Type') || '';
    const blob = await res.blob();
    let view = null;
    if (/json/.test(type)) {
      const text = await blob.text();
      try { view = h('pre', {}, JSON.stringify(JSON.parse(text), null, 2)); } catch { view = h('pre', {}, text); }
    } else if (/^text\//.test(type)) view = h('pre', {}, await blob.text());
    else if (blob.size) view = h('p', {}, h('a', { href: URL.createObjectURL(blob), download: o.id }, `Download (${blob.size} bytes, ${type || 'unknown type'})`));
    out.replaceChildren(h('p', {}, h('strong', {}, `${res.status} ${res.statusText}`), ` in ${Math.round(performance.now() - started)} ms`), view || '',
      h('details', {}, h('summary', {}, 'As a curl command'), h('pre', {}, curl.join(' '))));
  } catch (e) {
    out.replaceChildren(h('p', { class: 'req' }, `The request failed: ${e.message}`));
  }
}

function toc() {
  const q = $('#filter').value.trim().toLowerCase();
  const tags = {};
  for (const o of ops) {
    const tag = (o.op.tags || ['Other'])[0];
    if (!q || `${o.method} ${o.path} ${o.op.summary} ${tag}`.toLowerCase().includes(q)) (tags[tag] ||= []).push(o);
  }
  $('#toc').replaceChildren(...Object.keys(tags).sort().flatMap((tag) => [h('h2', {}, tag),
    ...tags[tag].map((o) => h('a', { href: `#${o.id}`, title: `${o.method} ${o.path}`, 'aria-current': location.hash === `#${o.id}` ? 'page' : null },
      h('span', { class: `method ${o.method}` }, o.method), h('span', {}, o.op.summary || o.path)))]));
}

async function start() {
  try {
    spec = await (await fetch('/api/openapi.json')).json();
  } catch (e) {
    $('#main').replaceChildren(h('p', { class: 'req' }, `The API description could not be loaded: ${e.message}`));
    return;
  }
  const order = ['get', 'post', 'put', 'patch', 'delete'];
  for (const path of Object.keys(spec.paths).sort()) {
    for (const m of order) if (spec.paths[path][m]) ops.push({ id: spec.paths[path][m].operationId, method: m.toUpperCase(), path, op: spec.paths[path][m] });
  }
  $('#version').textContent = spec.info.version;
  $('#filter').addEventListener('input', toc);
  window.addEventListener('hashchange', () => show(location.hash.slice(1)));
  toc();
  show(location.hash.slice(1));
}
start();
