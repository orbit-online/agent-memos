const fs = require('fs')
const os = require('os')
const path = require('path')
const vscode = require('vscode')
const { LanguageClient } = require('vscode-languageclient/node')

const install = 'https://github.com/orbit-online/agent-memos/blob/main/docs/install.md'

function configPath(p) {
  if (p === '~' || p.startsWith('~/')) p = path.join(os.homedir(), p.slice(1))
  const folder = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath
  return path.isAbsolute(p) || !folder ? p : path.join(folder, p)
}

function isFile(p) {
  try {
    return fs.statSync(p).isFile()
  } catch {
    return false
  }
}

function onPath(name) {
  const exts = process.platform === 'win32' ? ['', ...(process.env.PATHEXT || '.EXE').split(';')] : ['']
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    for (const ext of exts) {
      if (dir && isFile(path.join(dir, name + ext))) return path.join(dir, name + ext)
    }
  }
}

function memoCommand(context, config) {
  const setting = config.get('path')
  if (setting) {
    const found = setting.includes('/') || setting.includes(path.sep) ? isFile(setting) && setting : onPath(setting)
    if (found) return found
    vscode.window.showErrorMessage(`agent-memos: agent-memos.path names ${setting}, which does not exist.`)
    return
  }
  const bundled = context.asAbsolutePath(path.join('bin', process.platform === 'win32' ? 'memo.exe' : 'memo'))
  if (isFile(bundled)) return bundled
  const found = onPath('memo')
  if (found) return found
  vscode.window.showErrorMessage(
    'agent-memos: this build of the extension brings no memo for this platform, and there is no memo on PATH. Install memo or set agent-memos.path.',
    'Installing memo',
  ).then((choice) => choice && vscode.env.openExternal(vscode.Uri.parse(install)))
}

let client

async function start(context) {
  const config = vscode.workspace.getConfiguration('agent-memos')
  const command = memoCommand(context, config)
  if (!command) return
  client = new LanguageClient('agent-memos', 'agent-memos', {
    command,
    args: ['lsp', ...(config.get('config') ? ['--config=' + configPath(config.get('config'))] : []), ...config.get('args')],
  }, {
    documentSelector: [{ language: 'memo' }],
  })
  await client.start()
}

async function activate(context) {
  await start(context)
  context.subscriptions.push(vscode.workspace.onDidChangeConfiguration(async (e) => {
    if (e.affectsConfiguration('agent-memos')) {
      await client?.stop()
      client = undefined
      await start(context)
    }
  }))
}

async function deactivate() {
  await client?.stop()
}

module.exports = { activate, deactivate }
