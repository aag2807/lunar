local json = require("lunar.json")
local c = require("lib.check")

assert(json.decode("0") == 0 and math.type(json.decode("0")) == "integer")
assert(math.type(json.decode("-12")) == "integer" and json.decode("-12") == -12)
local nz = json.decode("-0")
assert(math.type(nz) == "float" and 1 / nz == -math.huge, "-0 is the float -0.0")
assert(math.type(json.decode("1.0")) == "float" and json.decode("1.0") == 1.0)
assert(json.decode("1.5e2") == 150.0 and math.type(json.decode("1.5e2")) == "float")
assert(json.decode("1E-2") == 0.01)
assert(math.type(json.decode("1e2")) == "float", "an exponent makes a float")

local max = json.decode("9223372036854775807")
assert(math.type(max) == "integer" and max == math.maxinteger)
local min = json.decode("-9223372036854775808")
assert(math.type(min) == "integer" and min == math.mininteger)
assert(math.type(json.decode("9223372036854775808")) == "float", "past int64 is a float")
assert(math.type(json.decode("-9223372036854775809")) == "float")
assert(math.type(json.decode("12345678901234567890123")) == "float")

c.decodeFails("number-out-of-range", "1e400")
c.decodeFails("number-out-of-range", "-1e400")
for _, bad in ipairs({ "01", "-01", "1.", "1.e5", "-", "1e", "1e+", "1E-", "00" }) do
  c.decodeFails("invalid-number", bad)
end
for _, bad in ipairs({ "+1", ".5", "0x10", "Infinity", "NaN", "-Infinity" }) do
  local _, err = json.tryDecode(bad)
  assert(err and (err.code == "unexpected-char" or err.code == "invalid-number"), bad .. ": " .. tostring(err and err.code))
end

-- integers = "float": every number is a float.
assert(math.type(json.decode("7", { integers = "float" })) == "float")
local negz = json.decode("-0", { integers = "float" })
assert(math.type(negz) == "float" and 1 / negz == -math.huge, "-0 stays -0.0 with integers = float")
