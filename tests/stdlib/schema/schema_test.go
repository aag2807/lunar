// Package schematest compiles the typed-save programs here (each file, or
// each folder as a project) and runs them under every Lua interpreter.
package schematest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lunar/internal/project"
	"lunar/internal/testutil"
)

func TestTypedSaves(t *testing.T) {
	entries, _ := os.ReadDir(".")
	var programs []string
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".lunar") {
			programs = append(programs, e.Name())
		}
	}
	if len(programs) == 0 {
		t.Fatal("no programs")
	}
	for _, lua := range testutil.Interpreters(t) {
		for _, prog := range programs {
			t.Run(lua.Version+"/"+prog, func(t *testing.T) {
				dir := t.TempDir()
				src := filepath.Join(dir, "src")
				os.MkdirAll(src, 0o755)
				if info, _ := os.Stat(prog); info.IsDir() {
					files, _ := filepath.Glob(filepath.Join(prog, "*.lunar"))
					for _, f := range files {
						data, _ := os.ReadFile(f)
						os.WriteFile(filepath.Join(src, filepath.Base(f)), data, 0o644)
					}
				} else {
					data, _ := os.ReadFile(prog)
					os.WriteFile(filepath.Join(src, "main.lunar"), data, 0o644)
				}
				os.WriteFile(filepath.Join(src, "lunar.config.json"), []byte(`{"outDir": "../out", "target": "`+lua.Target+`"}`), 0o644)
				p, diags := project.Open(project.Options{Dir: src})
				if !diags.HasErrors() {
					_, diags = project.Build(p)
				}
				if diags.HasErrors() {
					var msgs []string
					for _, d := range diags {
						msgs = append(msgs, fmt.Sprintf("%s:%d:%d: %s", filepath.Base(d.File), d.Line, d.Column, d.Message))
					}
					t.Fatalf("compile:\n%s", strings.Join(msgs, "\n"))
				}
				out := filepath.Join(dir, "out")
				stdout, stderr, err := lua.Run(out, filepath.Join(out, "main.lua"))
				if err != nil || stderr != "" {
					t.Errorf("%v\n%s%s", err, stdout, stderr)
				}
			})
		}
	}
}
