// The Z-Axis picker inside VS Code: results on the left, the selected code on
// the right. It only draws what the extension sends; keys and clicks go back
// to the extension as messages.
(function () {
  'use strict';
  const vscode = acquireVsCodeApi();
  const q = document.getElementById('q');
  const list = document.getElementById('list');
  const preview = document.getElementById('preview');
  const licenseSel = document.getElementById('license');
  const langEl = document.getElementById('lang');
  const ctxEl = document.getElementById('ctx');
  const CYCLE = ['any', 'permissive', 'known'];

  let state = null; // the last state the extension sent
  let rows = []; // the selectable results, in list order
  let selected = null; // id of the selected result
  let focusListOnResults = false;

  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  }

  window.addEventListener('message', (event) => {
    const m = event.data;
    if (m.type === 'state') apply(m);
    else if (m.type === 'focus') {
      q.focus();
      q.select();
    }
  });

  function apply(s) {
    const fresh = !state || s.searchId !== state.searchId;
    state = s;
    if (fresh) {
      selected = null;
      focusListOnResults = true;
      if (document.activeElement !== q || !q.value.trim()) q.value = s.question;
    }
    langEl.textContent = s.lang && s.lang !== 'plaintext' ? s.lang : '';
    q.placeholder = s.mode === 'stuck'
      ? 'Which step are you stuck on? e.g. making my fibonacci fast'
      : 'Ask a coding question and press Enter';
    renderHeader(s);
    if (![...licenseSel.options].some((o) => o.value === s.license)) {
      licenseSel.append(new Option(s.license, s.license));
    }
    licenseSel.value = s.license;
    renderList();

    const active = document.activeElement;
    const waiting = active === document.body || active === null || (active === q && q.value.trim() === s.question);
    if (focusListOnResults && rows.length && waiting) {
      list.focus();
      focusListOnResults = false;
    }
    if (!loading()) focusListOnResults = false;
  }

  function loading() {
    return state && Object.values(state.groups).some((g) => g.loading);
  }

  // The line under the question: what zaxis read from your file, or in
  // "I'm stuck here" what the local model made of the situation, labelled
  // as the model's words.
  function renderHeader(s) {
    ctxEl.textContent = '';
    ctxEl.classList.toggle('model', s.mode === 'stuck');
    if (s.mode !== 'stuck' || !s.stuck) {
      ctxEl.textContent = s.context || '';
      ctxEl.title = 'zaxis read this from the file you’re in. Your code stays on your computer.';
      return;
    }
    const st = s.stuck;
    ctxEl.append(el('span', 'who', st.label));
    if (st.summary) ctxEl.append(document.createTextNode(st.summary));
    if (st.constraints) ctxEl.append(el('div', 'sub', `Fits when: ${st.constraints}`));
    if (st.fallback) ctxEl.append(el('div', 'sub warn', st.fallback));
    ctxEl.title = [
      'Written by a model on your computer. It reads the code around your cursor, finds and orders snippets, and never writes code.',
      st.detail,
    ].filter(Boolean).join('\n');
  }

  // The list ---------------------------------------------------------------

  function renderList() {
    const top = list.scrollTop;
    list.textContent = '';
    rows = [];
    const groups = [
      ['stuck', null, 'Reading your code with the local model, then searching', 'No snippets found.'],
      ['main', null, 'Searching Stack Overflow', 'No snippets found on Stack Overflow.'],
      ['web', 'Docs, tutorials and blogs', 'Searching the web', 'No code found on other sites.'],
    ];
    for (const [name, heading, busy, none] of groups) {
      const g = state.groups[name];
      if (!g) continue;
      if (heading) list.append(el('div', 'heading', heading));
      if (g.loading) list.append(el('div', 'note loading', busy));
      for (const v of g.items) {
        list.append(row(v));
        rows.push(v);
      }
      for (const e of g.errors) list.append(el('div', 'note error', `${e.source}: ${e.error}`));
      if (!g.loading && !g.items.length && !g.errors.length) list.append(el('div', 'note', none));
    }
    if (!rows.some((v) => v.id === selected)) selected = rows.length ? rows[0].id : null;
    list.scrollTop = top;
    mark(false);
    renderPreview();
    const cur = current();
    vscode.postMessage({ type: 'rendered', count: rows.length, selected, context: ctxEl.textContent, note: cur ? cur.note : '' });
  }

  function badge(v) {
    return el('span', `badge k-${v.kind}`, v.license);
  }

  function row(v) {
    const r = el('div', 'row');
    r.dataset.id = v.id;
    r.setAttribute('role', 'option');
    r.append(el('div', 'title', v.title));
    const meta = el('div', 'meta');
    meta.append(badge(v));
    if (v.votes) meta.append(el('span', 'votes', v.votes));
    meta.append(el('span', 'src', v.source));
    if (v.note) {
      const fit = el('span', 'fit', '✦ fits');
      fit.title = 'The local model picked this one for your code';
      meta.append(fit);
    }
    r.append(meta);
    if (v.firstLine) r.append(el('div', 'first', v.firstLine));
    r.addEventListener('click', () => {
      select(v.id);
      list.focus();
    });
    r.addEventListener('dblclick', () => act('insert'));
    return r;
  }

  function mark(scroll) {
    for (const r of list.querySelectorAll('.row')) {
      const on = r.dataset.id === selected;
      r.classList.toggle('sel', on);
      r.setAttribute('aria-selected', String(on));
      if (on && scroll) r.scrollIntoView({ block: 'nearest' });
    }
  }

  function select(id) {
    if (id === selected) return;
    selected = id;
    mark(true);
    renderPreview();
  }

  function move(by) {
    if (!rows.length) return;
    const i = rows.findIndex((v) => v.id === selected);
    const next = Math.max(0, Math.min(rows.length - 1, (i < 0 ? 0 : i) + by));
    select(rows[next].id);
  }

  function current() {
    return rows.find((v) => v.id === selected) || null;
  }

  // The preview --------------------------------------------------------------

  function renderPreview() {
    preview.textContent = '';
    const v = current();
    if (!v) {
      const text = !state || !state.question ? 'Ask a question above and press Enter.'
        : loading() ? 'Searching…' : 'Nothing to show.';
      preview.append(el('div', 'empty', text));
      return;
    }
    const head = el('div', 'ph');
    head.append(el('div', 'pt', v.title));

    const meta = el('div', 'pm');
    meta.append(badge(v), document.createTextNode(` ${v.kindName}`));
    for (const part of [v.votes, v.source, v.block]) {
      if (part) meta.append(document.createTextNode(`  ·  ${part}`));
    }
    head.append(meta);

    const src = el('div', 'ps');
    const link = el('a', '', v.url);
    link.href = '#';
    link.title = 'Open the page this came from';
    link.addEventListener('click', (e) => {
      e.preventDefault();
      act('open');
    });
    src.append(link);
    if (v.author) src.append(document.createTextNode(`  by ${v.author}`));
    head.append(src);

    const mode = state.credit || 'auto';
    const credited = mode === 'always' || (mode === 'auto' && v.creditRequired);
    head.append(el('div', 'pc', credited
      ? 'Insert adds a one-line credit comment above the code, as its license asks.'
      : mode === 'never' ? 'Insert adds no credit comment (your setting).'
        : 'Free to use: insert adds no credit comment.'));

    if (v.note) {
      // The model's words, apart from the code and the credit line: never inserted or copied.
      const note = el('div', 'model-note');
      note.title = 'Written by the model on your computer. It is not part of the code and is never inserted or copied.';
      note.append(el('span', 'who', 'Local model: '), document.createTextNode(v.note));
      head.append(note);
    }

    const actions = el('div', 'actions');
    actions.append(button('Insert', 'Enter', 'insert', true), button('Copy', 'C', 'copy'), button('Open page', 'O', 'open'));
    head.append(actions);

    if (v.console) {
      head.append(el('div', 'pc', 'From a console session: the prompts are left out and what it printed is kept as comments, so it runs as pasted. Open page shows it as published.'));
    }

    const pre = el('pre', 'code');
    const code = el('code');
    code.append(highlight(v.code, state.lang));
    pre.append(code);
    const body = el('div', 'pbody'); // the code and the words around it scroll together
    if (v.textBefore) body.append(prose(v.textBefore, 'before'));
    body.append(pre);
    if (v.textAfter) body.append(prose(v.textAfter, 'after'));
    preview.append(head, body);
  }

  // The author's own words around the code, quoted: paragraphs on their own
  // lines, `inline code` in backticks.
  function prose(text, where) {
    const box = el('blockquote', `prose ${where}`);
    box.title = where === 'before' ? 'What the author wrote just before this code' : 'What the author wrote just after this code';
    for (const para of text.split('\n')) {
      const p = el('p');
      para.split('`').forEach((part, i) => {
        if (part) p.append(i % 2 ? el('code', '', part) : document.createTextNode(part));
      });
      box.append(p);
    }
    return box;
  }

  function button(label, key, action, primary) {
    const b = el('button', primary ? 'primary' : '');
    b.append(document.createTextNode(label), el('kbd', '', key));
    b.addEventListener('click', () => act(action));
    return b;
  }

  // A small highlighter: comments, strings, numbers and keywords, in the
  // theme's colors. The code itself is shown exactly as published.
  const KEYWORDS = new Set(('abstract and as assert async await break case catch chan class const continue def defer ' +
    'del delete do elif else end enum except export extends extern final finally fn for foreach from func function ' +
    'go goto if impl implements import in instanceof interface is lambda let local loop match mod module mut ' +
    'namespace new nonlocal not of or package pass private protected pub public raise readonly ref return select ' +
    'static struct super switch then throw throws trait try type typedef typeof unless until use using var void ' +
    'when where while with yield').split(' '));
  const CONSTANTS = new Set('true false True False None nil null undefined self this NaN Infinity iota'.split(' '));
  const HASH = /^(python|ruby|perl|r|shellscript|bash|sh|zsh|fish|powershell|yaml|toml|dockerfile|makefile|elixir|julia|nim|coffeescript|crystal|cmake|nix|tcl|raku|gdscript)$/;
  const DASH = /^(lua|sql|haskell|elm|ada|purescript|plsql)$/;

  function highlight(code, lang) {
    const comment = HASH.test(lang) ? '#[^\\n]*' : DASH.test(lang) ? '--[^\\n]*' : '//[^\\n]*|/\\*[\\s\\S]*?\\*/';
    const re = new RegExp(
      '(?<p>^(?:>>>|\\.\\.\\.)(?= |$))' +
      `|(?<c>${comment})` +
      '|(?<s>"""[\\s\\S]*?"""|\'\'\'[\\s\\S]*?\'\'\'|"(?:[^"\\\\\\n]|\\\\.)*"|\'(?:[^\'\\\\\\n]|\\\\.)*\'|`(?:[^`\\\\]|\\\\.)*`)' +
      '|(?<n>\\b(?:0x[0-9a-fA-F]+|\\d[\\d_]*(?:\\.\\d+)?(?:[eE][+-]?\\d+)?)\\b)' +
      '|(?<w>[A-Za-z_][A-Za-z0-9_]*)', 'gm');
    const out = document.createDocumentFragment();
    let last = 0;
    for (const m of code.matchAll(re)) {
      if (m.index > last) out.append(code.slice(last, m.index));
      const g = m.groups;
      let cls = '';
      if (g.p) cls = 'tk-prompt';
      else if (g.c) cls = 'tk-comment';
      else if (g.s) cls = 'tk-string';
      else if (g.n) cls = 'tk-number';
      else if (KEYWORDS.has(g.w)) cls = 'tk-keyword';
      else if (CONSTANTS.has(g.w)) cls = 'tk-constant';
      else if (code[m.index + m[0].length] === '(') cls = 'tk-function';
      out.append(cls ? el('span', cls, m[0]) : m[0]);
      last = m.index + m[0].length;
    }
    if (last < code.length) out.append(code.slice(last));
    return out;
  }

  // Actions and keys ---------------------------------------------------------

  function act(type) {
    const v = current();
    if (v) vscode.postMessage({ type, id: v.id });
  }

  function search() {
    const text = q.value.trim();
    if (!text) return;
    if (state && text === state.question && rows.length) {
      list.focus(); // same question: go to the results
      return;
    }
    vscode.postMessage({ type: 'search', question: text });
  }

  licenseSel.addEventListener('change', () => vscode.postMessage({ type: 'license', value: licenseSel.value }));

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      vscode.postMessage({ type: 'close' });
      return;
    }
    if (e.target === q) {
      if (e.key === 'Enter') {
        e.preventDefault();
        search();
      } else if (e.key === 'ArrowDown' && rows.length) {
        e.preventDefault();
        list.focus();
      }
      return;
    }
    if (e.target === licenseSel || e.target.tagName === 'BUTTON' || e.ctrlKey || e.metaKey || e.altKey) return;
    switch (e.key) {
      case 'ArrowDown':
      case 'j':
        move(1);
        break;
      case 'ArrowUp':
      case 'k':
        if (rows.length && rows[0].id === selected) q.focus();
        else move(-1);
        break;
      case 'PageDown':
        move(10);
        break;
      case 'PageUp':
        move(-10);
        break;
      case 'Home':
        move(-rows.length);
        break;
      case 'End':
        move(rows.length);
        break;
      case 'Enter':
        act('insert');
        break;
      case 'c':
      case 'C':
        act('copy');
        break;
      case 'o':
      case 'O':
        act('open');
        break;
      case 'l':
      case 'L':
        vscode.postMessage({ type: 'license', value: CYCLE[(CYCLE.indexOf(state ? state.license : 'any') + 1) % CYCLE.length] });
        break;
      case '/':
        q.focus();
        q.select();
        break;
      default:
        return;
    }
    e.preventDefault();
  });

  vscode.postMessage({ type: 'ready' });
})();
