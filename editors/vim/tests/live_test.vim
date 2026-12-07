" Run from the repository root:
"   ZAXIS_BIN=bin/zaxis vim -Nu NONE -i NONE -es -S editors/vim/tests/live_test.vim
" Runs the real zaxis program against Stack Overflow, so it needs the network
" (Stack Overflow allows 300 requests a day without a key; zaxis caches
" answers on disk for 7 days). Without ZAXIS_BIN it uses bin/zaxis(.exe) in
" the repository, else zaxis on PATH.
" Prints one line per check and exits non-zero when one fails.
set encoding=utf-8
scriptencoding utf-8
set nomore columns=160 lines=40

let s:root = fnamemodify(expand('<sfile>:p'), ':h:h')
let s:repo = fnamemodify(s:root, ':h:h')
execute 'set runtimepath^=' . fnameescape(s:root)
runtime plugin/zaxis.vim

botright new
let s:outbuf = bufnr('%')
let s:outwin = win_getid()
wincmd p

let s:failures = 0
function! s:say(line) abort
  call setbufline(s:outbuf, 1, a:line)
  call win_execute(s:outwin, '1print', '')
endfunction

function! s:check(cond, msg) abort
  if a:cond
    call s:say('ok    ' . a:msg)
  else
    let s:failures += 1
    call s:say('FAIL  ' . a:msg)
  endif
  return a:cond
endfunction

function! s:zaxis() abort
  if $ZAXIS_BIN !=# ''
    return $ZAXIS_BIN
  endif
  for path in [s:repo . '/bin/zaxis.exe', s:repo . '/bin/zaxis']
    if executable(path)
      return path
    endif
  endfor
  return 'zaxis'
endfunction

function! s:run() abort
  let bin = s:zaxis()
  call s:say('using ' . bin)
  let g:zaxis = {'cmd': bin, 'limit': 5}

  setlocal filetype=python commentstring=#\ %s
  call setline(1, ['def backwards(xs):', '    '])
  call cursor(2, 1)
  let S = zaxis#search('reverse a list')
  call s:check(!empty(S) && index(popup_list(), S.list) >= 0, 'the picker opens')

  let n = 0
  while S.loading && n < 1200
    sleep 50m
    let n += 1
  endwhile
  if !s:check(!S.loading, printf('zaxis answered in %.1fs', n * 0.05))
    return
  endif
  if !s:check(S.error ==# '' && len(S.items) > 0, printf('%d snippets%s', len(S.items), S.error !=# '' ? ': ' . S.error : ''))
    return
  endif
  for e in S.errors
    call s:say(printf('note  %s: %s', get(e, 'source', '?'), get(e, 'error', '')))
  endfor
  let first = S.items[0]
  call s:say(printf('      first: %s by %s (%s), paste: %s, text_before: %s, text_after: %s',
        \ get(first, 'url', '?'), get(first, 'author', '?'), get(get(first, 'license', {}), 'spdx', '?'),
        \ has_key(first, 'paste') ? 'yes' : 'no', has_key(first, 'text_before') ? 'yes' : 'no',
        \ has_key(first, 'text_after') ? 'yes' : 'no'))

  let rows = getbufline(winbufnr(S.list), 1, '$')
  call s:check(len(rows) == len(S.items), 'the list shows a row per snippet: ' . rows[0])
  let code = split(get(first, 'paste', '') !=# '' ? first.paste : first.code, "\n", 1)
  let prev = getbufline(winbufnr(S.prev), 1, '$')
  call s:check(index(prev, code[0]) > 0, 'the preview shows the code')

  call feedkeys("\<CR>", 'xt')
  call s:check(empty(popup_list()), 'Enter closes the picker')
  let out = getline(1, '$')
  let want = map(copy(code), 'v:val ==# "" ? "" : "    " . v:val')
  let credited = get(first, 'credit_required', v:true) isnot v:false
  if credited
    call s:check(out[1] =~# '^    # ' && stridx(out[1], first.url) >= 0, 'a credit comment comes first: ' . out[1])
    let got = out[2:]
  else
    let got = out[1:]
  endif
  call s:check(out[0] ==# 'def backwards(xs):' && got == want,
        \ printf('Enter inserts the code on the blank line, indented (%d lines)', len(want)))
endfunction

try
  call s:run()
catch
  call s:check(0, 'test error: ' . v:exception . ' at ' . v:throwpoint)
endtry

if s:failures > 0
  call s:say(s:failures . ' failed')
  cquit
endif
call s:say('live test passed')
qall!
