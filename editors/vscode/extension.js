// Starts `memo lsp` for memo stores.
const os = require('os')
const path = require('path')
const vscode = require('vscode')
const { LanguageClient } = require('vscode-languageclient/node')

// configPath resolves agent-memos.config: `~` is the home directory, and a
// relative path is relative to the first workspace folder.
function configPath(p) {
  if (p === '~' || p.startsWith('~/')) p = path.join(os.homedir(), p.slice(1))
  const folder = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath
  return path.isAbsolute(p) || !folder ? p : path.join(folder, p)
}

let client

async function start() {
  const config = vscode.workspace.getConfiguration('agent-memos')
  client = new LanguageClient('agent-memos', 'agent-memos', {
    command: config.get('path'),
    args: ['lsp', ...(config.get('config') ? ['--config=' + configPath(config.get('config'))] : []), ...config.get('args')],
  }, {
    documentSelector: [{ language: 'memo' }],
  })
  await client.start()
}

async function activate(context) {
  await start()
  // A changed binary or argument takes effect without a reload.
  context.subscriptions.push(vscode.workspace.onDidChangeConfiguration(async (e) => {
    if (e.affectsConfiguration('agent-memos')) {
      await client?.stop()
      await start()
    }
  }))
}

async function deactivate() {
  await client?.stop()
}

module.exports = { activate, deactivate }
