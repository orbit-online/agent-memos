// Usage: node test/run.js, with CODE the Electron binary of a VS Code for
// Linux (default: a stable VS Code downloaded for this platform) and either
// MEMO_BIN, the memo binary to test the extension in this directory with, or
// VSIX, a package with memo inside to install and test. With VSIX, a memo on
// PATH that fails stands in for any other memo.
const { spawnSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { downloadAndUnzipVSCode, resolveCliPathFromVSCodeExecutablePath } = require('@vscode/test-electron')

async function main() {
  // X11 only, so under xvfb-run nothing reaches a real Wayland screen.
  const env = { ...process.env }
  delete env.WAYLAND_DISPLAY
  let code = process.env.CODE
  let cli
  if (code) {
    // The code CLI is the same binary run as Node.js.
    cli = { cmd: code, args: [path.join(path.dirname(fs.realpathSync(code)), 'resources/app/out/cli.js')], env: { ELECTRON_RUN_AS_NODE: '1' } }
  } else {
    code = await downloadAndUnzipVSCode('stable')
    cli = { cmd: resolveCliPathFromVSCodeExecutablePath(code), args: [], env: {} }
  }
  const data = fs.mkdtempSync(path.join(os.tmpdir(), 'memo-vscode-'))
  const extensions = path.join(data, 'extensions')
  let ext = path.resolve(__dirname, '..')
  if (process.env.VSIX) {
    const install = spawnSync(cli.cmd, [
      ...cli.args,
      '--extensions-dir=' + extensions,
      '--install-extension', path.resolve(process.env.VSIX),
    ], { stdio: 'inherit', env: { ...env, ...cli.env }, shell: process.platform === 'win32' })
    if (install.status !== 0) return install.status ?? 1
    ext = path.join(extensions, fs.readdirSync(extensions).find((d) => d.startsWith('orbit-online.agent-memos-')))
    const memo = path.join(ext, 'bin', process.platform === 'win32' ? 'memo.exe' : 'memo')
    console.log(memo, 'mode', (fs.statSync(memo).mode & 0o777).toString(8))
    if (process.platform === 'darwin') spawnSync('xattr', ['-l', memo], { stdio: 'inherit' })
    const decoy = path.join(data, 'path')
    fs.mkdirSync(decoy)
    if (process.platform === 'win32') fs.writeFileSync(path.join(decoy, 'memo.cmd'), '@exit /b 1\r\n')
    else fs.writeFileSync(path.join(decoy, 'memo'), '#!/bin/sh\nexit 1\n', { mode: 0o755 })
    const key = Object.keys(env).find((k) => k.toUpperCase() === 'PATH') || 'PATH'
    env[key] = decoy + path.delimiter + env[key]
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
    ...(process.platform === 'linux' ? ['--ozone-platform=x11'] : []),
    path.join(__dirname, 'fixtures'),
  ], { stdio: 'inherit', env })
  fs.rmSync(data, { recursive: true, force: true })
  return res.status ?? 1
}

main().then((status) => process.exit(status), (err) => {
  console.error(err)
  process.exit(1)
})
