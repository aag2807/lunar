# Spec A: `lunar/json` and typed save data (`lunar/schema`)

- **Status:** ready for implementation
- **Audience:** a Claude Code agent working in `github.com/aag2807/lunar` (Lunar 2.1.3, commit `1f34c99`)
- **Companion:** `stdlib-yaml.md` (Spec B), which starts after this spec is merged
- **Location:** commit this file under `docs/specs/`, not `docs/` itself: `tests/examples/docs_test.go` compiles every ```` ```lunar ```` block in `docs/*.md`, and these examples only compile once the spec is built.

---

## 0. How to work through this spec

1. Read `README.md`, `docs/LANGUAGE.md`, `docs/ENGINE_INTEGRATION.md`, `docs/STATUS.md`, `CHANGELOG.md`, `stdlib/README.md`, `stdlib/embed.go`, `internal/project/{project,check,build}.go`, `internal/codegen/generator.go` (imports, classes, `fieldDecorators`), `internal/types/decorators.go`.
2. Before writing code, write `docs/design/runtime-modules.md` (one page): how runtime modules plug into resolve, check, emit, the manifest, the LSP and the tests, and every place where this spec disagrees with the code. **Where this spec and the repo's conventions disagree, follow the repo and write the deviation down there.**
3. Work in the PR order of section 11. Each PR leaves `make test-lua` green and `gofmt -l .` empty.
4. Stop and ask the user (don't improvise) if:
   - the project/module pipeline can't host a module whose source isn't a file under `rootDir` without a redesign;
   - the checker can't tell which import a decorator name came from;
   - a benchmark target in section 9 is missed by more than 2x after profiling.

### Facts about the repo this spec relies on (verified at `1f34c99`)

| Fact | Where |
|---|---|
| Go module is named `lunar` (imports read `lunar/internal/types`), `go 1.23.1`, **no dependencies** | `go.mod` |
| Stdlib today is declarations only: `//go:embed *.d.lunar`, lists `Core` and `ForTarget(target)`; errors read `<stdlib>/<file>` | `stdlib/embed.go`, `stdlib/README.md` |
| Lunar has no `declare module`; declarations are global. An import must resolve to a `.lunar` file inside `rootDir` (`Project.resolve`) | `internal/project/check.go` |
| Import forms: `import { a, b } from "x"` and `import * as m from "x"`. **No default import.** Emitted as `local m = require("dotted.name")` | `docs/LANGUAGE.md#modules`, `generator.go` `generateImportStatement` |
| `Program.Emit()` returns `[]Output{Rel, Content, Source}`; `writeOutputs` records them in `.lunar-manifest.json` and removes stale ones; diagnostic `output-conflict` exists | `internal/project/build.go` |
| Classes compile to `C = {}; C.__index = C; function C.__init(self, ...)` (field initializers, then constructor body) and `function C.new(...) local self = setmetatable({}, C) ... end` | probe compile |
| Field decorators run once, after the class table is built and before class decorators: `deco(Class, "name", { type, default, has_default, choices, line, file, doc })`. Decorator names are plain identifiers | `generator.go` `fieldDecorators`, `docs/LANGUAGE.md#decorators-on-class-fields` |
| The checker already gives a decorator compile-time meaning: a class decorator returning `InstanceOf<T>` sets `classType.InstanceDecorator` | `internal/types/check.go` ~line 4818 |
| Lunar's numeric type is `number` only; there is no `integer` type | `docs/LANGUAGE.md#types` |
| Every Lua 5.3/5.4 program is a Lunar program (proved by `tests/luacompat/`) | `docs/LANGUAGE.md#lua` |
| Every ```` ```lunar ```` block in `README.md` and `docs/*.md` is compiled by `tests/examples/docs_test.go` unless marked ```` ```lunar fragment ```` | `tests/examples/docs_test.go` |
| CI (`.github/workflows/ci.yml`) has six jobs: `linux` (gofmt, vet, `go test -race ./...` with `LUNAR_REQUIRE_LUA=1`, `LUNAR_LUA_BINS="lua5.3 lua5.4"`), `windows`, `grammar` (tree-sitter parses **every** `.lunar` file in the repo), `neovim`, `zed`, `vscode` | `ci.yml`, `editors/tree-sitter-lunar/check.sh` |
| Lua runner helpers for Go tests: `interpreters(t)` | `tests/examples/runtime_test.go` |
| `.claude/` holds only `settings.local.json` (no CLAUDE.md) | `.claude/` |

### Checker bug found while writing this spec (fix first, PR 0)

`T?` where `T` is a union rejects members of that union. `T | nil` works.

```lunar fragment
type N = number | string
local a: N? = 1            -- error: Cannot assign type '1' to variable 'a' of type 'number | string | nil'
local b: (number | string)? = 1   -- same error
local c: N | nil = 1       -- ok
```

The likely cause is `?` wrapping the union instead of flattening it. The public API below returns `JsonValue?`, so this has to work. Add `tests/regress/run/optional_union.lunar` (assignments, returns, multi-returns, parameters). If the fix turns out to be large, write the API with `| nil` and note it in the design doc.

Two decorator-argument quirks also showed up. They don't block this spec (5.2 works around them), but fix them in PR 0 if they're small:

- `@deco(x)` against `function deco(a: any, b?: any)` reports "expects 2 arguments, got 1": optional parameters are ignored in the decorator arity check.
- `@deco({ ... })` against `function deco(...: any)` reports "expected any[], got <table literal>": a rest parameter is compared as a whole array instead of per argument.

---

## 1. Decisions (locked by the user, 29 Nov 2026)

| # | Decision |
|---|---|
| D1 | Built-in modules live under a reserved `lunar/` prefix: `import * as json from "lunar/json"` emits `require("lunar.json")`. |
| D2 | **Both** typed paths: a `schemaOf<T>()` compiler intrinsic **and** `@serializable` (class) / `@transient` (field) decorators. They share one schema generator in the compiler and one runtime schema format. |
| D3 | `sortKeys` defaults to `true`: the same data always encodes to the same bytes. |
| D4 | `null` decodes to the sentinel `json.null`; an unmarked empty table encodes as `{}`. |
| D5 | Relaxed JSON (comments, trailing commas) is opt-in: `relaxed = true`. |
| D6, D7 | YAML only; see Spec B. |
| D8 | Test corpora are pinned git submodules under `external/`. `go.mod` may gain a YAML dependency (Spec B only). |
| D9 | Lunar's modules turn values into strings and back; they never touch files. The host (Phosphor) owns reading and writing save files (Appendix A). |
| D10 | Saves are versioned. When loading, missing fields come from class defaults and unknown fields are ignored, so old saves load in new builds. |

The main consumer is **Phosphor** (C++ engine, Lunar scripting), and the main use is **save games**, then configs and level data.

---

## 2. Goals and non-goals

### Goals

- `require("lunar.json")` works in any Lua 5.3/5.4 state that has the base library plus `string`, `math`, `table` and `utf8`. No C modules, no `io`, `os`, `load` or `debug`.
- Strict RFC 8259 decoding: every `y_` file in nst/JSONTestSuite accepted, every `n_` rejected, no `i_` file crashes or hangs.
- Lossless round trips for `null` (sentinel), `[]` vs `{}` (markers) and integer vs float (Lua's integer subtype).
- Errors carry a stable `code`, byte `offset`, 1-based `line` and byte `column`, the same conventions as `lunar --json` diagnostics.
- Default-on limits: depth, input size, cycles.
- Typed save data: a class marked `@serializable` saves with `json.encode(obj)` and loads with `json.load(Class, text)`. That covers defaults, `@transient`, versions with `migrate`, an `onLoaded` hook, and path-accurate errors (`$.inventory.items[3]`).
- Speed competitive with lunajson on PUC Lua 5.4 (section 9).

### Non-goals (v1)

JSON5 beyond `relaxed`; comment-preserving editing; lazy/tape DOM; streaming from file handles; polymorphic fields (a field typed `Item` holding a `Lantern` subclass, the RE:Dox `$type` idea; planned for v2); generic `@serializable` classes; binary formats (CBOR, MessagePack); parallel parsing.

---

## 3. Part 1: runtime modules (new to Lunar)

`lunar/json` is the first module Lunar ships that runs, not just declares. Build the mechanism once, generically, because Spec B reuses it.

### 3.1 Source: write the runtime modules in Lunar

- Put them in `stdlib/runtime/lunar/`: `_core.lunar`, `json.lunar`, `schema.lunar` (Spec B adds `yaml.lunar`).
- Write internals in **plain Lua style** (every Lua program is a Lunar program) and type the **public surface** with `export`. Exports are then typed for free, with no new declaration syntax, and the module compiles for the project's target like any other.
- Use nothing 5.4-only (`<const>`, `<close>`, `warn`): the same source must compile for `lua53` and `lua54`.
- Hot loops use localized library functions (`local byte, find, sub = string.byte, string.find, string.sub`) and integer indexes. No method calls on strings (`s:byte()`) in hot paths.
- Embed with a second directive in `stdlib/embed.go`: `//go:embed runtime` → `var Runtime embed.FS`, plus a list of built-in module names.

### 3.2 Resolution, checking, emission

- In `Project.resolve`, a spec beginning with `lunar/` resolves to the embedded file. The virtual path for diagnostics is `<stdlib>/lunar/json.lunar`, and the module's `Rel` is `lunar/json.lunar`, so the existing code gives output `lunar/json.lua` and require name `lunar.json`.
- An unknown name such as `lunar/xml` fails with: `Cannot find module 'lunar/xml'; Lunar's built-in modules are lunar/json, lunar/schema` (list from the embed list).
- A runtime module joins `Program.Modules` **only when something imports it** (directly or transitively). It is emitted like any module, so it lands in the manifest and is deleted by the next build once nothing imports it.
- **Reserved folder:** any file under `rootDir/lunar/` is an error, code `usage`: `the folder 'lunar/' under rootDir is reserved for Lunar's built-in modules`.
- **Single-file mode** (`lunar game.lunar`): write each imported runtime module beside the output (`<outdir>/lunar/json.lua`) and say so in the success line. Test it.
- **Host-provided modules:** a new config key `"hostModules": ["lunar/json"]` (and CLI `--host-module lunar/json`). Such a module is type-checked against the embedded source but **not written**; the engine supplies it through `package.preload` or its own file. Unknown names are a `usage` error.
- **Data files:** importing a runtime module from a `dataFiles` match must stay an error under the existing `data-file` rule (it needs `require`). Add a test.
- The checker must report **zero** diagnostics on every runtime module for both targets. Add a test like the existing "stdlib declarations load with none" test.
- **LSP:** hover, completion and signature help on `json.` members are required. Go-to-definition into the embedded source should open a read-only virtual document if the server can do that cheaply; otherwise list the gap in `docs/STATUS.md`.
- **Codegen guard:** commit the emitted Lua of each runtime module for `lua53` and `lua54` as golden files (follow `tests/examples/testdata/golden/` conventions), so any codegen change that touches the hot loops shows up in review.
- The `grammar` CI job parses every `.lunar` file, so the runtime sources must parse in tree-sitter with no `ERROR`/`MISSING`.

### 3.3 Shared core (`lunar/_core`)

`_core` holds the pieces every data module shares, so `json`, `schema` and later `yaml` agree on identity:

- `null`: a frozen table, `__name = "lunar.null"`, `__tostring` returning `"null"`, `__newindex` raising. **One object for the whole Lua state**, the same through every module.
- `arrayMt` and `objectMt`: marker metatables. `__name` is `"lunar.array"` / `"lunar.object"`; they carry no other behavior.
- The error constructor: an error is a table with `code`, `message`, `offset`, `line`, `column` and `path` (any may be absent), a `__tostring` returning `message`, raised with `error(err, 0)`.
- The class registry: a weak-keyed table `class → schema`, used by `schema` and the encoders.
- Optionally, the value types (`JsonValue`, `JsonNull`, `JsonObject`, `JsonArray`), so `lunar/yaml` (Spec B) can use them without pulling `json.lua` into a build. If you put them here, `lunar/json` must still let users write `json.JsonValue` (or document where to import them from).

Users never import `_core`; it is emitted whenever a module that needs it is.

---

## 4. Part 2: `lunar/json`

### 4.1 Public surface (`stdlib/runtime/lunar/json.lunar`)

Semantics are normative. Adjust the syntax to what the checker accepts.

```lunar fragment
-- The value types. The alias must come first: an interface can't name an alias declared after it.
export type JsonValue = boolean | number | string | JsonNull | JsonObject | JsonArray
export interface JsonNull
    readonly __lunar_null: boolean
end
export interface JsonObject
    [key: string]: JsonValue
end
export interface JsonArray
    [index: number]: JsonValue
end

export const null: JsonNull             -- same object as _core.null
export const arrayMt: table<string, any>
export const objectMt: table<string, any>
export const version: string            -- the Lunar version that emitted the module

export function decode(text: string, opts?: DecodeOptions): JsonValue
export function tryDecode(text: string, opts?: DecodeOptions): (JsonValue?, JsonError?)
export function encode(value: any, opts?: EncodeOptions): string
export function tryEncode(value: any, opts?: EncodeOptions): (string?, JsonError?)

-- typed, see Part 3
export function load<T>(cls: T, text: string, opts?: LoadOptions): InstanceOf<T>
export function tryLoad<T>(cls: T, text: string, opts?: LoadOptions): (InstanceOf<T>?, JsonError?)
export function decodeAs<T>(schema: Schema<T>, text: string, opts?: LoadOptions): T

-- markers and guards
export function array<T>(t: T[]): T[]                         -- sets arrayMt, returns t
export function object<V>(t: table<string, V>): table<string, V>
export function isNull(v: any): v is JsonNull
export function isArray(v: any): v is JsonArray               -- marked, or a non-empty 1..n sequence
export function isObject(v: any): v is JsonObject
export function isString(v: any): v is string
export function isNumber(v: any): v is number
export function isBoolean(v: any): v is boolean

-- pull events, the same steps decode uses
export type JsonEvent = "startObject" | "endObject" | "startArray" | "endArray" | "key" | "value"
export function events(text: string, opts?: DecodeOptions): () => (JsonEvent?, any)
```

`JsonError`:

```lunar fragment
export type JsonErrorCode = "unexpected-char" | "unexpected-end" | "unterminated-string"
    | "invalid-escape" | "invalid-unicode" | "invalid-utf8" | "invalid-number"
    | "number-out-of-range" | "control-char" | "trailing-data" | "depth-limit" | "size-limit"
    | "duplicate-key" | "cycle" | "unencodable"
    | "schema" | "missing-field" | "version-too-new" | "not-serializable" | "migrate-failed"

export interface JsonError
    code: JsonErrorCode
    message: string     -- "expected ',' or '}' at line 3, column 17"
    offset?: number     -- 1-based byte offset (parse errors)
    line?: number
    column?: number     -- bytes, as in lunar --json
    path?: string       -- "$.inventory.items[3]" (encode and schema errors)
end
```

Options and defaults:

```lunar fragment
export interface DecodeOptions
    maxDepth?: number                         -- 1000
    maxBytes?: number                         -- 64 MiB; 0 = unlimited
    nullValue?: "sentinel" | "nil"            -- "sentinel" ("nil" is documented as lossy)
    markContainers?: boolean                  -- true
    duplicateKeys?: "last" | "first" | "error"  -- "last"
    integers?: "auto" | "float"               -- "auto": integer literals that fit int64 become Lua integers
    relaxed?: boolean                         -- false; true allows // and /* */ comments and trailing commas only
end

export interface EncodeOptions
    indent?: number | string                  -- compact when absent
    sortKeys?: boolean                        -- true (D3); bytewise order
    keyOrder?: string[]                       -- keys listed first, in this order, then the rest sorted
    emptyTable?: "object" | "array"           -- unmarked empty table; "object" (D4)
    invalidNumbers?: "error" | "null"         -- NaN/±Inf; "error"
    escapeSlash?: boolean                     -- false
    asciiOnly?: boolean                       -- false
    maxDepth?: number                         -- 1000; cycles always fail with "cycle"
    floatIntegral?: "decimal" | "plain"       -- "decimal": 1.0 encodes as 1.0, so it reloads as a float
    unknownMetatables?: "error" | "plain"     -- "error"; see 4.2
end

export interface LoadOptions extends DecodeOptions
    unknownFields?: "ignore" | "error"        -- "ignore" (D10)
end
```

### 4.2 Data model

| JSON | Decodes to | Encodes from |
|---|---|---|
| `null` | `json.null` (or `nil` when `nullValue = "nil"`) | `json.null`. A `nil` object field is omitted |
| integer literal that fits int64 | Lua integer | `math.type(v) == "integer"`, written `%d` |
| other number | float. Integer literals outside int64 become floats (documented) | `%.14g`; if `tonumber(s) ~= v`, `%.17g`; integral floats get `.0` under `floatIntegral = "decimal"` |
| `-0` | float `-0.0` | `-0.0` |
| — | NaN/Inf are never produced | `unencodable` (default) or `null` |
| string | UTF-8 validated; `\u` surrogate pairs combined; lone surrogates are `invalid-unicode` | escape `"`, `\`, controls; with `asciiOnly`, also bytes ≥ 0x80 as `\u` |
| array | table `1..n`, `arrayMt` set | marked, or keys exactly `1..n` (n ≥ 1); sparse or mixed is `unencodable` with a path |
| object | string-keyed table, `objectMt` set | marked, or all keys strings; other keys are `unencodable` |
| `[]` / `{}` | empty table with `arrayMt` / `objectMt` | unmarked empty table follows `emptyTable` |
| — | — | functions, userdata, threads: `unencodable` with a path (`$.player.onHit`) |

Tables with other metatables, in this order:

1. The metatable is a **registered** (`@serializable`) class: encode through the schema (Part 3).
2. It has `__tojson(self)`: encode what that returns.
3. Otherwise, under `unknownMetatables = "error"`, fail with `unencodable` and the hint `class instances need @serializable`. Under `"plain"`, encode the raw fields.

The strict default exists so a save can't silently include an engine handle or a half-serialized object.

### 4.3 Parser architecture

- One file, an estimated 700–1,000 lines. No globals written, no `load`, `io`, `os` or `debug`.
- **Pull core:** one loop with an **explicit container stack** (no recursion), so depth limits are exact and a 100,000-deep `[` fails with `depth-limit` instead of "C stack overflow". `decode` drives the step function directly and builds no event objects; `events()` exposes the same steps.
- **Dispatch** on `byte(s, i)` through a 256-entry table or a frequency-ordered `if` chain. Never take a substring per character.
- **Whitespace:** `find(s, "^[ \t\r\n]*", i)`.
- **Strings:** find the end with `find(s, '["\\%c]', i)`. An escape-free string is one `sub`; otherwise collect pieces in a buffer table and `concat` them. Validate raw slices with a cheap ASCII check (`find(slice, "[\128-\255]")`), then `utf8.len(slice)` when non-ASCII. **Test `utf8.len`'s surrogate behavior on both 5.3 and 5.4** and add an explicit range check if they differ. Decode `\u` with `utf8.char` after combining surrogates.
- **Numbers:** match the token, enforce the RFC grammar with strict patterns (no leading zeros, no `+`, no `.5`, no `1.`), convert with `tonumber`, then `math.tointeger` when `integers = "auto"` and the token has no `.`, `e` or `E`. Detect int64 overflow by comparing against the string forms of `math.maxinteger` and `math.mininteger`. `1e400` is `number-out-of-range`.
- **Errors:** compute line and column **only when raising**, by scanning back from `offset`. `try*` functions wrap the call in `pcall` and return `nil, err` for Lunar errors only. Anything else (a bug) re-raises.
- **Encoder:** one buffer table plus an index counter, one `concat` at the end. Escape only when `find(s, '[%c"\\]')` (or a byte ≥ 0x80 under `asciiOnly`) hits. Keep a depth counter and a `visited` set for cycles. Use `table.sort` for `sortKeys` (keys are strings by then) and precompute indent strings per depth.

---

## 5. Part 3: typed save data (`lunar/schema`, compiler support)

### 5.1 The runtime schema format (shared by the compiler and the DSL)

A schema is a plain table. The compiler emits these literals and the DSL builds them; the runtime validates a schema once and caches the result in a weak table.

```lua
-- object (class or interface shape)
{ k = "object", name = "SaveGame", class = SaveGame --[[nil for interfaces]], version = 2 --[[optional]],
  fields = {                                  -- declaration order, parent class fields first
    { name = "map",       t = { k = "string" },  default = "innsmouth_docks" },
    { name = "sanity",    t = { k = "number" },  default = 100 },
    { name = "kind",      t = { k = "enum", values = { "lantern", "torch" } }, default = "lantern" },
    { name = "inventory", t = { k = "class", class = Inventory } },          -- resolved via the registry
    { name = "flags",     t = { k = "map", of = { k = "boolean" } }, default = {} },
    { name = "notes",     t = { k = "array", of = { k = "string" } }, optional = true },
    { name = "lantern",   transient = true, default = nil },
  } }
-- other kinds: { k = "boolean" }, { k = "any" }, { k = "literal", value = 3 },
--              { k = "union", of = { ...primitive kinds only... } }
```

- `default` is present only when the field's initializer is a literal (number, string, boolean, nil, or a table of those): the same rule as the `default` in field decorators' `info`. Table defaults are deep-copied on use.
- `{ k = "class", class = C }` is resolved lazily through the registry, so self-referential classes (a quest that holds sub-quests) work.

### 5.2 Public surface of `lunar/schema`

```lunar fragment
export interface Schema<T>
    readonly k: string
    readonly __type?: T                -- phantom, never set; carries T for decodeAs/validate
end
export const S: SchemaBuilder          -- the DSL below
-- Both decorator forms are declared as overloads, with one implementation (Lunar allows one body per name).
-- Verified at 1f34c99: this pattern compiles for @serializable and @serializable({ version = 2 }), across modules.
-- (A single `function serializable(a: any, schema?: any)` does NOT work: the decorator check
--  ignores the optional parameter and reports "expects 2 arguments, got 1".)
export interface SerializableOptions
    version?: number
end
declare function serializable(cls: any): any
declare function serializable(opts: SerializableOptions): (cls: any) => any
export function serializable(a: any, schema?: any): any
    -- (cls, schema) registers and returns cls; (opts) returns function(cls, schema)
end
export function transient(owner: any, name: string, info: any): void     -- no-op at run time
export function schemaOf<T>(): Schema<T>                                  -- compiler intrinsic (5.4)
export function toPlain(value: any): any
export function fromPlain<T>(cls: T, plain: any, opts?: table<string, any>): InstanceOf<T>
export function validate<T>(schema: Schema<T>, value: any, opts?: table<string, any>): T
```

### 5.3 Runtime DSL (PR 2)

```lunar fragment
import { S } from "lunar/schema"
local EnemyDef = S.object({
    name = S.string(),
    hp = S.number({ min = 0, integer = true }),
    kind = S.enum({ "brute", "imp" }),
    drops = S.optional(S.array(S.string())),
})
local e = json.decodeAs(EnemyDef, text)
```

`S.object` keeps declaration order when given a list of `{ name, type }` pairs; with a record, it sorts names. `S.class(C)` references a registered class. `integer = true` and `min`/`max` are runtime checks; Lunar has no `integer` type.

### 5.4 `schemaOf<T>()` (compiler intrinsic, PR 3)

- `lunar/schema` exports `schemaOf<T>(): Schema<T>` (5.2). Its runtime body raises `"schemaOf must be called with a type argument and compiled by lunar"`.
- When the checker sees a call to **that** symbol (follow the import binding; a local function named `schemaOf` is not it), it resolves `T` and the generator **replaces the call with the schema literal**. The emitted code needs no `require` for it.
- Supported `T`: classes and interfaces whose fields are `number`, `string`, `boolean`, `any`, string/number literal unions and enums (→ `enum`), unions of primitives (→ `union`), `T[]`, `table<string, V>` / `Record<string, V>` (→ `map`), optional fields (`x?: T`, `x: T?`), nested interfaces (inline `object`), and `@serializable` classes (→ `class`).
- Excluded silently: methods, getters/setters, `static` members.
- **Compile errors** (code `type`, message names the type and field, location at the field):
  - a function-typed field that isn't `@transient`;
  - a union containing a class or object type;
  - optional array elements (`(T?)[]`);
  - `table<number, V>` (suggest an array);
  - a recursive interface (suggest a `@serializable` class);
  - a generic class;
  - a field of a class type that isn't `@serializable` (`'Inventory' is used in saved data but is not @serializable`).
- If a class in the schema is only **type-imported** in this module (the generator drops type-only imports), the checker must mark that import as used as a value so the class is in scope at runtime.

### 5.5 `@serializable` and `@transient` (compiler + runtime, PR 3)

```lunar fragment
import * as json from "lunar/json"
import { serializable, transient } from "lunar/schema"

@serializable
class Inventory
    items: string[] = {}
    oil: number = 1.0
end

@serializable({ version = 2 })
export class SaveGame
    map: string = "innsmouth_docks"
    sanity: number = 100
    inventory: Inventory = Inventory()
    flags: table<string, boolean> = {}

    -- engine handle, rebuilt after loading
    @transient
    lantern: any = nil

    static migrate(raw: table<string, any>, from: number): table<string, any>
        if from < 2 then
            raw.sanity = 100
        end
        return raw
    end

    onLoaded(): void
        self.lantern = engine.spawnLantern()
    end
end

local text = json.encode(game, { indent = 2 })
local game2 = json.load(SaveGame, text)       -- InstanceOf<SaveGame>
```

**Compiler:**

- When a class decorator resolves to `lunar/schema`'s `serializable`, the generator builds the class's schema (as `schemaOf` would, including `version` from a literal options table) and **appends it as the last argument of the call that receives the class**: `SaveGame = serializable({ version = 2 })(SaveGame, <schema>)`, or `Inventory = serializable(Inventory, <schema>)`. The checker type-checks the user-written form only. Both forms are declared as overloads in `schema.lunar`.
- A field decorated with `lunar/schema`'s `transient` is marked `transient = true` in the schema (it stays in the schema so its literal default is restored on load). At runtime `transient` is a no-op field decorator.
- The `@serializable` options table must be a literal (`{ version = <integer literal> }`); anything else is a `type` error.
- A subclass of a `@serializable` class is only loadable or encodable as itself when it is `@serializable` too. Its schema lists parent fields first.

**Runtime (`schema.lunar`):**

- `serializable` registers `class → schema` in the `_core` registry and returns the class unchanged.
- `toPlain(obj)`, used by every encoder:
  - walk the schema fields; skip transient ones;
  - write `["$version"] = N` when the class is versioned;
  - nested registered instances recurse;
  - arrays get `arrayMt` and maps `objectMt`, so an empty inventory saves as `[]` and empty flags as `{}`;
  - a `nil` optional field is omitted; a `nil` required field is `unencodable` with a path.
- `fromPlain(cls, plain, opts)`, used by `json.load`, `json.decodeAs` and Spec B:
  1. `plain` must be an object, otherwise `schema`.
  2. **Versions:** `stored = plain["$version"] or 0`. `stored > N` fails with `version-too-new` (an old build must not eat a newer save). `stored < N` with a `static migrate` calls `plain = cls.migrate(plain, stored)` **once**; an error inside it is `migrate-failed` with the original message. Classes without a version ignore `$version`.
  3. `obj = setmetatable({}, cls)`. **The constructor and `__init` are not run.** Check this against the generated class layout, including inherited classes.
  4. For each field in order: a value that is missing (or `null` for a non-`any` field) takes, in order: the literal default (deep copy); `fromPlain(C, {})` for a `@serializable` class `C`; `nil` when optional; otherwise `missing-field` with a path. Transient fields always take their literal default (or nil).
  5. Present values are checked and converted by kind: numbers keep their Lua subtype, enum/literal values must be allowed (`schema`: `$.kind: expected one of "lantern", "torch", got "lamp"`), arrays and maps recurse and get markers, `any` passes through unchanged.
  6. Unknown keys: ignored by default; `unknownFields = "error"` fails with `schema` and a path.
  7. If the class has an `onLoaded` method, call it (`obj:onLoaded()`) after every field is set, innermost objects first.
- Error messages follow the compiler's wording: `Field 'sanity' of 'SaveGame' must be 'number', got 'string' ($.sanity)`.

### 5.6 Diagnostics and the LSP

- New compile errors use the existing code `type`. Don't add codes unless the design doc justifies it; if you do, add them to the README's list.
- LSP: hovering over `schemaOf<SaveGame>()` shows `Schema<SaveGame>`; completion works on `json.` and `S.`.

---

## 6. Host integration

### 6.1 Contract for a native implementation

`docs/STDLIB_JSON.md#host-implementations` defines what an engine must match to replace `lunar.json` with native code (`hostModules`):

- the same exported names and option semantics;
- `null`, `arrayMt` and `objectMt` **taken from `require("lunar._core")`**, so the pure-Lua `lunar.schema` keeps working with a native parser;
- the same `JsonError` fields and codes.

`tests/stdlib/json/contract.lua` takes a module name argument (`lua5.4 contract.lua lunar.json`) and checks all of the above with a fixed set of vectors. CI runs it against the pure-Lua module; an engine runs it against its own.

### 6.2 Phosphor

See Appendix A. Nothing in this repo changes for it beyond `hostModules` and the contract test.

---

## 7. File layout (adjust to repo conventions after discovery)

```
stdlib/embed.go                              # + //go:embed runtime, built-in module list
stdlib/runtime/lunar/_core.lunar
stdlib/runtime/lunar/json.lunar
stdlib/runtime/lunar/schema.lunar
internal/project/runtime_modules.go          # resolve/emit glue (name per repo style)
internal/types/schema.go                     # schemaOf + @serializable type → schema
internal/codegen/schema.go                   # schema literal emission
tests/stdlib/json/json_test.go               # Go driver; runs Lua under every interpreter
tests/stdlib/json/unit/*.lua
tests/stdlib/json/conformance_test.go        # JSONTestSuite
tests/stdlib/json/differential_test.go       # vs Go encoding/json
tests/stdlib/json/contract.lua
tests/stdlib/schema/*.lunar                  # typed save tests (compiled + run)
tests/regress/refuse/schema_*.lunar          # compile-error cases for schemaOf / @serializable
tests/regress/run/optional_union.lunar       # PR 0
external/JSONTestSuite                       # pinned submodule
external/simdjson-data                       # pinned submodule (benchmarks)
examples/features/NN_json.lunar, NN_save_game.lunar   # next free numbers
bench/json/bench.lua, bench/json/run.sh
docs/STDLIB_JSON.md                          # user docs (its lunar blocks are compiled by docs_test)
docs/design/runtime-modules.md
```

---

## 8. Test plan

1. **Unit, under every interpreter:**
   - numbers: `0`, `-0`, `1e400` (→ `number-out-of-range`), `9223372036854775807` (integer), `9223372036854775808` (float), `1.0` (float), and every RFC-invalid form;
   - strings: all escapes, surrogate pairs, lone surrogates, raw controls, invalid UTF-8;
   - depth at `maxDepth` (accepted) and `maxDepth + 1` (`depth-limit`);
   - null inside containers; each duplicate-key mode; trailing data; empty input; a UTF-8 BOM (reject, with a clear message);
   - line and column on multi-line input; `relaxed` on and off.
2. **JSONTestSuite:**
   - every `y_` decodes and every `n_` fails with a `JsonError`;
   - every `i_` finishes in under 1 s with a value or a `JsonError`; record the outcomes in `tests/stdlib/json/i_decisions.txt` and fail CI when one changes;
   - the 100,000-deep file fails with `depth-limit`.
3. **Differential:** 10,000 seeded random documents (nesting ≤ 20). Lua decode → compact sorted encode equals Go `encoding/json`'s canonical output after float normalization; integers within ±2^53 compare exactly.
4. **Round trips:** `decode(encode(v))` deep-equals `v`, including markers and the sentinel; `encode(decode(s))` is idempotent. Sorted output is byte-identical across runs and across 5.3/5.4.
5. **Typed saves (compiled from `.lunar`, run under every interpreter):**
   - nested classes and an empty inventory (`[]`) round-trip;
   - `@transient` fields are excluded, then restored to their literal default, then rebuilt by `onLoaded`;
   - versions: an older save with `migrate`, an older save without it (defaults fill in), a newer save (`version-too-new`), a `migrate` that throws (`migrate-failed`);
   - `unknownFields` modes; an invalid enum value with an exact path; `missing-field`; a self-referential class;
   - `schemaOf` on an interface, and a class that is only type-imported.
6. **Compile errors (`tests/regress/refuse/`):** every item in the 5.4 error list, plus a non-literal `@serializable` options table.
7. **Build integration:**
   - importing a runtime module writes `lunar/json.lua`, and removing the import deletes it;
   - `hostModules` writes nothing;
   - importing from a data file is a `data-file` error;
   - a user file under `rootDir/lunar/` is a `usage` error;
   - single-file mode writes the runtime beside the output;
   - runtime modules compile with zero diagnostics on both targets; golden output is updated only with `-update`.
8. **Contract:** `contract.lua` passes against the pure-Lua module.

Corpus tests skip when the submodules are missing, unless `LUNAR_REQUIRE_CORPORA=1` (set in the `linux` job).

---

## 9. Benchmarks

- **Inputs:** `twitter.json`, `citm_catalog.json` and `canada.json` (simdjson-data), plus a synthetic **Phosphor-style save**: about 1 MB of nested `@serializable` objects (inventory, flags map, 2,000 world-object states).
- `bench/json/run.sh` runs 5 warmups and 20 timed iterations on `lua5.3` and `lua5.4`, reporting median ms, MB/s and the `collectgarbage("count")` delta.
- The comparators (lunajson, rxi/json.lua) are downloaded at bench time, never vendored.
- **Targets on PUC Lua 5.4:**
  - `decode` within 1.25x of lunajson's time on all three datasets, and at least 1.5x faster than rxi/json.lua on `twitter.json`;
  - `encode` within 1.25x of lunajson;
  - typed `load` of the synthetic save within 2x of plain `decode` of the same text.
- Report misses with a profile; never relax a target silently. In CI, add a non-blocking `bench` job (manual dispatch plus weekly) that uploads results as artifacts.

## 10. CI, docs and release

- **`linux` job:** `actions/checkout` with `submodules: true`, and `LUNAR_REQUIRE_CORPORA=1` added to the `go test` env. Nothing else in the job changes. `windows` keeps skipping the corpus tests, but the runtime-module and path tests must pass there, since output paths include `lunar/`.
- **Docs:**
  - `docs/STDLIB_JSON.md`: API, data model, limits, errors, typed saves (defaults, transient, versions, `migrate`, `onLoaded`), `hostModules`, the host contract. Its examples are compiled by `docs_test`;
  - `README.md` "What works today" bullet;
  - `docs/STATUS.md` rows naming the proving tests;
  - `docs/ENGINE_INTEGRATION.md`: a "Built-in modules" section (`package.path` already covers `lunar/json.lua`) and "Saving games" pointing to Appendix A's pattern;
  - `stdlib/README.md`: runtime modules.
- **CHANGELOG:** "Added: first runtime modules shipped with lunar (`lunar/json`, `lunar/schema`)". Version bump per the repo's practice (probably 2.2.0).

## 11. PR plan

| PR | Contents |
|---|---|
| 0 | `T?` on unions fix + regress test |
| 1 | runtime-module mechanism (3.1–3.3), `lunar/_core`, `lunar/json` (decode, encode, events, limits, errors), tests 1–4, 7, 8, docs |
| 2 | `lunar/schema` runtime: format, DSL, registry, `toPlain`/`fromPlain`, `json.load`/`decodeAs`. `serializable(cls, schema)` usable by hand |
| 3 | compiler: `schemaOf<T>()`, `@serializable`/`@transient` recognition, compile errors, LSP; tests 5–6 |
| 4 | benchmarks and the `bench` job |

## 12. Acceptance criteria

- [ ] `make test-lua` and `go test -race ./...` pass; all six CI jobs green.
- [ ] JSONTestSuite: 100% of `y_` accepted, 100% of `n_` rejected, `i_` outcomes recorded, no crashes or timeouts.
- [ ] Differential: 10,000/10,000 match.
- [ ] Null, `[]`/`{}` and integer/float round trips are lossless; sorted output is deterministic.
- [ ] Every error has the right code, and line/column or path.
- [ ] Depth, size and cycle limits on by default.
- [ ] Runtime modules emitted only when imported and removed when unused; `hostModules` emits nothing; `rootDir/lunar/` is refused.
- [ ] `@serializable` save/load works as specified: defaults, transient, versions, `migrate`, `onLoaded`, nested classes, empty containers.
- [ ] Every compile-error case in 5.4 is reported at the field with code `type`.
- [ ] LSP hover/completion on `json.`, `S.` and `schemaOf`.
- [ ] Benchmark targets met, or misses documented with profiles.
- [ ] Docs, STATUS, README, ENGINE_INTEGRATION, stdlib/README and CHANGELOG updated.

---

## Appendix A: Phosphor (C++ engine) side, not in this repo

For the Phosphor tutorial series or engine work, not for the Lunar agent.

**1. Save API exposed to scripts** (Phosphor's own `.d.lunar` in its `declarations` folder):

```lunar fragment
declare namespace save
    function write(slot: string, text: string): boolean
    function read(slot: string): string | nil
    function exists(slot: string): boolean
    function remove(slot: string): boolean
    function list(): string[]
end
```

**2. C++ implementation rules:**

- Folder: `SHGetKnownFolderPath(FOLDERID_SavedGames)` → `...\Saved Games\<GameName>\`.
- Slot names match `[A-Za-z0-9_-]{1,64}`; anything else is refused, so a script can't escape the folder.
- `write`: write `<slot>.json.tmp`, call `FlushFileBuffers`, then `ReplaceFileW(<slot>.json, <slot>.json.tmp, <slot>.json.bak, ...)`. Use `MoveFileExW(MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH)` the first time, when there's no file to replace. A crash mid-save leaves the old slot intact.
- `read`: return the main file. Scripts call `json.tryLoad`; on failure the game can offer the `.bak`.
- Don't open `io` or `os` in the scripting state. Scripts only get `save.*`.
- Run `save.write` synchronously at first. If a save ever causes a hitch, move the file write (not the encode) to a worker thread.

**3. Script side:**

```lunar fragment
local ok = save.write("slot1", json.encode(game, { indent = 2 }))
local text = save.read("slot1")
if text then
    local loaded, err = json.tryLoad(SaveGame, text)
    if loaded then game = loaded else log("save corrupt: " .. err.message) end
end
```

Keep `indent = 2` while developing; drop it for release if file size matters.

**4. Optional native fast path, only if profiling shows a need:** a C module built on yyjson (MIT) registered as `package.preload["lunar.json"]`, listed in `hostModules`, that passes `contract.lua` and takes `null`/`arrayMt`/`objectMt` from `lunar._core`. Typed loading keeps using the pure-Lua `lunar.schema`.
