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
  -- "I'm stuck here" (:ZAxisStuck), off unless set. A model on your own
  -- computer (Ollama, LM Studio or llama-server) reads the code around the
  -- cursor and your question, and puts the snippets that fit your code
  -- first. It never writes code, and your code goes only to that model.
  -- true for the defaults, or a table with any of
  -- { url = "http://localhost:11434/v1", name = "qwen2.5-coder:7b", timeout = 20 }.
  local_model = false,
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
  vim.api.nvim_create_user_command("ZAxisStuck", function(o)
    M.stuck(o.args ~= "" and o.args or nil)
  end, { nargs = "*", desc = "I'm stuck here: a local model picks the published code that fits your code" })
end

--- The local model's settings, or nil when "I'm stuck here" is off.
local function local_model()
  local lm = M.config.local_model
  if lm == true then
    return {}
  end
  return type(lm) == "table" and lm or nil
end

local function command()
  local cmd = M.config.cmd
  if type(cmd) == "string" then
    return { cmd }
  end
  return vim.deepcopy(cmd)
end

--- The command line that runs the core. opts.stuck (the local model's
--- settings) turns on "I'm stuck here".
---@param query string
---@param opts { lang?: string, license?: string, limit?: integer, code?: string, cursor?: integer, stuck?: table }
---@return string[]
function M.args(query, opts)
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
  local lm = opts.stuck
  if lm then
    table.insert(args, "--stuck")
    if lm.url then
      vim.list_extend(args, { "--model-url", lm.url })
    end
    if lm.name then
      vim.list_extend(args, { "--model", lm.name })
    end
    if lm.timeout then
      vim.list_extend(args, { "--model-timeout", tostring(lm.timeout) .. "s" })
    end
  end
  vim.list_extend(args, { "--", query })
  return args
end

--- Load the local model in the background while the question is typed (a
--- first load from disk can be slow), and say early if it isn't there.
function M.warm(lm)
  local args = command()
  vim.list_extend(args, { "check-model", "--json" })
  if lm.url then
    vim.list_extend(args, { "--model-url", lm.url })
  end
  if lm.name then
    vim.list_extend(args, { "--model", lm.name })
  end
  pcall(vim.system, args, { text = true }, function(res)
    local ok, data = pcall(vim.json.decode, res.stdout or "")
    if not (ok and type(data) == "table" and data.ok) then
      local msg = ok and type(data) == "table" and data.error or vim.trim(res.stderr or "")
      vim.schedule(function()
        vim.notify("zaxis: local model: " .. (msg ~= "" and msg or "no answer"), vim.log.levels.WARN)
      end)
    end
  end)
end

--- Run the core. Calls on_done(result) or on_done(nil, message) on the main loop.
---@param query string
---@param opts { lang?: string, license?: string, limit?: integer }
---@param on_done fun(result: table|nil, err: string|nil)
function M.fetch(query, opts, on_done)
  local args = M.args(query, opts)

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

--- Ask the web. With no query, prompt for one. With lm (the local model's
--- settings), "I'm stuck here": the model reads the code and reorders.
---@param query string|nil
---@param lm table|nil
function M.search(query, lm)
  if not query then
    vim.ui.input({ prompt = lm and "Stuck on which step? " or "Find code: " }, function(input)
      if input and vim.trim(input) ~= "" then
        M.search(input, lm)
      end
    end)
    return
  end
  local buf, win = vim.api.nvim_get_current_buf(), vim.api.nvim_get_current_win()
  local lang = vim.bo[buf].filetype
  local code, cursor
  -- :ZAxisStuck is asked to read the code, so it does even with context off.
  if lm or M.config.context ~= false then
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
    stuck = lm ~= nil,
    fetch = function(license, cb)
      M.fetch(query, { lang = lang, license = license, code = code, cursor = cursor, stuck = lm }, cb)
    end,
  })
end

--- "I'm stuck here": like M.search, but a model on this computer reads the
--- code around the cursor and the question, and puts what fits first.
---@param query string|nil
function M.stuck(query)
  local lm = local_model()
  if not lm then
    vim.notify("zaxis: :ZAxisStuck uses a model running on your own computer (Ollama, LM Studio or llama-server). "
      .. "Turn it on with require('zaxis').setup({ local_model = true })", vim.log.levels.WARN)
    return
  end
  if not query then
    M.warm(lm)
  end
  return M.search(query, lm)
end

return M
