-- Times lunar/json against lunajson and rxi/json.lua: 5 warm-up runs, then
-- the median of 20, as ms and MB/s, and the memory one run allocates.
-- Run by run.sh: lua bench.lua <lunar out dir> <comparators dir> <corpus dir>
local outDir, compDir, corpus = arg[1], arg[2], arg[3]
package.path = outDir .. "/?.lua;" .. compDir .. "/lunajson/src/?.lua;" .. compDir .. "/rxi/?.lua;" .. package.path

local lunar = require("lunar.json")
local save = require("save")
local okL, lunajson = pcall(require, "lunajson")
local okR, rxi = pcall(require, "json")

local function readFile(path)
  local f = assert(io.open(path, "rb"))
  local s = f:read("a")
  f:close()
  return s
end

local results = {}

local function bench(name, fn, input, bytes)
  for _ = 1, 5 do fn(input) end
  local times = {}
  for i = 1, 20 do
    local t0 = os.clock()
    fn(input)
    times[i] = os.clock() - t0
  end
  table.sort(times)
  local median = (times[10] + times[11]) / 2
  collectgarbage()
  collectgarbage("stop")
  local before = collectgarbage("count")
  fn(input)
  local kb = collectgarbage("count") - before
  collectgarbage("restart")
  print(string.format("%-34s %9.2f ms %8.1f MB/s %10.0f KB", name, median * 1000, bytes / 1e6 / median, kb))
  results[name] = median
  return median
end

local function ratio(a, b)
  return results[a] and results[b] and results[a] / results[b] or 0 / 0
end

print(_VERSION)
for _, file in ipairs({ "twitter.json", "citm_catalog.json", "canada.json" }) do
  local text = readFile(corpus .. "/" .. file)
  bench("decode " .. file .. " lunar", lunar.decode, text, #text)
  if okL then bench("decode " .. file .. " lunajson", lunajson.decode, text, #text) end
  if okR then bench("decode " .. file .. " rxi", rxi.decode, text, #text) end
  local mine = lunar.decode(text)
  bench("encode " .. file .. " lunar", lunar.encode, mine, #text)
  bench("encode " .. file .. " lunar unsorted", function(v) return lunar.encode(v, { sortKeys = false }) end, mine, #text)
  if okL then local theirs = lunajson.decode(text); bench("encode " .. file .. " lunajson", lunajson.encode, theirs, #text) end
end

local text = save.encode(save.makeGame())
bench("decode save lunar", lunar.decode, text, #text)
bench("load save lunar", function(t) return lunar.load(save.SaveGame, t) end, text, #text)

print()
print(string.format("save: %d bytes", #text))
for _, file in ipairs({ "twitter.json", "citm_catalog.json", "canada.json" }) do
  print(string.format("%-20s decode %.2fx lunajson, %.2fx rxi; encode %.2fx lunajson (unsorted %.2fx)", file,
    ratio("decode " .. file .. " lunar", "decode " .. file .. " lunajson"),
    ratio("decode " .. file .. " lunar", "decode " .. file .. " rxi"),
    ratio("encode " .. file .. " lunar", "encode " .. file .. " lunajson"),
    ratio("encode " .. file .. " lunar unsorted", "encode " .. file .. " lunajson")))
end
print(string.format("typed load %.2fx plain decode", ratio("load save lunar", "decode save lunar")))
