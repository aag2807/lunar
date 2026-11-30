local json = require("lunar.json")
local c = require("lib.check")

-- events: the steps decode takes, pulled one by one.
local got = {}
for event, value in json.events('{"a":[1,true,null],"b":{}}') do
  got[#got + 1] = event .. (value ~= nil and ("=" .. tostring(value)) or "")
end
assert(table.concat(got, " ") == "startObject key=a startArray value=1 value=true value=null endArray key=b startObject endObject endObject",
  table.concat(got, " "))
local iter = json.events("[1 2]")
assert(iter() == "startArray" and select(2, iter()) == 1)
c.fails("unexpected-char", iter)

-- Guards and markers.
assert(json.isNull(json.null) and not json.isNull(nil) and not json.isNull({}))
assert(json.isArray(json.array({})) and json.isArray({ 1, 2 }) and not json.isArray({}) and not json.isArray({ a = 1 }))
assert(json.isObject(json.object({})) and json.isObject({ a = 1 }) and not json.isObject({ 1 }) and not json.isObject(json.null))
assert(json.isString("s") and json.isNumber(1) and json.isBoolean(false) and not json.isString(1))
local t = { 1 }
assert(json.array(t) == t and getmetatable(t) == json.arrayMt)

-- null is frozen and shared with lunar._core.
assert(not pcall(function() json.null.x = 1 end))
assert(require("lunar._core").null == json.null)
assert(require("lunar._core").arrayMt == json.arrayMt)
assert(type(json.version) == "string" and json.version:match("^%d+%.%d+"))
