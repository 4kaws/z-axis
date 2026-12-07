-- zaxis: find code that people published on the web, see its license and
-- author, and insert it with credit. Nothing here generates code.
local M = {}

M.config = {
  -- How to run the zaxis core: a command name on PATH, a path, or a list
  -- such as { "go", "run", "/path/to/z-axis/cmd/zaxis" }.
  cmd = "zaxis",
  -- Licenses shown when the picker opens: "any", "permissive", "known",
  -- a kind such as "share-alike", or SPDX ids like "MIT,Apache-2.0".
  license = "any",
  limit = 30,
  -- A one-line credit comment (source, author, license) above inserted code:
  -- "auto" adds it only when the license asks for credit (not for public
  -- domain or permissive code such as MIT), "always", or "never".
  credit = "auto",
  -- Also search docs, tutorials and blogs: true uses a search engine
  -- (DuckDuckGo unless zaxis is set up for another), or name one:
  -- "duckduckgo", "searxng", "brave", or "claude" (an AI model, optional).
  web = false,
  -- Fit searches to the buffer, without AI: the libraries used near the
  -- cursor and the function you're in. The code stays on your computer.
  context = true,
}

function M.setup(opts)
  if vim.fn.has("nvim-0.10") == 0 then
    vim.notify("zaxis needs Neovim 0.10 or newer", vim.log.levels.ERROR)
    return
  end
  M.config = vim.tbl_deep_extend("force", M.config, opts or {})
  vim.api.nvim_create_user_command("ZAxis", function(o)
    M.search(o.args ~= "" and o.args or nil)
  end, { nargs = "*", desc = "Find code people published on the web for a question" })
end

local function command()
  local cmd = M.config.cmd
  if type(cmd) == "string" then
    return { cmd }
  end
  return vim.deepcopy(cmd)
end

--- Run the core. Calls on_done(result) or on_done(nil, message) on the main loop.
---@param query string
---@param opts { lang?: string, license?: string, limit?: integer }
---@param on_done fun(result: table|nil, err: string|nil)
function M.fetch(query, opts, on_done)
  local args = command()
  vim.list_extend(args, {
    "search", "--json",
    "--limit", tostring(opts.limit or M.config.limit),
    "--license", opts.license or M.config.license,
  })
  if opts.lang and opts.lang ~= "" then
    vim.list_extend(args, { "--lang", opts.lang })
  end
  local web = M.config.web
  if type(web) == "string" and web ~= "" then
    vim.list_extend(args, { "--engine", web })
  elseif web == true then
    table.insert(args, "--web")
  end
  if opts.code and opts.cursor then
    vim.list_extend(args, { "--context", "-", "--cursor", tostring(opts.cursor) })
  end
  vim.list_extend(args, { "--", query })

  local ok, err = pcall(vim.system, args, { text = true, stdin = opts.code or false }, function(res)
    vim.schedule(function()
      if res.code ~= 0 then
        local msg = vim.trim(res.stderr or "")
        return on_done(nil, msg ~= "" and msg or ("zaxis exited with code " .. res.code))
      end
      local decoded, data = pcall(vim.json.decode, res.stdout, { luanil = { object = true, array = true } })
      if not decoded or type(data) ~= "table" then
        return on_done(nil, "zaxis printed something that isn't JSON")
      end
      on_done(data)
    end)
  end)
  if not ok then
    vim.schedule(function()
      on_done(nil, ("couldn't run %s (%s). Set cmd in require('zaxis').setup()"):format(args[1], err))
    end)
  end
end

--- Ask the web. With no query, prompt for one.
---@param query string|nil
function M.search(query)
  if not query then
    vim.ui.input({ prompt = "Find code: " }, function(input)
      if input and vim.trim(input) ~= "" then
        M.search(input)
      end
    end)
    return
  end
  local buf, win = vim.api.nvim_get_current_buf(), vim.api.nvim_get_current_win()
  local lang = vim.bo[buf].filetype
  local code, cursor
  if M.config.context ~= false then
    code = table.concat(vim.api.nvim_buf_get_lines(buf, 0, -1, false), "\n")
    cursor = vim.api.nvim_win_get_cursor(win)[1]
  end
  local credit = M.config.credit
  if M.config.attribution == false then
    credit = "never" -- the option's old name
  end
  return require("zaxis.picker").open({
    query = query,
    lang = lang,
    target = { buf = buf, win = win },
    license = M.config.license,
    credit = credit,
    fetch = function(license, cb)
      M.fetch(query, { lang = lang, license = license, code = code, cursor = cursor }, cb)
    end,
  })
end

return M
