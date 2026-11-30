-- Helpers for the lunar/json tests. Run from tests/stdlib/json, so
-- require("lib.check") finds this file.
local json = require("lunar.json")
local M = {}

-- fails runs fn and checks it raised a lunar error with code; returns it.
function M.fails(code, fn, ...)
  local ok, err = pcall(fn, ...)
  assert(not ok, "expected an error with code " .. code)
  assert(type(err) == "table" and err.code, "not a lunar error: " .. tostring(err))
  assert(err.code == code, ("want code %s, got %s (%s)"):format(code, tostring(err.code), tostring(err.message)))
  return err
end

-- decodeFails checks that tryDecode refuses text with code; returns the error.
function M.decodeFails(code, text, opts)
  local v, err = json.tryDecode(text, opts)
  assert(v == nil and err ~= nil, ("expected %s for %q"):format(code, text))
  assert(err.code == code, ("for %q want %s, got %s (%s)"):format(text, code, tostring(err.code), tostring(err.message)))
  return err
end

-- eq compares deeply: values, and the metatables of tables (the markers).
function M.eq(a, b, path)
  path = path or "$"
  if type(a) ~= "table" or type(b) ~= "table" then
    if a ~= a and b ~= b then return true end -- NaN
    assert(a == b and math.type(a) == math.type(b),
      ("%s: %s (%s) ~= %s (%s)"):format(path, tostring(a), tostring(math.type(a) or type(a)), tostring(b), tostring(math.type(b) or type(b))))
    return true
  end
  assert(getmetatable(a) == getmetatable(b), path .. ": metatables differ")
  for k, v in pairs(a) do M.eq(v, b[k], path .. "." .. tostring(k)) end
  for k in pairs(b) do assert(a[k] ~= nil, path .. "." .. tostring(k) .. " missing") end
  return true
end

return M
