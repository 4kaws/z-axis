-- Run: nvim --headless --clean -l editors/nvim/tests/live_test.lua [path/to/zaxis]
-- Runs the real zaxis binary against Stack Overflow, so it needs the network.
local root = vim.fn.fnamemodify(debug.getinfo(1, "S").source:sub(2), ":p:h:h")
vim.opt.rtp:prepend(root)

local zaxis = require("zaxis")
zaxis.setup({ cmd = _G.arg[1] or "zaxis" })

local result, err
zaxis.fetch("how do I reverse a list", { lang = "python", license = "any", limit = 5 }, function(res, e)
  result, err = res, e
end)
vim.wait(30000, function() return result ~= nil or err ~= nil end, 50)

if err or not result then
  io.stdout:write("FAIL  " .. tostring(err or "timed out") .. "\n")
  os.exit(1)
end
local n = #(result.snippets or {})
io.stdout:write(("ok    %d snippets, first from %s (%s)\n"):format(
  n, n > 0 and result.snippets[1].url or "-", n > 0 and result.snippets[1].license.spdx or "-"))
os.exit(n > 0 and 0 or 1)
