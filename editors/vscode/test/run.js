// Usage: node test/run.js, with CODE the VS Code binary (default `code`) and
// either MEMO_BIN, the memo binary to test the extension in this directory
// with, or VSIX, a package with memo inside to install and test. With VSIX,
// a memo on PATH that fails stands in for any other memo.
const { spawnSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')

const code = process.env.CODE || 'code'
// X11 only, so under xvfb-run nothing reaches a real Wayland screen.
const env = { ...process.env }
delete env.WAYLAND_DISPLAY
const data = fs.mkdtempSync(path.join(os.tmpdir(), 'memo-vscode-'))
const extensions = path.join(data, 'extensions')
let ext = path.resolve(__dirname, '..')
if (process.env.VSIX) {
  // The code CLI is the same binary run as Node.js.
  const install = spawnSync(code, [
    path.join(path.dirname(fs.realpathSync(code)), 'resources/app/out/cli.js'),
    '--extensions-dir=' + extensions,
    '--install-extension', path.resolve(process.env.VSIX),
  ], { stdio: 'inherit', env: { ...env, ELECTRON_RUN_AS_NODE: '1' } })
  if (install.status !== 0) process.exit(install.status ?? 1)
  ext = path.join(extensions, fs.readdirSync(extensions).find((d) => d.startsWith('orbit-online.agent-memos-')))
  fs.mkdirSync(path.join(data, 'path'))
  fs.writeFileSync(path.join(data, 'path', 'memo'), '#!/bin/sh\nexit 1\n', { mode: 0o755 })
  env.PATH = path.join(data, 'path') + path.delimiter + env.PATH
}
const res = spawnSync(code, [
  '--extensionDevelopmentPath=' + ext,
  '--extensionTestsPath=' + path.join(__dirname, 'suite.js'),
  '--user-data-dir=' + path.join(data, 'user'),
  '--extensions-dir=' + extensions,
  '--disable-extensions',
  '--disable-workspace-trust',
  '--no-sandbox',
  '--disable-gpu',
  '--ozone-platform=x11',
  path.join(__dirname, 'fixtures'),
], { stdio: 'inherit', env })
fs.rmSync(data, { recursive: true, force: true })
process.exit(res.status ?? 1)
