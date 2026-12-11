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
"     \ 'local_model': v:false, " :ZAxisStuck, "I'm stuck here": a model on
"     \                      " your own computer (Ollama, LM Studio or
"     \                      " llama-server) reads the code around the
"     \                      " cursor and puts the snippets that fit first.
"     \                      " It never writes code. v:true for the
"     \                      " defaults, or {'url': 'http://localhost:11434/v1',
"     \                      " 'name': 'qwen2.5-coder:7b', 'timeout': 20}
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
      \ 'local_model': v:false,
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
  let lm = get(a:opts, 'stuck', v:null)
  if type(lm) == v:t_dict
    call extend(args, ['--stuck'] + s:model_args(lm))
    if get(lm, 'timeout', 0) > 0
      call extend(args, ['--model-timeout', printf('%ds', lm.timeout)])
    endif
  endif
  call extend(args, ['--', a:query])
  return args
endfunction

function! s:model_args(lm) abort
  let args = []
  if type(get(a:lm, 'url', 0)) == v:t_string
    call extend(args, ['--model-url', a:lm.url])
  endif
  if type(get(a:lm, 'name', 0)) == v:t_string
    call extend(args, ['--model', a:lm.name])
  endif
  return args
endfunction

" The local model's settings, or v:null when "I'm stuck here" is off.
function! zaxis#local_model() abort
  let lm = zaxis#config().local_model
  if type(lm) == v:t_dict
    return lm
  endif
  return (type(lm) == v:t_bool || type(lm) == v:t_number) && lm ? {} : v:null
endfunction

" Load the local model in the background while the question is typed (a
" first load from disk can be slow), and say early if it isn't there.
function! zaxis#warm(lm) abort
  let args = s:command(zaxis#config()) + ['check-model', '--json'] + s:model_args(a:lm)
  if !executable(args[0])
    return
  endif
  let out = []
  try
    call job_start(args, {'in_io': 'null', 'out_mode': 'raw',
          \ 'out_cb': {ch, msg -> add(out, msg)},
          \ 'exit_cb': {job, status -> s:warmed(out, status)}})
  catch
  endtry
endfunction

function! s:warmed(out, status) abort
  if a:status == 0
    return
  endif
  try
    let res = json_decode(join(a:out, ''))
  catch
    let res = {}
  endtry
  let msg = type(res) == v:t_dict ? get(res, 'error', '') : ''
  echohl WarningMsg
  echomsg 'zaxis: local model: ' . (type(msg) == v:t_string && msg !=# '' ? msg : 'no answer')
  echohl None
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
" state (for tests), or {} when nothing was searched. A second argument,
" the local model's settings, makes it "I'm stuck here" (see zaxis#stuck).
function! zaxis#search(...) abort
  let query = trim(a:0 ? a:1 : '')
  let lm = a:0 > 1 ? a:2 : v:null
  if query ==# ''
    let query = trim(input(type(lm) == v:t_dict ? 'Stuck on which step? ' : 'Find code: '))
    redraw
    if query ==# ''
      return {}
    endif
  endif
  let cfg = zaxis#config()
  let opts = {'lang': &filetype, 'limit': cfg.limit}
  " :ZAxisStuck is asked to read the code, so it does even with context off.
  if cfg.context || type(lm) == v:t_dict
    let opts.code = join(getline(1, '$'), "\n")
    let opts.cursor = line('.')
  endif
  if type(lm) == v:t_dict
    let opts.stuck = lm
  endif
  return zaxis#picker#open({
        \ 'query': query,
        \ 'lang': &filetype,
        \ 'target': {'buf': bufnr('%'), 'win': win_getid()},
        \ 'license': cfg.license,
        \ 'credit': cfg.credit,
        \ 'stuck': type(lm) == v:t_dict,
        \ 'fetch': function('zaxis#fetch', [query, opts]),
        \ })
endfunction

" :ZAxisStuck [question]: "I'm stuck here". A model on this computer reads
" the code around the cursor and the question, and puts what fits first.
function! zaxis#stuck(...) abort
  let lm = zaxis#local_model()
  if type(lm) != v:t_dict
    echohl WarningMsg
    echomsg "zaxis: :ZAxisStuck uses a model running on your own computer (Ollama, LM Studio or llama-server). Turn it on with let g:zaxis = {'local_model': v:true}"
    echohl None
    return {}
  endif
  let query = trim(a:0 ? a:1 : '')
  if query ==# ''
    call zaxis#warm(lm)
  endif
  return zaxis#search(query, lm)
endfunction

let &cpo = s:save_cpo
unlet s:save_cpo
