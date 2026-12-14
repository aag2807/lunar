# Lunar

**A statically-typed superset of Lua that compiles to plain Lua 5.3 / 5.4.**

Every Lua 5.3/5.4 program is a Lunar program, with two exceptions kept on
purpose ([below](#plain-lua-that-lunar-reads-differently)). Latest release:
[**2.2.0**](https://github.com/aag2807/lunar/releases/tag/v2.2.0), with
binaries for Linux, macOS and Windows. What works and what does not, with the
test behind each claim: [`docs/STATUS.md`](docs/STATUS.md).

```lunar
class Cart
    private items: number[]

    constructor()
        self.items = {}
    end

    add(price: number): void
        table.insert(self.items, price)
    end

    total(): number
        local sum: number = 0
        for _, price in ipairs(self.items) do
            sum = sum + price
        end
        return sum
    end
end

local cart: Cart = Cart()
cart.add(10)
cart.add(20)
assert(cart.total() == 30)
```

## What works today

Every line below is backed by a test that CI compiles and **runs** under Lua
5.3 and 5.4: mostly programs in [`examples/features/`](examples/features/)
that assert their own results (`tests/examples`); [`docs/STATUS.md`](docs/STATUS.md)
names the test for each. If a feature is not on this list, treat it as
unsupported.

- Lua itself: locals, `local function`, `if`/`while`/numeric and generic `for`,
  `repeat … until`, varargs, closures, `pcall`/`error`, method calls with `:`
- Plain Lua unchanged: the files in [`tests/luacompat/`](tests/luacompat/)
  compile with no diagnostics and print what they print under Lua: Lua's
  operator precedence, `f{...}`/`f"..."` calls, `goto` and labels,
  `<const>`/`<close>`, `;` in tables, and Lunar's own words (`from`, `match`,
  `class`, ...) as names
- The whole standard library of each target: every library member, global
  and file method, checked against the `lua5.3` and `lua5.4` interpreters
  themselves (`bit32` for 5.3, `warn` for 5.4), and every function used in
  the forms the Lua manual gives. Functions that return nil only on failure
  (`io.open`, `os.getenv`) are typed by their success result, as in Teal
- Type annotations on variables, parameters and returns; optional parameters
  (`b: number?` or `b?: number`); multiple returns (`(number, string)`)
- Classes: fields, `private`/`protected`, methods, `static` methods and fields,
  `extends` with `super(...)`, `abstract`, `readonly`, constructor parameter
  properties (`constructor(public x: number)`)
- Interfaces (`implements`, structural checks for tables, `static` members),
  type aliases, union and literal types, type guards (`value is string`),
  `as` assertions
- Enums, numeric or string (`Brute = "brute"`), typed: `"brute"` is no
  `Kind`, one enum's member is not another's
- Generics on functions, methods, classes, interfaces and declarations
  (erased at runtime), inferred or explicit (`firstOf<number>(xs)`,
  `c:children<Enemy>("enemy")`)
- Utility types: `Pick`, `Omit`, `Partial`, `Required`, `Readonly`, `Record`,
  `InstanceOf`
- Optional chaining `?.`, `?[`, `?.()` and nullish coalescing `??`
- `match … with` pattern matching with guards and table patterns; a match
  on an enum or a string union covers every value or has a catch-all
- Array and table spread (`{...a, 4}`, `{...defaults, ...overrides}`)
- Template strings (`` `Hello, ${name}!` ``)
- Bitwise operators `& | ~ << >>`; `^` is exponentiation, as in Lua
- `import { a } from "./mod"` / `export function` (exports stay out of the
  global environment), `namespace`; a module that returns a class, loaded
  with `local Thing = require("data.thing")`, names the class as a type
  everywhere in the file, checked
- Decorators on functions, methods, classes (exported ones too) and class
  fields, checked against what they decorate. A field decorator runs once,
  when the class is defined, and is given what types no longer say at run
  time: the declared type, the default, a string union's or enum's choices,
  the line and file, and the comment above, for an engine's inspector
  ([Fields an editor shows](docs/ENGINE_INTEGRATION.md#fields-an-editor-shows)).
  A singleton decorator returns `InstanceOf<T>`, and the class's name then
  holds the instance
- Getters and setters (`get amount(): number`), inherited by subclasses
- Lua numerals in every form (`0xFF`, `1e-9`, `.5`); conditions test
  truthiness as in Lua, so `while true do` and `if enemy then` work
- `lunar/json`, the first module Lunar ships as code: strict JSON (all of
  JSONTestSuite), `null`, `[]`/`{}` and integers kept apart, sorted output,
  errors with line and column or path ([docs/STDLIB_JSON.md](docs/STDLIB_JSON.md)).
  Imported as `lunar/json`, it is written with the build only when used; an
  engine may supply its own, native one instead (`hostModules`)
- Typed save data: a `@serializable` class saves with `json.encode` and
  loads with `json.load(Class, text)`; the compiler writes its schema, so
  loading checks every field and fills in defaults, with versions and
  `migrate`, `@transient` fields and `onLoaded`; `schemaOf<T>()` checks data
  against an interface, and `lunar/schema`'s `S` builds a schema by hand for
  `json.decodeAs` ([docs/STDLIB_JSON.md](docs/STDLIB_JSON.md#typed-save-data))
- Data files that end in `return { ... }`, loaded with no libraries opened
  (`examples/data/`, checked by `tests/host`)
- Optional fields (`speed: number?` or `speed?: number`) may be left out of a
  table literal, and a literal that does not fit names the field at fault:

  ```
  Field 'hp' of 'Enemy' must be 'number', got 'string'
  'hpp' is not a field of 'Enemy'. Did you mean 'hp'?
  Missing field(s) 'hp' required by 'Enemy'
  ```
- `Enemy.new(3)` and `Enemy(3)` both construct
- `async`/`await` for scripts that pause: an async function is only ever
  called with `await`, inside another async function, so nothing pauses
  outside a coroutine. Both are erased: the Lua is plain coroutines, which
  the engine resumes ([Scripts that pause](docs/ENGINE_INTEGRATION.md#scripts-that-pause))
- Declarations: `declare function` (the trailing `end` is optional),
  `declare class`, `declare namespace`, interfaces that refer to themselves
  or to each other

## Not supported

Function overloading is for `declare function` only. Targets other than Lua
5.3 and 5.4 (LuaJIT, 5.1, 5.2) are not supported. Code nested more than 200
levels deep is refused, as Lua itself refuses to load it. Destructuring a
table's fields and nested template strings are not supported yet.
`lunar/json` is strict where lunajson is not, and decodes 1.5-1.8x slower
than it; float-heavy text such as canada.json encodes about 2x slower
([bench/json/RESULTS.md](bench/json/RESULTS.md)). The full list is in
[`docs/STATUS.md`](docs/STATUS.md).

### Plain Lua that Lunar reads differently

Lua compiles unchanged, with two known exceptions, both kept on purpose:

- `f(a < b, c > (d))` reads as a call of the generic `a<b, c>` with `(d)`,
  as TypeScript reads it; in Lua it is two comparisons. Lunar refuses it
  with "'a' is not a generic type or function". Write `c > d` without the
  parentheses. With one type between the brackets there is no ambiguity:
  `a < b > (c)` compares a boolean, which Lua refuses at runtime.
- A local declared with a value keeps that value's type, as in TypeScript:
  `local x = 1` then `x = "s"` is refused. A name that holds different kinds
  of value is declared empty (`local x`) or with its type
  (`local x: number | string = 1`). Any local may be set to nil.

## Install

Download the archive for your system from the
[2.2.0 release](https://github.com/aag2807/lunar/releases/tag/v2.2.0)
(Linux, macOS and Windows, each for x86-64 and ARM64), unpack it, and put
`lunar` (`lunar.exe` on Windows) on your `PATH`. `SHA256SUMS` lists the
archives' checksums.

```sh
lunar --version   # lunar 2.2.0, then the revision it was built from
```

The binary is self-contained: the standard library declarations are built in.

Or build from source, with Go 1.23 or newer:

```sh
make build                       # builds dist/lunar (and dist/lunar-lsp, an alias for `lunar lsp`)
make install PREFIX=$HOME/.local # copies them to $HOME/.local/bin
```

## Use

A project is a folder of scripts with a `lunar.config.json` (paths are
relative to it):

```json
{
  "rootDir": "scripts",
  "outDir": "../build/scripts",
  "target": "lua54",
  "declarations": ["../engine/api"],
  "dataFiles": ["data/**"]
}
```

```sh
lunar build                 # compile every script under rootDir into outDir
lunar build --json --watch  # for an editor: JSON lines, rebuild on change
```

`lunar build` checks the whole folder first and writes only if nothing is
wrong, so the last good Lua stays in place when a script has an error. The
output mirrors `rootDir`; plain `.lua` scripts are copied through, and outputs
whose source was deleted are removed (nothing lunar did not write is touched).

- **Imports** starting with `./` or `../` are relative to the importing file,
  others to `rootDir`. `require` names are relative to `rootDir`:
  `scripts/ai/brain.lunar` is `require("ai.brain")`, so the engine sets
  `package.path` to the output folder.
- **Declarations** are the bundled Lua standard library (built into lunar),
  every `*.d.lunar` under `rootDir`, and the `declarations` paths and `--decl`
  flags, which may be anywhere, such as the engine's API.
- **Data files** (`dataFiles` globs) are loaded by the engine with no libraries
  opened, so using a global (`tostring`, the engine API) or a construct whose
  Lua needs one (classes, spreads, template strings, `match`) is an error in
  them.

Single files compile the same way, checking what they import:

```sh
lunar game.lunar                    # writes game.lua
lunar -o out/game.lua game.lunar    # choose the output file
lunar --target lua54 game.lunar     # lua53 (default) or lua54
lunar --source-map game.lunar       # also writes game.lua.map
lunar --watch game.lunar            # recompile on change
lunar --json game.lunar             # errors as JSON lines, for tools
lunar --version
```

### Errors for tools

With `--json`, stdout carries one JSON object per line and stderr stays
empty, so a program that runs the compiler can list errors and jump to them:

```
{"kind":"diagnostic","file":"/game/scripts/enemy.lunar","line":5,"column":37,"endLine":5,"endColumn":42,"severity":"error","code":"field-type","message":"Field 'hp' of 'Enemy' must be 'number', got 'string'"}
{"kind":"summary","errors":1,"warnings":0,"files":1,"written":false}
```

Lines and columns are 1-based, columns count bytes, and the end is just past
the span. `file` is absolute; errors in the bundled declarations read
`<stdlib>/lua.d.lunar`. `code` names the kind of error and does not change
between releases: `syntax`, `type`, `field-type`, `unknown-field`,
`missing-fields`, `unknown-member`, `duplicate-function`, `async`,
`usage`, `io`, `internal`. In watch mode every rebuild ends with a summary.

Exit codes: `0` compiled, `1` the source has errors and nothing was written
(the previous output is left as it was), `2` usage or configuration error,
`3` I/O failure or internal error.

The type checker decides whether a member call needs Lua's `:` (an instance
method) or `.` (a function in a table). When it cannot know, because a value
is typed `any`, the call is emitted as written: write `obj:method()` to pass
`self`.

Declaration files (`*.d.lunar`) describe existing Lua or C APIs to the type
checker:

```lunar
declare function spawn(name: string, x?: number): number

declare namespace audio
    function play(name: string, volume?: number): void
end
```

## In the browser

The compiler also builds to WebAssembly (`make wasm`: `dist/lunar.wasm`,
about 2.3 MB gzipped, plus Go's `dist/wasm_exec.js`). It compiles in memory
and touches no file system. It defines a global `lunar`:

```js
// after <script src="wasm_exec.js">
globalThis.__lunarReady = (lunar) => {
  lunar.version;    // "2.2.0"
  const out = lunar.compile(source, {
    target: "lua54",                                       // default lua53, as for the CLI
    declarations: "declare function log(s: string): void", // host globals
    modules: { "ui/h.lunar": "export function h() end" },  // importable, checked, not compiled
    hostModules: ["lunar/json"],                           // built-ins the host supplies
  });
  out.ok;           // no errors, Lua generated
  out.lua;          // the Lua the CLI writes (without --source-map)
  out.lineMap;      // Lunar line for each Lua line (0 if none)
  out.diagnostics;  // [{file, line, column, endLine, endColumn, severity, code, message}]
  out.modules;      // runtime modules the script needs: {"lunar/json.lua": "..."}
  out.sourceMap;    // v3 source map, JSON
  out.ms;           // check + codegen time

  lunar.hover(source, offset);     // {text, start, end} or null
  lunar.complete(source, offset);  // [{label, kind, detail}]
  lunar.signature(source, offset); // {label, params, active} or null: the call being typed
};
const go = new Go();
WebAssembly.instantiateStreaming(fetch("lunar.wasm"), go.importObject)
  .then(({ instance }) => go.run(instance));
```

Host globals are declared with `declarations` (declaration source, checked
as `host.d.lunar`). Bad arguments and internal errors come back as a
result with an error diagnostic (`usage`, `internal`), never as a throw.
Offsets and columns are JavaScript string indices
(UTF-16 units), lines count from 1. `make test-wasm` compiles every example
through the WebAssembly build and requires the native compiler's Lua byte
for byte.

## Editor support

`lunar lsp` is the language server. It reads the same configuration and
declarations as `lunar build`, so the editor and the build agree:
diagnostics for every file as you type, go to definition (into the standard
library too), references and rename across files, hover with types,
completion of members and names in scope (and, inside quotes, of the strings
a parameter typed as a union of string literals allows), signature help, and
document and workspace symbols.

| Editor | | |
|---|---|---|
| Neovim 0.11+ | [`editors/nvim`](editors/nvim) | `vim.lsp`, tree-sitter highlighting, folding and indentation; CI tests it headless on 0.12 |
| VS Code | [`editors/vscode`](editors/vscode) | the language server and TextMate highlighting; runs in WSL. Install `lunar-2.2.0.vsix` from the release (not on the Marketplace yet) |
| Zed | [`editors/zed`](editors/zed) | the language server and tree-sitter highlighting, as a dev extension; it builds in CI but has not been tried inside Zed yet |

The tree-sitter grammar is [`editors/tree-sitter-lunar`](editors/tree-sitter-lunar).

## Documentation

- [`docs/LANGUAGE.md`](docs/LANGUAGE.md): the language, with examples the tests compile
- [`docs/ENGINE_INTEGRATION.md`](docs/ENGINE_INTEGRATION.md): running Lunar from a
  game engine or build tool: configuration, `lunar build`, JSON output, exit
  codes, `require` names, data files, declaring the engine's API, built-in
  modules and saving games
- [`docs/STDLIB_JSON.md`](docs/STDLIB_JSON.md): `lunar/json` and
  `lunar/schema`: decoding, encoding, errors, typed save data, schemas, and
  what a native replacement must do
- [`bench/json/RESULTS.md`](bench/json/RESULTS.md): `lunar/json`'s speed
  against lunajson and rxi/json.lua
- [`docs/STATUS.md`](docs/STATUS.md): what works (with the test that proves
  it) and what does not yet
- [`CHANGELOG.md`](CHANGELOG.md)

## Development

```sh
go test ./...                                   # unit, golden, runtime and integration tests
LUNAR_REQUIRE_LUA=1 go test ./...               # fail (not skip) when Lua is missing
go test ./tests/examples -run TestGoldenOutput -update   # accept new codegen output
editors/tree-sitter-lunar/check.sh              # the grammar: needs the tree-sitter CLI
editors/nvim/test/run.sh                        # headless Neovim smoke test
git submodule update --init                     # the JSON test corpora, under external/
LUNAR_REQUIRE_CORPORA=1 go test ./tests/stdlib/...   # fail (not skip) when they are missing
bench/json/run.sh                               # lunar/json against lunajson and rxi/json.lua
```

The runtime tests need `lua5.3` and `lua5.4`; the no-libraries host test needs
their development files (`liblua5.3-dev`, `liblua5.4-dev`) and a C compiler.
The JSON tests use JSONTestSuite and simdjson-data, pinned as submodules, and
skip when they are not checked out; the benchmarks also download lunajson and
rxi/json.lua at pinned commits.

## License

MIT
