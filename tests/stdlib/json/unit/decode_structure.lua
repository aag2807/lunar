local json = require("lunar.json")
local c = require("lib.check")

-- Containers are marked, so [] and {} stay apart.
local arr = json.decode("[]")
local obj = json.decode("{}")
assert(getmetatable(arr) == json.arrayMt and getmetatable(obj) == json.objectMt)
assert(getmetatable(json.decode("[1]", { markContainers = false })) == nil)

local v = json.decode(' { "a" : [ 1 , true , false , null , { "b" : null } ] , "c" : "d" } ')
assert(v.c == "d" and v.a[1] == 1 and v.a[2] == true and v.a[3] == false)
assert(v.a[4] == json.null and v.a[5].b == json.null and #v.a == 5)
assert(json.isNull(v.a[4]) and tostring(json.null) == "null")
assert(json.decode("null") == json.null and json.decode("true") == true)

-- nullValue = "nil" drops nulls (lossy: an array keeps its length gap).
local n = json.decode('[1,null,3]', { nullValue = "nil" })
assert(n[1] == 1 and n[2] == nil and n[3] == 3)
assert(json.decode("null", { nullValue = "nil" }) == nil)

-- Duplicate keys.
assert(json.decode('{"a":1,"a":2}').a == 2)
assert(json.decode('{"a":1,"a":2}', { duplicateKeys = "first" }).a == 1)
c.decodeFails("duplicate-key", '{"a":1,"a":2}', { duplicateKeys = "error" })

-- Depth: maxDepth is allowed, one more is not, and a deep input is an
-- error, not a C stack overflow.
local deep = string.rep("[", 1000) .. string.rep("]", 1000)
assert(type(json.decode(deep)) == "table")
c.decodeFails("depth-limit", string.rep("[", 1001) .. string.rep("]", 1001))
c.decodeFails("depth-limit", string.rep("[", 100000))
c.decodeFails("depth-limit", '[[[1]]]', { maxDepth = 2 })
assert(json.decode('[[1]]', { maxDepth = 2 })[1][1] == 1)

-- Size.
c.decodeFails("size-limit", "[1, 2, 3]", { maxBytes = 4 })
assert(json.decode("[1, 2, 3]", { maxBytes = 0 })[3] == 3)

-- Ends and trailing data.
c.decodeFails("unexpected-end", "")
c.decodeFails("unexpected-end", "   ")
c.decodeFails("unexpected-end", "[1,")
c.decodeFails("unexpected-end", '{"a"')
c.decodeFails("trailing-data", "1 2")
c.decodeFails("trailing-data", "[1] x")
c.decodeFails("unexpected-char", "[1,]")
c.decodeFails("unexpected-char", '{"a":1,}')
c.decodeFails("unexpected-char", "{a:1}")
c.decodeFails("unexpected-char", "[1 2]")
c.decodeFails("unexpected-char", "nul")
c.decodeFails("unexpected-char", "tru")
local bom = c.decodeFails("unexpected-char", "\xEF\xBB\xBF{}")
assert(bom.message:find("byte order mark"), bom.message)

-- Positions: 1-based line, byte column and offset, computed when raising.
local err = c.decodeFails("unexpected-char", '{\n  "a": 1,\n  "b" 2\n}')
assert(err.line == 3 and err.column == 7 and err.offset == 19, ("%s:%s @%s"):format(err.line, err.column, err.offset))
assert(err.message:find("line 3, column 7", 1, true), err.message)
assert(tostring(err) == err.message)

-- Relaxed: comments and trailing commas, only when asked for.
local text = '{ // a comment\n "a": [1, 2,], /* another */ "b": 3, }'
c.decodeFails("unexpected-char", text)
local r = json.decode(text, { relaxed = true })
assert(r.a[2] == 2 and #r.a == 2 and r.b == 3)
c.decodeFails("unexpected-end", "[1 /* open", { relaxed = true })

-- tryDecode returns lunar errors; a wrong argument is a plain error.
local ok, e = pcall(json.tryDecode, 42)
assert(not ok and type(e) == "string" and e:find("string"), tostring(e))
