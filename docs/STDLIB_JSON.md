# lunar/json

`lunar/json` turns JSON text into Lua values and back. It is one of the
modules Lunar ships as code: importing it puts `lunar/json.lua` (and
`lunar/_core.lua`, which it shares with other data modules) in the build, in
plain Lua that runs in any Lua 5.3 or 5.4 state with the base library and
`string`, `math`, `table` and `utf8`. It never touches files: the host reads
and writes them, and the script turns text into values and back.

```lunar
import * as json from "lunar/json"

local level = json.decode('{"name": "docks", "enemies": [{"kind": "imp", "hp": 3}]}')
print(level.name, level.enemies[1].hp)

local text = json.encode({ name = "docks", spawns = json.array({}) }, { indent = 2 })
print(text)
```

The rules are RFC 8259's, strictly: everything in
[JSONTestSuite](https://github.com/nst/JSONTestSuite) that must be accepted
is, and everything that must be refused is. The same data always encodes to
the same text, keys sorted.

## Decoding

| JSON | Lua |
|---|---|
| `null` | `json.null`, one object for the whole Lua state (or `nil` with `nullValue = "nil"`, which loses array positions and object keys) |
| an integer that fits 64 bits | a Lua integer (`math.type` is `"integer"`) |
| any other number | a float; `-0` is `-0.0`, and an integer past 64 bits is a float |
| a string | the string, checked as UTF-8; `\u` surrogate pairs become one character |
| an array | a table `1..n`, with `json.arrayMt` as its metatable |
| an object | a table of string keys, with `json.objectMt` as its metatable |

The metatables are markers only: they keep `[]` and `{}` apart, so text
decoded and encoded again comes back the same.

`json.decode(text, opts)` raises an error for text that is not JSON;
`json.tryDecode(text, opts)` returns `nil, err` instead. Options:

| Option | Default | |
|---|---|---|
| `maxDepth` | `1000` | containers nested deeper are a `depth-limit` error |
| `maxBytes` | 64 MiB | longer text is a `size-limit` error; `0` for no limit |
| `nullValue` | `"sentinel"` | `"nil"` decodes null as `nil` |
| `markContainers` | `true` | `false` leaves tables without the markers |
| `duplicateKeys` | `"last"` | `"first"` keeps the first; `"error"` refuses the text |
| `integers` | `"auto"` | `"float"` makes every number a float |
| `relaxed` | `false` | `true` allows `//` and `/* */` comments and trailing commas, nothing else |

A UTF-8 byte order mark at the start is refused, with a message saying so.

## Encoding

`json.encode(value, opts)` returns JSON text; `json.tryEncode` returns
`nil, err` for a value JSON cannot hold.

- A table is an array when it is marked (`json.array(t)`), or its keys are
  exactly `1..n`; an object when it is marked (`json.object(t)`) or all its
  keys are strings. An unmarked empty table is `{}` (option `emptyTable`).
- A table with holes, with both kinds of keys, or with keys that are neither
  is refused, with the path to it: `$.inventory.items`.
- Integers are written as integers, floats so that they read back as the same
  float, and an integral float with `.0` (`1.0`), so it reloads as a float.
- NaN and the infinities are refused (`invalidNumbers = "null"` writes null).
- Functions, threads and userdata are refused, with their path:
  `$.player.onHit`. So is a table that contains itself.
- A table with another metatable is refused, so a save cannot silently
  include an engine handle: give the metatable `__tojson(self)` returning
  what to write, or pass `unknownMetatables = "plain"` to write its fields.

| Option | Default | |
|---|---|---|
| `indent` | none (compact) | a number of spaces or a string, such as `"\t"` |
| `sortKeys` | `true` | `false` writes keys in `pairs` order |
| `keyOrder` | none | keys written first, in this order; the rest sorted |
| `emptyTable` | `"object"` | `"array"` writes an unmarked empty table as `[]` |
| `invalidNumbers` | `"error"` | `"null"` writes NaN and infinities as null |
| `escapeSlash` | `false` | `true` writes `/` as `\/` |
| `asciiOnly` | `false` | `true` writes every non-ASCII character as `\u` escapes |
| `maxDepth` | `1000` | deeper tables are a `depth-limit` error |
| `floatIntegral` | `"decimal"` | `"plain"` writes `1.0` as `1` |
| `unknownMetatables` | `"error"` | `"plain"` writes a table with another metatable as its fields |

Keys are sorted bytewise, so the same data gives the same bytes, under Lua
5.3 and 5.4 alike.

## Errors

An error is a table: `code`, `message`, and where it happened. A parse error
has `offset` (1-based byte), `line` and `column` (bytes, as in `lunar --json`
diagnostics); an encode error has `path`. `tostring(err)` is the message:
`expected ',' or '}', found '2' at line 3, column 7`.

| Code | |
|---|---|
| `unexpected-char` | something other than what the grammar allows there |
| `unexpected-end` | the text ended inside a value |
| `unterminated-string` | a string is not closed |
| `invalid-escape` | a `\` escape that does not exist, or `\u` without four hex digits |
| `invalid-unicode` | a lone surrogate in a `\u` escape |
| `invalid-utf8` | bytes that are not UTF-8 |
| `invalid-number` | a number the grammar refuses: `01`, `1.`, `-`, `1e` |
| `number-out-of-range` | a number too large for a float: `1e400` |
| `control-char` | a raw control character in a string |
| `trailing-data` | more text after the value |
| `depth-limit`, `size-limit` | over `maxDepth` or `maxBytes` |
| `duplicate-key` | a key twice in an object, with `duplicateKeys = "error"` |
| `cycle` | encoding a table that contains itself |
| `unencodable` | encoding a value JSON cannot hold |

`tryDecode` and `tryEncode` return these errors; anything else, such as
passing a number where text is expected, is raised as a plain Lua error.

## Markers, guards and events

- `json.array(t)` and `json.object(t)` mark a table and return it.
- `json.isNull`, `json.isArray`, `json.isObject`, `json.isString`,
  `json.isNumber` and `json.isBoolean` test a decoded value, narrowing its
  type: after `if json.isArray(v)`, `v` is a `JsonArray`.
- `json.events(text, opts)` pulls the steps of decoding one at a time, for
  text too large to hold as values: `startObject`, `key` (with the name),
  `value` (with it), `endObject`, `startArray`, `endArray`, then `nil`.

```lunar
import * as json from "lunar/json"

local count = 0
for event, value in json.events('{"hp": [1, 2, 3]}') do
    if event == "value" then
        count = count + value
    end
end
print(count)
```

The types `json.JsonValue`, `json.JsonNull`, `json.JsonObject`,
`json.JsonArray`, `json.JsonError`, `json.DecodeOptions` and
`json.EncodeOptions` are exported for annotations.

## Typed save data

A class marked `@serializable` (from `lunar/schema`) saves with
`json.encode(obj)` and loads with `json.load(Class, text)`. The compiler
writes the class's schema from its fields and their types, so a save holds
exactly the fields and a load checks every one.

```lunar
import * as json from "lunar/json"
import { serializable, transient } from "lunar/schema"

@serializable
class Inventory
    items: string[] = {}
    oil: number = 1.0
end

@serializable({ version = 2 })
class SaveGame
    map: string = "innsmouth_docks"
    sanity: number = 100
    inventory: Inventory = Inventory()
    flags: table<string, boolean> = {}

    -- an engine handle, rebuilt after loading
    @transient
    lantern: any = nil

    static migrate(raw: table<string, any>, from: number): table<string, any>
        if from < 2 then
            raw.sanity = 100
        end
        return raw
    end

    onLoaded(): void
        self.lantern = "lit"
    end
end

local game = SaveGame()
local text = json.encode(game, { indent = 2 })
local loaded = json.load(SaveGame, text)
print(loaded.map, loaded.sanity)
```

- **Saving** writes the fields in the order declared (a parent class's
  first), keys sorted, `"$version"` when the class has a version, `[]` for an
  empty array field and `{}` for an empty map. A `@transient` field is not
  written. A required field that is `nil` is an `unencodable` error.
- **Loading** builds the instance without running the constructor. A field
  missing from the text (or `null`) takes its initial value when that is a
  literal, a table of literals or an enum member; a field of a
  `@serializable` class takes that class's defaults; an optional field
  (`notes?: string[]`) stays `nil`; anything else is a `missing-field` error.
  A `@transient` field takes its initial value. Unknown keys are ignored, so
  old saves load in new builds (`unknownFields = "error"` refuses them).
- **Versions:** a save newer than the class is refused (`version-too-new`),
  so an old build cannot eat a newer save. An older one goes through the
  class's `static migrate(raw, from)` once, with the plain table and its
  version; an error in it is `migrate-failed`. Without a `migrate`, defaults
  fill in what the older save lacks.
- **`onLoaded()`**, when the class has one, runs once every field is set,
  inner objects first: the place to rebuild what was not saved.
- Errors name the field and its path: `Field 'sanity' of 'SaveGame' must be
  'number', got 'string' ($.sanity)`; `$.light: expected one of "lantern",
  "torch", got "lamp"`.

What a field may be: `number`, `string`, `boolean`, `any`, unions of string
or number literals and enums (saved as their values), unions of those
primitives, arrays (`T[]`), maps (`table<string, V>`), optional fields,
interfaces (saved as objects), and `@serializable` classes. The compiler
refuses, at the field: a function (mark it `@transient`), a union holding a
class or an object, `(T?)[]`, `table<number, V>` (use an array), an
interface that holds itself (use a class), a generic class, and a class that
is not `@serializable`. `@serializable`'s options are a literal, `{ version
= 2 }`.

`schemaOf<T>()` is the schema of a class or interface, written by the
compiler where it is called: `json.decodeAs(schemaOf<EnemyDef>(), text)`
checks level data against an interface.

## Schemas

`lunar/schema` checks decoded data against a schema. `S` builds one, and
`json.decodeAs` decodes and checks in one step; a value that does not fit is
an error with the code `schema` (or `missing-field`) and the path to it.

```lunar
import * as json from "lunar/json"
import { S } from "lunar/schema"

local EnemyDef = S.object({
    name = S.string(),
    hp = S.number({ min = 0, integer = true }),
    kind = S.enum({ "brute", "imp" }),
    drops = S.optional(S.array(S.string())),
})

local enemy = json.decodeAs(EnemyDef, '{"name": "imp", "hp": 3, "kind": "imp"}')
print(enemy.name, enemy.hp)
```

`S.string()`, `S.number({ min, max, integer })`, `S.boolean()`, `S.any()`,
`S.literal(v)`, `S.enum({ ... })`, `S.union({ ... })`, `S.array(t)`,
`S.map(t)` (an object of `t` values), `S.optional(t)` (a field that may be
absent), `S.class(C)` (an instance of a serializable class) and
`S.object(fields)`: a record of fields, whose names are sorted, or a list of
`{ name, schema }` pairs, whose order is kept. `validate(schema, value)`
checks a value already decoded.

## Host implementations

An engine may supply `lunar.json` itself, as native code, by listing it in
`lunar.config.json`'s `hostModules` (or passing `--host-module
lunar/json`): scripts are checked against Lunar's module, but
`lunar/json.lua` is not written, and the engine provides the module through
`package.preload` or its own file. `lunar/_core.lua` is still written. A
replacement must:

- export the same names, with the same options and behaviour;
- take `null`, `arrayMt` and `objectMt` from `require("lunar._core")`, so the
  pure-Lua modules that share them keep working with it;
- raise and return errors with the same fields and codes.

[`tests/stdlib/json/contract.lua`](../tests/stdlib/json/contract.lua)
checks all three: `lua5.4 contract.lua lunar.json`, with `package.path`
reaching the engine's module and `lunar/_core.lua`. CI runs it against
Lunar's own.
