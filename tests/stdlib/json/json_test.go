// Package jsontest runs lunar/json under every Lua interpreter: the Lua
// tests in unit/, the JSONTestSuite corpus, a differential test against Go's
// encoding/json, and the host contract.
package jsontest

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"lunar/internal/diag"
	"lunar/internal/project"
	"lunar/internal/testutil"
)

var (
	runtimeOnce = map[string]*sync.Once{"lua53": {}, "lua54": {}}
	runtimeDirs = map[string]string{}
	runtimeErr  = map[string]string{}
)

// runtimeDir compiles the runtime modules for a target, once, into a
// folder holding lunar/json.lua and the rest, and returns it.
func runtimeDir(t *testing.T, target string) string {
	t.Helper()
	runtimeOnce[target].Do(func() {
		dir, err := os.MkdirTemp("", "lunar-json-"+target)
		if err != nil {
			runtimeErr[target] = err.Error()
			return
		}
		src := filepath.Join(dir, "src")
		os.MkdirAll(src, 0o755)
		os.WriteFile(filepath.Join(src, "lunar.config.json"), []byte(`{"outDir": "../out", "target": "`+target+`"}`), 0o644)
		os.WriteFile(filepath.Join(src, "main.lunar"), []byte("import * as json from \"lunar/json\"\nimport * as schema from \"lunar/schema\"\nprint(json.version, schema.registry)\n"), 0o644)
		p, diags := project.Open(project.Options{Dir: src})
		if diags.HasErrors() {
			runtimeErr[target] = describe(diags)
			return
		}
		if _, diags := project.Build(p); diags.HasErrors() {
			runtimeErr[target] = describe(diags)
			return
		}
		runtimeDirs[target] = filepath.Join(dir, "out")
	})
	if msg := runtimeErr[target]; msg != "" {
		t.Fatalf("compiling the runtime modules for %s: %s", target, msg)
	}
	return runtimeDirs[target]
}

// The Lua tests in unit/ assert on lunar/json's behaviour; each runs under
// every interpreter, against the modules compiled for its target.
func TestUnit(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("unit", "*.lua"))
	if len(files) == 0 {
		t.Fatal("no Lua tests in unit/")
	}
	for _, lua := range testutil.Interpreters(t) {
		dir := runtimeDir(t, lua.Target)
		for _, file := range files {
			t.Run(lua.Version+"/"+filepath.Base(file), func(t *testing.T) {
				out, errOut, err := lua.Run(dir, file)
				if err != nil || errOut != "" {
					t.Errorf("%v\n%s%s", err, out, errOut)
				}
			})
		}
	}
}

func describe(diags diag.List) string {
	out := ""
	for _, d := range diags {
		out += fmt.Sprintf("\n%s:%d:%d: %s", d.File, d.Line, d.Column, d.Message)
	}
	return out
}

// contract.lua, the contract a host's own lunar.json must meet, passes
// against Lunar's.
func TestHostContract(t *testing.T) {
	for _, lua := range testutil.Interpreters(t) {
		out, errOut, err := lua.Run(runtimeDir(t, lua.Target), "contract.lua", "lunar.json")
		if err != nil || errOut != "" || out != "contract ok\n" {
			t.Errorf("%s: %v %s%s", lua.Version, err, out, errOut)
		}
	}
}
