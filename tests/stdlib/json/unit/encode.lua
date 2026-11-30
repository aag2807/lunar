local json = require("lunar.json")
local c = require("lib.check")
local E = json.encode

-- Scalars.
assert(E(json.null) == "null" and E(true) == "true" and E(false) == "false")
assert(E(1) == "1" and E(-7) == "-7" and E(math.maxinteger) == "9223372036854775807")
assert(E(1.5) == "1.5" and E(1.0) == "1.0" and E(-0.0) == "-0.0" and E(0.1) == "0.1")
assert(E(1.0, { floatIntegral = "plain" }) == "1")
assert(E(1e300) == "1e+300", E(1e300))
for _, x in ipairs({ 1 / 3, 2 / 3, 0.1 + 0.2, 123456.789, 5e-324, 1.7976931348623157e308 }) do
  assert(tonumber(E(x)) == x, "round trip of " .. E(x))
end
c.fails("unencodable", E, 0 / 0)
c.fails("unencodable", E, math.huge)
assert(E(-math.huge, { invalidNumbers = "null" }) == "null")

-- Strings.
assert(E('a"b\\c\n\1') == [["a\"b\\c\n\u0001"]])
assert(E("caf\u{e9}") == '"caf\u{e9}"')
assert(E("caf\u{e9}", { asciiOnly = true }) == [["caf\u00e9"]])
assert(E("\u{1F600}", { asciiOnly = true }) == [["\ud83d\ude00"]])
assert(E("a/b") == '"a/b"' and E("a/b", { escapeSlash = true }) == [["a\/b"]])
c.fails("unencodable", E, "\xff")

-- Arrays and objects.
assert(E({ 1, 2, 3 }) == "[1,2,3]")
assert(E({}) == "{}" and E({}, { emptyTable = "array" }) == "[]")
assert(E(json.array({})) == "[]" and E(json.object({})) == "{}")
assert(E({ b = 1, a = 2, c = { 2, 1 } }) == '{"a":2,"b":1,"c":[2,1]}')
assert(E({ b = 1, a = 2, z = 0 }, { keyOrder = { "z", "b" } }) == '{"z":0,"b":1,"a":2}')
assert(E({ "x", json.null, { y = json.null } }) == '["x",null,{"y":null}]')
local sparse = c.fails("unencodable", E, { 1, nil, 3 })
assert(sparse.path == "$", tostring(sparse.path))
c.fails("unencodable", E, { 1, a = 2 })
local key = c.fails("unencodable", E, { a = { [true] = 1 } })
assert(key.path == "$.a", tostring(key.path))
local fn = c.fails("unencodable", E, { player = { onHit = function() end } })
assert(fn.path == "$.player.onHit", tostring(fn.path))
local inArr = c.fails("unencodable", E, { list = { 1, 2, print } })
assert(inArr.path == "$.list[3]", tostring(inArr.path))

-- Cycles and depth.
local t = {}
t.self = t
c.fails("cycle", E, t)
local shared = { 1 }
assert(E({ a = shared, b = shared }) == '{"a":[1],"b":[1]}', "a shared table is no cycle")
local nest = {}
local cur = nest
for _ = 1, 5 do cur.n = {}; cur = cur.n end
c.fails("depth-limit", E, nest, { maxDepth = 3 })

-- Indentation.
assert(E({ a = { 1, 2 }, b = {} }, { indent = 2 }) == '{\n  "a": [\n    1,\n    2\n  ],\n  "b": {}\n}')
assert(E({ 1 }, { indent = "\t" }) == "[\n\t1\n]")

-- Other metatables: refused unless plain, or __tojson.
local inst = setmetatable({ x = 1 }, { __name = "Thing" })
local refused = c.fails("unencodable", E, { thing = inst })
assert(refused.message:find("class instances need @serializable", 1, true), refused.message)
assert(refused.path == "$.thing")
assert(E(inst, { unknownMetatables = "plain" }) == '{"x":1}')
local custom = setmetatable({}, { __tojson = function(self) return { kind = "custom" } end })
assert(E(custom) == '{"kind":"custom"}')

-- Sorted output does not depend on insertion order.
local a, b = {}, {}
for i = 1, 50 do a["k" .. i] = i end
for i = 50, 1, -1 do b["k" .. i] = i end
assert(E(a) == E(b))

-- tryEncode returns the error.
local s, err = json.tryEncode({ f = print })
assert(s == nil and err.code == "unencodable" and err.path == "$.f")
