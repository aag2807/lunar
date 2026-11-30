-- Decodes every file listed in arg[1] (one path a line) and prints, per
-- file: its name, ok / error:<code> / crash:<message>, and the seconds it
-- took.
local json = require("lunar.json")
for path in io.lines(arg[1]) do
  local f = assert(io.open(path, "rb"))
  local text = f:read("a")
  f:close()
  local t0 = os.clock()
  local ok, value, err = pcall(json.tryDecode, text)
  local dt = os.clock() - t0
  local result
  if not ok then
    result = "crash:" .. tostring(value):gsub("[\r\n\t]", " ")
  elseif err then
    result = "error:" .. err.code
  else
    result = "ok"
  end
  io.write(path:match("[^/\\]+$"), "\t", result, "\t", string.format("%.3f", dt), "\n")
end
