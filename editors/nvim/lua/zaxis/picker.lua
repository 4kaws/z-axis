-- A picker with no dependencies: results on the left, the code on the right,
-- and each snippet's license, author and source always on screen.
local P = {}

local ns = vim.api.nvim_create_namespace("zaxis")
local LICENSE_CYCLE = { "any", "permissive", "known" }

local KIND_HL = {
  ["public-domain"] = "DiagnosticOk",
  permissive = "DiagnosticOk",
  ["weak-copyleft"] = "DiagnosticWarn",
  ["share-alike"] = "DiagnosticWarn",
  copyleft = "DiagnosticError",
  none = "DiagnosticError",
  unknown = "Comment",
}

local KEYS_HELP = " ⏎ insert  y copy  o open source  L license  q close "

-- Text helpers -------------------------------------------------------------

local width = vim.fn.strdisplaywidth

--- Cut s to at most w display cells, ending with … when cut.
local function trunc(s, w)
  s = (s or ""):gsub("%s+", " ")
  if width(s) <= w then
    return s
  end
  local n = vim.fn.strchars(s)
  local out = s
  while n > 0 and width(out) > w - 1 do
    n = n - 1
    out = vim.fn.strcharpart(s, 0, n)
  end
  return out .. "…"
end

--- Cut or pad s to exactly w display cells.
local function pad(s, w)
  s = trunc(s, w)
  return s .. string.rep(" ", w - width(s))
end

local function count(n)
  n = n or 0
  if n >= 1000 then
    return (("%.1fk"):format(n / 1000):gsub("%.0k$", "k"))
  end
  return tostring(n)
end

local function license_label(item)
  local l = item.license or {}
  if l.spdx and l.spdx ~= "" then
    return l.spdx
  end
  return l.kind == "none" and "no license" or (l.name or "unknown")
end

local function votes_label(item)
  if item.source == "github" then
    return "★" .. count(item.votes)
  end
  return "▲" .. count(item.votes) .. (item.accepted and "✓" or "")
end

local function source_label(item)
  return ({ stackoverflow = "SO", github = "GH" })[item.source] or item.source or "?"
end

--- The code to insert or copy: a console session comes without its prompts,
--- its output kept as comments.
local function code_of(item)
  if type(item.paste) == "string" and item.paste ~= "" then
    return item.paste
  end
  return item.code or ""
end

--- Wrap text to w display cells; each "\n" starts a new paragraph.
local function wrap(text, w)
  local out = {}
  for para in (text .. "\n"):gmatch("(.-)\n") do
    local line = ""
    for word in para:gmatch("%S+") do
      if line ~= "" and width(line) + 1 + width(word) > w then
        table.insert(out, line)
        line = word
      else
        line = line == "" and word or (line .. " " .. word)
      end
    end
    if line ~= "" then
      table.insert(out, line)
    end
  end
  return out
end

--- The author's words as virtual lines: dimmed and marked, so they're never
--- taken for code (and never yanked or inserted).
local function prose_lines(text, w)
  local v = {}
  for _, l in ipairs(wrap(text, math.max(10, w - 3))) do
    table.insert(v, { { "│ " .. l, "Comment" } })
  end
  return v
end

local function title_of(item)
  local t = item.title or ""
  if (item.parts or 0) > 1 then
    t = ("%s (%d/%d)"):format(t, item.part, item.parts)
  end
  return t
end

-- Buffers and windows ------------------------------------------------------

local function scratch()
  local b = vim.api.nvim_create_buf(false, true)
  vim.bo[b].bufhidden = "wipe"
  vim.bo[b].modifiable = false
  return b
end

local function set_lines(buf, lines)
  vim.bo[buf].modifiable = true
  vim.api.nvim_buf_set_lines(buf, 0, -1, false, lines)
  vim.bo[buf].modifiable = false
end

local function valid(win)
  return win and vim.api.nvim_win_is_valid(win)
end

--- Highlight code with treesitter if a parser exists, else with syntax.
--- (Setting 'filetype' would start language servers on the preview.)
local function highlight(buf, ft)
  if not ft or ft == "" then
    return
  end
  local lang = vim.treesitter.language.get_lang(ft) or ft
  if not pcall(vim.treesitter.start, buf, lang) then
    vim.bo[buf].syntax = ft
  end
end

local function current(S)
  if S.loading or #S.items == 0 or not valid(S.list_win) then
    return nil
  end
  return S.items[vim.api.nvim_win_get_cursor(S.list_win)[1]]
end

-- Rendering ----------------------------------------------------------------

local function render_preview(S)
  if not valid(S.prev_win) then
    return
  end
  local item = current(S)
  if not item then
    set_lines(S.prev_buf, {})
    vim.api.nvim_win_set_config(S.prev_win, { title = " preview ", title_pos = "left" })
    vim.wo[S.prev_win].winbar = ""
    return
  end
  local lines = vim.split(code_of(item), "\n", { plain = true })
  set_lines(S.prev_buf, lines)
  vim.api.nvim_buf_clear_namespace(S.prev_buf, ns, 0, -1)
  local w = vim.api.nvim_win_get_width(S.prev_win)
  local above = 0
  local v = {}
  -- The local model's note on why this fits: its words, never the code's.
  local note = P.note(S, item)
  if note then
    for i, l in ipairs(wrap("local model: " .. note, math.max(10, w - 3))) do
      table.insert(v, { { (i == 1 and "✦ " or "  ") .. l, "DiagnosticInfo" } })
    end
    table.insert(v, { { " " } })
  end
  if type(item.text_before) == "string" and item.text_before ~= "" then
    vim.list_extend(v, prose_lines(item.text_before, w))
    table.insert(v, { { " " } })
  end
  if #v > 0 then
    vim.api.nvim_buf_set_extmark(S.prev_buf, ns, 0, 0, { virt_lines = v, virt_lines_above = true })
    above = #v
  end
  if type(item.text_after) == "string" and item.text_after ~= "" then
    local v = prose_lines(item.text_after, w)
    table.insert(v, 1, { { " " } })
    vim.api.nvim_buf_set_extmark(S.prev_buf, ns, #lines - 1, 0, { virt_lines = v })
  end
  if not S.highlighted then
    highlight(S.prev_buf, (S.opts.lang ~= "" and S.opts.lang) or item.language)
    S.highlighted = true
  end
  local l = item.license or {}
  vim.api.nvim_win_set_config(S.prev_win, {
    title = {
      { " " .. license_label(item) .. " ", KIND_HL[l.kind] or "Comment" },
      { (l.kind or "unknown") .. " ", "FloatTitle" },
    },
    title_pos = "left",
  })
  local bar = item.url or ""
  if item.author and item.author ~= "" then
    bar = bar .. "  by " .. item.author
  end
  if code_of(item) ~= (item.code or "") then
    bar = bar .. "  · console session: prompts left out"
  end
  vim.wo[S.prev_win].winbar = "%#Comment# " .. bar:gsub("%%", "%%%%")
  vim.api.nvim_win_set_cursor(S.prev_win, { 1, 0 })
  if above > 0 then
    -- Lines above the first one only show when the view says so.
    vim.api.nvim_win_call(S.prev_win, function()
      vim.fn.winrestview({ topline = 1, topfill = above })
    end)
  end
end

--- The local model's note on item, in "I'm stuck here", or nil.
function P.note(S, item)
  local notes = S.opts.stuck and type(S.stuck) == "table" and S.stuck.notes
  local n = type(notes) == "table" and item.id and notes[item.id]
  return type(n) == "string" and n ~= "" and n or nil
end

--- In "I'm stuck here", the list's top line says what the local model made
--- of the situation, marked as the model's words.
local function render_header(S)
  if not S.opts.stuck or not valid(S.list_win) then
    return
  end
  local esc = function(t) return (tostring(t):gsub("%%", "%%%%")) end
  local st = S.stuck
  local bar
  if S.loading then
    bar = "%#DiagnosticInfo# ✦ local model: %#Comment#reading your code, then searching…"
  elseif type(st) == "table" and type(st.summary) == "string" and st.summary ~= "" then
    bar = "%#DiagnosticInfo# ✦ local model: %#Normal#" .. esc(st.summary)
  elseif type(st) == "table" and type(st.fallback) == "string" and st.fallback ~= "" then
    bar = "%#DiagnosticWarn# ✦ " .. esc(st.fallback)
  else
    bar = ""
  end
  vim.wo[S.list_win].winbar = bar
end

local function render_list(S)
  vim.api.nvim_buf_clear_namespace(S.list_buf, ns, 0, -1)
  render_header(S)
  local footer
  if S.loading then
    set_lines(S.list_buf, { "", "  Searching the web…" })
    footer = (" license: %s "):format(S.license)
  elseif #S.items == 0 then
    set_lines(S.list_buf, {
      "",
      "  No snippets found.",
      "",
      ("  L   try another license filter (now: %s)"):format(S.license),
      "  q   close",
    })
    footer = (" 0 results · license: %s "):format(S.license)
  else
    local w = vim.api.nvim_win_get_width(S.list_win)
    local lines, marks = {}, {}
    for i, item in ipairs(S.items) do
      local lic = pad(license_label(item), 12)
      local votes = pad(votes_label(item), 7)
      local src = source_label(item)
      local title = trunc(title_of(item), math.max(8, w - 12 - 7 - #src - 3))
      lines[i] = table.concat({ lic, votes, src, title }, " ")
      local c1 = #lic
      local c2 = c1 + 1 + #votes
      local c3 = c2 + 1 + #src
      marks[i] = {
        { 0, c1, KIND_HL[(item.license or {}).kind] or "Comment" },
        { c1 + 1, c2, "Number" },
        { c2 + 1, c3, "Comment" },
      }
    end
    set_lines(S.list_buf, lines)
    for i, m in ipairs(marks) do
      for _, span in ipairs(m) do
        vim.api.nvim_buf_set_extmark(S.list_buf, ns, i - 1, span[1], { end_col = span[2], hl_group = span[3] })
      end
    end
    footer = (" %d results · license: %s "):format(#S.items, S.license)
  end
  vim.api.nvim_win_set_config(S.list_win, { footer = footer, footer_pos = "right" })
  vim.api.nvim_win_set_cursor(S.list_win, { 1, 0 })
  render_preview(S)
end

-- Actions ------------------------------------------------------------------

function P.close(S)
  if S.closed then
    return
  end
  S.closed = true
  pcall(vim.api.nvim_del_augroup_by_id, S.augroup)
  for _, win in ipairs({ S.prev_win, S.list_win }) do
    if valid(win) then
      pcall(vim.api.nvim_win_close, win, true)
    end
  end
  if valid(S.opts.target.win) then
    vim.api.nvim_set_current_win(S.opts.target.win)
  end
end

--- Whether inserted code gets a credit comment. Under "auto" that's when its
--- license asks for credit; an older core without credit_required keeps it.
local function wants_credit(S, item)
  local mode = S.opts.credit or "auto"
  if mode == "never" then
    return false
  elseif mode == "always" then
    return true
  end
  return item.credit_required ~= false
end

local function credit_line(buf, text)
  local cs = vim.bo[buf].commentstring
  if not cs or not cs:find("%%s") then
    return nil
  end
  return (cs:gsub("%%s", function() return text end))
end

--- Insert the selected code below the cursor in the buffer the search came
--- from (or in place of the cursor line if it is blank), matching its indent.
function P.insert(S)
  local item = current(S)
  if not item then
    return
  end
  local target = S.opts.target
  P.close(S)
  if not vim.api.nvim_buf_is_valid(target.buf) or not valid(target.win) then
    return
  end

  local row = vim.api.nvim_win_get_cursor(target.win)[1]
  local cur = vim.api.nvim_buf_get_lines(target.buf, row - 1, row, false)[1] or ""
  local indent = cur:match("^%s*")
  local lines = {}
  if wants_credit(S, item) then
    local credit = credit_line(target.buf, item.attribution or item.url)
    if credit then
      table.insert(lines, indent .. credit)
    else
      vim.notify("zaxis: no 'commentstring' for this buffer, so no credit line was added", vim.log.levels.WARN)
    end
  end
  for _, l in ipairs(vim.split(code_of(item), "\n", { plain = true })) do
    table.insert(lines, l == "" and "" or indent .. l)
  end

  local blank = cur:match("^%s*$") ~= nil
  local start = blank and row - 1 or row
  local ok, err = pcall(vim.api.nvim_buf_set_lines, target.buf, start, blank and row or row, false, lines)
  if not ok then
    vim.notify("zaxis: couldn't insert: " .. tostring(err), vim.log.levels.ERROR)
    return
  end
  vim.api.nvim_win_set_cursor(target.win, { start + #lines, 0 })
  vim.notify("zaxis: inserted code from " .. (item.url or "?"))
end

function P.yank(S)
  local item = current(S)
  if not item then
    return
  end
  vim.fn.setreg('"', code_of(item))
  pcall(vim.fn.setreg, "+", code_of(item))
  if item.credit_required ~= false then
    vim.notify("zaxis: copied. Credit it: " .. (item.attribution or item.url or ""))
  else
    vim.notify("zaxis: copied (" .. license_label(item) .. ", free to use)")
  end
end

function P.open_source(S)
  local item = current(S)
  -- Only web pages: a result never needs a file:// or program link opened.
  if item and type(item.url) == "string" and item.url:lower():match("^https?://") then
    local ok, err = pcall(vim.ui.open, item.url)
    if not ok then
      vim.notify("zaxis: couldn't open " .. item.url .. ": " .. tostring(err), vim.log.levels.ERROR)
    end
  end
end

function P.load(S)
  S.loading, S.items, S.stuck = true, {}, nil
  render_list(S)
  local token = {}
  S.token = token
  S.opts.fetch(S.license, function(res, err)
    if S.closed or S.token ~= token then
      return
    end
    S.loading = false
    if err then
      vim.notify("zaxis: " .. err, vim.log.levels.ERROR)
    else
      S.items = res.snippets or {}
      S.stuck = res.stuck
      if type(S.stuck) == "table" and type(S.stuck.fallback) == "string" and S.stuck.fallback ~= "" then
        vim.notify("zaxis: " .. S.stuck.fallback, vim.log.levels.WARN)
      end
      for _, e in ipairs(res.errors or {}) do
        vim.notify(("zaxis: %s: %s"):format(e.source, e.error), vim.log.levels.WARN)
      end
    end
    render_list(S)
  end)
end

function P.cycle_license(S)
  local next_filter = LICENSE_CYCLE[1]
  for i, f in ipairs(LICENSE_CYCLE) do
    if f == S.license then
      next_filter = LICENSE_CYCLE[i % #LICENSE_CYCLE + 1]
    end
  end
  S.license = next_filter
  P.load(S)
end

local function scroll_preview(S, key)
  if valid(S.prev_win) then
    vim.api.nvim_win_call(S.prev_win, function()
      vim.cmd.normal({ args = { vim.keycode(key) }, bang = true })
    end)
  end
end

-- Opening ------------------------------------------------------------------

---@param opts { query: string, lang: string, target: { buf: integer, win: integer },
---  license: string, credit?: "auto"|"always"|"never", stuck?: boolean,
---  fetch: fun(license: string, cb: fun(res: table|nil, err: string|nil)) }
---@return table state, for tests
function P.open(opts)
  local S = { opts = opts, items = {}, license = opts.license or "any", loading = true }

  local cols = vim.o.columns
  local rows = vim.o.lines - vim.o.cmdheight
  local total_w = math.max(60, math.min(cols - 2, math.floor(cols * 0.9)))
  local height = math.max(8, math.min(rows - 4, math.floor(rows * 0.7)))
  local row = math.max(0, math.floor((rows - height) / 2) - 1)
  local col = math.max(0, math.floor((cols - total_w) / 2))
  local list_w = math.max(36, math.floor(total_w * 0.45))
  local prev_w = math.max(20, total_w - list_w - 4) -- each window adds 2 border columns

  S.list_buf, S.prev_buf = scratch(), scratch()
  vim.bo[S.list_buf].filetype = "zaxis"

  local base = { relative = "editor", style = "minimal", border = "rounded", row = row, height = height }
  S.list_win = vim.api.nvim_open_win(S.list_buf, true, vim.tbl_extend("force", base, {
    col = col,
    width = list_w,
    title = " " .. trunc(opts.query, list_w - 4) .. " ",
    title_pos = "left",
    footer = " ",
    footer_pos = "right",
  }))
  S.prev_win = vim.api.nvim_open_win(S.prev_buf, false, vim.tbl_extend("force", base, {
    col = col + list_w + 2,
    width = prev_w,
    title = " preview ",
    title_pos = "left",
    footer = KEYS_HELP,
    footer_pos = "right",
    focusable = false,
  }))
  vim.wo[S.list_win].cursorline = true
  vim.wo[S.list_win].wrap = false
  vim.wo[S.prev_win].wrap = false

  local function map(lhs, fn)
    vim.keymap.set("n", lhs, function() fn(S) end, { buffer = S.list_buf, nowait = true, silent = true })
  end
  map("<CR>", P.insert)
  map("y", P.yank)
  map("o", P.open_source)
  map("L", P.cycle_license)
  map("q", P.close)
  map("<Esc>", P.close)
  map("<C-d>", function() scroll_preview(S, "<C-d>") end)
  map("<C-u>", function() scroll_preview(S, "<C-u>") end)

  S.augroup = vim.api.nvim_create_augroup("zaxis_picker", { clear = true })
  vim.api.nvim_create_autocmd("CursorMoved", {
    group = S.augroup,
    buffer = S.list_buf,
    callback = function() render_preview(S) end,
  })
  -- Close when focus goes anywhere else.
  vim.api.nvim_create_autocmd("WinEnter", {
    group = S.augroup,
    callback = function()
      local w = vim.api.nvim_get_current_win()
      if w ~= S.list_win and w ~= S.prev_win then
        P.close(S)
      end
    end,
  })

  P.load(S)
  return S
end

P._render_preview = render_preview

return P
