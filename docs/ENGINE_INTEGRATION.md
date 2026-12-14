# Running Lunar from a game engine

This is the contract between Lunar and a program that runs it: an engine's
editor, a development build, a build pipeline. The program starts `lunar` as
a child process and reads its output; nothing links against the compiler, and
a shipped game never needs it.

## The project

A project is a folder of scripts with a `lunar.config.json`. Paths in it are
relative to the file.

```json
{
  "rootDir": "scripts",
  "outDir": "../build/scripts",
  "target": "lua54",
  "declarations": ["../engine/api"],
  "copyLua": true,
  "sourceMap": false,
  "dataFiles": ["data/**"]
}
```

| Option | Meaning | Default |
|---|---|---|
| `rootDir` | The scripts folder. Imports and `require` names are relative to it. | the config's folder |
| `outDir` | Where the Lua goes, mirroring `rootDir`'s layout. Required for `lunar build`, and not the same folder as `rootDir`. | none |
| `target` | `lua53` or `lua54`. | `lua53` |
| `declarations` | Extra `*.d.lunar` files or folders, anywhere on disk: the engine's API. | none |
| `copyLua` | Copy plain `.lua` scripts under `rootDir` to `outDir`. | `true` |
| `sourceMap` | Write `<file>.lua.map` next to each output. | `false` |
| `dataFiles` | Globs (relative to `rootDir`, `**` crosses folders) of scripts loaded with no libraries opened. | none |

A key that is not in this table is an error, so a misspelt option fails
instead of being ignored.

## Building

```sh
lunar build --json
```

`lunar` finds `lunar.config.json` by walking up from the working directory;
`--project path/to/lunar.config.json` names it instead. One run:

1. reads every `*.lunar` file under `rootDir` and every declaration file;
2. checks them all, following imports, so an error that crosses files is
   caught;
3. **only if there are no errors**, writes every output: each file is written
   next to its target and renamed over it, so nothing ever reads half a file.

A failed build writes nothing. The Lua from the last good build stays in
place, so a running game keeps working on it while the script is fixed. That
holds when writing itself fails, too: if one file cannot be replaced (on
Windows, a file another program has open; renames are retried briefly
first), every file already replaced is put back and the run exits 3 with
"... (nothing was changed)".

The output folder mirrors `rootDir`. Plain `.lua` scripts are copied through
(a `foo.lua` next to a `foo.lunar` is an error, since both would write
`foo.lua`). `outDir/.lunar-manifest.json` records what the build wrote: when a
script is deleted, the next build removes its output, and nothing lunar did not
write is ever touched. Declaration files produce no output.

Flags:

| Flag | |
|---|---|
| `--json` | Machine-readable output (below). |
| `--watch` | Rebuild whenever a script, plain Lua file or declaration changes. |
| `--out <dir>` | Override `outDir`. |
| `--target lua53\|lua54` | Override `target`. |
| `--decl <path>` | Add a declaration file or folder; repeatable. |
| `--source-map` | Write source maps. |

## Output

With `--json`, stdout carries one JSON object per line and stderr stays empty.
Each problem is a `diagnostic` line, and every build ends with one `summary`
line (in watch mode, every rebuild does):

```
{"kind":"diagnostic","file":"/game/scripts/enemy.lunar","line":5,"column":37,"endLine":5,"endColumn":42,"severity":"error","code":"field-type","message":"Field 'hp' of 'Enemy' must be 'number', got 'string'"}
{"kind":"summary","errors":1,"warnings":0,"files":14,"written":false}
```

- The fields always come in this order, so a simple reader can rely on it.
- `file` is an absolute path. Errors in the bundled standard library read
  `<stdlib>/lua.d.lunar`. A problem that is not about a file (bad usage, an
  I/O failure) has an empty `file` and zero positions.
- `line` and `column` are 1-based; `column` counts bytes. `endLine` and
  `endColumn` are just past the span.
- `severity` is `error`, `warning` or `info`.
- `code` names the kind of problem and does not change between releases.
- `summary.files` is how many scripts were compiled; `written` says whether
  the output folder was updated.

| Code | |
|---|---|
| `syntax` | The script does not parse. |
| `type` | A type error. |
| `field-type` | A table literal's field has the wrong type. |
| `unknown-field` | A table literal has a field its type does not. |
| `missing-fields` | A table literal leaves out required fields. |
| `unknown-member` | A class, declared namespace or string has no such member. |
| `method-value` | A method read without calling it (`local f = e.hit`): Lua has no bound methods. |
| `union-dispatch` | A method called on a union whose types disagree about calling it with `:` or `.`. |
| `unknown` | A value of type `unknown` used before it is narrowed. |
| `duplicate-function` | A second definition of a function. |
| `import` | An import names no module, or something the module does not export. |
| `import-cycle` | Imports form a cycle, which `require` cannot load. |
| `module-name` | A file name `require` cannot express (a `.` in a folder or file name), or two modules with one `require` name (`a.lunar` and `a/init.lunar`). |
| `output-conflict` | A `.lua` script and a `.lunar` one would write the same file. |
| `data-file` | A data file uses something a state with no libraries lacks. |
| `async` | An async function called without `await`, `await` outside an async function, or an async function where a plain one is expected ([Scripts that pause](#scripts-that-pause)). |
| `not-supported` | No longer reported: 2.0 refused `async`/`await` with it. |
| `usage` | Bad flags or arguments. |
| `config` | A bad or missing `lunar.config.json`, or no `outDir`. |
| `io` | Reading or writing failed. |
| `internal` | A compiler bug. |

Without `--json`, errors go to stderr with a line of context around each.

### Exit codes

| Code | |
|---|---|
| `0` | Compiled; the output is up to date. |
| `1` | The scripts have errors; nothing was written. |
| `2` | Usage or configuration error. |
| `3` | I/O failure or internal error. |

### Version

`lunar --version` prints one line, `lunar 2.2.0` followed by the git revision
it was built from when known: `lunar 2.2.0 (1a2b3c4d5e6f)`. An editor can
compare the version with the one it expects.

## Loading the Lua

`require` names are relative to `rootDir`: `scripts/ai/brain.lunar` is
`require("ai.brain")`, and `scripts/ai/init.lunar` is `require("ai")`. Point
`package.path` at the output folder:

```lua
package.path = "build/scripts/?.lua;build/scripts/?/init.lua"
```

An exported function, class or constant is a field of the table the module
returns, never a global.

## Built-in modules

Lunar ships modules as code, imported under the reserved `lunar/` prefix:
`import * as json from "lunar/json"` ([docs/STDLIB_JSON.md](STDLIB_JSON.md)).
A build that imports one writes it with the scripts, as `lunar/json.lua`
(and `lunar/_core.lua`, which the data modules share), so the
`package.path` above already finds them; a build that no longer imports it
removes it. They are plain Lua for any 5.3 or 5.4 state with the base
library and `string`, `math`, `table` and `utf8`, and never touch files.

- `rootDir/lunar/` is reserved for them: a script there is a `config` error.
- An engine that supplies a module itself, as native code, lists it in
  `"hostModules": ["lunar/json"]` (or passes `--host-module lunar/json`): it
  is checked against Lunar's but not written. `lunar/_core.lua` is still
  written; the engine's module takes `null` and the container markers from
  it, and must pass [`tests/stdlib/json/contract.lua`](../tests/stdlib/json/contract.lua).
- Compiling one file (`lunar game.lunar -o out/game.lua`) writes the modules
  it imports beside the output, under `out/lunar/`.

## Data files

A data file is a script whose chunk returns a table:

```lunar
interface EnemyDef
    name: string
    hp: number
    speed: number?
end

local goblin: EnemyDef = {
    name = "goblin",
    hp = 10,
}

return goblin
```

The engine can load it with `luaL_newstate()` and no `luaL_openlibs`. Files
matching `dataFiles` are checked for that: a use of any global (`tostring`,
the engine's API) or of a construct whose Lua needs one (a class needs
`setmetatable`, a spread `table.unpack`, a template string `tostring`, `match`
`error`), or a string method (`name:upper()`, which needs the string
library's metatable), is a `data-file` error. Interfaces cost nothing at run
time.

## Declaring the engine's API

Declarations describe Lua the engine provides. They are signatures only:

```lunar
declare function log(message: string): void

declare namespace engine
    function spawn(kind: string, x?: number, y?: number): number
    function despawn(id: number): void
    const frame: number
end

declare class Sprite
    x: number
    y: number
    constructor(path: string)
    draw(): void
    static load(path: string): Sprite
end
```

- A trailing `end` after `declare function` is accepted but not needed.
- Members of a declared namespace are reached through it (`engine.spawn`), and
  one it does not list is an error.
- A declared class describes a Lua table the engine made, so calling it is
  emitted as written (`Sprite("hero.png")` stays `Sprite("hero.png")`);
  declare `static new(...)` if the engine's constructor is `Sprite.new`.
- Overloads are written as several `declare function` signatures with the
  same name. They are all async or none.
- Declared functions and methods may be generic, so what the engine hands
  back keeps its type: `declare function children<T>(parent: Node, kind:
  string): T[]` makes `children<Enemy>(root, "enemy")` an `Enemy[]`, and a
  `declare class` method `children<T>(kind: string): T[]` is called as
  `container:children<Enemy>("enemy")`.
- Declaring an interface again adds to it, so one file can extend another's.

## Sharing code between scripts

Each script is checked on its own, so a global one script defines is unknown
to the others. Two ways to share a helper:

- **Modules (recommended).** `export function ring_run(n: number): number` in
  one script, `import { ring_run } from "./rings"` in the others. The compiler
  follows the import, checks every call against the definition, and emits a
  `require`, so load order takes care of itself.
- **A declared global.** For a function the engine calls by name (an
  `update`, an `on_hit`), or Lua that still shares globals through an
  include: describe it in a declaration file and define it in one script.

  ```lunar fragment
  -- shared.d.lunar
  declare function ring_run(n: number, speed?: number): number

  -- rings.lunar: untyped parameters take the declared types
  function ring_run(n, speed)
      return n * (speed or 1)
  end
  ```

  The defining script is checked against the declaration, and every other
  script's calls against it. The engine still has to load rings.lua before
  the scripts that call it.

A module that is its class, ending in `return WeaponData`, is what an
engine that requires a script and checks the result is the class it was
given needs. `local WeaponData = require("data.weapon_data")` at the top of
another script then names the class as a type everywhere in that script,
class members included, and the compiler checks the module first; a
`require` of a plain `.lua` file stays untyped.

## Calling methods

The checker decides whether a call needs Lua's `:` (an instance method) or `.`
(a function in a table). When a value's type is `any`, it cannot know, and the
call is emitted as written: write `obj:method()` to pass `self`.

- A function in a table literal is a plain field: `M.greet("bob")`.
- A method declared in an interface or class takes `self`; a table literal
  that implements one writes `function(self, ...)`.
- A union calls through `:` or `.` when all its types agree, and is an error
  when they do not.
- A method has to be called where it is named: `local f = e.hit` is an
  error, since `f(3)` would pass 3 as `self`. Wrap it in a function instead.

## Scripts that pause

A script that waits (`wait(2)`), or waits for something the engine finishes
on a later frame (a texture that streams in), runs in a coroutine that the
engine resumes. Lunar checks that it only pauses where it can: a function
declared `async` may pause, and is only ever called with `await` inside
another async function. `async` and `await` are erased, so the engine sees
plain Lua coroutines.

```lunar
-- engine.d.lunar
interface Texture
    width: number
end

declare async function wait(seconds: number): void
declare async function loadTexture(path: string): Texture
declare function spawn(f: async function(): void): void
```

What the engine does:

- An `async` function of the engine's pauses by yielding the running
  coroutine: `coroutine.yield(...)` from Lua, `lua_yield` or `lua_yieldk`
  from C. When it is done, the engine resumes that coroutine (`lua_resume`)
  with the function's results: what it passes is what `await
  loadTexture(path)` returns.
- `spawn` (whatever the engine calls it) runs a script function in a new
  coroutine: `lua_newthread`, then `lua_resume`. It may be given an async
  function or a plain one.
- A callback that may pause (`async function on_enter()`) is started the
  same way, on a new thread with `lua_resume`, never with `lua_call` or
  `lua_pcall`, which a yield cannot cross.
- C that calls back into Lua that may pause uses `lua_callk` or
  `lua_pcallk` with a continuation, as for any yield across C.

A scheduler in Lua takes a few lines, and is enough to test scripts without
the engine (this one knows only `wait`):

```lua
local tasks = {}
local now = 0

function wait(seconds)
    coroutine.yield(now + seconds)
end

function spawn(f)
    tasks[#tasks + 1] = { co = coroutine.create(f), at = now }
end

function update(dt) -- once a frame
    now = now + dt
    for i = #tasks, 1, -1 do
        local t = tasks[i]
        if t.at <= now then
            local ok, at = coroutine.resume(t.co)
            assert(ok, at)
            if coroutine.status(t.co) == "dead" then
                table.remove(tasks, i)
            else
                t.at = at
            end
        end
    end
end
```

## Fields an editor shows

A class field may carry decorators, so the engine's editor can learn which
fields a script wants shown in an inspector, and how. The engine declares
the decorator, here `export`, once for both forms:

```lunar
interface FieldInfo
    type?: string
    default?: any
    has_default: boolean
    choices?: string[]
    line: number
    file?: string
    doc?: string
end

interface ExportOptions
    min?: number
    max?: number
    group?: string
end

declare function export(owner: any, name: string, info: FieldInfo): void
declare function export(options: ExportOptions): (owner: any, name: string, info: FieldInfo) => void
```

A script then writes:

```lunar fragment
class Guard
    @export
    speed: number = 2.0

    -- How it fights.
    @export
    kind: "sentry" | "brute" | "warden" = "brute"

    @export({ min = 0, max = 50, group = "Combat" })
    health: number = 5
end
```

The Lua calls each field's decorators once, as the class is defined (not
for each instance), for the decorated fields in declaration order and the
decorators of one field from the bottom up. The field keeps its value:

```lua
export(Guard, "speed", { type = "number", default = 2.0, has_default = true, line = 3, file = "guard.lunar" })
export(Guard, "kind", { type = "\"sentry\" | \"brute\" | \"warden\"", default = "brute", has_default = true,
    choices = { "sentry", "brute", "warden" }, line = 7, file = "guard.lunar", doc = "How it fights." })
export({min = 0, max = 50, group = "Combat"})(Guard, "health", { type = "number", default = 5, has_default = true, line = 10, file = "guard.lunar" })
```

`info`, one fresh table per call:

| Key | What it is |
|---|---|
| `type` | the declared type as written; absent when the field has none |
| `default`, `has_default` | the initial value when it is a literal, a table of literals (`{ 0, 1, 0 }`) or an enum member; otherwise `has_default` is false and `default` absent |
| `choices` | the strings a union of string literals or a string enum allows, in order, for a drop-down |
| `line`, `file` | where the field is; `file` is relative to `rootDir`, with `/`, as in the build's diagnostics |
| `doc` | the `--` comment lines directly above the field or its decorators, for a tooltip |

A decorator meant for functions on a field, or a field decorator on a
function or method, is a compile error naming both. A class decorator may
also come before `export`; one declared to return `InstanceOf<T>` (a
singleton) leaves the instance in the class's name, checked as one in every
module that imports it.

## Saving games

Scripts turn the game into text and back with `lunar/json` and
`@serializable` classes ([Typed save data](STDLIB_JSON.md#typed-save-data));
the engine owns the files. Give scripts a small API, and keep `io` and `os`
out of their Lua state:

```lunar fragment
declare namespace save
    function write(slot: string, text: string): boolean
    function read(slot: string): string | nil
end
```

```lunar fragment
local ok = save.write("slot1", json.encode(game))
local text = save.read("slot1")
if text then
    local loaded, err = json.tryLoad(SaveGame, text)
    if loaded then
        game = loaded
    else
        log("save corrupt: " .. err.message)
    end
end
```

On the engine's side, write a slot atomically (a temporary file, flushed,
then renamed over the old one, keeping a `.bak`), so a crash mid-save leaves
the last good save; refuse slot names that could leave the save folder. A
save from a newer build of the game is refused by `json.load` with
`version-too-new` rather than misread.

## Editors

`lunar lsp` is the language server; it reads the same configuration and
declarations as `lunar build`, so the editor and the build agree. Each open
file uses the `lunar.config.json` found from its own folder, so the editor
may open a folder above the game's. A config error is shown on the config
file and as a message. Rename is refused while any file has a syntax error.
Inside the quotes of an argument whose parameter is a union of string
literals (such as a `declare function play(anim: "idle" | "run")`),
completion offers those strings.
See `editors/` for Neovim, VS Code and Zed.

Compiling one file (`lunar file.lunar [-o out.lua]`, flags before or after
the name) uses the config found above it; with none, it sees the
declaration files in its own folder and any given with `--decl`. `-o` may
name a device or pipe, such as `/dev/stdout`.
