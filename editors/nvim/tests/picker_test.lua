-- Run: nvim --headless --clean -l editors/nvim/tests/picker_test.lua
-- Drives the picker with canned results; needs no network or zaxis binary.
local root = vim.fn.fnamemodify(debug.getinfo(1, "S").source:sub(2), ":p:h:h")
vim.opt.rtp:prepend(root)

local failures = 0
local function check(cond, msg)
  if cond then
    io.stdout:write("ok    " .. msg .. "\n")
  else
    failures = failures + 1
    io.stdout:write("FAIL  " .. msg .. "\n")
  end
end

local fixture = {
  query = "reverse a list",
  snippets = {
    {
      source = "stackoverflow",
      title = "How do I reverse a list?",
      code = "xs[::-1]",
      url = "https://stackoverflow.com/a/1",
      author = "ann",
      license = { spdx = "CC-BY-SA-4.0", name = "CC BY-SA 4.0", kind = "share-alike" },
      votes = 1739,
      accepted = true,
      attribution = "Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)",
      credit_required = true,
    },
    {
      source = "github",
      title = "alice/tools: rev.py",
      code = "def rev(xs):\n    return list(reversed(xs))",
      url = "https://github.com/alice/tools/blob/main/rev.py",
      author = "alice",
      license = { spdx = "MIT", name = "MIT License", kind = "permissive" },
      votes = 42,
      attribution = "Source: https://github.com/alice/tools/blob/main/rev.py by alice (license: MIT)",
      credit_required = false,
    },
  },
}

local buf = vim.api.nvim_get_current_buf()
vim.bo[buf].commentstring = "# %s"
vim.api.nvim_buf_set_lines(buf, 0, -1, false, { "def f(xs):", "    " })
vim.api.nvim_win_set_cursor(0, { 2, 0 })

local picker = require("zaxis.picker")
local fetched = {}
local S = picker.open({
  query = "reverse a list",
  lang = "python",
  target = { buf = buf, win = vim.api.nvim_get_current_win() },
  license = "any",
  fetch = function(license, cb)
    table.insert(fetched, license)
    cb(fixture)
  end,
})

check(#fetched == 1 and fetched[1] == "any", "fetches once with the default license filter")

local list = vim.api.nvim_buf_get_lines(S.list_buf, 0, -1, false)
check(#list == 2, "lists both results")
check(list[1]:find("CC-BY-SA-4.0", 1, true) and list[1]:find("▲1.7k✓", 1, true) and list[1]:find(" SO ", 1, true),
  "row 1 shows license, votes and source: " .. list[1])
check(list[2]:find("MIT", 1, true) and list[2]:find("★42", 1, true) and list[2]:find(" GH ", 1, true),
  "row 2 shows license, stars and source: " .. list[2])
check(vim.api.nvim_win_get_config(S.list_win).footer ~= nil, "list footer is set")

local prev = vim.api.nvim_buf_get_lines(S.prev_buf, 0, -1, false)
check(prev[1] == "xs[::-1]", "preview shows the first snippet")
local title = vim.api.nvim_win_get_config(S.prev_win).title
check(type(title) == "table" and title[1][1]:find("CC-BY-SA-4.0", 1, true) ~= nil, "preview title shows the license")
check(vim.wo[S.prev_win].winbar:find("stackoverflow.com/a/1", 1, true) ~= nil, "preview winbar shows the source")

-- CursorMoved needs the main loop, which -l doesn't run between calls.
vim.api.nvim_win_set_cursor(S.list_win, { 2, 0 })
picker._render_preview(S)
prev = vim.api.nvim_buf_get_lines(S.prev_buf, 0, -1, false)
check(prev[1] == "def rev(xs):", "preview follows the selection")

vim.api.nvim_feedkeys("L", "x", false)
check(fetched[2] == "permissive", "L switches the filter to permissive and searches again")

vim.api.nvim_win_set_cursor(S.list_win, { 2, 0 })
vim.api.nvim_feedkeys(vim.keycode("<CR>"), "x", false)
check(S.closed and not vim.api.nvim_win_is_valid(S.list_win) and not vim.api.nvim_win_is_valid(S.prev_win),
  "Enter closes the picker")

local out = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
check(out[2] == "    def rev(xs):" and out[3] == "        return list(reversed(xs))",
  "MIT code goes in without a credit comment, keeping its indentation inside the cursor line's: " .. tostring(out[2]))
check(#out == 3, "the blank cursor line was replaced, not pushed down")

-- Share-alike code keeps its credit, in the buffer's comment syntax.
local function insert_first(credit)
  vim.api.nvim_buf_set_lines(buf, 0, -1, false, { "" })
  vim.api.nvim_win_set_cursor(0, { 1, 0 })
  local s = picker.open({
    query = "x", lang = "python", target = { buf = buf, win = vim.api.nvim_get_current_win() },
    license = "any", credit = credit, fetch = function(_, cb) cb(fixture) end,
  })
  return s
end
local S3 = insert_first(nil)
vim.api.nvim_feedkeys(vim.keycode("<CR>"), "x", false)
out = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
check(out[1] == "# Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)" and out[2] == "xs[::-1]",
  "CC BY-SA code gets a credit comment: " .. tostring(out[1]))

S3 = insert_first("always")
vim.api.nvim_win_set_cursor(S3.list_win, { 2, 0 })
vim.api.nvim_feedkeys(vim.keycode("<CR>"), "x", false)
out = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
check(out[1]:find("license: MIT", 1, true) ~= nil, "credit = \"always\" credits MIT code too")

S3 = insert_first("never")
vim.api.nvim_feedkeys(vim.keycode("<CR>"), "x", false)
out = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
check(out[1] == "xs[::-1]" and #out == 1, "credit = \"never\" adds no comment")

-- Escape closes without inserting.
local before = vim.api.nvim_buf_line_count(buf)
local S2 = picker.open({
  query = "x", lang = "", target = { buf = buf, win = vim.api.nvim_get_current_win() },
  license = "any", fetch = function(_, cb) cb({ snippets = {} }) end,
})
local empty = vim.api.nvim_buf_get_lines(S2.list_buf, 0, -1, false)
check(table.concat(empty, "\n"):find("No snippets found", 1, true) ~= nil, "empty results say so")
vim.api.nvim_feedkeys(vim.keycode("<Esc>"), "x", false)
check(S2.closed and vim.api.nvim_buf_line_count(buf) == before, "Esc closes without inserting")

-- A console session: shown and inserted without its prompts; the author's
-- words show around it in the preview but never go into the buffer.
local session = {
  source = "stackoverflow",
  title = "Reverse a list",
  code = ">>> xs = [1, 2]\n>>> xs[::-1]\n[2, 1]",
  paste = "xs = [1, 2]\nxs[::-1]\n# [2, 1]",
  text_before = "Use a slice with a step of `-1`:",
  text_after = "It makes a new list and leaves the old one as it was.",
  url = "https://stackoverflow.com/a/9",
  license = { spdx = "CC-BY-SA-4.0", kind = "share-alike" },
  attribution = "Source: https://stackoverflow.com/a/9 (license: CC-BY-SA-4.0)",
  credit_required = true,
}
vim.api.nvim_buf_set_lines(buf, 0, -1, false, { "" })
vim.api.nvim_win_set_cursor(0, { 1, 0 })
local S3 = picker.open({
  query = "reverse", lang = "python", credit = "never",
  target = { buf = buf, win = vim.api.nvim_get_current_win() },
  license = "any", fetch = function(_, cb) cb({ snippets = { session } }) end,
})
prev = vim.api.nvim_buf_get_lines(S3.prev_buf, 0, -1, false)
check(prev[1] == "xs = [1, 2]" and prev[3] == "# [2, 1]", "the preview shows the session without prompts")
local virt = {}
for _, m in ipairs(vim.api.nvim_buf_get_extmarks(S3.prev_buf, -1, 0, -1, { details = true })) do
  for _, vl in ipairs(m[4].virt_lines or {}) do
    table.insert(virt, (vl[1][1]:gsub("^│ ", "")))
  end
end
local shown = table.concat(virt, " "):gsub("%s+", " ")
check(shown:find("step of `-1`:", 1, true) ~= nil and shown:find("leaves the old one", 1, true) ~= nil,
  "the author's words show around the code: " .. shown)
check(vim.wo[S3.prev_win].winbar:find("console session", 1, true) ~= nil, "the winbar says it's a console session")
picker.yank(S3)
check(vim.fn.getreg('"') == session.paste, "y copies the code without prompts")
picker.insert(S3)
out = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
check(table.concat(out, "\n") == session.paste, "Enter inserts it without prompts or the author's words")

-- "I'm stuck here": the local model's summary and notes show as its words,
-- and only the code (with its credit) goes into the buffer.
local NOTE = "print('model') keeps your recursion"
local stuck_result = {
  snippets = { fixture.snippets[1], fixture.snippets[2] },
  stuck = {
    model = "gemma3:4b",
    summary = "recursive fib(n) without a cache; asks how to make it fast",
    searched = { "make fib fast", "python memoize recursive function" },
    notes = { ["so:1"] = NOTE },
  },
}
stuck_result.snippets[1].id = "so:1"
vim.api.nvim_buf_set_lines(buf, 0, -1, false, { "" })
vim.api.nvim_win_set_cursor(0, { 1, 0 })
local S4 = picker.open({
  query = "make fib fast", lang = "python", stuck = true,
  target = { buf = buf, win = vim.api.nvim_get_current_win() },
  license = "any", fetch = function(_, cb) cb(stuck_result) end,
})
check(vim.wo[S4.list_win].winbar:find("recursive fib(n) without a cache", 1, true) ~= nil
  and vim.wo[S4.list_win].winbar:find("local model", 1, true) ~= nil,
  "the list's top bar shows the model's summary as the model's: " .. vim.wo[S4.list_win].winbar)
virt = {}
for _, m in ipairs(vim.api.nvim_buf_get_extmarks(S4.prev_buf, -1, 0, -1, { details = true })) do
  for _, vl in ipairs(m[4].virt_lines or {}) do
    table.insert(virt, vl[1][1])
  end
end
check(table.concat(virt, " "):gsub("%s+", " "):find("local model: " .. NOTE, 1, true) ~= nil, "the preview shows the model's note above the code")
check(vim.api.nvim_buf_get_lines(S4.prev_buf, 0, 1, false)[1] == "xs[::-1]", "the note is not part of the code")
picker.insert(S4)
out = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
check(out[1] == "# " .. fixture.snippets[1].attribution and out[2] == "xs[::-1]" and #out == 2,
  "Enter inserts the code and its credit, not the model's words: " .. table.concat(out, " | "))

local S5 = picker.open({
  query = "make fib fast", lang = "python", stuck = true,
  target = { buf = buf, win = vim.api.nvim_get_current_win() },
  license = "any",
  fetch = function(_, cb) cb({ snippets = { fixture.snippets[2] }, stuck = { fallback = "The local model couldn't help (it took too long)" } }) end,
})
check(vim.wo[S5.list_win].winbar:find("couldn't help", 1, true) ~= nil, "a fallback says why: " .. vim.wo[S5.list_win].winbar)
picker.close(S5)
local S6 = picker.open({
  query = "x", lang = "python", target = { buf = buf, win = vim.api.nvim_get_current_win() },
  license = "any", fetch = function(_, cb) cb(stuck_result) end,
})
check(vim.wo[S6.list_win].winbar == "", "the plain search has no model bar")
picker.close(S6)

local zaxis = require("zaxis")
local args = zaxis.args("make fib fast", { lang = "python", code = "x", cursor = 3, stuck = { url = "http://localhost:1234/v1", name = "m", timeout = 9 } })
check(table.concat(args, " "):find("--context - --cursor 3 --stuck --model-url http://localhost:1234/v1 --model m --model-timeout 9s -- make fib fast", 1, true) ~= nil,
  "the stuck search's arguments: " .. table.concat(args, " "))
check(not table.concat(zaxis.args("q", { lang = "python" }), " "):find("--stuck", 1, true), "the plain search never uses the model")

if failures > 0 then
  io.stdout:write(failures .. " failed\n")
  os.exit(1)
end
io.stdout:write("all picker tests passed\n")
