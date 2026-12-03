// Usage: node test/run.js, with MEMO_BIN the memo binary to test and CODE
// the VS Code binary (default `code`).
const { spawnSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ext = path.resolve(__dirname, '..')
// X11 only, so under xvfb-run nothing reaches a real Wayland screen.
const env = { ...process.env }
delete env.WAYLAND_DISPLAY
const data = fs.mkdtempSync(path.join(os.tmpdir(), 'memo-vscode-'))
const res = spawnSync(process.env.CODE || 'code', [
  '--extensionDevelopmentPath=' + ext,
  '--extensionTestsPath=' + path.join(__dirname, 'suite.js'),
  '--user-data-dir=' + path.join(data, 'user'),
  '--extensions-dir=' + path.join(data, 'extensions'),
  '--disable-extensions',
  '--disable-workspace-trust',
  '--no-sandbox',
  '--disable-gpu',
  '--ozone-platform=x11',
  path.join(__dirname, 'fixtures'),
], { stdio: 'inherit', env })
fs.rmSync(data, { recursive: true, force: true })
process.exit(res.status ?? 1)
