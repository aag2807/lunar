package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A class a module returns is a type in a module that requires it
// (docs/specs/required-class.md). These tests pin the spec's twelve.

const thingModule = "class Thing\n    size: number = 1\nend\n\nreturn Thing\n"

// checkTree checks files (a lunar.config.json is added) and returns the
// diagnostics' messages.
func checkTree(t *testing.T, files map[string]string) []string {
	t.Helper()
	if _, ok := files["lunar.config.json"]; !ok {
		files["lunar.config.json"] = `{"outDir": "../build"}`
	}
	_, diags := open(t, Options{Dir: tree(t, files)}).Check()
	return messagesOf(diags)
}

func wantClean(t *testing.T, files map[string]string) {
	t.Helper()
	if got := checkTree(t, files); len(got) > 0 {
		t.Fatalf("unexpected diagnostics: %v", got)
	}
}

// wantErrors checks that the diagnostics are exactly one per fragment,
// each containing its fragment, in order.
func wantErrors(t *testing.T, files map[string]string, fragments ...string) {
	t.Helper()
	got := checkTree(t, files)
	if len(got) != len(fragments) {
		t.Fatalf("got %d diagnostics %v, want %d (%v)", len(got), got, len(fragments), fragments)
	}
	for i, f := range fragments {
		if !strings.Contains(got[i], f) {
			t.Errorf("diagnostic %d: %q, want it to mention %q", i, got[i], f)
		}
	}
}

// 1. A required class types a class field, a constructor parameter, a
// method parameter and a method return.
func TestRequiredClassTypesClassMembers(t *testing.T) {
	wantClean(t, map[string]string{
		"data/thing.lunar": thingModule,
		"main.lunar": `local Thing = require("data.thing")

class Holder
    held: Thing? = nil
    constructor(t: Thing)
        self.held = t
    end
    take(t: Thing): number
        return t.size
    end
    give(): Thing?
        return self.held
    end
    look(): number
        local x: Thing? = nil
        return 0
    end
end

return Holder
`,
	})
}

// 2. The required class is checked: a string is not a Thing, and Thing has
// no field 'nonsense'. The spec's repro reports exactly these two.
func TestRequiredClassIsChecked(t *testing.T) {
	wantErrors(t, map[string]string{
		"data/thing.lunar": thingModule,
		"main.lunar": `local Thing = require("data.thing")

local function grow(t: Thing): number
    return t.size + t.nonsense
end

local n = grow("not a thing")

class Holder
    held: Thing? = nil
    constructor(t: Thing)
    end
    take(t: Thing): number
        return 0
    end
    give(): Thing?
        return nil
    end
    look(): number
        local x: Thing? = nil
        return 0
    end
end

return Holder
`,
	}, "nonsense", "'\"not a thing\"' to parameter of type 'Thing'")
}

// 3. The local's name need not be the class's.
func TestRequiredClassUnderAnotherName(t *testing.T) {
	files := func(extra string) map[string]string {
		return map[string]string{
			"data/thing.lunar": thingModule,
			"main.lunar":       "local W = require(\"data.thing\")\n\nlocal function take(t: W): number\n    return t.size\nend\n\nlocal n = take(W()) + W.new().size\n" + extra,
		}
	}
	wantClean(t, files(""))
	wantErrors(t, files("local m = take(\"x\")\n"), "Thing")
}

// 4. Every place a type is written: a hoisted function's signature, an
// interface field, a type alias, extends, generic arguments.
func TestRequiredClassInEveryTypePosition(t *testing.T) {
	files := func(extra string) map[string]string {
		return map[string]string{
			"data/thing.lunar": thingModule,
			"main.lunar": `local W = require("data.thing")

function measure(t: W): W
    return t
end

interface Shelf
    top: W
end

type Pile = W[]

class Big extends W
    weight: number = 2
end

local list: W[] = { W() }
local named: Record<string, W> = { a = W() }
local pile: Pile = list
local shelf: Shelf = { top = Big() }
local s: number = measure(shelf.top).size + named.a.size
` + extra,
		}
	}
	wantClean(t, files(""))
	wantErrors(t, files("local bad: W[] = { \"a\" }\n"), "of type 'Thing[]'")
}

// 5. Still 'any', with no new diagnostic: a plain .lua module, a name no
// module has, a non-literal argument, a module with no top-level return.
func TestRequireThatIsNotAClassStaysAny(t *testing.T) {
	wantClean(t, map[string]string{
		"lib.lua":          "return { x = 1 }\n",
		"data/noret.lunar": "local x = 1\n",
		"main.lunar": `local L = require("lib")
local N = require("nope")
local name = "data.noret"
local D = require(name)
local R = require("data.noret")

local function f(a: L, b: N, c: D, d: R): number
    return a.x + b.x + c.x + d.x
end

print(f(1, 2, 3, 4))
`,
	})
}

// A require the file defines itself is not Lua's: it stays as typed.
func TestOwnRequireIsNotTyped(t *testing.T) {
	wantClean(t, map[string]string{
		"data/thing.lunar": thingModule,
		"main.lunar": `local function require(name: string): any
    return name
end
local Thing = require("data.thing")
local function f(t: Thing): number
    return t.anything
end
print(f(1))
`,
	})
}

// 6. A module that returns a table or a function types the local by that
// value, and the local is not a class type.
func TestRequiredValueIsTyped(t *testing.T) {
	wantErrors(t, map[string]string{
		"data/tbl.lunar": "return { size = 1 }\n",
		"data/fn.lunar":  "return function(n: number): number\n    return n\nend\n",
		"main.lunar": `local T = require("data.tbl")
local f = require("data.fn")
local s: string = T.size
local m = f("x")

class Holder
    held: T? = nil
end
`,
	}, "to variable 's' of type 'string'", "parameter of type 'number'", "Unknown type 'T'")
}

// 7. A module that requires one checked after it still gets the type.
func TestRequiredModuleIsCheckedFirst(t *testing.T) {
	wantErrors(t, map[string]string{
		"a.lunar":             "local Thing = require(\"zz.thing\")\n\nclass Holder\n    held: Thing? = nil\n    size(): number\n        return self.held.size + self.held.mass\n    end\nend\n\nreturn Holder\n",
		"zz/thing/init.lunar": thingModule,
	}, "mass")
}

// 8. Top-level requires that form a cycle are an import cycle, as Lua
// cannot load them either; inside functions they are not.
func TestRequireCycle(t *testing.T) {
	wantErrors(t, map[string]string{
		"a.lunar": "local B = require(\"b\")\nreturn {}\n",
		"b.lunar": "local A = require(\"a\")\nreturn {}\n",
	}, "Import cycle")
	wantClean(t, map[string]string{
		"a.lunar": "local function load()\n    return require(\"b\")\nend\nreturn { load = load }\n",
		"b.lunar": "local function load()\n    return require(\"a\")\nend\nreturn { load = load }\n",
	})
}

// 9. The Lua written does not change: these are the files 2.2.0 wrote.
func TestRequiredClassOutputUnchanged(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build", "target": "lua54"}`,
		"data/thing.lunar": `class Thing
    size: number = 1
    static count: number = 0

    grow(by: number): number
        self.size = self.size + by
        return self.size
    end
end

return Thing
`,
		"main.lunar": `local Thing = require("data.thing")

local function grow(t: Thing): number
    return t:grow(2) + t.size
end

local made = Thing.new()
local n = grow(made) + Thing.count

class Holder
    look(): number
        local x: Thing = Thing.new()
        return x.size
    end
end

return Holder
`,
	})
	prog := checkClean(t, open(t, Options{Dir: root}))
	outs, diags := prog.Emit()
	if len(diags) > 0 {
		t.Fatal(messagesOf(diags))
	}
	want := map[string]string{
		"main.lua": `local Holder

local Thing = require("data.thing")

local function grow(t)
    return t:grow(2) + t.size
end

local made = Thing.new()

local n = grow(made) + Thing.count

Holder = {}
Holder.__index = Holder

function Holder.__init(self)
end
function Holder.new(...)
    local self = setmetatable({}, Holder)
    Holder.__init(self, ...)
    return self
end

function Holder:look()
    local x = Thing.new()
    return x.size
end


return Holder
`,
		"data/thing.lua": `local Thing

Thing = {}
Thing.__index = Thing

function Thing.__init(self)
    self.size = 1
end
function Thing.new(...)
    local self = setmetatable({}, Thing)
    Thing.__init(self, ...)
    return self
end

Thing.count = 0

function Thing:grow(by)
    self.size = self.size + by
    return self.size
end


return Thing
`,
	}
	for rel, text := range want {
		if got := string(outputNamed(t, outs, rel)); got != text {
			t.Errorf("%s changed:\n%s", rel, got)
		}
	}
}

// A required class is called as any class is: W() constructs, written
// W.new(), and a method called with '.' gets its receiver, written ':'.
// 2.2.0 wrote both as they stood, and both failed at run time (the class
// has no __call; the method got 2 as self).
func TestRequiredClassCallsAsAnyClass(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"data/thing.lunar":  "class Thing\n    size: number = 1\n\n    grow(by: number): number\n        self.size = self.size + by\n        return self.size\n    end\nend\n\nreturn Thing\n",
		"main.lunar":        "local W = require(\"data.thing\")\nlocal made = W()\nprint(made.grow(2))\n",
	})
	outs, diags := checkClean(t, open(t, Options{Dir: root})).Emit()
	if len(diags) > 0 {
		t.Fatal(messagesOf(diags))
	}
	got := string(outputNamed(t, outs, "main.lua"))
	for _, want := range []string{"local made = W.new()", "print(made:grow(2))"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

// 10. Editing the required class checks the module that requires it again.
func TestRequiredClassEditRechecks(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"data/thing.lunar":  thingModule,
		"main.lunar":        "local Thing = require(\"data.thing\")\n\nlocal function grow(t: Thing): number\n    return t.size\nend\n\nreturn grow\n",
	})
	at := filepath.Join(root, "data", "thing.lunar")
	first, diags := open(t, Options{Dir: root}).CheckReusing(nil)
	if len(diags) > 0 {
		t.Fatal(messagesOf(diags))
	}
	overlay := map[string]string{at: strings.Replace(thingModule, "size", "bulk", 1)}
	second, diags := open(t, Options{Dir: root, Overlay: overlay}).CheckReusing(first)
	_, full := open(t, Options{Dir: root, Overlay: overlay}).Check()
	sameDiagnostics(t, "after renaming the field", messagesOf(diags), messagesOf(full))
	if len(diags) != 1 || !strings.Contains(diags[0].Message, "'size'") {
		t.Errorf("after renaming size: %v", messagesOf(diags))
	}
	if moduleNamed(t, second, "main.lunar").Index == moduleNamed(t, first, "main.lunar").Index {
		t.Error("main.lunar was not checked again after the class it requires changed")
	}
}

// A module created after a check, under a name a require already gave,
// checks the module that requires it again.
func TestRequiredModuleCreatedLaterRechecks(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"main.lunar":        "local function grow()\n    local Thing = require(\"data.thing\")\n    return Thing.nonsense\nend\n\nlocal Top = require(\"data.top\")\nlocal n = Top.nonsense\n\nreturn grow\n",
	})
	first, diags := open(t, Options{Dir: root}).CheckReusing(nil)
	if len(diags) > 0 {
		t.Fatal(messagesOf(diags))
	}
	for _, rel := range []string{"data/thing.lunar", "data/top.lunar"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(thingModule), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, diags = open(t, Options{Dir: root}).CheckReusing(first)
	_, full := open(t, Options{Dir: root}).Check()
	sameDiagnostics(t, "after creating the modules", messagesOf(diags), messagesOf(full))
	if len(diags) == 0 || !strings.Contains(messagesOf(diags)[len(diags)-1], "main.lunar:7:") {
		t.Errorf("want Top.nonsense reported, got %v", messagesOf(diags))
	}
}

// 11. Definition on the type reaches the class in its module.
func TestRequiredClassTypeResolvesToItsDefinition(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"data/thing.lunar":  thingModule,
		"main.lunar":        "local Thing = require(\"data.thing\")\n\nclass Holder\n    take(t: Thing): number\n        return t.size\n    end\nend\n\nreturn Holder\n",
	})
	prog := checkClean(t, open(t, Options{Dir: root}))
	main := moduleNamed(t, prog, "main.lunar")
	occ, ok := main.Index.At(main.Path, strings.Index(main.Source, "Thing):"))
	if !ok {
		t.Fatal("nothing indexed at the type")
	}
	if !strings.HasSuffix(occ.Sym.Decl.File, filepath.Join("data", "thing.lunar")) || occ.Sym.Decl.Line != 1 {
		t.Errorf("Thing resolves to %s:%d", occ.Sym.Decl.File, occ.Sym.Decl.Line)
	}
}

// 12. Phosphor's shape: a data class module, required by a class script
// whose method takes one.
func TestRequiredDataClassInAScript(t *testing.T) {
	wantErrors(t, map[string]string{
		"data/weapon_data.lunar": "class WeaponData\n    damage: number = 1\n    name: string = \"pistol\"\nend\n\nreturn WeaponData\n",
		"scripts/firearms.lunar": `local WeaponData = require("data.weapon_data")

class Firearms
    grip(w: WeaponData): number
        return w.damage + #w.name + w.recoil
    end
end

return Firearms
`,
	}, "recoil")
}
