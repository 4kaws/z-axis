'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('path');
const core = require('../lib/core');

test('license button cycles any → permissive → known → any', () => {
  assert.equal(core.nextLicense('any'), 'permissive');
  assert.equal(core.nextLicense('permissive'), 'known');
  assert.equal(core.nextLicense('known'), 'any');
  assert.equal(core.nextLicense('share-alike'), 'any');
});

test('finds zaxis: setting, then the extension, then the repository, then PATH', () => {
  const ext = path.join('repo', 'editors', 'vscode');
  const inExt = path.join(ext, 'bin', 'zaxis.exe');
  const inRepo = path.join(ext, '..', '..', 'bin', 'zaxis.exe');
  const find = (setting, present) => core.findBinary({
    setting, extensionPath: ext, platform: 'win32', exists: (p) => present.includes(p),
  });
  assert.equal(find(' C:\tools\zaxis.exe ', [inExt]), 'C:\tools\zaxis.exe');
  assert.equal(find('', [inExt, inRepo]), inExt);
  assert.equal(find('', [inRepo]), inRepo);
  assert.equal(find('', []), 'zaxis');
  assert.equal(core.findBinary({ setting: '', extensionPath: ext, platform: 'linux', exists: () => false }), 'zaxis');
});

test('search arguments put the question last, after --', () => {
  assert.deepEqual(
    core.searchArgs({ question: '-1 to the power', lang: 'python', license: 'any', limit: 30, sources: 'web', engine: 'duckduckgo' }),
    ['search', '--json', '--limit', '30', '--license', 'any', '--lang', 'python', '--sources', 'web', '--engine', 'duckduckgo', '--', '-1 to the power'],
  );
  assert.deepEqual(
    core.searchArgs({ question: 'remove duplicates', lang: 'python', license: 'any', limit: 30, sources: 'stackoverflow', cursor: 12 }).slice(-6),
    ['--context', '-', '--cursor', '12', '--', 'remove duplicates'],
    'the file goes on stdin, with the cursor line',
  );
  const plain = core.searchArgs({ question: 'q', lang: 'plaintext', license: 'permissive', sources: 'stackoverflow' });
  assert.ok(!plain.includes('--context'), 'no context unless asked');
  assert.ok(!plain.includes('--lang'), 'plain text has no language');
  assert.ok(!plain.includes('--engine'));
});

test('parses zaxis output, including a run where every source failed', () => {
  assert.deepEqual(core.parseResult('{"query":"q","snippets":[{"id":"a"}]}'), { snippets: [{ id: 'a' }], errors: [], context: null, stuck: null });
  assert.deepEqual(core.parseResult('{"snippets":null,"errors":[{"source":"web","error":"x"}]}'),
    { snippets: [], errors: [{ source: 'web', error: 'x' }], context: null, stuck: null });
  assert.deepEqual(core.parseResult('{"snippets":[],"context":{"focus":"pandas"}}').context, { focus: 'pandas' });
  assert.equal(core.parseResult('panic: oops'), null);
  assert.equal(core.parseResult(''), null);
});

test('credit comments use the language comment syntax', () => {
  assert.equal(core.commentLine('python', 'Source: x'), '# Source: x');
  assert.equal(core.commentLine('typescriptreact', 'Source: x'), '// Source: x');
  assert.equal(core.commentLine('lua', 'Source: x'), '-- Source: x');
  assert.equal(core.commentLine('html', 'Source: x'), '<!-- Source: x -->');
  assert.equal(core.commentLine('css', 'Source: x'), '/* Source: x */');
  assert.equal(core.commentLine('bat', 'Source: x'), 'REM Source: x');
  assert.equal(core.commentLine('some-new-language', 'Source: x'), null);
});

test('free-to-use code goes in without credit unless asked', () => {
  const mit = { credit_required: false };
  const ccbysa = { credit_required: true };
  const oldCore = {}; // a core from before credit_required: keep the credit
  assert.equal(core.wantsCredit('auto', mit), false);
  assert.equal(core.wantsCredit('auto', ccbysa), true);
  assert.equal(core.wantsCredit('auto', oldCore), true);
  assert.equal(core.wantsCredit(undefined, mit), false);
  assert.equal(core.wantsCredit('always', mit), true);
  assert.equal(core.wantsCredit('never', ccbysa), false);
});

test('inserted lines take the cursor line indent; blank lines stay empty', () => {
  assert.deepEqual(core.indentLines(['def f():', '', '    return 1'], '    '), ['    def f():', '', '        return 1']);
  assert.deepEqual(core.splitLines('a\r\nb\nc'), ['a', 'b', 'c']);
});

test('picker rows', () => {
  const so = {
    id: 'so:1', source: 'stackoverflow', title: 'How do I reverse a list?', code: '\n  xs[::-1]\nmore', url: 'https://stackoverflow.com/a/1',
    author: 'ann', license: { spdx: 'CC-BY-SA-4.0', name: 'CC BY-SA 4.0', kind: 'share-alike' }, votes: 1739, accepted: true,
    part: 2, parts: 3, credit_required: true,
  };
  const v = core.view(so);
  assert.equal(v.license, 'CC-BY-SA-4.0');
  assert.equal(v.kindName, 'share alike');
  assert.equal(v.votes, '▲1.7k ✓');
  assert.equal(v.source, 'Stack Overflow');
  assert.equal(v.firstLine, 'xs[::-1]');
  assert.equal(v.block, 'block 2 of 3');
  assert.equal(v.creditRequired, true);
  assert.equal(v.code, so.code, 'the code is passed on untouched');

  const web = {
    source: 'web', title: 'Reverse Python Lists', code: 'items.reverse()', url: 'https://www.realpython.com/x',
    license: { name: 'Unknown: check the page', kind: 'unknown' }, votes: 0, part: 1, parts: 1,
  };
  assert.equal(core.view(web).license, 'license unknown');
  assert.equal(core.view(web).source, 'realpython.com');
  assert.equal(core.view(web).votes, '');
  assert.equal(core.view(web).block, '');
  assert.equal(core.view({ ...web, source: 'github', votes: 42, license: { spdx: 'MIT', kind: 'permissive' }, credit_required: false }).creditRequired, false);
  assert.equal(core.count(999), '999');
  assert.equal(core.count(1000), '1k');
  assert.equal(core.count(2500000), '2.5M');
});

test('says what it took from the code', () => {
  assert.equal(core.contextLine(null), '');
  assert.equal(core.contextLine({ focus: 'pandas', function: 'load_orders' }), 'Fitted to your code: uses pandas, in load_orders()');
  assert.equal(core.contextLine({ function: 'bubble_sort' }), 'Fitted to your code: in bubble_sort()');
  assert.equal(core.contextLine({ libraries: [] }), '');
});

test('inserts console sessions without their prompts, and shows the words around the code', () => {
  const session = {
    source: 'stackoverflow', title: 'Reverse a list', url: 'https://stackoverflow.com/a/1',
    code: '>>> xs = [1, 2]\n>>> xs[::-1]\n[2, 1]', paste: 'xs = [1, 2]\nxs[::-1]\n# [2, 1]',
    text_before: 'Use a slice with a step of `-1`:', text_after: 'It makes a new list.',
    license: { spdx: 'CC-BY-SA-4.0', kind: 'share-alike' },
  };
  assert.equal(core.pasteCode(session), session.paste);
  const v = core.view(session);
  assert.equal(v.code, session.paste, 'the preview shows what Insert puts in');
  assert.equal(v.console, true);
  assert.equal(v.firstLine, 'xs = [1, 2]');
  assert.equal(v.textBefore, 'Use a slice with a step of `-1`:');
  assert.equal(v.textAfter, 'It makes a new list.');

  const plain = { ...session, paste: undefined, text_before: undefined, text_after: undefined, code: 'xs.reverse()' };
  assert.equal(core.pasteCode(plain), 'xs.reverse()');
  assert.equal(core.view(plain).console, false);
  assert.equal(core.view(plain).textBefore, '');
});

test('"I\'m stuck here" adds the local model to the search, after the context', () => {
  const args = core.searchArgs({
    question: 'make fib fast', lang: 'python', license: 'any', limit: 30, sources: 'stackoverflow,web', engine: 'duckduckgo',
    cursor: 7, stuck: true, modelUrl: 'http://localhost:11434/v1', model: 'gemma3:4b', modelTimeout: 20,
  });
  assert.deepEqual(args.slice(-13), [
    '--context', '-', '--cursor', '7',
    '--stuck', '--model-url', 'http://localhost:11434/v1', '--model', 'gemma3:4b', '--model-timeout', '20s',
    '--', 'make fib fast',
  ]);
  const plain = core.searchArgs({ question: 'q', lang: 'python', sources: 'stackoverflow', cursor: 3 });
  assert.ok(!plain.includes('--stuck') && !plain.includes('--model'), 'the plain search never uses a model');
  assert.deepEqual(core.checkModelArgs({ modelUrl: 'http://localhost:1234/v1', model: 'm' }),
    ['check-model', '--json', '--model-url', 'http://localhost:1234/v1', '--model', 'm']);
  assert.deepEqual(core.checkModelArgs({}), ['check-model', '--json']);
});

test('reads the warm-up answer', () => {
  assert.deepEqual(core.parseCheck('{"ok":true,"ms":812}'), { ok: true, ms: 812, error: '' });
  assert.deepEqual(core.parseCheck('{"ok":false,"error":"model not installed"}'), { ok: false, ms: 0, error: 'model not installed' });
  assert.equal(core.parseCheck('', 'zaxis: boom\n').error, 'zaxis: boom');
});

test('the stuck header labels the model\'s words as the model\'s', () => {
  assert.equal(core.stuckView(null, 'gemma3:4b', null).summary, 'Loading the model…');
  assert.equal(core.stuckView(null, 'gemma3:4b', { ok: true }).label, 'Local model · gemma3:4b');
  assert.equal(core.stuckView(null, 'm', { ok: false, error: 'no model' }).fallback, 'no model');
  const v = core.stuckView({
    model: 'qwen2.5-coder:7b', summary: 'recursive fib(n) without a cache', constraints: ['keep it recursive', 'Python 3'],
    searched: ['make fib fast', 'python memoize recursive function'], dropped: [{ phrasing: 'acme fib', reason: 'uses "acme" from your code' }],
    fallback: '',
  }, 'ignored', null);
  assert.equal(v.label, 'Local model · qwen2.5-coder:7b');
  assert.equal(v.summary, 'recursive fib(n) without a cache');
  assert.equal(v.constraints, 'keep it recursive · Python 3');
  assert.match(v.detail, /Searched: make fib fast \| python memoize recursive function/);
  assert.match(v.detail, /Kept on this computer: “acme fib” \(uses "acme" from your code\)/);
});

test('parses the model report next to the snippets', () => {
  const r = core.parseResult('{"snippets":[{"id":"a","code":"x"}],"stuck":{"summary":"s","notes":{"a":"fits"}}}');
  assert.deepEqual(r.stuck, { summary: 's', notes: { a: 'fits' } });
  assert.equal(core.pasteCode(r.snippets[0]), 'x', 'the note is not part of the code');
});

// A shortcut that only works once a setting is on never reaches the
// command, and the command is what offers to turn the setting on. So the
// shortcuts don't depend on any setting, and the commands handle the rest.
test('the shortcuts always reach their commands', () => {
  const pkg = require(path.join(__dirname, '..', 'package.json'));
  const keys = pkg.contributes.keybindings;
  for (const command of ['zaxis.search', 'zaxis.stuck']) {
    const binding = keys.find((k) => k.command === command);
    assert.ok(binding, `${command} has a shortcut`);
    assert.ok(!/\bconfig\./.test(binding.when || ''), `${command}'s shortcut depends on a setting: ${binding.when}`);
  }
  assert.equal(keys.find((k) => k.command === 'zaxis.stuck').key, 'ctrl+alt+shift+z');
});
