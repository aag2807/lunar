# Runtime modules

How modules Lunar ships as code, not just declarations (`lunar/json`,
`lunar/schema`, their shared `lunar/_core`), plug into the compiler. Written
before the code, from Spec A (`docs/specs/stdlib-json.md`) and the repo at
`1f34c99`; the deviations from the spec are at the end.

## Source and embedding

The modules are `.lunar` files in `stdlib/runtime/lunar/`, embedded by a
second directive in `stdlib/embed.go` (`//go:embed runtime` → `Runtime`) with
a list of their names (`Modules`: `lunar/json`, `lunar/schema`; `_core` is
internal). A helper reads a bundled file by its `<stdlib>/` name, a
declaration file or a runtime module, for everything that today calls
`stdlib.Files.ReadFile` (the checker's stdlib load, the LSP).

## Resolve, load, check

A runtime module is a `Module` like any other; only where its text comes
from differs.

- `Project.resolve`: a spec starting `lunar/` names a built-in module. A
  known one resolves to the virtual path `<stdlib>/lunar/json.lunar`; an
  unknown one fails with the list of names. Relative specs never reach
  this, so `./lunar/x` stays a user file (but see the reserved folder).
- `Project.read`: a `<stdlib>/` path is served from the embedded files.
- `Project.rel`: a `<stdlib>/` path's `Rel` is the part after the prefix
  (`lunar/json.lunar`), so `requireName` gives `lunar.json` and the output
  is `lunar/json.lua`, with no change to either.
- `load` in `CheckReusing` already follows imports transitively, so a
  runtime module joins `Program.Modules` only when something imports it, and
  `json` pulls in `_core`.
- Diagnostics carry `<stdlib>/lunar/json.lunar`, as declaration files'
  already do. A test checks that every runtime module has none, per target.
- The reserved folder: `Open` refuses any file found under `rootDir/lunar/`
  (code `usage`).

## Emit and the manifest

- In a build, a runtime module that is loaded is emitted (`Emit = true`),
  unless it is in `hostModules`; then it is checked but not written. The
  outputs go through `writeOutputs` like any other, so the manifest records
  `lunar/json.lua` and a later build that no longer imports it deletes it.
- In single-file mode, the imported runtime modules are emitted too, and
  `writeSingle` writes them beside the output (`<dir>/lunar/json.lua`); the
  success line names them.
- Data files: the existing `data-file` rule refuses `require`, so an import
  in a data file stays an error; a test pins it.

## Decorators and intrinsics from a module

The checker binds an imported name from the exporting module's `Symbols`.
It will also record, per name, which module it came from, so a decorator or
a call can be recognised as `lunar/schema`'s `serializable`, `transient` or
`schemaOf` only when the name in scope is still that import (a local of the
same name is not).

## LSP

Hover, completion and signature help work on a namespace import's members
already, so `json.` needs nothing new. Go-to-definition into a runtime
module uses the existing route for `<stdlib>/` declaration files: the file
is copied to the user's cache folder (per version) and opened from there.

## Tests

- Runtime modules: zero diagnostics on `lua53` and `lua54`; their emitted
  Lua committed as golden files per target (`-update` to regenerate).
- Build integration in `internal/project`: writes and removes
  `lunar/json.lua`, `hostModules`, the reserved folder, data files, single
  file.
- JSON behaviour: Lua test files run under every interpreter by a Go driver
  in `tests/stdlib/json`, with the corpora as pinned submodules under
  `external/`, skipped when missing unless `LUNAR_REQUIRE_CORPORA=1`.

## Deviations from the spec

- "PR" means a commit series pushed to `master` (and `lunar-2.0`): the repo
  is developed on `master` directly, as its owner asked.
- 3.2 says decorator names are plain identifiers; since 2.1.2 they may be
  Lunar's own words too (`@export`). Nothing in the spec depends on it.
- 5.2's overload workaround for `serializable` is kept, though PR 0 also
  fixes the optional-parameter arity check it works around.
- More deviations are added here as they are found.
