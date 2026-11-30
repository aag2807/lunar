-- lunar/schema's runtime, used by hand with the schemas the compiler will
-- emit (Spec A, 5.1): registration, toPlain/fromPlain through json.encode
-- and json.load, versions, defaults, transient fields, errors with paths.
local json = require("lunar.json")
local schema = require("lunar.schema")
local S = schema.S
local c = require("lib.check")

-- A class as Lunar compiles one.
local function class(name)
  local C = {}
  C.__index = C
  C.__name = name
  C.new = function() return setmetatable({}, C) end
  return C
end

local Inventory = class("Inventory")
schema.serializable(Inventory, { k = "object", name = "Inventory", fields = {
  { name = "items", t = { k = "array", of = { k = "string" } }, default = {} },
  { name = "oil", t = { k = "number" }, default = 1.0 },
} })

local SaveGame = class("SaveGame")
function SaveGame.migrate(raw, from)
  if from < 2 then raw.sanity = 77 end
  if raw.explode then error("cannot migrate this one") end
  return raw
end
function SaveGame:onLoaded()
  self.lantern = "rebuilt"
  self.innerFirst = self.inventory.loaded == true
end
function Inventory:onLoaded() self.loaded = true end
schema.serializable({ version = 2 })(SaveGame, { k = "object", name = "SaveGame", fields = {
  { name = "map", t = { k = "string" }, default = "innsmouth_docks" },
  { name = "sanity", t = { k = "number" }, default = 100 },
  { name = "kind", t = { k = "enum", values = { "lantern", "torch" } }, default = "lantern" },
  { name = "inventory", t = { k = "class", class = Inventory } },
  { name = "flags", t = { k = "map", of = { k = "boolean" } }, default = {} },
  { name = "notes", t = { k = "array", of = { k = "string" } }, optional = true },
  { name = "lantern", transient = true },
  { name = "cache", transient = true, default = 5 },
} })

-- Encode an instance: $version, [] and {} kept, transient fields left out.
local game = SaveGame.new()
game.map, game.sanity, game.kind = "docks", 42, "torch"
game.inventory = Inventory.new()
game.inventory.items, game.inventory.oil = {}, 0.5
game.flags = {}
game.lantern, game.cache = "a handle", 9
local text = json.encode(game)
assert(text == '{"$version":2,"flags":{},"inventory":{"items":[],"oil":0.5},"kind":"torch","map":"docks","sanity":42}', text)

-- And load it back: an instance of the class, constructor not run,
-- transient fields at their default, onLoaded called innermost first.
local loaded = json.load(SaveGame, text)
assert(getmetatable(loaded) == SaveGame and getmetatable(loaded.inventory) == Inventory)
assert(loaded.map == "docks" and loaded.sanity == 42 and loaded.kind == "torch" and loaded.inventory.oil == 0.5)
assert(getmetatable(loaded.inventory.items) == json.arrayMt and #loaded.inventory.items == 0)
assert(getmetatable(loaded.flags) == json.objectMt)
assert(loaded.lantern == "rebuilt" and loaded.cache == 5 and loaded.innerFirst == true)
assert(loaded.notes == nil)

-- Missing fields take their defaults; a missing class field is the class's
-- defaults; table defaults are copies.
local a = json.load(SaveGame, '{"$version":2}')
local b = json.load(SaveGame, '{"$version":2}')
assert(a.map == "innsmouth_docks" and a.sanity == 100 and a.kind == "lantern" and a.inventory.oil == 1.0)
assert(a.flags ~= b.flags and a.inventory.items ~= b.inventory.items)
assert(json.load(SaveGame, '{"$version":2,"map":null}').map == "innsmouth_docks", "null is missing")

-- Versions.
assert(json.load(SaveGame, '{"sanity":5}').sanity == 77, "an older save goes through migrate")
c.fails("version-too-new", json.load, SaveGame, '{"$version":3}')
local mf = c.fails("migrate-failed", json.load, SaveGame, '{"$version":1,"explode":true}')
assert(mf.message:find("cannot migrate this one", 1, true), mf.message)
local Plain = class("Plain")
schema.serializable(Plain, { k = "object", name = "Plain", fields = { { name = "x", t = { k = "number" }, default = 1 } } })
assert(json.load(Plain, '{"$version":9,"x":2}').x == 2, "no version: $version is ignored")

-- Errors, with paths.
local e1 = c.fails("schema", json.load, SaveGame, '{"$version":2,"kind":"lamp"}')
assert(e1.path == "$.kind" and e1.message:find('expected one of "lantern", "torch", got "lamp"', 1, true), e1.message)
local e2 = c.fails("schema", json.load, SaveGame, '{"$version":2,"sanity":"x"}')
assert(e2.message == "Field 'sanity' of 'SaveGame' must be 'number', got 'string' ($.sanity)", e2.message)
local e3 = c.fails("schema", json.load, SaveGame, '{"$version":2,"inventory":{"items":["a",2]}}')
assert(e3.path == "$.inventory.items[2]", e3.path)
local e4 = c.fails("schema", json.load, SaveGame, '[]')
assert(e4.path == "$")
assert(json.load(SaveGame, '{"$version":2,"zzz":1}').map, "unknown keys are ignored")
local e5 = c.fails("schema", json.load, SaveGame, '{"$version":2,"zzz":1}', { unknownFields = "error" })
assert(e5.path == "$.zzz", e5.path)
local Needy = class("Needy")
schema.serializable(Needy, { k = "object", name = "Needy", fields = { { name = "id", t = { k = "string" } } } })
local e6 = c.fails("missing-field", json.load, Needy, "{}")
assert(e6.path == "$.id", e6.path)
local Loose = class("Loose")
c.fails("not-serializable", json.load, Loose, "{}")
local got, err = json.tryLoad(SaveGame, '{"$version":2,"kind":1}')
assert(got == nil and err.code == "schema")

-- A class holding itself: quests with sub-quests.
local Quest = class("Quest")
schema.serializable(Quest, { k = "object", name = "Quest", fields = {
  { name = "title", t = { k = "string" } },
  { name = "subs", t = { k = "array", of = { k = "class", class = Quest } }, default = {} },
} })
local q = Quest.new()
q.title, q.subs = "main", { Quest.new() }
q.subs[1].title, q.subs[1].subs = "side", {}
local q2 = json.load(Quest, json.encode(q))
assert(getmetatable(q2.subs[1]) == Quest and q2.subs[1].title == "side")

-- Encoding refuses what the schema says is required but missing.
local hole = Needy.new()
local enc = c.fails("unencodable", json.encode, { save = hole })
assert(enc.path == "$.save.id", tostring(enc.path))

-- toPlain and fromPlain directly.
local plain = schema.toPlain(game)
assert(plain["$version"] == 2 and plain.lantern == nil and getmetatable(plain.inventory.items) == json.arrayMt)
assert(getmetatable(schema.fromPlain(SaveGame, plain)) == SaveGame)

-- The DSL, with decodeAs and validate.
local EnemyDef = S.object({
  name = S.string(),
  hp = S.number({ min = 0, integer = true }),
  kind = S.enum({ "brute", "imp" }),
  drops = S.optional(S.array(S.string())),
  tags = S.optional(S.map(S.boolean())),
  any = S.optional(S.any()),
  level = S.optional(S.union({ S.number(), S.string() })),
  three = S.optional(S.literal(3)),
})
local enemy = json.decodeAs(EnemyDef, '{"name":"imp","hp":3,"kind":"imp","level":"x"}')
assert(enemy.name == "imp" and enemy.hp == 3 and enemy.drops == nil and enemy.level == "x")
c.fails("schema", json.decodeAs, EnemyDef, '{"name":"imp","hp":-1,"kind":"imp"}')
c.fails("schema", json.decodeAs, EnemyDef, '{"name":"imp","hp":1.5,"kind":"imp"}')
c.fails("schema", json.decodeAs, EnemyDef, '{"name":"imp","hp":1,"kind":"ghost"}')
c.fails("schema", json.decodeAs, EnemyDef, '{"name":"imp","hp":1,"kind":"imp","level":true}')
c.fails("schema", json.decodeAs, EnemyDef, '{"name":"imp","hp":1,"kind":"imp","three":4}')
c.fails("missing-field", json.decodeAs, EnemyDef, '{"hp":1,"kind":"imp"}')
local ordered = S.object({ { "b", S.number() }, { "a", S.string() } })
assert(ordered.fields[1].name == "b" and ordered.fields[2].name == "a", "a list keeps its order")
assert(S.object({ z = S.number(), a = S.number() }).fields[1].name == "a", "a record sorts its names")
assert(schema.validate(S.array(S.number()), { 1, 2 })[2] == 2)
c.fails("schema", schema.validate, S.array(S.number()), { 1, "x" })
local cls = S.class(SaveGame)
assert(cls.k == "class" and cls.class == SaveGame)

-- schemaOf is the compiler's: called at run time it says so.
local ok, msg = pcall(schema.schemaOf)
assert(not ok and tostring(msg):find("schemaOf must be called with a type argument and compiled by lunar", 1, true))
