'use strict';
// The parts of the extension that don't need VS Code, so plain Node can test
// them: finding the zaxis binary, building its arguments, labels, and the
// text that gets inserted.

const path = require('path');

const LICENSE_CYCLE = ['any', 'permissive', 'known'];

/** The next license filter for the picker's license button. */
function nextLicense(current) {
  return LICENSE_CYCLE[(LICENSE_CYCLE.indexOf(current) + 1) % LICENSE_CYCLE.length];
}

/**
 * Where the zaxis core is: the zaxis.path setting, a copy shipped inside the
 * extension, the repository's bin folder (when run from a checkout), or PATH.
 */
function findBinary({ setting, extensionPath, platform, exists }) {
  if (setting && setting.trim()) {
    return setting.trim();
  }
  const exe = platform === 'win32' ? 'zaxis.exe' : 'zaxis';
  const candidates = [
    path.join(extensionPath, 'bin', exe),
    path.join(extensionPath, '..', '..', 'bin', exe),
  ];
  return candidates.find((c) => exists(c)) || 'zaxis';
}

/**
 * Arguments for one `zaxis search --json` run. With stuck, the local model
 * at modelUrl reads the code (sent on stdin) and the question.
 */
function searchArgs({ question, lang, license, limit, sources, engine, cursor, stuck, modelUrl, model, modelTimeout }) {
  const args = ['search', '--json', '--limit', String(limit || 30), '--license', license || 'any'];
  if (lang && lang !== 'plaintext') {
    args.push('--lang', lang);
  }
  args.push('--sources', sources);
  if (engine) {
    args.push('--engine', engine);
  }
  if (cursor) {
    // The file's text goes to zaxis on stdin; it reads the libraries and the
    // function around the cursor from it, and nothing leaves the computer.
    args.push('--context', '-', '--cursor', String(cursor));
  }
  if (stuck) {
    args.push('--stuck');
    if (modelUrl) args.push('--model-url', modelUrl);
    if (model) args.push('--model', model);
    if (modelTimeout > 0) args.push('--model-timeout', `${modelTimeout}s`);
  }
  args.push('--', question);
  return args;
}

/** Arguments that load the local model and say whether it answers. */
function checkModelArgs({ modelUrl, model }) {
  const args = ['check-model', '--json'];
  if (modelUrl) args.push('--model-url', modelUrl);
  if (model) args.push('--model', model);
  return args;
}

/** What `zaxis check-model --json` printed, as { ok, ms, error }. */
function parseCheck(stdout, stderr) {
  try {
    const data = JSON.parse(stdout);
    if (data && typeof data === 'object') return { ok: Boolean(data.ok), ms: data.ms || 0, error: data.error || '' };
  } catch (_) {
    // fall through
  }
  return { ok: false, ms: 0, error: String(stderr || '').trim() || 'zaxis check-model printed nothing' };
}

/**
 * What the picker header says in "I'm stuck here" mode. The model's words
 * are labelled as the model's; they never go into the code.
 */
function stuckView(report, modelName, check) {
  const name = (report && report.model) || modelName || 'local model';
  const view = { label: `Local model · ${name}`, summary: '', constraints: '', fallback: '', detail: '' };
  if (!report) {
    if (check && check.error) view.fallback = check.error;
    else if (check && check.ok) view.summary = 'Ready. Say which step you’re stuck on.';
    else view.summary = 'Loading the model…';
    return view;
  }
  view.summary = report.summary || '';
  view.constraints = (report.constraints || []).join(' · ');
  view.fallback = report.fallback || '';
  const lines = [`Searched: ${(report.searched || []).join(' | ')}`];
  for (const d of report.dropped || []) lines.push(`Kept on this computer: “${d.phrasing}” (${d.reason})`);
  view.detail = lines.join('\n');
  return view;
}

/** Parse what zaxis printed. It prints JSON even when every source failed. */
function parseResult(stdout) {
  try {
    const data = JSON.parse(stdout);
    if (data && typeof data === 'object') {
      return { snippets: data.snippets || [], errors: data.errors || [], context: data.context || null, stuck: data.stuck || null };
    }
  } catch (_) {
    // fall through
  }
  return null;
}

// Line comments by VS Code language id, for the credit line.
const LINE_COMMENTS = {
  '#': ['python', 'ruby', 'perl', 'r', 'shellscript', 'powershell', 'yaml', 'toml', 'dockerfile',
    'makefile', 'coffeescript', 'julia', 'elixir', 'nim', 'crystal', 'cmake', 'graphql', 'nix',
    'gdscript', 'tcl', 'dotenv', 'properties', 'raku'],
  '//': ['javascript', 'typescript', 'javascriptreact', 'typescriptreact', 'java', 'c', 'cpp',
    'csharp', 'go', 'rust', 'swift', 'kotlin', 'scala', 'dart', 'php', 'groovy', 'fsharp',
    'objective-c', 'objective-cpp', 'zig', 'odin', 'jsonc', 'less', 'scss', 'solidity', 'v',
    'glsl', 'hlsl', 'proto', 'cuda-cpp', 'vala', 'haxe', 'gleam'],
  '--': ['lua', 'sql', 'haskell', 'elm', 'ada', 'purescript', 'plsql'],
  ';': ['clojure', 'lisp', 'scheme', 'racket', 'ini', 'commonlisp', 'fennel'],
  '%': ['erlang', 'latex', 'tex', 'matlab', 'prolog'],
  '"': ['vim'],
  "'": ['vb'],
  'REM': ['bat'],
};
const BLOCK_COMMENTS = {
  html: ['<!--', '-->'],
  xml: ['<!--', '-->'],
  markdown: ['<!--', '-->'],
  svg: ['<!--', '-->'],
  vue: ['<!--', '-->'],
  svelte: ['<!--', '-->'],
  css: ['/*', '*/'],
  ocaml: ['(*', '*)'],
};
const lineFor = {};
for (const [mark, ids] of Object.entries(LINE_COMMENTS)) {
  for (const id of ids) {
    lineFor[id] = mark;
  }
}

/**
 * The text as a one-line comment in this language, or null when the
 * language isn't known here (the extension then asks VS Code to comment it).
 */
function commentLine(languageId, text) {
  if (lineFor[languageId]) {
    return `${lineFor[languageId]} ${text}`;
  }
  const block = BLOCK_COMMENTS[languageId];
  return block ? `${block[0]} ${text} ${block[1]}` : null;
}

/**
 * Whether inserted code gets a credit comment. "auto" adds one only when
 * the license asks for credit: not for public-domain or permissive code.
 */
function wantsCredit(mode, snippet) {
  if (mode === 'never') {
    return false;
  }
  if (mode === 'always') {
    return true;
  }
  return snippet.credit_required !== false;
}

/** Lines indented to match the cursor line; blank lines stay empty. */
function indentLines(lines, indent) {
  return lines.map((l) => (l === '' ? '' : indent + l));
}

function splitLines(code) {
  return String(code || '').split(/\r?\n/);
}

function count(n) {
  if (n >= 1000000) return (n / 1000000).toFixed(1).replace(/\.0$/, '') + 'M';
  if (n >= 1000) return (n / 1000).toFixed(1).replace(/\.0$/, '') + 'k';
  return String(n);
}

function licenseLabel(s) {
  const l = s.license || {};
  if (l.spdx) return l.spdx;
  if (l.kind === 'unknown' || !l.name) return 'license unknown';
  return l.name;
}

function sourceLabel(s) {
  switch (s.source) {
    case 'stackoverflow':
      return 'Stack Overflow';
    case 'github':
      return 'GitHub';
    default:
      try {
        return new URL(s.url).hostname.replace(/^www\./, '');
      } catch (_) {
        return s.source || 'web';
      }
  }
}

function votesLabel(s) {
  if (s.source === 'stackoverflow') return `▲${count(s.votes || 0)}${s.accepted ? ' ✓' : ''}`;
  if (s.source === 'github') return `★${count(s.votes || 0)}`;
  return '';
}

/** A short line saying what zaxis took from the code, or ''. */
function contextLine(ctx) {
  if (!ctx) return '';
  const parts = [];
  if (ctx.focus) parts.push(`uses ${ctx.focus}`);
  if (ctx.function) parts.push(`in ${ctx.function}()`);
  return parts.length ? `Fitted to your code: ${parts.join(', ')}` : '';
}

/** What one result looks like in the picker. */
/** The code to insert or copy: a console session comes without its prompts. */
function pasteCode(s) {
  return s.paste || s.code;
}

function view(s) {
  const code = pasteCode(s);
  const first = splitLines(code).find((l) => l.trim() !== '') || '';
  const kind = (s.license && s.license.kind) || 'unknown';
  return {
    id: s.id,
    title: s.title || s.url,
    code,
    console: Boolean(s.paste),
    textBefore: s.text_before || '',
    textAfter: s.text_after || '',
    url: s.url,
    author: s.author || '',
    license: licenseLabel(s),
    kind,
    kindName: kind.replace(/-/g, ' '),
    votes: votesLabel(s),
    source: sourceLabel(s),
    firstLine: first.trim(),
    block: s.parts > 1 ? `block ${s.part} of ${s.parts}` : '',
    creditRequired: s.credit_required !== false,
  };
}

module.exports = {
  LICENSE_CYCLE,
  pasteCode,
  nextLicense,
  findBinary,
  searchArgs,
  checkModelArgs,
  parseCheck,
  stuckView,
  parseResult,
  commentLine,
  wantsCredit,
  indentLines,
  splitLines,
  count,
  licenseLabel,
  sourceLabel,
  votesLabel,
  view,
  contextLine,
};
