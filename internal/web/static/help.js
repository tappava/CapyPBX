// CapyPBX – built-in help.
// The manual lives in Markdown files under /help/<lang>/<topic>.md (German and
// English for now, other UI languages fall back to English). They are rendered
// here without a build step and searched in the browser.
// Uses the helpers from app.js (S, $, esc, t, render).
'use strict';

const HELP_LANGS = ['de', 'en'];
const H = { lang: null, topics: null, groups: null, pages: new Map(), loading: null, q: '', mark: '' };

// Which help page belongs to which page of the UI ("Help" button in the page head).
const HELP_FOR_ROUTE = {
  dashboard: 'dashboard', calls: 'calls', extensions: 'extensions', groups: 'groups', queues: 'queues', conferences: 'conferences', ivr: 'ivr',
  voicemail: 'voicemail', audio: 'audio', trunks: 'trunks', timectl: 'timectl', phones: 'phones',
  phonebook: 'phonebook', security: 'security', logs: 'logs',
  'settings/system': 'settings', 'settings/users': 'users', 'settings/keys': 'api', 'settings/agents': 'agents', 'settings/codes': 'settings/codes', 'settings/recording': 'recording',
  'settings/certificate': 'settings/certificate', 'settings/backups': 'backups',
};

function helpLang() { return HELP_LANGS.includes(S.lang) ? S.lang : 'en'; }

// ---------- loading ----------
async function helpLoad() {
  const lang = helpLang();
  if (H.lang === lang && H.topics) return;
  if (H.loading && H.loading.lang === lang) return H.loading.p;
  const p = (async () => {
    const res = await fetch('/help/topics.json', { cache: 'no-cache' });
    if (!res.ok) throw new Error(res.statusText);
    const manifest = await res.json();
    const pages = new Map();
    await Promise.all(manifest.topics.map(async (tp) => {
      const r = await fetch(`/help/${lang}/${tp.id}.md`, { cache: 'no-cache' });
      const md = r.ok ? await r.text() : `# ${tp.id}\n`;
      pages.set(tp.id, helpParse(tp.id, md, lang));
    }));
    H.topics = manifest.topics;
    H.groups = manifest.groups;
    H.pages = pages;
    H.lang = lang;
  })();
  H.loading = { lang, p };
  try { await p; } finally { H.loading = null; }
}

// ---------- Markdown (the subset the manual uses) ----------
function helpSlug(s) {
  return s.toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/ß/g, 'ss')
    .replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
}

function helpHref(href) {
  if (/^(https?:|mailto:)/.test(href)) return { href, ext: true };
  if (href.startsWith('#/') || href.startsWith('/')) return { href };
  // "topic" or "topic#anchor" points into the help
  const [topic, anchor] = href.split('#');
  return { href: `#/help/${topic}${anchor ? '/' + anchor : ''}` };
}

function helpInline(s) {
  // s is already escaped
  const codes = [];
  s = s.replace(/`([^`]+)`/g, (m, c) => { codes.push(c); return `\u0000${codes.length - 1}\u0000`; });
  s = s.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (m, alt, src) => `<img src="/help/${src}" alt="${alt}" class="help-inline-img" loading="lazy">`);
  s = s.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (m, text, href) => {
    const h = helpHref(href.replace(/&amp;/g, '&'));
    return `<a href="${esc(h.href)}"${h.ext ? ' target="_blank" rel="noopener noreferrer"' : ''}>${text}</a>`;
  });
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  s = s.replace(/(^|[\s(„"])_([^_]+)_(?=[\s.,;:!?)“"]|$)/g, '$1<em>$2</em>');
  s = s.replace(/\[\[([^\]]+)\]\]/g, '<kbd>$1</kbd>');
  s = s.replace(/\u0000(\d+)\u0000/g, (m, i) => `<code>${codes[Number(i)]}</code>`);
  return s;
}

const plain = (s) => s.replace(/!\[[^\]]*\]\([^)]*\)/g, '').replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
  .replace(/\[\[([^\]]+)\]\]/g, '$1').replace(/[*`]/g, '').replace(/(^|\s)_([^_]+)_/g, '$1$2');

// helpParse turns a manual page into HTML plus search sections (one per heading).
function helpParse(id, md, lang) {
  const lines = md.replace(/\r/g, '').split('\n');
  const out = [];
  const sections = [];
  let title = id, sec = null, i = 0, figure = 0;
  const newSection = (anchor, heading, level) => {
    sec = { anchor, title: heading, level, text: [], keywords: '' };
    sections.push(sec);
  };
  const addText = (s) => { if (sec) sec.text.push(plain(s)); };
  newSection('', '', 1);

  while (i < lines.length) {
    let line = lines[i];
    // search keywords, not shown: <!-- keywords: a, b -->
    const kw = line.match(/^<!--\s*keywords:\s*(.*?)\s*-->$/);
    if (kw) { sec.keywords += ' ' + kw[1]; i++; continue; }
    if (/^<!--/.test(line)) { while (i < lines.length && !lines[i].includes('-->')) i++; i++; continue; }
    if (!line.trim()) { i++; continue; }

    const h = line.match(/^(#{1,4})\s+(.*?)(?:\s+\{#([a-z0-9-]+)\})?\s*$/);
    if (h) {
      const level = h[1].length, text = h[2];
      if (level === 1) {
        title = text;
        sec.title = text;
        out.push(`<h1>${helpInline(esc(text))}</h1>`);
      } else {
        const anchor = h[3] || helpSlug(text);
        if (level <= 3) newSection(anchor, text, level);
        out.push(`<h${level} id="help-${esc(anchor)}">${helpInline(esc(text))}<a class="help-anchor" href="#/help/${esc(id)}/${esc(anchor)}" aria-hidden="true" tabindex="-1">#</a></h${level}>`);
      }
      i++; continue;
    }

    if (line.startsWith('```')) {
      const buf = [];
      i++;
      while (i < lines.length && !lines[i].startsWith('```')) buf.push(lines[i++]);
      i++;
      addText(buf.join(' '));
      out.push(`<pre class="help-code"><code>${esc(buf.join('\n'))}</code></pre>`);
      continue;
    }

    const img = line.match(/^!\[([^\]]*)\]\(([^)\s]+)(?:\s+"([^"]*)")?\)\s*$/);
    if (img) {
      const [, alt, src, cap] = img;
      figure++;
      out.push(`<figure class="help-fig"><a href="/help/${esc(src)}" target="_blank" rel="noopener" class="help-zoom" data-zoom="/help/${esc(src)}">
        <img src="/help/${esc(src)}" alt="${esc(alt)}" loading="lazy"></a>${cap ? `<figcaption>${helpInline(esc(cap))}</figcaption>` : ''}</figure>`);
      addText(alt + ' ' + (cap || ''));
      i++; continue;
    }

    if (line.startsWith('>')) {
      const buf = [];
      while (i < lines.length && lines[i].startsWith('>')) buf.push(lines[i++].replace(/^>\s?/, ''));
      let kind = 'note';
      const m = buf[0].match(/^\[!(NOTE|TIP|WARNING|RUFUS)\]\s*(.*)$/);
      if (m) { kind = m[1].toLowerCase(); buf[0] = m[2]; if (!buf[0]) buf.shift(); }
      addText(buf.join(' '));
      const body = helpBlocks(buf);
      out.push(kind === 'rufus'
        ? `<div class="help-callout help-rufus"><img src="/img/rufus-support.webp" alt="" width="64" height="64"><div>${body}</div></div>`
        : `<div class="help-callout help-${kind}"><strong class="help-callout-title">${esc(t('help.callout.' + kind))}</strong>${body}</div>`);
      continue;
    }

    if (line.startsWith('|')) {
      const rows = [];
      while (i < lines.length && lines[i].startsWith('|')) rows.push(lines[i++]);
      const cells = (r) => r.replace(/^\||\|\s*$/g, '').split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, '|'));
      const head = cells(rows[0]);
      const body = rows.slice(rows[1] && /^\|[\s:|-]+\|?\s*$/.test(rows[1]) ? 2 : 1).map(cells);
      rows.forEach((r) => addText(cells(r).join(' ')));
      out.push(`<div class="table-wrap"><table class="t help-table"><thead><tr>${head.map((c) => `<th>${helpInline(esc(c))}</th>`).join('')}</tr></thead>
        <tbody>${body.map((r) => `<tr>${r.map((c) => `<td>${helpInline(esc(c))}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`);
      continue;
    }

    if (/^\s*([-*]|\d+\.)\s+/.test(line)) {
      const buf = [];
      while (i < lines.length && (/^\s*([-*]|\d+\.)\s+/.test(lines[i]) || (/^\s{2,}\S/.test(lines[i])))) buf.push(lines[i++]);
      addText(buf.join(' '));
      out.push(helpList(buf));
      continue;
    }

    const buf = [];
    while (i < lines.length && lines[i].trim() && !/^(#{1,4}\s|```|>|\||\s*([-*]|\d+\.)\s+|!\[)/.test(lines[i])) buf.push(lines[i++]);
    if (!buf.length) { buf.push(lines[i++]); }
    addText(buf.join(' '));
    out.push(`<p>${helpInline(esc(buf.join(' ')))}</p>`);
  }

  const norm = (s) => helpNorm(s);
  const page = { id, title, html: out.join('\n').split('#/help//').join('#/help/' + id + '/'), lang, sections: sections.filter((s) => s.title || s.text.length) };
  page.sections.forEach((s) => {
    s.text = s.text.join(' ').replace(/\s+/g, ' ').trim();
    s.title = s.title || title;
    s.ntitle = norm(s.title);
    s.ntext = norm(s.text + ' ' + s.keywords);
  });
  page.ntitle = norm(title);
  return page;
}

// helpBlocks renders the inside of a callout (paragraphs and lists).
function helpBlocks(lines) {
  const out = [];
  let i = 0;
  while (i < lines.length) {
    if (!lines[i].trim()) { i++; continue; }
    if (/^\s*([-*]|\d+\.)\s+/.test(lines[i])) {
      const buf = [];
      while (i < lines.length && /^\s*([-*]|\d+\.)\s+|^\s{2,}\S/.test(lines[i])) buf.push(lines[i++]);
      out.push(helpList(buf));
      continue;
    }
    const buf = [];
    while (i < lines.length && lines[i].trim() && !/^\s*([-*]|\d+\.)\s+/.test(lines[i])) buf.push(lines[i++]);
    out.push(`<p>${helpInline(esc(buf.join(' ')))}</p>`);
  }
  return out.join('');
}

// helpList renders a list with one level of nesting (indented by two or more spaces).
function helpList(lines) {
  const items = [];
  for (const l of lines) {
    const m = l.match(/^(\s*)([-*]|\d+\.)\s+(.*)$/);
    if (m) items.push({ indent: m[1].length, ordered: /\d/.test(m[2]), text: m[3], children: [] });
    else if (items.length) items[items.length - 1].text += ' ' + l.trim();
  }
  const top = [];
  for (const it of items) {
    if (it.indent >= 2 && top.length) top[top.length - 1].children.push(it); else top.push(it);
  }
  const render = (list) => {
    const tag = list[0].ordered ? 'ol' : 'ul';
    return `<${tag}>${list.map((it) => `<li>${helpInline(esc(it.text))}${it.children.length ? render(it.children) : ''}</li>`).join('')}</${tag}>`;
  };
  return render(top);
}

// ---------- search ----------
function helpNorm(s) {
  return String(s).toLowerCase().replace(/ß/g, 'ss').replace(/ä/g, 'a').replace(/ö/g, 'o').replace(/ü/g, 'u')
    .normalize('NFD').replace(/[̀-ͯ]/g, '');
}

// helpTerms returns the search words, each also with "ae/oe/ue" folded (for ä/ö/ü).
function helpTerms(q) {
  const words = helpNorm(q).split(/[^a-z0-9*#]+/).filter((x) => x.length >= 2 || /^[*#0-9]+$/.test(x));
  return [...new Set(words.flatMap((x) => [x, x.replace(/ae/g, 'a').replace(/oe/g, 'o').replace(/ue/g, 'u')]))];
}

function helpSearch(q) {
  const raw = helpNorm(q).split(/[^a-z0-9*#]+/).filter(Boolean);
  const terms = raw.filter((x) => x.length >= 2 || /^[*#0-9]+$/.test(x));
  if (!terms.length) return [];
  // "ae" typed for "ä": also accept the folded spelling
  const alts = terms.map((x) => [...new Set([x, x.replace(/ae/g, 'a').replace(/oe/g, 'o').replace(/ue/g, 'u')])]);
  const results = [];
  for (const tp of H.topics) {
    const page = H.pages.get(tp.id);
    if (!page) continue;
    for (const s of page.sections) {
      let score = 0, ok = true;
      for (const variants of alts) {
        let best = 0;
        for (const v of variants) {
          const inTitle = s.ntitle.includes(v) ? 12 : 0;
          const inPage = page.ntitle.includes(v) ? 4 : 0;
          let n = 0, pos = s.ntext.indexOf(v);
          while (pos >= 0 && n < 8) { n++; pos = s.ntext.indexOf(v, pos + v.length); }
          const wordStart = new RegExp('(^|[^a-z0-9])' + v.replace(/[*#]/g, '\\$&')).test(s.ntitle + ' ' + s.ntext) ? 2 : 0;
          best = Math.max(best, inTitle + inPage + n + (n || inTitle ? wordStart : 0));
        }
        if (!best) { ok = false; break; }
        score += best;
      }
      if (!ok) continue;
      if (s.level <= 1) score -= 1; // prefer the specific section over the page intro
      results.push({ page, section: s, score });
    }
  }
  results.sort((a, b) => b.score - a.score);
  return results.slice(0, 40);
}

function helpSnippet(text, q) {
  const terms = helpTerms(q);
  const ntext = helpNorm(text);
  let pos = -1;
  for (const x of terms) { const p = ntext.indexOf(x); if (p >= 0 && (pos < 0 || p < pos)) pos = p; }
  let start = Math.max(0, pos - 70);
  if (start > 0) { const sp = text.indexOf(' ', start); if (sp > 0 && sp < pos) start = sp + 1; }
  let snip = text.slice(start, start + 220);
  if (start + 220 < text.length) snip = snip.replace(/\s\S*$/, '') + ' …';
  if (start > 0) snip = '… ' + snip;
  return helpHighlight(esc(snip), terms);
}

function helpHighlight(html, terms) {
  if (!terms.length) return html;
  // highlight on the folded text, keep the original characters
  const folded = helpNorm(html);
  if (folded.length !== html.length) return html;
  const marks = new Array(html.length).fill(false);
  for (const x of terms) {
    let p = folded.indexOf(x);
    while (p >= 0) { for (let k = p; k < p + x.length; k++) marks[k] = true; p = folded.indexOf(x, p + x.length); }
  }
  let out = '', open = false, inTag = false, inEnt = false;
  for (let k = 0; k < html.length; k++) {
    const c = html[k];
    if (c === '<') inTag = true;
    if (c === '&') inEnt = true;
    const m = marks[k] && !inTag && !inEnt;
    if (m && !open) { out += '<mark>'; open = true; }
    if (!m && open) { out += '</mark>'; open = false; }
    out += c;
    if (c === '>') inTag = false;
    if (c === ';') inEnt = false;
  }
  if (open) out += '</mark>';
  return out;
}

// ---------- rendering ----------
function helpTopicTitle(id) { const p = H.pages.get(id); return p ? p.title : id; }

function helpToc(cur) {
  return H.groups.map((g) => `<div class="help-toc-group"><h2>${esc(t('help.group.' + g))}</h2><ul>${H.topics.filter((tp) => tp.group === g)
    .map((tp) => `<li><a href="#/help/${esc(tp.id)}"${tp.id === cur ? ' aria-current="page" class="active"' : ''}>${esc(helpTopicTitle(tp.id))}</a></li>`).join('')}</ul></div>`).join('');
}

function helpSearchBox() {
  return `<form class="help-search" id="help-search" role="search">
    <label class="search"><span class="sr">${esc(t('help.search'))}</span>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#7A8395" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>
      <input id="help-q" type="search" autocomplete="off" placeholder="${esc(t('help.search'))}" value="${esc(H.q)}"></label></form>`;
}

async function renderHelp() {
  if (H.hash !== location.hash) { H.q = ''; H.hash = location.hash; }
  const parts = location.hash.replace(/^#\/help\/?/, '').split('/').map(decodeURIComponent);
  const topicId = parts[0] || '';
  const anchor = parts[1] || '';
  const view = $('#view');
  if (!H.topics || H.lang !== helpLang()) view.innerHTML = `<div class="page-head"><div><h1>${esc(t('help.title'))}</h1><p>${esc(t('help.loading'))}</p></div></div>`;
  try { await helpLoad(); } catch (e) {
    view.innerHTML = `<div class="page-head"><div><h1>${esc(t('help.title'))}</h1></div></div><p class="error">${esc(e.message)}</p>`;
    return;
  }
  if (currentRoute() !== 'help') return;
  const page = topicId ? H.pages.get(topicId) : null;
  if (topicId && !page) { location.replace('#/help'); return; }

  const note = HELP_LANGS.includes(S.lang) ? '' : `<p class="notice help-lang-note">${esc(t('help.lang_note'))}</p>`;
  view.innerHTML = `
    <div class="page-head help-head"><div><h1>${esc(t('help.title'))}</h1><p>${esc(t('help.subtitle'))}</p></div>${helpSearchBox()}</div>
    ${note}
    <div class="help-layout${page ? ' has-topic' : ''}">
      <nav class="help-toc card" aria-label="${esc(t('help.contents'))}">${helpToc(topicId)}</nav>
      <div class="help-main" id="help-main"></div>
    </div>`;
  const main = $('#help-main');
  if (H.q.trim()) helpShowResults(main);
  else if (page) helpShowPage(main, page, anchor);
  else helpShowHome(main);

  const input = $('#help-q');
  let timer;
  input.addEventListener('input', () => {
    H.q = input.value;
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (H.q.trim()) helpShowResults(main);
      else if (page) helpShowPage(main, page, '');
      else helpShowHome(main);
    }, 120);
  });
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && input.value) { e.preventDefault(); input.value = ''; input.dispatchEvent(new Event('input')); }
  });
  $('#help-search').addEventListener('submit', (e) => {
    e.preventDefault();
    const first = main.querySelector('.help-results a');
    if (first) first.click();
  });
  if (!topicId && !anchor && !H.q) input.focus();
}

function helpShowHome(main) {
  main.innerHTML = `
    <section class="card help-hero">
      <img src="/img/rufus-support.webp" alt="" width="132" height="132">
      <div><h2>${esc(t('help.welcome_title'))}</h2><p>${esc(t('help.welcome_text'))}</p>
        <p><a class="btn primary" href="#/help/firststeps">${esc(t('help.start_here'))}</a> <a class="btn" href="#/help/troubleshooting">${esc(t('help.problems'))}</a></p></div>
    </section>
    ${H.groups.map((g) => `<section class="help-group"><h2>${esc(t('help.group.' + g))}</h2><div class="help-cards">${H.topics.filter((tp) => tp.group === g).map((tp) => {
      const p = H.pages.get(tp.id);
      const intro = p.sections[0] ? p.sections[0].text : '';
      return `<a class="card help-card" href="#/help/${esc(tp.id)}"><b>${esc(p.title)}</b><span>${esc(intro.length > 150 ? intro.slice(0, 150).replace(/\s\S*$/, '') + ' …' : intro)}</span></a>`;
    }).join('')}</div></section>`).join('')}`;
}

function helpShowResults(main) {
  const q = H.q.trim();
  const res = helpSearch(q);
  const terms = helpTerms(q);
  main.innerHTML = `<section class="card help-results-card"><h2 class="help-results-title">${esc(res.length ? t('help.results', { n: res.length, q }) : t('help.no_results', { q }))}</h2>
    ${res.length ? `<ol class="help-results">${res.map((r) => `<li><a href="#/help/${esc(r.page.id)}${r.section.anchor ? '/' + esc(r.section.anchor) : ''}" data-q="${esc(q)}">
      <span class="help-res-path">${helpHighlight(esc(r.page.title), terms)}${r.section.anchor ? ` › ${helpHighlight(esc(r.section.title), terms)}` : ''}</span>
      <span class="help-res-snip">${helpSnippet(r.section.text || r.section.title, q)}</span></a></li>`).join('')}</ol>`
    : `<p class="muted">${esc(t('help.no_results_hint'))}</p>`}</section>`;
  main.querySelectorAll('.help-results a').forEach((a) => a.addEventListener('click', () => { H.mark = a.dataset.q; H.q = ''; }));
}

function helpShowPage(main, page, anchor) {
  const idx = H.topics.findIndex((tp) => tp.id === page.id);
  const prev = H.topics[idx - 1], next = H.topics[idx + 1];
  const subs = page.sections.filter((s) => s.level === 2);
  const tp = H.topics[idx];
  main.innerHTML = `<article class="card help-article" id="help-article">
    <p class="help-crumbs"><a href="#/help">${esc(t('help.title'))}</a> › ${esc(t('help.group.' + tp.group))}</p>
    ${subs.length > 2 ? `<nav class="help-onpage" aria-label="${esc(t('help.on_this_page'))}"><strong>${esc(t('help.on_this_page'))}</strong><ul>${subs.map((s) => `<li><a href="#/help/${esc(page.id)}/${esc(s.anchor)}">${esc(s.title)}</a></li>`).join('')}</ul></nav>` : ''}
    ${page.html}
    <nav class="help-pager" aria-label="${esc(t('help.more'))}">
      ${prev ? `<a class="btn" href="#/help/${esc(prev.id)}">← ${esc(helpTopicTitle(prev.id))}</a>` : '<span></span>'}
      ${next ? `<a class="btn" href="#/help/${esc(next.id)}">${esc(helpTopicTitle(next.id))} →</a>` : ''}
    </nav></article>`;
  const art = $('#help-article');
  if (H.mark) {
    const terms = helpTerms(H.mark);
    H.mark = '';
    art.querySelectorAll('p, li, td, h2, h3, h4, figcaption').forEach((el) => {
      if (el.querySelector('p, li, td, img, a, code')) return; // keep nested markup intact
      el.innerHTML = helpHighlight(el.innerHTML, terms);
    });
  }
  art.querySelectorAll('[data-zoom]').forEach((a) => a.addEventListener('click', (e) => { e.preventDefault(); helpZoom(a.dataset.zoom, a.querySelector('img').alt); }));
  const target = anchor ? document.getElementById('help-' + anchor) : null;
  if (target) {
    target.scrollIntoView({ block: 'start' });
    target.classList.add('help-target');
    setTimeout(() => target.classList.remove('help-target'), 2000);
  } else {
    window.scrollTo(0, 0);
  }
}

function helpZoom(src, alt) {
  const d = $('#dialog');
  d.innerHTML = `<form method="dialog" class="help-zoom-dialog"><img src="${esc(src)}" alt="${esc(alt)}">
    <div class="buttons"><a class="btn" href="${esc(src)}" target="_blank" rel="noopener">${esc(t('help.open_image'))}</a><button class="btn primary" value="ok">${esc(t('common.close'))}</button></div></form>`;
  d.classList.add('zoom');
  d.addEventListener('close', () => d.classList.remove('zoom'), { once: true });
  d.showModal();
}

// ---------- "Help" button in the head of every page ----------
function helpRouteKey() {
  const parts = location.hash.replace(/^#\//, '').split('/');
  return parts[0] === 'settings' ? 'settings/' + (parts[1] || 'system') : (parts[0] || 'dashboard');
}

new MutationObserver(() => {
  const head = document.querySelector('#view > .page-head, #view .page-head');
  if (!head || head.querySelector('.help-link') || head.classList.contains('help-head')) return;
  const topic = HELP_FOR_ROUTE[helpRouteKey()];
  if (!topic) return;
  const a = document.createElement('a');
  a.className = 'btn help-link';
  a.href = '#/help/' + topic;
  a.title = t('help.for_page');
  a.innerHTML = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M9.5 9a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6V14M12 17h.01"/></svg><span>${esc(t('nav.help'))}</span>`;
  a.setAttribute('aria-label', t('help.for_page'));
  const first = head.firstElementChild;
  if (first && first.nextSibling) head.insertBefore(a, first.nextSibling); else head.appendChild(a);
}).observe(document.getElementById('view'), { childList: true, subtree: true });

// "?" anywhere outside a text field opens the help for the current page.
document.addEventListener('keydown', (e) => {
  if (e.key !== '?' || e.ctrlKey || e.metaKey || e.altKey || !S.me) return;
  if (e.target.closest('input, textarea, select, [contenteditable]') || $('#dialog').open) return;
  const topic = HELP_FOR_ROUTE[helpRouteKey()];
  location.hash = topic && currentRoute() !== 'help' ? '#/help/' + topic : '#/help';
});
