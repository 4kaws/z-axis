" zaxis: find code that people published on the web, see its license and
" author, and insert it with credit. Nothing here generates code.
" Usage: :ZAxis [question]. Settings: g:zaxis, see autoload/zaxis.vim.

if exists('g:loaded_zaxis') || has('nvim')
  finish
endif
let g:loaded_zaxis = 1

" (No line continuations in this file: it may be read with 'compatible' set.)
if v:version < 802 || !has('popupwin') || !has('job') || !has('channel')
  command! -nargs=* ZAxis echohl ErrorMsg | echomsg 'zaxis needs Vim 8.2 or newer with +popupwin, +job and +channel (see :version)' | echohl None
  command! -nargs=* ZAxisStuck ZAxis
  finish
endif

command! -nargs=* ZAxis call zaxis#search(<q-args>)
command! -nargs=* ZAxisStuck call zaxis#stuck(<q-args>)
