local json = require("lunar.json")
local c = require("lib.check")

local docs = {
  '{"a":[1,2.5,-0.0,"x",null,true,false,{},[]],"b":{"c":{"d":[[]]}}}',
  '[]', '{}', '[null]', '"\\u0000"', '1.0', '-0.0', '9223372036854775807',
  '{"\\u00e9":"\\ud83d\\ude00","emoji":"\u{1F600}"}',
}
for _, text in ipairs(docs) do
  local v = json.decode(text)
  local once = json.encode(v)
  local again = json.encode(json.decode(once))
  assert(once == again, ("not idempotent: %s then %s"):format(once, again))
  c.eq(json.decode(once), v)
end

-- decode(encode(v)) is v, markers and the sentinel included.
local values = {
  json.array({}), json.object({}), json.array({ json.null, 1, 2.0 }),
  json.object({ name = "imp", hp = 3, tags = json.array({ "a" }), none = json.null }),
}
for _, v in ipairs(values) do
  c.eq(json.decode(json.encode(v)), v)
  c.eq(json.decode(json.encode(v, { indent = 2 })), v)
end
