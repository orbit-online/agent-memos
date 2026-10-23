-- memo stores (*.memo) with `memo lsp`: diagnostics, highlighting through
-- semantic tokens, completion, hover and go-to-definition. Neovim 0.11 or
-- later; copy this into your config, e.g. plugin/memo.lua.
vim.filetype.add({ extension = { memo = 'memo' } })

vim.lsp.config['memo'] = {
  -- Add `--config=PATH` or `--store=PATH` after 'lsp' to pick the stores.
  cmd = { 'memo', 'lsp' },
  filetypes = { 'memo' },
  root_markers = { '.git' },
}
vim.lsp.enable('memo')
