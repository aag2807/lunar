-- Decodes each document in arg[1] (separated by NUL bytes, which JSON text
-- cannot hold) and prints it encoded compact and sorted, one a line.
local json = require("lunar.json")
local f = assert(io.open(arg[1], "rb"))
local all = f:read("a")
f:close()
local out = {}
for doc in all:gmatch("([^%z]+)") do
  local ok, result = pcall(function() return json.encode(json.decode(doc)) end)
  out[#out + 1] = ok and result or ("ERROR " .. tostring(result))
end
io.write(table.concat(out, "\n"), "\n")
