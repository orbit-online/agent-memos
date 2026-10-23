// Starts `memo lsp` for memo stores.
const vscode = require('vscode')
const { LanguageClient } = require('vscode-languageclient/node')

let client

async function start() {
  const config = vscode.workspace.getConfiguration('memo')
  client = new LanguageClient('memo', 'memo', {
    command: config.get('path'),
    args: ['lsp', ...config.get('args')],
  }, {
    documentSelector: [{ language: 'memo' }],
  })
  await client.start()
}

async function activate(context) {
  await start()
  // A changed binary or argument takes effect without a reload.
  context.subscriptions.push(vscode.workspace.onDidChangeConfiguration(async (e) => {
    if (e.affectsConfiguration('memo')) {
      await client?.stop()
      await start()
    }
  }))
}

async function deactivate() {
  await client?.stop()
}

module.exports = { activate, deactivate }
