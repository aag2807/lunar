-- The contract an engine's own lunar.json must meet to replace Lunar's
-- (hostModules; docs/STDLIB_JSON.md#host-implementations). Run as:
--
--     lua5.4 contract.lua lunar.json
--
-- with package.path reaching the module and lunar/_core.lua. It prints
-- "contract ok" or stops at the first difference.
local name = arg[1] or "lunar.json"
local json = require(name)
local core = require("lunar._core")

local function check(cond, what)
  if not cond then
    error("contract: " .. what, 2)
  end
end

-- The same names.
for _, fn in ipairs({ "decode", "tryDecode", "encode", "tryEncode", "events", "array", "object",
  "isNull", "isArray", "isObject", "isString", "isNumber", "isBoolean" }) do
  check(type(json[fn]) == "function", "json." .. fn .. " is a function")
end
check(type(json.version) == "string", "json.version is a string")

-- null and the markers are lunar._core's, so lunar.schema works with it.
check(rawequal(json.null, core.null), "json.null is require('lunar._core').null")
check(rawequal(json.arrayMt, core.arrayMt), "json.arrayMt is lunar._core's")
check(rawequal(json.objectMt, core.objectMt), "json.objectMt is lunar._core's")

-- Decoding: the data model.
local v = json.decode('{"a":[1,2.0,null,true],"e":{},"l":[]}')
check(math.type(v.a[1]) == "integer" and math.type(v.a[2]) == "float", "integers and floats stay apart")
check(rawequal(v.a[3], core.null), "null decodes to the sentinel")
check(getmetatable(v.e) == core.objectMt and getmetatable(v.l) == core.arrayMt, "{} and [] are marked")
check(math.type(json.decode("-0")) == "float", "-0 is a float")

-- Encoding: sorted, and the markers honoured.
check(json.encode({ b = 1, a = { 2, 3 } }) == '{"a":[2,3],"b":1}', "keys are sorted")
check(json.encode(json.array({})) == "[]" and json.encode({}) == "{}", "[] and {}")
check(json.encode(1.0) == "1.0" and json.encode(core.null) == "null", "1.0 and null")

-- Errors: the same codes and fields.
local vectors = {
  { "[1,", "unexpected-end" }, { "[1 2]", "unexpected-char" }, { '"abc', "unterminated-string" },
  { [["\x"]], "invalid-escape" }, { [["\ud800"]], "invalid-unicode" }, { '"\255"', "invalid-utf8" },
  { "01", "invalid-number" }, { "1e400", "number-out-of-range" }, { '"\1"', "control-char" },
  { "1 2", "trailing-data" }, { string.rep("[", 1001), "depth-limit" },
}
for _, vec in ipairs(vectors) do
  local value, err = json.tryDecode(vec[1])
  check(value == nil and type(err) == "table", "tryDecode refuses " .. vec[1])
  check(err.code == vec[2], ("%q gives %s, not %s"):format(vec[1], tostring(err.code), vec[2]))
  check(type(err.message) == "string" and tostring(err) == err.message, "an error's tostring is its message")
  check(type(err.offset) == "number" and type(err.line) == "number" and type(err.column) == "number", "a parse error has offset, line, column")
end
local _, sized = json.tryDecode("[1]", { maxBytes = 2 })
check(sized and sized.code == "size-limit", "maxBytes gives size-limit")
local _, dup = json.tryDecode('{"a":1,"a":2}', { duplicateKeys = "error" })
check(dup and dup.code == "duplicate-key", "duplicateKeys = error gives duplicate-key")
local cyc = {}
cyc.self = cyc
local _, cycle = json.tryEncode(cyc)
check(cycle and cycle.code == "cycle", "a cycle gives cycle")
local _, bad = json.tryEncode({ f = print })
check(bad and bad.code == "unencodable" and bad.path == "$.f", "unencodable, with the path")

print("contract ok")
