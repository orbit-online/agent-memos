-- memo stores (*.memo) with `memo lsp`: diagnostics, highlighting through
-- semantic tokens, completion, hover, go-to-definition, references and an
-- outline. Neovim 0.11 or later; copy this into your config, e.g.
-- plugin/memo.lua.
vim.filetype.add({ extension = { memo = 'memo' } })

vim.lsp.config['memo'] = {
  -- Add `--config=PATH` or `--store=PATH` after 'lsp' to pick the stores.
  cmd = { 'memo', 'lsp' },
  filetypes = { 'memo' },
  root_markers = { '.git' },
}
vim.lsp.enable('memo')

-- Markdown in instructions, with a txtar tree-sitter parser on
-- 'runtimepath' (parser/txtar.so, built from tree-sitter-txtar) and
-- queries/memo/ from here copied into your config. The semantic tokens
-- leave instructions to it, but for their lookups.
vim.api.nvim_create_autocmd('FileType', {
  pattern = 'memo',
  callback = function(ev)
    local txtar = vim.api.nvim_get_runtime_file('parser/txtar.*', false)[1]
    if txtar and vim.treesitter.language.add('memo', { path = txtar, symbol_name = 'txtar' }) then
      vim.treesitter.start(ev.buf, 'memo')
    end
  end,
})
