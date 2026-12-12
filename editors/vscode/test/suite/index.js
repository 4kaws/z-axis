'use strict';
// Runs inside a real VS Code window (see ../run-vscode.js). It drives the
// picker panel the way a person does, using the real zaxis core and the
// network: ask, wait for the panel to draw the results, insert, read the file.

const vscode = require('vscode');
const fs = require('fs');

const lines = [];
let failures = 0;
function check(cond, msg) {
  lines.push(`${cond ? 'ok   ' : 'FAIL '} ${msg}`);
  if (!cond) failures++;
}

async function waitFor(what, fn, ms = 30000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    const v = await fn();
    if (v) return v;
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`timed out waiting for ${what}`);
}

/** Open a Python file, put the cursor somewhere, ask, and wait for the panel. */
async function ask(question, content, line, character) {
  const doc = await vscode.workspace.openTextDocument({ language: 'python', content });
  const editor = await vscode.window.showTextDocument(doc, vscode.ViewColumn.One);
  editor.selection = new vscode.Selection(line, character, line, character);
  const picker = await vscode.commands.executeCommand('zaxis.search', { question });
  await picker.done;
  const count = () => Object.values(picker.groups).reduce((n, g) => n + g.snippets.length, 0);
  await waitFor('the panel to draw the results', () => picker.rendered && picker.rendered.count === count() && count() > 0);
  return { doc, picker };
}

function snippets(picker, source) {
  return Object.values(picker.groups).flatMap((g) => g.snippets).filter((s) => !source || s.source === source);
}

async function tests() {
  const pkg = require('../../package.json');
  const ext = vscode.extensions.getExtension(`${pkg.publisher}.${pkg.name}`);
  check(Boolean(ext), 'the extension is installed in this window');
  if (process.env.ZAXIS_TEST_INSTALLED) {
    // Testing a .vsix: the installed copy, with its own zaxis program.
    const exe = process.platform === 'win32' ? 'zaxis.exe' : 'zaxis';
    const own = require('path').join(ext.extensionPath, 'bin', exe);
    check(!ext.extensionPath.toLowerCase().includes('editors'), `installed from the .vsix: ${ext.extensionPath}`);
    check(fs.existsSync(own), `it carries its own zaxis: ${own}`);
  }
  await ext.activate();
  const commands = await vscode.commands.getCommands(true);
  check(commands.includes('zaxis.search') && commands.includes('zaxis.setKey'), 'both commands are registered');
  const cfg = vscode.workspace.getConfiguration('zaxis');
  check(cfg.get('webSearch') === 'duckduckgo' && cfg.get('credit') === 'auto' && cfg.get('useContext') === true,
    'defaults: DuckDuckGo web search (no AI), credit auto, fit to your code');

  // 1. Ask: results from Stack Overflow and the web, drawn in a panel beside the file.
  const { doc, picker } = await ask('bubble sort', 'def sort_scores(xs):\n    \n', 1, 4);
  const so = snippets(picker, 'stackoverflow');
  const web = snippets(picker, 'web');
  const errors = Object.values(picker.groups).flatMap((g) => g.errors).map((e) => `${e.source}: ${e.error}`);
  check(so.length > 0, `Stack Overflow results: ${so.length}`);
  check(web.length > 0, `web results without any AI: ${web.length}${errors.length ? ' (errors: ' + errors.join(' | ') + ')' : ''}`);
  check(picker.panel.viewColumn !== vscode.ViewColumn.One, 'the panel opens beside the file, not over it');
  check(picker.panel.title === 'Z-Axis: bubble sort', `panel title: ${picker.panel.title}`);
  check(picker.rendered.selected === (so[0] && so[0].id), 'the panel selects the first result');
  const otherLang = [...so, ...web].filter((s) => /#include|System\.out|console\.log|public static void/.test(s.code));
  check(otherLang.length === 0, `only Python code: ${otherLang.length} blocks in other languages`);
  check(picker.codeContext && picker.codeContext.function === 'sort_scores', `context from the file: ${JSON.stringify(picker.codeContext)}`);
  check(picker.rendered.context === 'Fitted to your code: in sort_scores()', `the panel says so: “${picker.rendered.context}”`);
  lines.push(`      first: ${so[0] && so[0].title}`);
  if (web[0]) lines.push(`      first web: ${web[0].title} (${web[0].url})`);

  // 2. Enter inserts at the cursor line's indent, with credit for CC BY-SA.
  const pick = so[0];
  await picker.handle({ type: 'insert', id: pick.id });
  check(picker.disposed, 'inserting closes the panel');
  await waitFor('the insert', () => doc.getText().split('\n').length > 3);
  const out = doc.getText().split('\n');
  check(out[1] === '    # ' + pick.attribution, `CC BY-SA code gets a credit comment: ${out[1]}`);
  check(out[2] === '    ' + pick.code.split('\n')[0], `code starts on the next line, indented: ${out[2]}`);

  // 3. Free-to-use code goes in without a comment.
  const second = await ask('bubble sort', '', 0, 0);
  const free = snippets(second.picker)[0];
  free.credit_required = false;
  free.license = { spdx: 'MIT', kind: 'permissive' };
  await second.picker.handle({ type: 'insert', id: free.id });
  await waitFor('the insert', () => second.doc.getText().length > 0);
  const first = second.doc.getText().split(/\r?\n/)[0];
  check(first === free.code.split(/\r?\n/)[0], `MIT code goes in without a credit comment: ${first}`);

  // 3b. A Python console session goes in without its prompts, and the
  // author's words show in the preview but never go into the file.
  const rev = await ask('reverse a list', '', 0, 0);
  const session = snippets(rev.picker).find((s) => s.paste);
  check(Boolean(session), `a console session among the results: ${session && session.title}`);
  check(snippets(rev.picker).some((s) => s.text_before || s.text_after), 'results carry the author\'s words around the code');
  if (session) {
    await rev.picker.handle({ type: 'insert', id: session.id });
    await waitFor('the insert', () => rev.doc.getText().length > 0);
    const text = rev.doc.getText();
    check(!/^>>>|^\.\.\. /m.test(text), `inserted without >>> prompts: ${JSON.stringify(text.slice(0, 120))}`);
    check(!session.text_before || !text.includes(session.text_before), 'the author\'s words are not inserted');
  } else {
    await rev.picker.handle({ type: 'close' });
  }

  // 4. The license filter searches again; Esc closes.
  const third = await ask('bubble sort', '', 0, 0);
  const before = third.picker.searchId;
  await third.picker.handle({ type: 'license', value: 'permissive' });
  check(third.picker.license === 'permissive' && third.picker.searchId === before + 1, 'changing the license filter searches again');
  await third.picker.handle({ type: 'close' });
  check(third.picker.disposed, 'Esc closes the panel');

  // 5. In a pandas file, "remove duplicates" means DataFrame rows.
  const pandas = 'import pandas as pd\n\ndef load_orders(path):\n    df = pd.read_csv(path)\n    df["date"] = pd.to_datetime(df["date"])\n    \n    return df\n';
  const fourth = await ask('remove duplicates', pandas, 5, 4);
  check(fourth.picker.codeContext && fourth.picker.codeContext.focus === 'pandas', `reads pandas from the imports: ${JSON.stringify(fourth.picker.codeContext)}`);
  const top = snippets(fourth.picker, 'stackoverflow')[0];
  check(top && /pandas|dataframe|df\./i.test(top.title + top.code), `first answer is about pandas: ${top && top.title}`);
  check(fourth.picker.rendered.context === 'Fitted to your code: uses pandas, in load_orders()', `the panel says so: “${fourth.picker.rendered.context}”`);
  await fourth.picker.handle({ type: 'close' });

  await stuckTests(cfg);
}

/**
 * A stand-in for Ollama's OpenAI-compatible API: it reads the situation,
 * then picks the second result with a note that tries to look like code.
 */
function fakeModel() {
  const http = require('http');
  const seen = [];
  const plan = {
    summary: 'recursive fib(n) without a cache; asks how to make it fast',
    queries: ['python memoize recursive function', 'acme ledger fib'],
    constraints: ['keep it recursive'],
  };
  const NOTE = "print('model text') # keeps your recursion";
  const server = http.createServer((req, res) => {
    let body = '';
    req.on('data', (c) => { body += c; });
    req.on('end', () => {
      const r = JSON.parse(body || '{}');
      const step = (r.response_format && r.response_format.json_schema && r.response_format.json_schema.name) || 'ping';
      seen.push({ step, prompt: (r.messages || []).map((m) => m.content).join('\n') });
      // Ranking: only the second result helps, so it goes first even after
      // zaxis fuses the model's order with the searches' (a mere swap of the
      // first two would be a tie, and the searches' order would stay).
      const content = step === 'situation' ? JSON.stringify(plan)
        : step === 'ranking' ? JSON.stringify({ order: [1], why: [NOTE] }) : 'OK';
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({ choices: [{ message: { role: 'assistant', content }, finish_reason: 'stop' }] }));
    });
  });
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve({ server, seen, plan, NOTE, port: server.address().port })));
}

async function stuckTests(cfg) {
  check(cfg.get('localModel.enabled') === false, 'the local model is off by default');
  const commands = await vscode.commands.getCommands(true);
  check(commands.includes('zaxis.stuck'), '“I\'m stuck here…” is registered');

  const fake = await fakeModel();
  const G = vscode.ConfigurationTarget.Global;
  await cfg.update('localModel.enabled', true, G);
  await cfg.update('localModel.url', `http://127.0.0.1:${fake.port}/v1`, G);
  await cfg.update('localModel.name', 'fake-coder', G);
  await cfg.update('webSearch', 'off', G); // the model is fake; Stack Overflow is enough to rank
  try {
    const code = '# far away: ACME_SECRET_TOKEN\n' + '\n'.repeat(200)
      + 'import sys\n\ndef fib(n):\n    if n < 2:\n        return n\n    return fib(n - 1) + fib(n - 2)\n';
    const doc = await vscode.workspace.openTextDocument({ language: 'python', content: code });
    const editor = await vscode.window.showTextDocument(doc, vscode.ViewColumn.One);
    editor.selection = new vscode.Selection(206, 4, 206, 4);
    const picker = await vscode.commands.executeCommand('zaxis.stuck', { question: "I'm stuck making my fibonacci fast" });
    await picker.done;
    const count = () => Object.values(picker.groups).reduce((n, g) => n + g.snippets.length, 0);
    await waitFor('the stuck results', () => picker.rendered && picker.rendered.count === count() && count() > 1);

    const situation = fake.seen.find((s) => s.step === 'situation');
    check(picker.mode === 'stuck' && Boolean(picker.stuckReport), `stuck mode with a report: ${JSON.stringify(picker.stuckReport && picker.stuckReport.timings)}`);
    check(situation && /def fib\(n\)/.test(situation.prompt), 'the model read the function at the cursor');
    check(situation && !situation.prompt.includes('ACME_SECRET_TOKEN'), 'the model was not sent code far from the cursor');
    check(fake.seen.some((s) => s.step === 'ranking'), 'the model ranked the results');
    const rep = picker.stuckReport;
    check(rep.searched.includes('python memoize recursive function') && !rep.searched.includes('acme ledger fib'),
      `searched ${JSON.stringify(rep.searched)}; kept on this computer ${JSON.stringify(rep.dropped)}`);
    check(picker.rendered.context.includes(fake.plan.summary) && picker.rendered.context.includes('Local model · fake-coder'),
      `the header shows the model's summary as the model's: “${picker.rendered.context}”`);
    const shown = snippets(picker);
    check(picker.rendered.note === fake.NOTE && rep.notes[shown[0].id] === fake.NOTE, `the first result carries the model's note: “${picker.rendered.note}”`);

    // Insert the result the model put first: its code and credit go in, the note doesn't.
    const top = shown[0];
    await picker.handle({ type: 'insert', id: top.id });
    await waitFor('the insert', () => doc.getText().length > code.length);
    const text = doc.getText();
    check(text.includes((top.paste || top.code).split('\n')[0]) && text.includes(top.attribution), 'the code and its credit line went in');
    check(!text.includes('model text') && !text.includes(fake.plan.summary), 'nothing the model wrote went into the file');

    // No model running: the usual results, and the header says why.
    await cfg.update('localModel.url', 'http://127.0.0.1:9/v1', G);
    const again = await vscode.commands.executeCommand('zaxis.stuck', { question: 'make fib fast' });
    await again.done;
    await waitFor('the fallback', () => again.rendered && again.stuckReport && again.rendered.count > 0);
    check(/couldn't help/.test(again.stuckReport.fallback) && again.rendered.context.includes("couldn't help"),
      `without a model: the usual results, and the header says so: “${again.stuckReport.fallback}”`);
    await again.handle({ type: 'close' });

    // The plain search is untouched: no model, no stuck report.
    const before = fake.seen.length;
    const plain = await ask('bubble sort', '', 0, 0);
    check(plain.picker.mode === 'search' && !plain.picker.stuckReport && fake.seen.length === before, 'the plain search never asks the model');
    await plain.picker.handle({ type: 'close' });
  } finally {
    fake.server.close();
    for (const k of ['localModel.enabled', 'localModel.url', 'localModel.name', 'webSearch']) await cfg.update(k, undefined, G);
  }
}

exports.run = async function run() {
  try {
    await tests();
  } catch (e) {
    failures++;
    lines.push(`FAIL  ${e && e.stack ? e.stack : e}`);
  } finally {
    lines.push(failures ? `${failures} failed` : 'all VS Code tests passed');
    if (process.env.ZAXIS_TEST_OUT) fs.writeFileSync(process.env.ZAXIS_TEST_OUT, lines.join('\n') + '\n');
    console.log(lines.join('\n'));
  }
  if (failures) throw new Error(`${failures} VS Code test(s) failed`);
};
