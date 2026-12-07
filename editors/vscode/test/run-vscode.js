'use strict';
// Runs test/suite in a separate VS Code window with its own settings and no
// other extensions, so it doesn't touch your VS Code setup.
//   node test/run-vscode.js            (set VSCODE_PATH if VS Code isn't found)
//   node test/run-vscode.js --vsix ../../dist/zaxis-0.1.0-win32-x64.vsix
// With --vsix it first installs that package the way VS Code installs any
// .vsix, then tests the installed copy instead of this folder.

const cp = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

function findCode() {
  if (process.env.VSCODE_PATH) return process.env.VSCODE_PATH;
  const candidates = {
    win32: [
      path.join(process.env.LOCALAPPDATA || '', 'Programs', 'Microsoft VS Code', 'Code.exe'),
      path.join(process.env.ProgramFiles || 'C:\\Program Files', 'Microsoft VS Code', 'Code.exe'),
    ],
    darwin: ['/Applications/Visual Studio Code.app/Contents/MacOS/Electron'],
    linux: ['/usr/share/code/code', '/snap/code/current/usr/share/code/code'],
  }[process.platform] || [];
  const found = candidates.find((c) => fs.existsSync(c));
  if (!found) throw new Error('VS Code not found: set VSCODE_PATH to its executable');
  return found;
}

/** VS Code's command-line interface: the app run as Node with its cli.js. */
function codeCli(code, args, env) {
  const dir = process.platform === 'darwin' ? path.join(path.dirname(code), '..', 'Resources') : path.dirname(code);
  // Newer Windows installs keep the app in a folder named after the build.
  const cli = [path.join(dir, 'resources', 'app', 'out', 'cli.js'), path.join(dir, 'app', 'out', 'cli.js')]
    .concat(fs.readdirSync(dir).map((d) => path.join(dir, d, 'resources', 'app', 'out', 'cli.js')))
    .find((p) => fs.existsSync(p));
  if (!cli) throw new Error(`VS Code's cli.js not found under ${dir}`);
  return cp.spawnSync(code, [cli, ...args], {
    env: { ...env, ELECTRON_RUN_AS_NODE: '1' },
    encoding: 'utf8',
    timeout: 2 * 60 * 1000,
  });
}

const ext = path.resolve(__dirname, '..');
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'zaxis-vscode-test-'));
const out = path.join(tmp, 'results.txt');
const extensions = path.join(tmp, 'extensions');
const code = findCode();
const env = { ...process.env, ZAXIS_TEST_OUT: out };
delete env.ELECTRON_RUN_AS_NODE;

let dev = ext;
const vsixAt = process.argv.indexOf('--vsix');
if (vsixAt > 0) {
  const vsix = path.resolve(process.argv[vsixAt + 1] || '');
  const res = codeCli(code, [`--extensions-dir=${extensions}`, `--user-data-dir=${path.join(tmp, 'user')}`, '--install-extension', vsix], env);
  process.stdout.write(res.stdout || '');
  process.stderr.write(res.stderr || '');
  if (res.status !== 0) {
    console.error('installing the .vsix failed');
    process.exit(1);
  }
  // The tests still need an extension under development to start them; an
  // empty one, so the extension tested is the installed one.
  dev = path.join(tmp, 'runner');
  fs.mkdirSync(dev);
  fs.writeFileSync(path.join(dev, 'package.json'), JSON.stringify({
    name: 'zaxis-test-runner', publisher: 'zaxis-tests', version: '0.0.0', engines: { vscode: '*' },
  }));
  env.ZAXIS_TEST_INSTALLED = '1';
}

const args = [
  `--extensionDevelopmentPath=${dev}`,
  `--extensionTestsPath=${path.join(ext, 'test', 'suite')}`,
  `--user-data-dir=${path.join(tmp, 'user')}`,
  `--extensions-dir=${extensions}`,
  '--disable-workspace-trust',
  '--skip-welcome',
  '--skip-release-notes',
  '--new-window',
];
const res = cp.spawnSync(code, args, { env, stdio: 'inherit', timeout: 5 * 60 * 1000 });
if (fs.existsSync(out)) process.stdout.write(fs.readFileSync(out, 'utf8'));
else console.error('no results written; VS Code exited with', res.status, res.error || '');
process.exit(res.status === 0 && fs.existsSync(out) ? 0 : 1);
