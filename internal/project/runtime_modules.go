package project

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"lunar/internal/diag"
	"lunar/internal/version"
	"lunar/stdlib"
)

// Runtime modules are the modules Lunar ships as code: a script imports
// "lunar/json", which is <stdlib>/lunar/json.lunar, embedded in the binary.
// They are modules like any other once loaded: checked, and emitted (to
// lunar/json.lua) when something imports them, unless the host supplies
// them (hostModules). See docs/design/runtime-modules.md.

// versionMark in a runtime module's source is replaced by the version of
// the lunar that compiles it (json.version).
const versionMark = "@LUNAR_VERSION@"

// isRuntime says whether path is a runtime module's virtual path.
func isRuntime(path string) bool {
	return strings.HasPrefix(path, stdlib.Prefix+"lunar/")
}

// resolveRuntime resolves an import naming a runtime module: "lunar/json"
// from anywhere, and "./_core" from a runtime module. ok is false when spec
// is neither, and the import is a script's own.
func resolveRuntime(from, spec string) (target string, ok bool, err error) {
	relative := strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../")
	if relative && isRuntime(from) {
		name := path.Join(path.Dir(strings.TrimPrefix(from, stdlib.Prefix)), strings.TrimSuffix(spec, ".lunar"))
		if stdlib.HasRuntime(name) {
			return stdlib.Prefix + name + ".lunar", true, nil
		}
		return "", true, fmt.Errorf("Cannot find module '%s'", spec)
	}
	if !strings.HasPrefix(spec, "lunar/") {
		return "", false, nil
	}
	name := strings.TrimSuffix(spec, ".lunar")
	if stdlib.IsModule(name) {
		return stdlib.Prefix + name + ".lunar", true, nil
	}
	return "", true, fmt.Errorf("Cannot find module '%s'; Lunar's built-in modules are %s", spec, strings.Join(stdlib.Modules, ", "))
}

// readRuntime returns a runtime module's source.
func readRuntime(path string) (string, error) {
	data, err := stdlib.ReadFile(strings.TrimPrefix(path, stdlib.Prefix))
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(data), versionMark, version.Version), nil
}

// checkHostModules refuses a hostModules name that is not a runtime module.
func checkHostModules(names []string) diag.List {
	for _, name := range names {
		if !stdlib.IsModule(name) {
			return configError("hostModules: '%s' is not one of Lunar's built-in modules (%s)", name, strings.Join(stdlib.Modules, ", "))
		}
	}
	return nil
}

// reservedFolder refuses a script, Lua file or declaration under
// rootDir/lunar/: that folder is where the runtime modules are written, and
// its require names are theirs.
func (p *Project) reservedFolder(files ...[]string) diag.List {
	for _, list := range files {
		for _, f := range list {
			if rel, err := filepath.Rel(p.Root, f); err == nil && strings.HasPrefix(filepath.ToSlash(rel), "lunar/") {
				return diag.List{{File: f, Line: 1, Column: 1, EndLine: 1, EndColumn: 1, Severity: diag.Error, Code: "config",
					Message: "the folder 'lunar/' under rootDir is reserved for Lunar's built-in modules; rename it"}}
			}
		}
	}
	return nil
}
