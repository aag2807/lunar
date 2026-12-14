# Lunar: a required class is a type

Dec 13, 2026 · Alvaro Guzman. Saved as written (tables restored), from the
issue found building Phosphor; implemented in 2.3.0. Where the code differs
from it, the difference is recorded at the end.

## The problem

A class a module returns and another module requires is not a type in the
module that requires it. In a class's members its name is an error;
everywhere else it is silently any, so nothing typed by it is checked.
Found in Lunar 2.2.0 (059492b), building Phosphor's firearms.lunar (Phosphor
open issue 86).

Two files reproduce it, in a project whose rootDir is their folder:

```
-- data/thing.lunar
class Thing
    size: number = 1
end

return Thing
```

```
-- main.lunar
local Thing = require("data.thing")

local function grow(t: Thing): number
    return t.size + t.nonsense   -- no error: t is any
end

local n = grow("not a thing")    -- no error either

class Holder
    held: Thing? = nil           -- Unknown type 'Thing'
    constructor(t: Thing)        -- Unknown type 'Thing'
    end
    take(t: Thing): number       -- Unknown type 'Thing'
        return 0
    end
    give(): Thing?               -- Unknown type 'Thing'
        return nil
    end
    look(): number
        local x: Thing? = nil    -- no error: any
        return 0
    end
end

return Holder
```

| Where Thing is written | Today |
|---|---|
| a class field's type | Unknown type 'Thing' |
| a constructor or method parameter | Unknown type 'Thing' |
| a method's return type | Unknown type 'Thing' |
| a local function's parameter, a local's annotation (top level or in a method body) | compiles, as any |

Two things cause it, both in the checker:

1. `require` is typed any. The project links modules only through import
   statements (internal/project/check.go, the loop in load() over
   `*ast.ImportStatement`), and a require call gets no type from the module
   it names. A name bound to any then passes as a type name, because
   resolveTypeExpression (internal/types/check.go) falls back to c.env and
   takes whatever type the name's value has. That is why the local function
   compiles and checks nothing.
2. The local is bound too late for class members. Checker.Check runs:
   imports bound; pass 0 predeclareTypeNames; pass 1 registerTypeDefinition,
   which resolves every class member's type; pass 2 hoistFunctionSignatures;
   pass 3 the statements. `local Thing = require(...)` is a plain variable
   declaration, bound in pass 3, after pass 1 has already failed to find
   Thing. A method body is checked in pass 3, after the local, so a local
   annotation inside one finds the name (as any).

## Why import is not the way out

Lunar's `import { Thing } from "data/thing"` already works in class members,
because imports are bound before pass 1. It needs the module to export
`class Thing`, and a module that exports cannot also return
(checkModuleShape): it compiles to `return { Thing = Thing }`.

Phosphor needs the module itself to be the class. data.load
(engine/assets/data_assets.cpp) calls require on the module a data file
names and refuses the file unless the result is the class the script passed
("not the class given"), and the script system loads a script's class the
same way. So require of a module that returns a class has to become a
typed, first-class way to name a class.

## What should happen

A require of a project module has that module's type, and a top-level local
holding a required class names that class as a type everywhere in the file,
as an imported class does. The generated Lua does not change.

1. **A require is typed by what the module returns.** `require("<literal>")`,
   where the literal is the require name of a .lunar module under rootDir
   (`data.thing` for data/thing.lunar, `ai` for ai/init.lunar), has the type
   of that module's top-level return value. A module that returns its class
   gives the class. Anything else stays any, with no new diagnostic: a plain
   .lua module, a name no module has, a non-literal argument, a module with
   no top-level return.
2. **A top-level required class is a type name from the top of the file.**
   For a top-level `local X = require("<literal>")` (one name, one call,
   `<const>` allowed) whose module returns a class, X is bound before pass
   0, beside the imports. It can then be written as a type anywhere in the
   file: class fields, constructor and method parameters and returns,
   hoisted function signatures, interfaces, type aliases, `extends X`,
   generic arguments.
3. **As a type, the name means an instance.** X in a type position is an
   instance of the required class, exactly as a class declared in the file
   is; as a value it is still the class (`X.new()`, `X.size` on statics).
   The local's name need not match the class's: `local W =
   require("data.weapon_data")` makes W name WeaponData.
4. **Checking follows requires.** The project checks a required module
   before a module that requires it at the top level, as it does for
   imports, so the type is known. A cycle of top-level requires is reported
   with the existing import-cycle code, since Lua cannot load it either;
   requires inside functions make no ordering edge and are never a cycle.
5. **The any hole closes.** With 1 to 3 in place, `grow("not a thing")` in
   the repro is an error and `t.nonsense` is an error. Code that compiled
   because a required class was any may now report real type errors: that
   is the point, and the changelog says so.
6. **Editors follow.** Hover, go to definition, find references and rename
   on X in a type position reach the class in its module, as they do for an
   imported name.
7. **Nothing else moves.** The Lua written is byte for byte what 2.2.0
   writes; .d.lunar declarations, import and export behave as now.

Out of scope: a name bound to a non-class value (`local n = 5`, then
`f(x: n)`) passing as a type through the c.env fallback. It is the same
fallback that hides this bug, and an error for it ("'n' is a value, not a
type") would be the natural follow-up.

## Where in Lunar's code

The change mirrors how imports already work, one layer at a time. Line
numbers are at 059492b; the shapes are suggestions, the behaviour above is
the requirement.

| Where | What it does today | What it needs |
|---|---|---|
| internal/project/check.go, load() (about line 179) | links a module to the modules its import statements name, and sets each module's RequireName | the same for top-level `local X = require("lit")`: look the literal up in the require-name map built just above (byName), keep it on the module beside imports |
| topoSort (about line 380) | orders modules by imports, reports import-cycle | the require edges too, so a required module is checked first |
| the checking loop (about line 204) | SetImportResolver hands each import a ModuleInfo of the target's exports | a matching require resolver, handing the target's return |
| checkModule (line 294) | stores Exports, Symbols, Index after checking | also the module's return type and symbol, from the checker's chunkReturns (one value, or several of the same class; otherwise any) |
| ModuleInfo (internal/types/check.go, line 408) | Path, Exports, Symbols, Broken | a Returns type and its symbol |
| Checker.Check (line 567) | binds imports, then passes 0 to 3 | binds top-level required classes right after the imports, before pass 0: the local's name as the class's value in env and as the class in a map resolveTypeExpression reads, with a symbol that points at the class for editors |
| resolveTypeExpression (line 1746) | tries classes, interfaces, enums, typeAliases, then env | finds a required class by the local's name before the env fallback, and records the reference |
| typing a call to require | any | a call with a string literal is typed by the resolver, so pass 3's `local X = require(...)` gives X the same type that was bound early, with no redeclaration error; a require inside a function body gets the type too (requirement 1) |

A broken target (it does not parse) gives any, as a broken import's names
do (Broken). The incremental path (reusable, about line 283) has to treat a
changed required module as it treats a changed import, or an edit in
data/thing.lunar would leave main.lunar's cached check stale.

## Tests to write

Together they pin the seven requirements. All but 5 and 9 fail on 2.2.0;
those two pass today and must keep passing. Project-level ones go beside
internal/project/project_test.go, checker-level ones beside
internal/types/export_import_test.go.

1. A required class types a class field, a constructor parameter, a method
   parameter and a method return, with no error (the repro's Holder).
2. Passing a string where the required class is wanted is an error, and so
   is reading a field the class lacks (`grow("not a thing")`, `t.nonsense`).
3. The local's name may differ from the class's: `local W =
   require("data.thing")`, then `take(t: W)` takes a Thing.
4. A required class works in a hoisted function's signature, an interface
   field, a type alias, extends, and a generic argument (`W[]`,
   `Record<string, W>`).
5. Still any, with no new diagnostic: require of a plain .lua module, of a
   name no module has, with a non-literal argument, and of a module with no
   top-level return.
6. A required module that returns a table or a function types the local by
   its value, and the local is not a class type.
7. Ordering: a module that requires another listed after it in the project
   still gets the type.
8. A cycle of top-level requires is an import-cycle error; the same requires
   inside function bodies are not an error.
9. The Lua written for the repro is byte for byte 2.2.0's.
10. Incremental: editing the required module's class (a field renamed)
    re-checks the requiring module and reports the use of the old name.
11. Editor: definition on Thing in `take(t: Thing)` goes to class Thing in
    data/thing.lunar, and a rename there renames the type uses.
12. Phosphor's shape: a data class module ending `return WeaponData`,
    required by a class script whose method takes `w: WeaponData`, compiles
    and checks the method's field reads.

## Done when, and what Phosphor does after

Done when the twelve tests pass, the repro reports exactly two errors, the
read of `t.nonsense` and the string passed to grow and none in Holder, and
Lunar's own suite is green. Released as 2.3.0, a minor version, with a
changelog line saying that a required class is now a checked type and that
code which leaned on its being any may now report errors.

Then, on Phosphor's side, in volume 8's first chapter:

- scripts/get_lunar.sh and .ps1 pin the 2.3.0 commit.
- The night's scripts are rebuilt, and any real type errors the stricter
  check finds are fixed and noted in the chapter.
- lantern_place and flame can go back to being Firearms methods, and the
  hands' grips can take a WeaponData again.
- Open issue 86 is struck with the commit that pinned 2.3.0.

## Deviations, as built

- **A required class is called as any class is.** The checker writes a
  class called like a function (`Thing()`) as `Thing.new()`, and an
  instance method called with `.` (`t.grow(2)`) with `:`, for every class
  it knows (README: "`Enemy.new(3)` and `Enemy(3)` both construct", and the
  `:`/`.` rule). 2.2.0 did not know a required class, so it wrote both as
  they stood, and both failed at run time: the class has no `__call`, and
  the method got `2` as `self`. Now they work. These are the only changes
  to the Lua written, and only for code that crashed before
  (`TestRequiredClassCallsAsAnyClass`); everything else is byte for byte
  (`TestRequiredClassOutputUnchanged`). For the same reason the explicit
  receiver form `t.grow(t, 2)` is refused, as for any Lunar class
  ("expects at most 1 arguments"): write `t:grow(2)`.
- **Under another name, still the class.** The checker tells the class from
  an instance by the name on the left of `.` (`Thing.new` against
  `t.size`); a local holding a required class under another name counts
  too, so `W.new()` and `W.count` reach the class.
- **Editors, when the names differ.** Named like its class (`local Thing =
  require("data.thing")`), the local is the class to an editor, as an
  imported name is: definition goes to the class, and renaming the class
  renames the local and its uses. Under another name (`local W = ...`), W
  is a definition of its own, so renaming the class cannot turn `W` into
  a name that no longer exists; hover on W still shows the class.
- **A file with its own `require`** (a local, a function or an assignment
  named require at its top level) takes nothing from its require calls,
  as they are not Lua's.
- **Only the type is bound early.** Before pass 0 the local's name becomes
  a type name; its value is bound where the local is declared, as in Lua,
  typed by the same require.
- **Requires inside functions** are typed when the module they name has been
  checked already (it is required at the top level of this file or one
  checked before it); otherwise they stay any, as they make no ordering
  edge.
- A table a module returns is typed as its literal is in that module, so
  the checker's existing narrowness for nested array literals (`{ list =
  { 1, 2 } }` holds `(1 | 2)[]`) now shows up in the requiring module too.
