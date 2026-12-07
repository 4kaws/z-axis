" zaxis: find code that people published on the web, see its license and
" author, and insert it with credit. Nothing here generates code: all the
" searching is done by the zaxis program, and this file only runs it.
"
" Settings, all optional (put them in your vimrc):
"   let g:zaxis = {
"     \ 'cmd': 'zaxis',      " a command on PATH, a full path, or a list such
"     \                      " as ['go', 'run', '/path/to/z-axis/cmd/zaxis']
"     \ 'license': 'any',    " licenses shown first: 'any', 'permissive',
"     \                      " 'known', a kind such as 'share-alike', or SPDX
"     \                      " ids like 'MIT,Apache-2.0'
"     \ 'limit': 30,
"     \ 'credit': 'auto',    " a one-line credit comment above inserted code:
"     \                      " 'auto' only when the license asks for credit,
"     \                      " 'always', or 'never'
"     \ 'web': v:false,      " also search docs, tutorials and blogs: v:true,
"     \                      " or an engine name: 'duckduckgo', 'searxng',
"     \                      " 'brave' or 'claude' (an AI model, optional)
"     \ 'context': v:true,   " fit results to the libraries used near the
"     \                      " cursor; the buffer stays on your computer
"     \ }

let s:save_cpo = &cpo
set cpo&vim

let s:defaults = {
      \ 'cmd': 'zaxis',
      \ 'license': 'any',
      \ 'limit': 30,
      \ 'credit': 'auto',
      \ 'web': v:false,
      \ 'context': v:true,
      \ }

" The settings: g:zaxis over the defaults.
function! zaxis#config() abort
  let cfg = copy(s:defaults)
  let user = get(g:, 'zaxis', {})
  if type(user) == v:t_dict
    call extend(cfg, user)
  endif
  return cfg
endfunction

function! s:command(cfg) abort
  let cmd = a:cfg.cmd
  if type(cmd) == v:t_list
    return copy(cmd)
  endif
  return [cmd]
endfunction

" The command line that runs the core.
" opts: {'lang': ..., 'limit': ..., 'code': buffer text, 'cursor': line}
function! zaxis#args(query, opts, license) abort
  let cfg = zaxis#config()
  let args = s:command(cfg)
  call extend(args, ['search', '--json',
        \ '--limit', printf('%d', get(a:opts, 'limit', cfg.limit)),
        \ '--license', a:license])
  let lang = get(a:opts, 'lang', '')
  if type(lang) == v:t_string && lang !=# ''
    call extend(args, ['--lang', lang])
  endif
  let web = cfg.web
  if type(web) == v:t_string && web !=# ''
    call extend(args, ['--engine', web])
  elseif (type(web) == v:t_bool || type(web) == v:t_number) && web
    call add(args, '--web')
  endif
  if type(get(a:opts, 'code', v:null)) == v:t_string && get(a:opts, 'cursor', 0) > 0
    call extend(args, ['--context', '-', '--cursor', printf('%d', a:opts.cursor)])
  endif
  call extend(args, ['--', a:query])
  return args
endfunction

" Run the core without blocking. Calls Done(result) when it printed JSON,
" or Done(v:null, message) when it failed. Usable as a picker fetch function:
" function('zaxis#fetch', [query, opts]) is called with (license, Done).
function! zaxis#fetch(query, opts, license, Done) abort
  let args = zaxis#args(a:query, a:opts, a:license)
  let code = get(a:opts, 'code', v:null)
  let feed = type(code) == v:t_string && index(args, '--context') >= 0
  if !executable(args[0])
    call a:Done(v:null, printf("can't find %s. Set g:zaxis.cmd to the zaxis program's full path", args[0]))
    return v:null
  endif
  let ctx = {'out': [], 'err': [], 'status': -1, 'exited': 0, 'closed': 0,
        \ 'done': 0, 'Done': a:Done}
  let job_opts = {
        \ 'in_io': feed ? 'pipe' : 'null',
        \ 'in_mode': 'raw', 'out_mode': 'raw', 'err_mode': 'raw',
        \ 'out_cb': function('s:on_out', [ctx]),
        \ 'err_cb': function('s:on_err', [ctx]),
        \ 'close_cb': function('s:on_close', [ctx]),
        \ 'exit_cb': function('s:on_exit', [ctx]),
        \ }
  try
    let job = job_start(args, job_opts)
  catch
    call s:finish(ctx, printf("couldn't run %s (%s). Set g:zaxis.cmd", args[0], v:exception))
    return v:null
  endtry
  if job_status(job) ==# 'fail'
    call s:finish(ctx, printf("couldn't run %s. Set g:zaxis.cmd", args[0]))
    return job
  endif
  if feed
    " The buffer goes to zaxis's stdin; it never leaves this computer.
    try
      call ch_sendraw(job, code . "\n")
      call ch_close_in(job)
    catch
      " zaxis exited before reading it all; its exit status says why.
    endtry
  endif
  return job
endfunction

function! s:on_out(ctx, ch, msg) abort
  call add(a:ctx.out, a:msg)
endfunction

function! s:on_err(ctx, ch, msg) abort
  call add(a:ctx.err, a:msg)
endfunction

" Output and exit status arrive in either order; finish when both are in.
function! s:on_close(ctx, ch) abort
  let a:ctx.closed = 1
  if a:ctx.exited
    call s:finish(a:ctx, '')
  endif
endfunction

function! s:on_exit(ctx, job, status) abort
  let a:ctx.status = a:status
  let a:ctx.exited = 1
  if a:ctx.closed
    call s:finish(a:ctx, '')
  endif
endfunction

function! s:finish(ctx, failure) abort
  if a:ctx.done
    return
  endif
  let a:ctx.done = 1
  if a:failure !=# ''
    return call(a:ctx.Done, [v:null, a:failure])
  endif
  if a:ctx.status != 0
    let msg = trim(join(a:ctx.err, ''))
    return call(a:ctx.Done, [v:null, msg !=# "" ? msg : "zaxis exited with code " . a:ctx.status])
  endif
  try
    let res = json_decode(join(a:ctx.out, ''))
  catch
    let res = v:null
  endtry
  if type(res) != v:t_dict
    return call(a:ctx.Done, [v:null, "zaxis printed something that isn't JSON"])
  endif
  call call(a:ctx.Done, [res])
endfunction

" :ZAxis [question]. With no question, ask for one. Returns the picker's
" state (for tests), or {} when nothing was searched.
function! zaxis#search(...) abort
  let query = trim(a:0 ? a:1 : '')
  if query ==# ''
    let query = trim(input('Find code: '))
    redraw
    if query ==# ''
      return {}
    endif
  endif
  let cfg = zaxis#config()
  let opts = {'lang': &filetype, 'limit': cfg.limit}
  if cfg.context
    let opts.code = join(getline(1, '$'), "\n")
    let opts.cursor = line('.')
  endif
  return zaxis#picker#open({
        \ 'query': query,
        \ 'lang': &filetype,
        \ 'target': {'buf': bufnr('%'), 'win': win_getid()},
        \ 'license': cfg.license,
        \ 'credit': cfg.credit,
        \ 'fetch': function('zaxis#fetch', [query, opts]),
        \ })
endfunction

let &cpo = s:save_cpo
unlet s:save_cpo
