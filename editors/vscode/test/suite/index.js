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
