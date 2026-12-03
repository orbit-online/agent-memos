vim.filetype.add({ extension = { memo = 'memo' } })

vim.lsp.config['memo'] = {
  cmd = { 'memo', 'lsp' },
  filetypes = { 'memo' },
  root_markers = { '.git' },
}
vim.lsp.enable('memo')

vim.api.nvim_create_autocmd('FileType', {
  pattern = 'memo',
  callback = function(ev)
    local txtar = vim.api.nvim_get_runtime_file('parser/txtar.*', false)[1]
    if txtar and vim.treesitter.language.add('memo', { path = txtar, symbol_name = 'txtar' }) then
      vim.treesitter.start(ev.buf, 'memo')
    end
  end,
})
