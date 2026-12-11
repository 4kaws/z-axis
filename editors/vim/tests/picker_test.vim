" Run from the repository root:
"   vim -Nu NONE -i NONE -es -S editors/vim/tests/picker_test.vim
" Drives the picker with canned results; needs no network or zaxis program.
" Prints one line per check and exits non-zero when one fails.
set encoding=utf-8
scriptencoding utf-8
set nomore columns=200 lines=50

let s:root = fnamemodify(expand('<sfile>:p'), ':h:h')
execute 'set runtimepath^=' . fnameescape(s:root)
runtime plugin/zaxis.vim
syntax on

" In -es mode :print writes to stdout; print each line from a window of its own.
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
endfunction

" Lines of a popup's buffer.
function! s:text(id) abort
  return getbufline(winbufnr(a:id), 1, '$')
endfunction

" Syntax groups at a position of a popup's buffer.
function! s:syn(id, lnum, col) abort
  let g:zaxis_test_syn = []
  call win_execute(a:id, 'let g:zaxis_test_syn = map(synstack(' . a:lnum . ', ' . a:col . '), "synIDattr(v:val, ''name'')")')
  return g:zaxis_test_syn
endfunction

function! s:alive(id) abort
  return index(popup_list(), a:id) >= 0
endfunction

function! s:has_prop(id, lnum, type) abort
  for p in prop_list(a:lnum, {'bufnr': winbufnr(a:id)})
    if p.type ==# a:type
      return 1
    endif
  endfor
  return 0
endfunction

" The same JSON zaxis prints (single quotes keep the \n escapes for JSON).
let s:long = join(map(range(1, 60), '"print(" . v:val . ")"'), '\n')
let s:fixture = json_decode(join([
      \ '{"query": "reverse a list", "language": "python", "errors": [], "snippets": [',
      \ ' {"id": "so:1:1", "source": "stackoverflow", "title": "How do I reverse a list?",',
      \ '  "code": ">>> xs[::-1]\n[3, 2, 1]", "paste": "xs[::-1]\n# [3, 2, 1]",',
      \ '  "text_before": "Use a slice with a negative step. It''s the shortest way:",',
      \ '  "text_after": "This makes a copy; `xs.reverse()` reverses in place.",',
      \ '  "url": "https://stackoverflow.com/a/1", "author": "ann",',
      \ '  "license": {"spdx": "CC-BY-SA-4.0", "name": "CC BY-SA 4.0", "kind": "share-alike"},',
      \ '  "votes": 1739, "accepted": true, "part": 1, "parts": 1,',
      \ '  "attribution": "Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)",',
      \ '  "credit_required": true},',
      \ ' {"id": "gh:1", "source": "github", "title": "alice/tools: rev.py",',
      \ '  "code": "def rev(xs):\n    return list(reversed(xs))",',
      \ '  "url": "https://github.com/alice/tools/blob/main/rev.py", "author": "alice",',
      \ '  "license": {"spdx": "MIT", "name": "MIT License", "kind": "permissive"},',
      \ '  "votes": 42, "part": 1, "parts": 1,',
      \ '  "attribution": "Source: https://github.com/alice/tools/blob/main/rev.py by alice (license: MIT)",',
      \ '  "credit_required": false},',
      \ ' {"id": "web:1", "source": "web", "title": "Printing numbers", "code": "' . s:long . '",',
      \ '  "url": "https://example.com/print", "author": "",',
      \ '  "license": {"spdx": "", "name": "", "kind": "unknown"},',
      \ '  "votes": 0, "part": 2, "parts": 3,',
      \ '  "attribution": "Source: https://example.com/print (license unknown)",',
      \ '  "credit_required": true}',
      \ ']}'], ''))

let s:fetched = []
function! s:fetch_now(license, Done) abort
  call add(s:fetched, a:license)
  call a:Done(s:fixture)
endfunction

let s:pending = []
function! s:fetch_later(license, Done) abort
  call add(s:fetched, a:license)
  call add(s:pending, a:Done)
endfunction

function! s:open(...) abort
  let opts = {
        \ 'query': 'reverse a list', 'lang': 'python',
        \ 'target': {'buf': bufnr('%'), 'win': win_getid()},
        \ 'license': 'any', 'credit': 'auto',
        \ 'fetch': function('s:fetch_now'),
        \ }
  return zaxis#picker#open(extend(opts, a:0 ? a:1 : {}))
endfunction

function! s:buffer(lines, row) abort
  silent %delete _
  call setline(1, a:lines)
  call cursor(a:row, 1)
endfunction

function! s:run() abort
  setlocal commentstring=#\ %s
  call s:check(exists(':ZAxis') == 2, ':ZAxis is defined')

  " Opening, rows and preview --------------------------------------------
  call s:buffer(['def f(xs):', '    '], 2)
  let S = s:open()
  call s:check(s:fetched == ['any'], 'fetches once with the default license filter')
  call s:check(s:alive(S.list) && s:alive(S.prev) && s:alive(S.list_foot) && s:alive(S.prev_foot),
        \ 'opens the list, the preview and their footers')
  let lp = popup_getpos(S.list)
  let pp = popup_getpos(S.prev)
  call s:check(lp.visible && pp.visible && pp.col >= lp.col + lp.width && pp.line == lp.line,
        \ printf('list and preview sit side by side: list %d+%d, preview at %d', lp.col, lp.width, pp.col))
  call s:check(popup_getoptions(S.list).title =~# 'reverse a list', 'list title is the question')

  let rows = s:text(S.list)
  call s:check(len(rows) == 3, 'lists all three results')
  call s:check(rows[0] =~# '^CC-BY-SA-4.0 ' && stridx(rows[0], '▲1.7k✓') >= 0 && stridx(rows[0], ' SO How do I') >= 0,
        \ 'row 1 shows license, votes and source: ' . rows[0])
  call s:check(rows[1] =~# '^MIT ' && stridx(rows[1], '★42') >= 0 && stridx(rows[1], ' GH alice/tools') >= 0,
        \ 'row 2 shows license, stars and source: ' . rows[1])
  call s:check(rows[2] =~# '^unknown ' && stridx(rows[2], ' web Printing numbers (2/3)') >= 0,
        \ 'row 3 shows an unknown license, the web source and the part: ' . rows[2])
  call s:check(s:has_prop(S.list, 1, 'zaxis_warn') && s:has_prop(S.list, 2, 'zaxis_ok'),
        \ 'license column is colored by kind')
  call s:check(s:text(S.list_foot)[0] =~# '3 results · license: any', 'list footer: ' . s:text(S.list_foot)[0])
  call s:check(s:text(S.prev_foot)[0] =~# 'insert.*copy.*open.*license.*close', 'preview footer shows the keys: ' . s:text(S.prev_foot)[0])

  let prev = s:text(S.prev)
  call s:check(prev[0] ==# 'https://stackoverflow.com/a/1  by ann  · console session: prompts left out',
        \ 'preview starts with url, author and a note that prompts were left out: ' . prev[0])
  call s:check(popup_getoptions(S.prev).title =~# 'CC-BY-SA-4.0 share-alike', 'preview title shows the license')
  let code_at = index(prev, 'xs[::-1]')
  call s:check(code_at > 0 && prev[code_at + 1] ==# '# [3, 2, 1]' && index(prev, '>>> xs[::-1]') < 0,
        \ 'preview shows the paste version of the code')
  let before_at = match(prev, 'negative step')
  let after_at = match(prev, 'reverses in place')
  call s:check(before_at > 0 && before_at < code_at && after_at > code_at + 1,
        \ 'text_before is above the code and text_after below it')
  call s:check(prev[before_at] =~# '^│ Use a slice' && prev[after_at] =~# '^│ ',
        \ 'the author''s words are marked with a bar: ' . prev[before_at])
  call s:check(s:has_prop(S.prev, before_at + 1, 'zaxis_prose') && s:has_prop(S.prev, after_at + 1, 'zaxis_prose')
        \ && !s:has_prop(S.prev, code_at + 1, 'zaxis_prose'),
        \ 'the words around the code are highlighted as prose, the code is not')
  call s:check(max(map(copy(prev), 'strdisplaywidth(v:val)')) <= S.text_w, 'prose is wrapped to the preview width')
  call s:check(getbufvar(winbufnr(S.prev), '&syntax') ==# 'python', 'preview code is highlighted as python')
  let has_python = !empty(globpath(&runtimepath, 'syntax/python.vim'))
  if has_python
    call s:check(s:syn(S.prev, 1, 1) == ['ZAxisProse'] && s:syn(S.prev, before_at + 1, 1) == ['ZAxisProse']
          \ && s:syn(S.prev, after_at + 1, 1) == ['ZAxisProse'],
          \ 'the code''s syntax stays out of the url line and the author''s words')
  endif

  " Moving and scrolling ----------------------------------------------------
  call feedkeys('j', 'xt')
  let prev = s:text(S.prev)
  call s:check(S.idx == 2 && prev[0] ==# 'https://github.com/alice/tools/blob/main/rev.py  by alice'
        \ && index(prev, 'def rev(xs):') >= 0, 'j moves down and the preview follows: ' . prev[0])
  let g:zaxis_test_line = 0
  call win_execute(S.list, 'let g:zaxis_test_line = line(".")')
  call s:check(g:zaxis_test_line == 2 && popup_getoptions(S.list).cursorline, 'the highlighted row follows')
  call s:check(popup_getoptions(S.prev).title =~# 'MIT permissive', 'preview title follows: ' . popup_getoptions(S.prev).title)
  if has_python
    let at = index(s:text(S.prev), 'def rev(xs):') + 1
    call s:check(index(s:syn(S.prev, at, 1), 'pythonStatement') >= 0, 'code gets python syntax colors: ' . string(s:syn(S.prev, at, 1)))
  endif
  call feedkeys("\<Down>", 'xt')
  call s:check(S.idx == 3 && s:text(S.prev)[0] ==# 'https://example.com/print', 'Down moves down')
  call feedkeys('j', 'xt')
  call s:check(S.idx == 3, 'j stops at the last result')
  call feedkeys("\<C-d>", 'xt')
  call s:check(popup_getoptions(S.prev).firstline > 1, 'Ctrl-d scrolls the preview')
  call feedkeys("\<C-u>", 'xt')
  call s:check(popup_getoptions(S.prev).firstline == 1, 'Ctrl-u scrolls it back')
  call feedkeys("k\<Up>", 'xt')
  call s:check(S.idx == 1 && s:text(S.prev)[0] =~# 'stackoverflow', 'k and Up move up')

  " Yank and open -------------------------------------------------------------
  let @" = ''
  call feedkeys('y', 'xt')
  call s:check(getreg('"') ==# "xs[::-1]\n# [3, 2, 1]", 'y copies the paste version: ' . string(getreg('"')))
  let opened = []
  let Old = zaxis#picker#set_opener({url -> add(opened, url)})
  call feedkeys('o', 'xt')
  call zaxis#picker#set_opener(Old)
  call s:check(opened == ['https://stackoverflow.com/a/1'], 'o opens the source URL')
  call s:check(!S.closed && s:alive(S.list), 'y and o keep the picker open')

  " License cycling ---------------------------------------------------------
  call feedkeys('L', 'xt')
  call s:check(s:fetched == ['any', 'permissive'], 'L switches the filter to permissive and searches again')
  call s:check(s:text(S.list_foot)[0] =~# 'license: permissive', 'footer shows the new filter')
  call feedkeys('LL', 'xt')
  call s:check(s:fetched[2:] == ['known', 'any'], 'L cycles permissive, known, then any again')

  " Insert: blank cursor line, free code, auto credit -----------------------
  call feedkeys("j\<CR>", 'xt')
  call s:check(S.closed && !s:alive(S.list) && !s:alive(S.prev) && !s:alive(S.list_foot) && !s:alive(S.prev_foot),
        \ 'Enter closes the picker and all its popups')
  let out = getline(1, '$')
  call s:check(out == ['def f(xs):', '    def rev(xs):', '        return list(reversed(xs))'],
        \ 'MIT code goes on the blank line, at its indentation, without a credit comment: ' . string(out))
  call s:check(line('.') == 3, 'cursor ends on the last inserted line')
  call s:check(v:statusmsg =~# 'free to use' || execute('messages') =~# 'free to use', 'says the code is free to use')

  " Insert below a non-blank line, with credit ------------------------------
  call s:buffer(['def f(xs):', '    ys = xs', 'end'], 2)
  let S = s:open()
  call feedkeys("\<CR>", 'xt')
  let out = getline(1, '$')
  call s:check(out == ['def f(xs):', '    ys = xs',
        \ '    # Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)',
        \ '    xs[::-1]', '    # [3, 2, 1]', 'end'],
        \ 'CC BY-SA code goes below the line, indented, with a credit comment: ' . string(out))
  call s:check(match(out, 'negative step\|reverses in place\|>>>') < 0,
        \ 'text_before, text_after and console prompts are never inserted')
  call s:check(line('.') == 5, 'cursor ends on the last inserted line (below)')

  " Credit settings -----------------------------------------------------------
  call s:buffer([''], 1)
  let S = s:open({'credit': 'always'})
  call feedkeys("j\<CR>", 'xt')
  call s:check(getline(1) =~# '^# .*license: MIT' && getline(2) ==# 'def rev(xs):', 'credit = "always" credits MIT code too')

  call s:buffer([''], 1)
  let S = s:open({'credit': 'never'})
  call feedkeys("\<CR>", 'xt')
  call s:check(getline(1, '$') == ['xs[::-1]', '# [3, 2, 1]'], 'credit = "never" adds no comment')

  setlocal commentstring=/*%s*/
  call s:buffer(['int x;'], 1)
  let S = s:open({'lang': 'c'})
  call feedkeys("\<CR>", 'xt')
  call s:check(getline(2) ==# '/*Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)*/',
        \ 'the credit comment uses the buffer''s commentstring: ' . getline(2))
  setlocal commentstring=
  call s:buffer([''], 1)
  let S = s:open()
  call feedkeys("\<CR>", 'xt')
  call s:check(getline(1, '$') == ['xs[::-1]', '# [3, 2, 1]'], 'without a commentstring the code still goes in, uncredited')
  setlocal commentstring=#\ %s

  " An apostrophe in the author's words doesn't turn shell code into a string.
  if !empty(globpath(&runtimepath, 'syntax/sh.vim'))
    let item = {'source': 'web', 'title': 't', 'url': 'u', 'code': 'echo hi' . "\n" . 'echo there',
          \ 'text_before': "Here's how:", 'credit_required': v:false}
    let S = s:open({'lang': 'sh', 'fetch': {license, Done -> Done({'snippets': [item]})}})
    let at = index(s:text(S.prev), 'echo hi') + 1
    let names = s:syn(S.prev, at, 6) + s:syn(S.prev, at + 1, 6)
    call s:check(at > 0 && match(names, 'Quote\|String') < 0 && match(names, 'ZAxisProse') < 0,
          \ 'prose with an apostrophe does not leak into sh code: ' . string(names))
    call feedkeys('q', 'xt')
  endif

  " Escape, empty results, errors ------------------------------------------
  call s:buffer(['a', 'b'], 1)
  let S = s:open({'fetch': {license, Done -> Done({'snippets': [], 'errors': [{'source': 'github', 'error': 'needs a token'}]})}})
  let rows = s:text(S.list)
  call s:check(match(rows, 'No snippets found') >= 0 && match(rows, 'github: needs a token') >= 0,
        \ 'empty results say so and list the errors')
  call s:check(s:text(S.list_foot)[0] =~# '0 results', 'footer says 0 results')
  call feedkeys("\<CR>", 'xt')
  call s:check(!S.closed && getline(1, '$') == ['a', 'b'], 'Enter with no results does nothing')
  call feedkeys("\<Esc>", 'xt')
  call s:check(S.closed && getline(1, '$') == ['a', 'b'] && !s:alive(S.list), 'Esc closes without inserting')

  let S = s:open({'fetch': {license, Done -> Done(v:null, 'boom: no network')}})
  let rows = s:text(S.list)
  call s:check(match(rows, 'zaxis failed') >= 0 && match(rows, 'boom: no network') >= 0, 'a failed search shows the error')
  call feedkeys('q', 'xt')
  call s:check(S.closed && !s:alive(S.list) && !s:alive(S.prev), 'q closes')

  " Loading and stale results -------------------------------------------------
  let s:fetched = []
  let s:pending = []
  let S = s:open({'fetch': function('s:fetch_later')})
  call s:check(S.loading && match(s:text(S.list), 'Searching the web') >= 0, 'shows a loading line while searching')
  call s:check(s:text(S.list_foot)[0] =~# 'license: any', 'footer shows the filter while loading')
  call feedkeys('L', 'xt')
  call s:check(s:fetched == ['any', 'permissive'] && len(s:pending) == 2, 'L while loading searches again')
  call s:pending[0](s:fixture)
  call s:check(S.loading && empty(S.items) && match(s:text(S.list), 'Searching the web') >= 0,
        \ 'a stale result for the old filter is ignored')
  call s:pending[1]({'snippets': [s:fixture.snippets[1]], 'errors': []})
  call s:check(!S.loading && len(S.items) == 1 && s:text(S.list)[0] =~# '^MIT', 'the current result is shown')
  call feedkeys('L', 'xt')
  call feedkeys('q', 'xt')
  let before = popup_list()
  call s:pending[2](s:fixture)
  call s:check(S.closed && empty(S.items) && popup_list() == before, 'a result arriving after close is ignored')

  " Close cleans up, also when the list is closed from outside ---------------
  let S = s:open()
  call popup_close(S.list)
  call s:check(S.closed && !s:alive(S.prev) && !s:alive(S.list_foot) && !s:alive(S.prev_foot),
        \ 'closing the list popup closes the rest')
  call s:check(empty(popup_list()), 'no popups are left over')

  " The command line ----------------------------------------------------------
  let g:zaxis = {'cmd': ['go', 'run', './cmd/zaxis'], 'web': 'duckduckgo', 'limit': 5}
  let args = zaxis#args('reverse a list', {'lang': 'python', 'code': "xs = [1]\n", 'cursor': 2}, 'permissive')
  call s:check(args == ['go', 'run', './cmd/zaxis', 'search', '--json', '--limit', '5', '--license', 'permissive',
        \ '--lang', 'python', '--engine', 'duckduckgo', '--context', '-', '--cursor', '2', '--', 'reverse a list'],
        \ 'builds the zaxis command line: ' . join(args))
  let g:zaxis = {'web': v:true}
  let args = zaxis#args('x', {'lang': ''}, 'any')
  call s:check(args == ['zaxis', 'search', '--json', '--limit', '30', '--license', 'any', '--web', '--', 'x'],
        \ 'web = v:true adds --web; no context, no --context: ' . join(args))

  let g:zaxis = {'cmd': 'zaxis-not-installed-anywhere'}
  let got = []
  call zaxis#fetch('x', {}, 'any', {res, ... -> add(got, a:000)})
  call s:check(len(got) == 1 && got[0][0] =~# "can't find zaxis-not-installed-anywhere", 'a missing zaxis says how to set g:zaxis.cmd')

  " I'm stuck here -------------------------------------------------------
  call s:check(exists(':ZAxisStuck') == 2, ':ZAxisStuck is defined')
  call s:check(zaxis#local_model() is v:null && zaxis#stuck('make fib fast') == {}, ':ZAxisStuck does nothing until the local model is turned on')
  let s:stuck_res = deepcopy(s:fixture)
  let s:stuck_res.stuck = {'model': 'gemma3:4b', 'summary': 'recursive fib(n) without a cache; asks how to make it fast',
        \ 'notes': {'so:1:1': "print('model') keeps your recursion"}}
  call s:buffer([''], 1)
  let S = s:open({'stuck': 1, 'credit': 'auto', 'fetch': {license, Done -> Done(s:stuck_res)}})
  call s:check(popup_getoptions(S.list).title =~# 'local model: recursive fib(n)', 'the list title shows the model''s summary: ' . popup_getoptions(S.list).title)
  let prev = s:text(S.prev)
  let note_at = match(prev, 'local model: print(''model'')')
  call s:check(note_at >= 0 && s:has_prop(S.prev, note_at + 1, 'zaxis_model'), 'the preview shows the model''s note, marked: ' . string(prev[:4]))
  call zaxis#picker#insert(S)
  call s:check(getline(1, '$') == ['# ' . s:fixture.snippets[0].attribution, 'xs[::-1]', '# [3, 2, 1]'],
        \ 'Enter inserts the code and its credit, not the model''s words: ' . string(getline(1, '$')))
  let S = s:open({'fetch': {license, Done -> Done(s:stuck_res)}})
  call s:check(popup_getoptions(S.list).title =~# 'reverse a list', 'the plain search keeps the question as the title')
  call zaxis#picker#close(S)
  let args = zaxis#args('make fib fast', {'code': 'x', 'cursor': 3, 'stuck': {'url': 'http://localhost:1234/v1', 'name': 'm', 'timeout': 9}}, 'any')
  call s:check(join(args) =~# '--context - --cursor 3 --stuck --model-url http://localhost:1234/v1 --model m --model-timeout 9s -- make fib fast$',
        \ 'the stuck search''s arguments: ' . join(args))
  call s:check(index(zaxis#args('q', {}, 'any'), '--stuck') < 0, 'the plain search never uses the model')
  let g:zaxis = {'local_model': v:true}
  call s:check(zaxis#local_model() == {}, 'local_model: v:true means the defaults')
  unlet g:zaxis

  if executable('sh')
    " A stand-in for zaxis: reads stdin and reports how much it got.
    let script = 'n=$(wc -c); printf ''{"query": "%s", "snippets": [], "errors": []}'' $n'
    let g:zaxis = {'cmd': ['sh', '-c', script]}
    let s:got = []
    let code = "import os\nprint(1)"
    call zaxis#fetch('x', {'code': code, 'cursor': 1}, 'any', {res, ... -> add(s:got, [res] + a:000)})
    call s:wait({-> !empty(s:got)})
    call s:check(len(s:got) == 1 && type(s:got[0][0]) == v:t_dict && s:got[0][0].query ==# string(len(code) + 1),
          \ 'runs the command as a job, feeds the buffer on stdin and decodes its JSON: ' . string(s:got))

    let g:zaxis = {'cmd': ['sh', '-c', 'echo "zaxis: bad flag" >&2; exit 2']}
    let s:got = []
    call zaxis#fetch('x', {}, 'any', {res, ... -> add(s:got, [res] + a:000)})
    call s:wait({-> !empty(s:got)})
    call s:check(len(s:got) == 1 && s:got[0][0] is v:null && get(s:got[0], 1, '') ==# 'zaxis: bad flag',
          \ 'a failing zaxis reports its stderr: ' . string(s:got))

    let g:zaxis = {'cmd': ['sh', '-c', 'echo not json']}
    let s:got = []
    call zaxis#fetch('x', {}, 'any', {res, ... -> add(s:got, [res] + a:000)})
    call s:wait({-> !empty(s:got)})
    call s:check(len(s:got) == 1 && get(s:got[0], 1, '') =~# "isn't JSON", 'output that is not JSON is an error')

    " The whole way through: :ZAxis, the job, the picker, Enter.
    let fake = '{"snippets": [{"source": "github", "code": "pass", "url": "u", "credit_required": false}], "errors": []}'
    let g:zaxis = {'cmd': ['sh', '-c', 'cat >/dev/null; printf ''%s'' ''' . fake . ''''], 'credit': 'never'}
    call s:buffer(['x = 1'], 1)
    ZAxis reverse a list
    call s:wait({-> len(popup_list()) == 4 && empty(filter(popup_list(),
          \ {_, id -> match(getbufline(winbufnr(id), 1, '$'), 'Searching') >= 0}))})
    call s:check(len(popup_list()) == 4, ':ZAxis opens the picker')
    call feedkeys("\<CR>", 'xt')
    call s:check(getline(1, '$') == ['x = 1', 'pass'] && empty(popup_list()), ':ZAxis result goes in with Enter: ' . string(getline(1, '$')))
    unlet g:zaxis
  else
    call s:say('skip  job tests: no sh on PATH')
  endif
endfunction

function! s:wait(Cond) abort
  let n = 0
  while !a:Cond() && n < 200
    sleep 25m
    let n += 1
  endwhile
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
call s:say('all picker tests passed')
qall!
