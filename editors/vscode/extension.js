'use strict';
// Z-Axis for VS Code: ask a coding question, pick from code people published
// on the web, see its source and license, and insert it. Nothing here
// generates code: the zaxis core finds it, and this file only shows it.

const vscode = require('vscode');
const cp = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const core = require('./lib/core');

// Keys live in VS Code's secret storage and are handed only to zaxis, as
// the environment variables it reads.
const SECRETS = [
  {
    key: 'github', env: 'GITHUB_TOKEN', label: 'GitHub token',
    detail: 'Also search code on GitHub. A token with no extra permissions is enough (github.com/settings/tokens).',
  },
  {
    key: 'stackexchange', env: 'ZAXIS_STACKEXCHANGE_KEY', label: 'Stack Exchange app key',
    detail: 'Optional: 10,000 Stack Overflow requests a day instead of 300 (stackapps.com/apps/oauth/register).',
  },
  {
    key: 'brave', env: 'ZAXIS_BRAVE_KEY', label: 'Brave Search API key',
    detail: 'Only for the "brave" web search engine (brave.com/search/api).',
  },
  {
    key: 'anthropic', env: 'ANTHROPIC_API_KEY', label: 'Anthropic API key',
    detail: 'Only for the optional "claude" web search, where an AI model picks the pages (paid, console.anthropic.com).',
  },
];

let picker = null; // the open picker, if any

function activate(context) {
  context.subscriptions.push(
    vscode.commands.registerCommand('zaxis.search', (arg) => search(context, arg)),
    vscode.commands.registerCommand('zaxis.stuck', (arg) => stuck(context, arg)),
    vscode.commands.registerCommand('zaxis.setKey', () => setKey(context)),
    { dispose: () => picker && picker.close() },
  );
  // For the extension's own tests.
  return {
    get picker() {
      return picker;
    },
  };
}

function deactivate() {
  if (picker) picker.close();
}

/** Open the picker beside the editor; ask right away when a question is given or selected. */
function search(context, arg, mode = 'search') {
  const editor = usable(vscode.window.activeTextEditor) || (picker && picker.target) || null;
  let question = arg && typeof arg.question === 'string' ? arg.question.trim() : '';
  if (!question && editor && !editor.selection.isEmpty) {
    const sel = editor.document.getText(editor.selection).trim();
    if (sel && !sel.includes('\n')) question = sel;
  }
  if (!picker || picker.disposed) picker = new Picker(context, editor);
  else if (editor) picker.target = editor;
  picker.setMode(mode);
  picker.show(question);
  return picker;
}

const HOW_STUCK_WORKS = 'https://github.com/4kaws/z-axis#im-stuck-here-optional-local-ai';

/**
 * "I'm stuck here": the same picker, but a model on this computer reads the
 * code around the cursor and the question, and puts the snippets that fit
 * first. It's off until you turn it on.
 */
async function stuck(context, arg) {
  if (!settings().get('localModel.enabled', false)) {
    const on = 'Turn it on';
    const how = 'How it works';
    const pick = await vscode.window.showInformationMessage(
      '“I\'m stuck here” uses an AI model running on your own computer (Ollama, LM Studio or llama.cpp) to read the '
      + 'code around the cursor and pick the snippets that fit it. Your code goes only to that model, and it never writes code.',
      on, how,
    );
    if (pick === how) vscode.env.openExternal(vscode.Uri.parse(HOW_STUCK_WORKS));
    if (pick !== on) return null;
    await settings().update('localModel.enabled', true, vscode.ConfigurationTarget.Global);
  }
  return search(context, arg, 'stuck');
}

/** An editor code can be inserted into (not an output pane or the like). */
function usable(editor) {
  if (!editor) return null;
  return ['file', 'untitled', 'vscode-remote', 'vscode-userdata'].includes(editor.document.uri.scheme) ? editor : null;
}

class Picker {
  constructor(context, target) {
    this.context = context;
    this.target = target; // where Enter inserts: the editor you came from, or the last one you clicked
    this.question = '';
    this.license = settings().get('license', 'any');
    this.groups = {};
    this.children = new Set();
    this.run = 0;
    this.searchId = 0;
    this.ready = false;
    this.disposed = false;
    this.done = Promise.resolve();
    this.mode = 'search'; // or 'stuck': the local model reads the code and reorders
    this.stuckReport = null; // what the local model said about the last search
    this.modelCheck = null; // { ok, ms, error } once the warm-up answered
    this.warming = null;

    const media = vscode.Uri.joinPath(context.extensionUri, 'media');
    this.panel = vscode.window.createWebviewPanel(
      'zaxis.picker',
      'Z-Axis',
      { viewColumn: target ? vscode.ViewColumn.Beside : vscode.ViewColumn.Active, preserveFocus: false },
      { enableScripts: true, retainContextWhenHidden: true, localResourceRoots: [media] },
    );
    this.panel.webview.html = pageHtml(this.panel.webview, media);
    this.subscriptions = [
      this.panel.webview.onDidReceiveMessage((m) => this.handle(m)),
      this.panel.onDidDispose(() => this.dispose()),
      vscode.window.onDidChangeActiveTextEditor((e) => {
        if (usable(e)) this.target = e;
      }),
    ];
  }

  get lang() {
    return this.target ? this.target.document.languageId : '';
  }

  /** Switch between the plain search and "I'm stuck here". */
  setMode(mode) {
    if (mode === this.mode) {
      // Again: the server may have started since, or unloaded an idle model.
      const stale = !this.modelCheck || !this.modelCheck.ok || Date.now() - this.modelCheckAt > 4 * 60 * 1000;
      if (mode === 'stuck' && stale) this.warmUp();
      return;
    }
    this.mode = mode;
    this.run++;
    for (const child of this.children) child.kill();
    this.children.clear();
    this.groups = {};
    this.stuckReport = null;
    this.question = '';
    this.searchId++;
    if (mode === 'stuck') this.warmUp();
    this.post();
  }

  /**
   * Load the local model while the question is typed: the first load from
   * disk can take a while. Its answer also says early when the model is
   * missing or the server isn't running.
   */
  warmUp() {
    if (this.warming) return;
    const cfg = settings();
    this.modelCheck = null;
    const bin = this.binary(cfg);
    const args = core.checkModelArgs({ modelUrl: cfg.get('localModel.url', ''), model: cfg.get('localModel.name', '') });
    this.warming = cp.execFile(bin, args, { windowsHide: true, timeout: 180000 }, (err, stdout, stderr) => {
      this.warming = null;
      if (this.disposed) return;
      this.modelCheck = core.parseCheck(stdout, stderr || (err && err.code === 'ENOENT' ? `Couldn't run “${bin}”.` : ''));
      this.modelCheckAt = Date.now();
      this.post();
    });
  }

  show(question) {
    this.panel.reveal(undefined, false);
    if (question) {
      this.question = question;
      this.load();
    } else {
      this.panel.webview.postMessage({ type: 'focus' });
    }
  }

  async handle(m) {
    switch (m.type) {
      case 'ready':
        this.ready = true;
        this.post();
        if (!this.question) this.panel.webview.postMessage({ type: 'focus' });
        break;
      case 'search':
        if (typeof m.question === 'string' && m.question.trim()) {
          this.question = m.question.trim();
          await this.load();
        }
        break;
      case 'license':
        this.license = m.value || core.nextLicense(this.license);
        await this.load();
        break;
      case 'insert': {
        const s = this.find(m.id);
        if (!s) break;
        const target = this.target;
        this.close();
        await insert(target, s, settings().get('credit', 'auto'));
        break;
      }
      case 'copy': {
        const s = this.find(m.id);
        if (!s) break;
        await vscode.env.clipboard.writeText(core.pasteCode(s));
        const note = s.credit_required === false
          ? `Copied (${core.licenseLabel(s)}: free to use).`
          : `Copied. Please credit it: ${s.attribution || s.url}`;
        vscode.window.setStatusBarMessage(`Z-Axis: ${note}`, 6000);
        break;
      }
      case 'open': {
        const s = this.find(m.id);
        // Only web pages: a result never needs a file:// or command: link opened.
        if (s && /^https?:\/\//i.test(s.url || '')) vscode.env.openExternal(vscode.Uri.parse(s.url));
        break;
      }
      case 'close':
        this.close();
        break;
      case 'rendered':
        this.rendered = m; // what the page drew; the tests read this
        break;
      default:
        break;
    }
  }

  find(id) {
    for (const g of Object.values(this.groups)) {
      const s = g.snippets.find((x) => x.id === id);
      if (s) return s;
    }
    return null;
  }

  /** Run the searches: Stack Overflow (and GitHub) in one, the web alongside. */
  load() {
    const run = ++this.run;
    this.searchId++;
    for (const child of this.children) child.kill();
    this.children.clear();
    this.panel.title = this.mode === 'stuck' ? `Z-Axis (stuck): ${this.question}` : `Z-Axis: ${this.question}`;
    this.done = this.search(run);
    return this.done;
  }

  async search(run) {
    const cfg = settings();
    const env = await this.environment(cfg);
    if (run !== this.run || this.disposed) return;
    const hasGitHub = Boolean(env.GITHUB_TOKEN || env.ZAXIS_GITHUB_TOKEN);
    const engine = cfg.get('webSearch', 'duckduckgo');
    const stuckMode = this.mode === 'stuck';
    let runs;
    if (stuckMode) {
      // One run over every source, so the model ranks all the results together.
      const sources = ['stackoverflow'];
      if (hasGitHub) sources.push('github');
      if (engine && engine !== 'off') sources.push('web');
      runs = [{ name: 'stuck', sources: sources.join(','), engine: engine !== 'off' ? engine : '' }];
    } else {
      runs = [{ name: 'main', sources: hasGitHub ? 'stackoverflow,github' : 'stackoverflow' }];
      if (engine && engine !== 'off') runs.push({ name: 'web', sources: 'web', engine });
    }
    this.groups = {};
    this.stuckReport = null;
    for (const r of runs) this.groups[r.name] = { loading: true, snippets: [], errors: [] };
    this.post();

    const lang = this.lang;
    // The file you're in, so zaxis can fit the search to it: the libraries
    // used near the cursor and the function you're in. It stays local; in
    // "I'm stuck here" it also goes to the model on this computer, which is
    // what that command is for.
    let code = null;
    let cursor = 0;
    if ((stuckMode || cfg.get('useContext', true)) && this.target && !this.target.document.isClosed) {
      code = this.target.document.getText().slice(0, 2 << 20);
      cursor = this.target.selection.active.line + 1;
    }
    this.codeContext = null;
    await Promise.all(runs.map(async (r) => {
      const args = core.searchArgs({
        question: this.question,
        lang,
        license: this.license,
        limit: cfg.get('limit', 30),
        sources: r.sources,
        engine: r.engine,
        cursor,
        stuck: stuckMode,
        modelUrl: cfg.get('localModel.url', ''),
        model: cfg.get('localModel.name', ''),
        modelTimeout: cfg.get('localModel.timeout', 20),
      });
      const res = await this.exec(cfg, args, env, code);
      if (run !== this.run || this.disposed) return;
      this.groups[r.name] = { loading: false, ...res };
      if (res.context) this.codeContext = res.context;
      if (res.stuck) this.stuckReport = res.stuck;
      this.post();
    }));
  }

  async environment(cfg) {
    const env = { ...process.env };
    delete env.ZAXIS_WEB; // the extension says which sources to use
    for (const s of SECRETS) {
      const v = await this.context.secrets.get(s.key);
      if (v) env[s.env] = v;
    }
    const searx = cfg.get('searxngUrl', '');
    if (searx) env.ZAXIS_SEARXNG_URL = searx;
    return env;
  }

  binary(cfg) {
    return core.findBinary({
      setting: cfg.get('path', ''),
      extensionPath: this.context.extensionPath,
      platform: process.platform,
      exists: (p) => fs.existsSync(p),
    });
  }

  exec(cfg, args, env, input) {
    const bin = this.binary(cfg);
    return new Promise((resolve) => {
      const child = cp.execFile(bin, args, { env, maxBuffer: 32 << 20, windowsHide: true, timeout: 120000 },
        (err, stdout, stderr) => {
          this.children.delete(child);
          const parsed = core.parseResult(stdout);
          if (parsed) return resolve(parsed);
          let msg = String(stderr || '').trim() || (err && err.message) || 'zaxis printed nothing';
          if (err && err.code === 'ENOENT') {
            msg = `Couldn't run “${bin}”. Build zaxis (go build -o bin/zaxis.exe ./cmd/zaxis) or set the zaxis.path setting.`;
          }
          resolve({ snippets: [], errors: [{ source: 'zaxis', error: msg }], context: null, stuck: null });
        });
      if (child.stdin) {
        child.stdin.on('error', () => {}); // zaxis may exit before reading it all
        child.stdin.end(input || '');
      }
      this.children.add(child);
    });
  }

  /** Send everything the page shows. */
  post() {
    if (!this.ready || this.disposed) return;
    const cfg = settings();
    const notes = (this.stuckReport && this.stuckReport.notes) || {};
    const groups = {};
    for (const [name, g] of Object.entries(this.groups)) {
      // The model's note travels next to the result, never inside its code.
      const items = g.snippets.map((s) => ({ ...core.view(s), note: notes[s.id] || '' }));
      groups[name] = { loading: g.loading, items, errors: g.errors };
    }
    this.panel.webview.postMessage({
      type: 'state',
      searchId: this.searchId,
      mode: this.mode,
      question: this.question,
      lang: this.lang,
      license: this.license,
      credit: cfg.get('credit', 'auto'),
      context: core.contextLine(this.codeContext),
      stuck: this.mode === 'stuck' ? core.stuckView(this.stuckReport, cfg.get('localModel.name', ''), this.modelCheck) : null,
      groups,
    });
  }

  close() {
    if (!this.disposed) this.panel.dispose();
  }

  dispose() {
    if (this.disposed) return;
    this.disposed = true;
    for (const child of this.children) child.kill();
    this.children.clear();
    if (this.warming) this.warming.kill();
    for (const s of this.subscriptions) s.dispose();
    if (picker === this) picker = null;
  }
}

function settings() {
  return vscode.workspace.getConfiguration('zaxis');
}

function pageHtml(webview, media) {
  const nonce = crypto.randomBytes(16).toString('base64');
  const uri = (f) => webview.asWebviewUri(vscode.Uri.joinPath(media, f));
  const licenses = ['any', 'permissive', 'known', 'public-domain', 'share-alike', 'copyleft']
    .map((l) => `<option value="${l}">${l === 'any' ? 'any license' : l}</option>`).join('');
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${webview.cspSource}; script-src 'nonce-${nonce}';">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<link rel="stylesheet" href="${uri('picker.css')}">
<title>Z-Axis</title>
</head>
<body>
<header>
  <input id="q" type="text" placeholder="Ask a coding question and press Enter" spellcheck="false" aria-label="Question">
  <span id="lang" class="lang"></span>
  <select id="license" title="Which licenses to show">${licenses}</select>
</header>
<div id="ctx" class="ctx" title="zaxis read this from the file you're in. Your code stays on your computer."></div>
<main>
  <div id="list" tabindex="0" role="listbox" aria-label="Results"></div>
  <section id="preview" aria-live="polite"></section>
</main>
<footer><b>↑↓</b> move · <b>Enter</b> insert · <b>C</b> copy · <b>O</b> open page · <b>L</b> license · <b>/</b> new question · <b>Esc</b> close</footer>
<script nonce="${nonce}" src="${uri('picker.js')}"></script>
</body>
</html>`;
}

/**
 * Insert the snippet below the cursor line (or in place of it when it's
 * blank), at the cursor line's indentation, with a credit comment when the
 * credit setting says so.
 */
async function insert(target, snippet, creditMode) {
  if (!target || target.document.isClosed) {
    await vscode.env.clipboard.writeText(core.pasteCode(snippet));
    vscode.window.showInformationMessage('Z-Axis: no editor to insert into, so the code was copied.');
    return;
  }
  const editor = await vscode.window.showTextDocument(target.document, target.viewColumn);
  const doc = editor.document;
  const line = doc.lineAt(editor.selection.active.line);
  const indent = line.text.match(/^\s*/)[0];
  const blank = line.isEmptyOrWhitespace;
  const eol = doc.eol === vscode.EndOfLine.CRLF ? '\r\n' : '\n';

  const lines = [];
  const credit = core.wantsCredit(creditMode, snippet);
  const creditText = snippet.attribution || `Source: ${snippet.url}`;
  const comment = credit ? core.commentLine(doc.languageId, creditText) : null;
  if (credit) lines.push(comment || creditText);
  lines.push(...core.splitLines(core.pasteCode(snippet)));
  const text = core.indentLines(lines, indent).join(eol);

  const firstLine = blank ? line.lineNumber : line.lineNumber + 1;
  const ok = await editor.edit((b) => {
    if (blank) b.replace(line.range, text);
    else b.insert(line.range.end, eol + text);
  });
  if (!ok) {
    vscode.window.showErrorMessage('Z-Axis: VS Code refused the edit (is the file read-only?).');
    return;
  }
  if (credit && !comment) {
    // A language this extension doesn't know: let VS Code comment the line.
    const l = doc.lineAt(firstLine);
    editor.selection = new vscode.Selection(l.range.start, l.range.end);
    await vscode.commands.executeCommand('editor.action.addCommentLine');
  }
  const last = doc.lineAt(firstLine + lines.length - 1);
  editor.selection = new vscode.Selection(last.range.end, last.range.end);
  editor.revealRange(new vscode.Range(doc.lineAt(firstLine).range.start, last.range.end));
  const why = credit ? 'with credit' : `${core.licenseLabel(snippet)}, no credit needed`;
  vscode.window.setStatusBarMessage(`Z-Axis: inserted code from ${core.sourceLabel(snippet)} (${why})`, 6000);
}

async function setKey(context) {
  const items = [];
  for (const s of SECRETS) {
    const set = Boolean(await context.secrets.get(s.key));
    items.push({ label: s.label, description: set ? '$(check) saved' : '', detail: s.detail, secret: s });
  }
  const pick = await vscode.window.showQuickPick(items, {
    title: 'Z-Axis: save a key or token',
    placeHolder: "Kept in VS Code's secret storage and passed only to zaxis. None are needed to start.",
  });
  if (!pick) return;
  const value = await vscode.window.showInputBox({
    title: pick.label,
    prompt: 'Paste it here. Leave it empty and press Enter to remove the saved one.',
    password: true,
    ignoreFocusOut: true,
  });
  if (value === undefined) return;
  if (value.trim()) {
    await context.secrets.store(pick.secret.key, value.trim());
    vscode.window.showInformationMessage(`Z-Axis: saved your ${pick.label}.`);
  } else {
    await context.secrets.delete(pick.secret.key);
    vscode.window.showInformationMessage(`Z-Axis: removed your ${pick.label}.`);
  }
}

module.exports = { activate, deactivate };
