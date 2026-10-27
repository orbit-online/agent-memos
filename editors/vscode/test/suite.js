// Checks the extension against `memo lsp` inside VS Code.
const assert = require('assert')
const path = require('path')
const vscode = require('vscode')

const fixtures = path.join(__dirname, 'fixtures')

async function waitFor(what, fn, ms = 20000) {
  const end = Date.now() + ms
  for (;;) {
    const v = await fn()
    if (v) return v
    if (Date.now() > end) throw new Error('timed out waiting for ' + what)
    await new Promise((r) => setTimeout(r, 200))
  }
}

exports.run = async function () {
  const memo = vscode.workspace.getConfiguration('agent-memos')
  await memo.update('path', process.env.MEMO_BIN, vscode.ConfigurationTarget.Global)
  // Relative to the workspace, the fixtures folder.
  await memo.update('config', 'config.yaml', vscode.ConfigurationTarget.Global)
  const doc = await vscode.workspace.openTextDocument(path.join(fixtures, 'doc.memo'))
  await vscode.window.showTextDocument(doc)
  assert.strictEqual(doc.languageId, 'memo')

  const diags = await waitFor('diagnostics', () => {
    const ds = vscode.languages.getDiagnostics(doc.uri)
    return ds.length > 0 && ds
  })
  const broken = diags.find((d) => d.code === 'pragmas')
  assert.ok(broken, 'a pragmas problem: ' + JSON.stringify(diags))
  assert.strictEqual(broken.severity, vscode.DiagnosticSeverity.Error)
  assert.deepStrictEqual([broken.range.start.line, broken.range.start.character, broken.range.end.character], [7, 12, 14])

  const at = (line, ch) => new vscode.Position(line, ch)
  const completion = await vscode.commands.executeCommand('vscode.executeCompletionItemProvider', doc.uri, at(8, 6))
  const labels = completion.items.map((i) => (typeof i.label === 'string' ? i.label : i.label.label))
  assert.ok(labels.includes('team/style'), 'completes team/style: ' + labels)

  const text = async (line, ch) => {
    const hs = await vscode.commands.executeCommand('vscode.executeHoverProvider', doc.uri, at(line, ch))
    return hs.flatMap((h) => h.contents.map((c) => c.value ?? c)).join('\n')
  }
  assert.match(await text(6, 8), /What the work is about/)
  assert.match(await text(10, 22), /SCOPE: topic=go/)

  const defs = await vscode.commands.executeCommand('vscode.executeDefinitionProvider', doc.uri, at(8, 12))
  assert.strictEqual(defs.length, 1)
  const def = defs[0].uri ?? defs[0].targetUri
  assert.strictEqual(path.basename(def.fsPath), 'team.memo')

  // The TextMate grammar (an internal command VS Code's own grammar tests
  // use): instructions are Markdown, a lookup in them inline code.
  const scopes = await vscode.commands.executeCommand('_workbench.captureSyntaxTokens', doc.uri)
  const scope = (text) => (scopes.find((t) => t.c.includes(text)) || { t: '' }).t
  assert.match(scope('Wrap errors'), /meta\.embedded\.block\.markdown/)
  assert.match(scope('memo:get:'), /markup\.inline\.raw/)
  assert.doesNotMatch(scope('filter=topic=go'), /markdown/)

  const tokens = await vscode.commands.executeCommand('vscode.provideDocumentSemanticTokens', doc.uri)
  assert.ok(tokens && tokens.data.length > 0 && tokens.data.length % 5 === 0, 'semantic tokens')
}
