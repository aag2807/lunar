// Package stdlib holds the declaration files for Lua's standard library,
// and the runtime modules Lunar ships as code (lunar/json, lunar/schema).
// Both are compiled into the lunar binary, so the type checker knows print,
// string, table and the rest wherever lunar is installed, and a script can
// import lunar/json without a copy of it.
package stdlib

import (
	"embed"
	"strings"
)

// Files holds every *.d.lunar in this directory.
//
//go:embed *.d.lunar
var Files embed.FS

// Core lists the declarations every script sees, whatever its target.
var Core = []string{
	"lua.d.lunar",
	"table.d.lunar",
	"string.d.lunar",
	"math.d.lunar",
	"utf8.d.lunar",
	"os.d.lunar",
	"io.d.lunar",
	"coroutine.d.lunar",
	"debug.d.lunar",
	"package.d.lunar",
}

// ForTarget lists the extra declarations for one Lua version.
func ForTarget(target string) []string {
	if target == "lua54" {
		return []string{"lua54.d.lunar"}
	}
	return []string{"lua53.d.lunar"}
}

// Runtime holds the runtime modules: runtime/lunar/json.lunar and the
// rest, compiled into a project's output when a script imports them.
//
//go:embed all:runtime
var Runtime embed.FS

// Prefix starts the virtual path of every bundled file in diagnostics:
// <stdlib>/lua.d.lunar, <stdlib>/lunar/json.lunar.
const Prefix = "<stdlib>/"

// Modules are the runtime modules a script may import, by the name it
// imports them with. lunar/_core is shared by them and not imported by
// scripts.
var Modules = []string{"lunar/json", "lunar/schema"}

// IsModule says whether name is a runtime module a script may import.
func IsModule(name string) bool {
	for _, m := range Modules {
		if m == name {
			return true
		}
	}
	return false
}

// HasRuntime says whether name (lunar/json, lunar/_core) is a bundled
// runtime module, public or not.
func HasRuntime(name string) bool {
	_, err := Runtime.ReadFile("runtime/" + name + ".lunar")
	return err == nil
}

// ReadFile reads a bundled file by its name under <stdlib>/: a declaration
// file (lua.d.lunar) or a runtime module (lunar/json.lunar).
func ReadFile(name string) ([]byte, error) {
	if strings.HasPrefix(name, "lunar/") {
		return Runtime.ReadFile("runtime/" + name)
	}
	return Files.ReadFile(name)
}
