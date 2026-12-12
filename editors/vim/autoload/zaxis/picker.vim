scriptencoding utf-8
" A picker with no dependencies: results on the left, the code on the right,
" and each snippet's license, author and source always on screen.
"
" Colors (link them to taste after your colorscheme):
"   ZAxisNormal, ZAxisBorder        the popups
"   ZAxisOk, ZAxisWarn, ZAxisBad    license kinds: permissive or public
"                                   domain / share-alike / copyleft or none
"   ZAxisUnknown                    license unknown
"   ZAxisVotes, ZAxisSource         the votes and SO/GH/web columns
"   ZAxisProse                      the author's words around the code
"   ZAxisModel                      the local model's words (:ZAxisStuck)

let s:save_cpo = &cpo
set cpo&vim

let s:LICENSE_CYCLE = ['any', 'permissive', 'known']

let s:KIND_PROP = {
      \ 'public-domain': 'zaxis_ok',
      \ 'permissive': 'zaxis_ok',
      \ 'weak-copyleft': 'zaxis_warn',
      \ 'share-alike': 'zaxis_warn',
      \ 'copyleft': 'zaxis_bad',
      \ 'none': 'zaxis_bad',
      \ }

let s:PROPS = {
      \ 'zaxis_ok': 'ZAxisOk',
      \ 'zaxis_warn': 'ZAxisWarn',
      \ 'zaxis_bad': 'ZAxisBad',
      \ 'zaxis_unknown': 'ZAxisUnknown',
      \ 'zaxis_votes': 'ZAxisVotes',
      \ 'zaxis_source': 'ZAxisSource',
      \ 'zaxis_prose': 'ZAxisProse',
      \ 'zaxis_model': 'ZAxisModel',
      \ }

" Setup ----------------------------------------------------------------------

function! s:setup() abort
  " Again on each open: a colorscheme change clears default links.
  hi def link ZAxisNormal Normal
  hi def link ZAxisBorder ZAxisNormal
  hi def link ZAxisOk Type
  hi def link ZAxisWarn Special
  hi def link ZAxisBad WarningMsg
  hi def link ZAxisUnknown Comment
  hi def link ZAxisVotes Number
  hi def link ZAxisSource Comment
  hi def link ZAxisProse Comment
  hi def link ZAxisModel Identifier
  if !has('textprop')
    return
  endif
  for [name, group] in items(s:PROPS)
    if empty(prop_type_get(name))
      " The author's words replace the code's syntax colors (combine off).
      call prop_type_add(name, {'highlight': group, 'combine': name !=# 'zaxis_prose' && name !=# 'zaxis_model'})
    endif
  endfor
endfunction

function! s:glyphs() abort
  if &encoding ==# 'utf-8'
    return {'up': '▲', 'star': '★', 'check': '✓', 'more': '…', 'dot': '·',
          \ 'enter': '⏎', 'bar': '│', 'border': ['─', '│', '─', '│', '╭', '╮', '╯', '╰']}
  endif
  return {'up': '^', 'star': '*', 'check': '+', 'more': '>', 'dot': '-',
        \ 'enter': 'Enter', 'bar': '|', 'border': ['-', '|', '-', '|', '+', '+', '+', '+']}
endfunction

" Text helpers ---------------------------------------------------------------

" A string field of a JSON object, or '' when it is missing or null.
function! s:str(d, key) abort
  let v = type(a:d) == v:t_dict ? get(a:d, a:key, '') : ''
  if type(v) == v:t_string
    return v
  elseif type(v) == v:t_number || type(v) == v:t_float
    return string(v)
  endif
  return ''
endfunction

function! s:num(d, key) abort
  let v = get(a:d, a:key, 0)
  if type(v) == v:t_number
    return v
  elseif type(v) == v:t_float
    return float2nr(v)
  endif
  return 0
endfunction

" One line of s, at most w display cells, ending with … when cut.
function! s:trunc(s, w) abort
  return s:cut(substitute(a:s, '\_s\+', ' ', 'g'), a:w)
endfunction

" Cut s to at most w display cells, ending with … when cut.
function! s:cut(s, w) abort
  let s = a:s
  if strdisplaywidth(s) <= a:w
    return s
  endif
  let more = s:glyphs().more
  let room = a:w - strdisplaywidth(more)
  let n = min([strchars(s), max([a:w, 0])])
  let out = strcharpart(s, 0, n)
  while n > 0 && strdisplaywidth(out) > room
    let n -= 1
    let out = strcharpart(s, 0, n)
  endwhile
  return out . more
endfunction

" Cut or pad s to exactly w display cells.
function! s:pad(s, w) abort
  let s = s:trunc(a:s, a:w)
  return s . repeat(' ', a:w - strdisplaywidth(s))
endfunction

" The longest start of s that fits in w cells (at least one character).
function! s:fit(s, w) abort
  let n = min([strchars(a:s), a:w])
  while n > 1 && strdisplaywidth(strcharpart(a:s, 0, n)) > a:w
    let n -= 1
  endwhile
  return strcharpart(a:s, 0, max([n, 1]))
endfunction

" Word-wrap text to w cells; "\n" separates paragraphs.
function! s:wrap(text, w) abort
  let out = []
  for para in split(a:text, "\n")
    let line = ''
    for word in split(para, '\s\+')
      if line ==# ''
        let line = word
      elseif strdisplaywidth(line . ' ' . word) <= a:w
        let line .= ' ' . word
      else
        call add(out, line)
        let line = word
      endif
      while strdisplaywidth(line) > a:w
        let cut = s:fit(line, a:w)
        call add(out, cut)
        let line = strcharpart(line, strchars(cut))
      endwhile
    endfor
    if line !=# ''
      call add(out, line)
    endif
  endfor
  return out
endfunction

function! s:count(n) abort
  if a:n >= 1000
    return substitute(printf('%.1fk', a:n / 1000.0), '\.0k$', 'k', '')
  endif
  return string(a:n)
endfunction

function! s:license(item) abort
  let l = get(a:item, 'license', {})
  return type(l) == v:t_dict ? l : {}
endfunction

function! s:license_label(item) abort
  let l = s:license(a:item)
  if s:str(l, 'spdx') !=# ''
    return l.spdx
  endif
  if s:str(l, 'kind') ==# 'none'
    return 'no license'
  endif
  return s:str(l, 'name') !=# '' ? l.name : 'unknown'
endfunction

function! s:kind(item) abort
  let k = s:str(s:license(a:item), 'kind')
  return k !=# '' ? k : 'unknown'
endfunction

function! s:votes_label(item, g) abort
  if s:str(a:item, 'source') ==# 'github'
    return a:g.star . s:count(s:num(a:item, 'votes'))
  endif
  let accepted = get(a:item, 'accepted', v:false)
  let accepted = (type(accepted) == v:t_bool || type(accepted) == v:t_number) && accepted
  return a:g.up . s:count(s:num(a:item, 'votes')) . (accepted ? a:g.check : '')
endfunction

function! s:source_label(item) abort
  let src = s:str(a:item, 'source')
  return get({'stackoverflow': 'SO', 'github': 'GH'}, src, src !=# '' ? src : '?')
endfunction

function! s:title_of(item) abort
  let t = s:str(a:item, 'title')
  if s:num(a:item, 'parts') > 1
    let t = printf('%s (%d/%d)', t, s:num(a:item, 'part'), s:num(a:item, 'parts'))
  endif
  return t
endfunction

" The code to insert and copy: the pasteable copy when the core made one
" (a console session without its prompts), else the code as published.
function! s:code_of(item) abort
  let paste = s:str(a:item, 'paste')
  return paste !=# '' ? paste : s:str(a:item, 'code')
endfunction

function! s:prop_line(text, type) abort
  if a:text ==# '' || !has('textprop')
    return {'text': a:text}
  endif
  return {'text': a:text, 'props': [{'col': 1, 'length': len(a:text), 'type': a:type}]}
endfunction

function! s:msg(text, ...) abort
  let hl = a:0 ? a:1 : 'None'
  " One screen line, so no hit-enter prompt.
  let text = s:trunc(a:text, max([20, &columns - 13]))
  execute 'echohl' hl
  echomsg text
  echohl None
endfunction

" Rendering ------------------------------------------------------------------

function! s:current(S) abort
  if a:S.loading || empty(a:S.items) || a:S.closed
    return {}
  endif
  return a:S.items[a:S.idx - 1]
endfunction

function! s:prose(S, text) abort
  let bar = a:S.g.bar . ' '
  return map(s:wrap(a:text, max([10, a:S.text_w - 3])), 's:prop_line(bar . v:val, "zaxis_prose")')
endfunction

function! s:render_preview(S) abort
  let S = a:S
  if S.closed
    return
  endif
  let S.first = 1
  let item = s:current(S)
  if empty(item)
    call popup_settext(S.prev, [])
    call popup_setoptions(S.prev, {'title': ' preview ', 'firstline': 1})
    return
  endif
  let w = S.text_w
  let lines = []
  let head = s:str(item, 'url')
  if s:str(item, 'author') !=# ''
    let head .= '  by ' . item.author
  endif
  if s:code_of(item) !=# s:str(item, 'code')
    let head .= '  ' . S.g.dot . ' console session: prompts left out'
  endif
  call add(lines, s:prop_line(s:cut(head, w), 'zaxis_prose'))
  call add(lines, {'text': ''})
  " The local model's note on why this fits: its words, never the code's.
  let note = zaxis#picker#note(S, item)
  if note !=# ''
    let wrapped = s:wrap('local model: ' . note, max([10, w - 3]))
    call map(wrapped, 's:prop_line((v:key == 0 ? "* " : "  ") . v:val, "zaxis_model")')
    call extend(lines, wrapped)
    call add(lines, {'text': ''})
  endif
  " The author's words, marked and dimmed so they're never taken for code
  " (they are never copied or inserted either).
  let before = s:prose(S, s:str(item, 'text_before'))
  if !empty(before)
    call extend(lines, before)
    call add(lines, {'text': ''})
  endif
  let code_first = len(lines) + 1
  call extend(lines, map(split(s:code_of(item), "\n", 1), '{"text": v:val}'))
  let code_last = len(lines)
  let after = s:prose(S, s:str(item, 'text_after'))
  if !empty(after)
    call add(lines, {'text': ''})
    call extend(lines, after)
  endif
  call popup_settext(S.prev, lines)
  call popup_setoptions(S.prev, {
        \ 'title': ' ' . s:license_label(item) . ' ' . s:kind(item) . ' ',
        \ 'firstline': 1,
        \ })

  " Color the code as the buffer's language. 'syntax', not 'filetype', so
  " no filetype plugin or language server attaches to the preview.
  if !S.highlighted
    let S.highlighted = 1
    let ft = S.opts.lang !=# '' ? S.opts.lang : s:str(item, 'language')
    if ft =~# '^[A-Za-z0-9_.-]\+$'
      call win_execute(S.prev, 'setlocal syntax=' . ft)
    endif
  endif
  " Keep the code's syntax out of the words around it (an apostrophe in
  " them would start a string in shell code, for example).
  call win_execute(S.prev, 'silent! syntax clear ZAxisProse')
  if code_first > 1
    call win_execute(S.prev, 'syntax match ZAxisProse /\%<' . code_first . 'l.*/')
  endif
  if code_last < len(lines)
    call win_execute(S.prev, 'syntax match ZAxisProse /\%>' . code_last . 'l.*/')
  endif
endfunction

function! s:render_list(S) abort
  let S = a:S
  if S.closed
    return
  endif
  let g = S.g
  let rows = []
  if S.loading
    let rows = ['', '  Searching the web' . g.more]
    let footer = printf(' license: %s ', S.license)
  elseif empty(S.items)
    if S.error !=# ''
      let rows = ['', '  zaxis failed:']
      call extend(rows, map(s:wrap(S.error, S.list_w - 4), '"  " . v:val'))
    else
      let rows = ['', '  No snippets found.']
      for e in S.errors
        call extend(rows, map(s:wrap(s:str(e, 'source') . ': ' . s:str(e, 'error'), S.list_w - 4), '"  " . v:val'))
      endfor
    endif
    call extend(rows, ['', printf('  L   try another license filter (now: %s)', S.license), '  q   close'])
    let footer = printf(' 0 results %s license: %s ', g.dot, S.license)
  else
    let w = S.list_w
    for item in S.items
      let lic = s:pad(s:license_label(item), 12)
      let votes = s:pad(s:votes_label(item, g), 7)
      let src = s:source_label(item)
      let title = s:trunc(s:title_of(item), max([8, w - 12 - 7 - strdisplaywidth(src) - 3]))
      let text = join([lic, votes, src, title], ' ')
      let row = {'text': text}
      if has('textprop')
        let c2 = len(lic) + 2
        let c3 = c2 + len(votes) + 1
        let row.props = [
              \ {'col': 1, 'length': len(lic), 'type': get(s:KIND_PROP, s:kind(item), 'zaxis_unknown')},
              \ {'col': c2, 'length': len(votes), 'type': 'zaxis_votes'},
              \ {'col': c3, 'length': len(src), 'type': 'zaxis_source'},
              \ ]
      endif
      call add(rows, row)
    endfor
    let footer = printf(' %d results %s license: %s ', len(S.items), g.dot, S.license)
  endif
  call popup_settext(S.list, rows)
  call popup_setoptions(S.list, {'cursorline': !S.loading && !empty(S.items), 'title': s:list_title(S)})
  call popup_settext(S.list_foot, s:trunc(footer, S.list_w))
  let S.idx = 1
  call win_execute(S.list, 'call cursor(1, 1)')
  call s:render_preview(S)
endfunction

" The list's title: the question, or in :ZAxisStuck what the local model
" made of the situation, marked as the model's words.
function! s:list_title(S) abort
  let w = a:S.list_w - 4
  let st = get(a:S, 'stuck', {})
  if get(a:S.opts, 'stuck', 0) && type(st) == v:t_dict
    if a:S.loading
      return ' ' . s:trunc('local model: reading your code' . a:S.g.more, w) . ' '
    elseif s:str(st, 'summary') !=# ''
      return ' ' . s:trunc('local model: ' . st.summary, w) . ' '
    endif
  endif
  return ' ' . s:trunc(a:S.opts.query, w) . ' '
endfunction

" The local model's note on item, or ''.
function! zaxis#picker#note(S, item) abort
  if !get(a:S.opts, 'stuck', 0)
    return ''
  endif
  let notes = get(get(a:S, 'stuck', {}), 'notes', {})
  return type(notes) == v:t_dict ? s:str(notes, s:str(a:item, 'id')) : ''
endfunction

" Actions --------------------------------------------------------------------

function! zaxis#picker#close(S) abort
  let S = a:S
  if S.closed
    return
  endif
  let S.closed = 1
  for id in [S.prev_foot, S.list_foot, S.prev, S.list]
    call popup_close(id)
  endfor
endfunction

" Whether inserted code gets a credit comment. Under 'auto' that's when its
" license asks for credit; an older core without credit_required keeps it.
function! s:wants_credit(S, item) abort
  let mode = get(a:S.opts, 'credit', 'auto')
  if mode ==# 'never'
    return 0
  elseif mode ==# 'always'
    return 1
  endif
  return s:credit_required(a:item)
endfunction

function! s:credit_required(item) abort
  let req = get(a:item, 'credit_required', v:true)
  return !((type(req) == v:t_bool || type(req) == v:t_number) && !req)
endfunction

" The credit text inside the buffer's comment syntax, or '' without one.
function! s:credit_line(cs, text) abort
  let at = stridx(a:cs, '%s')
  if at < 0
    return ''
  endif
  return strpart(a:cs, 0, at) . a:text . strpart(a:cs, at + 2)
endfunction

" Insert the selected code below the cursor in the buffer the search came
" from (or in place of the cursor line if it is blank), matching its indent.
function! zaxis#picker#insert(S) abort
  let S = a:S
  let item = s:current(S)
  if empty(item)
    return
  endif
  let target = S.opts.target
  call zaxis#picker#close(S)
  if !bufexists(target.buf) || win_id2win(target.win) == 0 || winbufnr(target.win) != target.buf
    call s:msg("zaxis: the window you searched from is gone, so nothing was inserted", 'WarningMsg')
    return
  endif
  call win_gotoid(target.win)
  if !&modifiable
    call s:msg("zaxis: can't insert here: 'modifiable' is off", 'ErrorMsg')
    return
  endif

  let row = line('.')
  let cur = getline(row)
  let indent = matchstr(cur, '^\s*')
  let lines = []
  let credited = 0
  if s:wants_credit(S, item)
    let text = s:str(item, 'attribution') !=# '' ? item.attribution : s:str(item, 'url')
    let credit = s:credit_line(&commentstring, text)
    if credit !=# ''
      call add(lines, indent . credit)
      let credited = 1
    endif
  endif
  for l in split(s:code_of(item), "\n", 1)
    call add(lines, l ==# '' ? '' : indent . l)
  endfor

  let blank = cur =~# '^\s*$'
  try
    if blank
      call setline(row, lines[0])
      if len(lines) > 1
        call append(row, lines[1:])
      endif
      let last = row - 1 + len(lines)
    else
      call append(row, lines)
      let last = row + len(lines)
    endif
  catch
    call s:msg("zaxis: couldn't insert: " . v:exception, 'ErrorMsg')
    return
  endtry
  call cursor(last, 1)

  let from = 'zaxis: inserted code from ' . s:str(item, 'url')
  if credited
    call s:msg(from . ' with a credit comment')
  elseif s:wants_credit(S, item)
    call s:msg("zaxis: no 'commentstring' for this buffer, so no credit line was added", 'WarningMsg')
  elseif get(S.opts, 'credit', 'auto') !=# 'never' && !s:credit_required(item)
    call s:msg(from . ' (' . s:license_label(item) . ', free to use: no credit needed)')
  else
    call s:msg(from)
  endif
endfunction

function! zaxis#picker#yank(S) abort
  let item = s:current(a:S)
  if empty(item)
    return
  endif
  let code = s:code_of(item)
  call setreg('"', code)
  if has('clipboard')
    silent! call setreg('+', code)
  endif
  if s:credit_required(item)
    let text = s:str(item, 'attribution') !=# '' ? item.attribution : s:str(item, 'url')
    call s:msg('zaxis: copied. Credit it: ' . text)
  else
    call s:msg('zaxis: copied (' . s:license_label(item) . ', free to use)')
  endif
endfunction

function! s:open_url(url) abort
  if has('win32') || has('win32unix')
    " Not cmd /c start: cmd would split the URL at & characters.
    let cmd = ['rundll32', 'url.dll,FileProtocolHandler', a:url]
  elseif has('mac') || has('macunix')
    let cmd = ['open', a:url]
  elseif executable('wslview')
    let cmd = ['wslview', a:url]
  else
    let cmd = ['xdg-open', a:url]
  endif
  try
    let job = job_start(cmd, {'in_io': 'null', 'out_io': 'null', 'err_io': 'null', 'stoponexit': ''})
    let ok = job_status(job) !=# 'fail'
  catch
    let ok = 0
  endtry
  if ok
    call s:msg('zaxis: opening ' . a:url)
  else
    call s:msg("zaxis: couldn't open " . a:url . ' with ' . cmd[0], 'ErrorMsg')
  endif
endfunction

let s:Opener = function('s:open_url')

function! zaxis#picker#open_source(S) abort
  let url = s:str(s:current(a:S), 'url')
  " Only web pages: a result never needs a file:// or program link opened.
  if url =~? '^https\=://'
    call call(s:Opener, [url])
  endif
endfunction

function! s:on_result(S, token, res, ...) abort
  let S = a:S
  if S.closed || S.token != a:token
    " A stale answer: the picker closed or searched again since.
    return
  endif
  let S.loading = 0
  let err = a:0 && type(a:1) == v:t_string ? a:1 : ''
  if err !=# '' || type(a:res) != v:t_dict
    let S.error = err !=# '' ? err : 'zaxis returned nothing'
    call s:msg('zaxis: ' . S.error, 'ErrorMsg')
  else
    let snippets = get(a:res, 'snippets', [])
    let S.items = type(snippets) == v:t_list ? filter(copy(snippets), 'type(v:val) == v:t_dict') : []
    let errors = get(a:res, 'errors', [])
    let S.errors = type(errors) == v:t_list ? filter(copy(errors), 'type(v:val) == v:t_dict') : []
    let st = get(a:res, 'stuck', {})
    let S.stuck = type(st) == v:t_dict ? st : {}
    if s:str(S.stuck, 'fallback') !=# ''
      call s:msg('zaxis: ' . S.stuck.fallback, 'WarningMsg')
    endif
    if !empty(S.items) && !empty(S.errors)
      call s:msg('zaxis: ' . join(map(copy(S.errors), 's:str(v:val, "source") . ": " . s:str(v:val, "error")'), '; '), 'WarningMsg')
    endif
  endif
  call s:render_list(S)
  redraw
endfunction

function! s:load(S) abort
  let S = a:S
  let S.loading = 1
  let S.items = []
  let S.error = ''
  let S.errors = []
  let S.stuck = {}
  call s:render_list(S)
  let S.token += 1
  let Done = function('s:on_result', [S, S.token])
  try
    call call(S.opts.fetch, [S.license, Done])
  catch
    call Done(v:null, v:exception)
  endtry
endfunction

function! zaxis#picker#cycle_license(S) abort
  let i = index(s:LICENSE_CYCLE, a:S.license)
  let a:S.license = s:LICENSE_CYCLE[(i + 1) % len(s:LICENSE_CYCLE)]
  call s:load(a:S)
endfunction

function! s:move(S, delta) abort
  if a:S.loading || empty(a:S.items)
    return
  endif
  let idx = max([1, min([len(a:S.items), a:S.idx + a:delta])])
  if idx != a:S.idx
    let a:S.idx = idx
    call win_execute(a:S.list, 'call cursor(' . idx . ', 1)')
    call s:render_preview(a:S)
  endif
endfunction

function! s:scroll(S, dir) abort
  let total = len(getbufline(winbufnr(a:S.prev), 1, '$'))
  let last = max([1, total - a:S.height + 1])
  let first = a:S.first + a:dir * max([1, a:S.height / 2])
  let a:S.first = max([1, min([last, first])])
  call popup_setoptions(a:S.prev, {'firstline': a:S.first})
endfunction

" Keys -----------------------------------------------------------------------

function! s:filter(S, id, key) abort
  let k = a:key
  try
    if k ==# 'j' || k ==# "\<Down>" || k ==# "\<C-n>"
      call s:move(a:S, 1)
    elseif k ==# 'k' || k ==# "\<Up>" || k ==# "\<C-p>"
      call s:move(a:S, -1)
    elseif k ==# "\<CR>" || k ==# "\<kEnter>"
      call zaxis#picker#insert(a:S)
    elseif k ==# 'y'
      call zaxis#picker#yank(a:S)
    elseif k ==# 'o'
      call zaxis#picker#open_source(a:S)
    elseif k ==# 'L'
      call zaxis#picker#cycle_license(a:S)
    elseif k ==# "\<C-d>"
      call s:scroll(a:S, 1)
    elseif k ==# "\<C-u>"
      call s:scroll(a:S, -1)
    elseif k ==# 'q' || k ==# "\<Esc>"
      call zaxis#picker#close(a:S)
    endif
  catch
    call zaxis#picker#close(a:S)
    call s:msg('zaxis: ' . v:exception, 'ErrorMsg')
  endtry
  " Every key goes to the picker while it is open, like a menu.
  return 1
endfunction

" Opening --------------------------------------------------------------------

" opts: {
"   'query': the question,
"   'lang': the buffer's filetype ('' for none),
"   'target': {'buf': bufnr, 'win': window id} to insert into,
"   'license': the first license filter,
"   'credit': 'auto' | 'always' | 'never',
"   'fetch': Funcref(license, Done); Done(result) or Done(v:null, error)
" }
" Returns the picker's state, for tests.
function! zaxis#picker#open(opts) abort
  call s:setup()
  let g = s:glyphs()
  let S = {'opts': a:opts, 'items': [], 'idx': 1, 'first': 1, 'g': g,
        \ 'license': get(a:opts, 'license', 'any'), 'loading': 1, 'error': '',
        \ 'errors': [], 'closed': 0, 'token': 0, 'highlighted': 0}
  let lang = get(a:opts, 'lang', '')
  let S.opts.lang = type(lang) == v:t_string ? lang : ''

  let cols = &columns
  let rows = &lines - &cmdheight
  let total_w = max([60, min([cols - 2, float2nr(cols * 0.9)])])
  let height = max([8, min([rows - 4, float2nr(rows * 0.7)])])
  let row = max([0, (rows - height) / 2 - 1])
  let col = max([0, (cols - total_w) / 2])
  let list_w = max([36, float2nr(total_w * 0.45)])
  " Each popup adds 2 border columns; the preview also has 1 of padding
  " each side.
  let prev_w = max([20, total_w - list_w - 4])
  let S.list_w = list_w
  let S.text_w = prev_w - 2
  let S.height = height

  " No scrollbars: one would widen a popup over its neighbour.
  let base = {
        \ 'line': row + 1, 'pos': 'topleft', 'fixed': 1,
        \ 'minheight': height, 'maxheight': height,
        \ 'border': [1, 1, 1, 1], 'borderchars': g.border,
        \ 'highlight': 'ZAxisNormal', 'borderhighlight': ['ZAxisBorder'],
        \ 'wrap': 0, 'zindex': 100,
        \ 'scrollbar': 0,
        \ }
  let S.list = popup_create([], extend(copy(base), {
        \ 'col': col + 1,
        \ 'minwidth': list_w, 'maxwidth': list_w,
        \ 'title': ' ' . s:trunc(S.opts.query, list_w - 4) . ' ',
        \ 'cursorline': 0, 'mapping': 0,
        \ 'filter': function('s:filter', [S]),
        \ 'callback': {id, result -> zaxis#picker#close(S)},
        \ }))
  let prev_col = col + 1 + list_w + 2
  let S.prev = popup_create([], extend(copy(base), {
        \ 'col': prev_col,
        \ 'minwidth': prev_w - 2, 'maxwidth': prev_w - 2,
        \ 'padding': [0, 1, 0, 1],
        \ 'title': ' preview ',
        \ }))
  " Vim popups have no footer: these sit on the bottom borders.
  let bottom = row + 1 + height + 1
  let foot = {'line': bottom, 'pos': 'topright', 'fixed': 1, 'wrap': 0,
        \ 'highlight': 'ZAxisBorder', 'zindex': 101}
  let S.list_foot = popup_create(' ', extend(copy(foot), {'col': col + 1 + list_w}))
  let keys = printf(' %s insert  y copy  o open source  L license  q close ', g.enter)
  if strdisplaywidth(keys) > prev_w
    let keys = printf(' %s insert  y copy  o open  L license  q close ', g.enter)
  endif
  let S.prev_foot = popup_create(s:cut(keys, prev_w), extend(copy(foot), {'col': prev_col + prev_w}))

  call s:load(S)
  return S
endfunction

" For tests --------------------------------------------------------------------

" Press a key in the picker, as the popup filter would get it.
function! zaxis#picker#key(S, key) abort
  return s:filter(a:S, a:S.list, a:key)
endfunction

" Replace what o uses to open a URL (a Funcref taking the URL); returns the old.
function! zaxis#picker#set_opener(F) abort
  let Old = s:Opener
  let s:Opener = a:F
  return Old
endfunction

let &cpo = s:save_cpo
unlet s:save_cpo
