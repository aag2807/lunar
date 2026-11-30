package examples

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"lunar/internal/version"
	"lunar/stdlib"
)

// The Lua each runtime module compiles to, per target, is kept as a
// snapshot, so a code generator change that touches their hot loops shows
// in review. The version is written as its mark, so a release changes no
// snapshot. Update with -update.
func TestRuntimeModulesGolden(t *testing.T) {
	var imports strings.Builder
	for i, name := range stdlib.Modules {
		imports.WriteString("import * as m" + string(rune('a'+i)) + " from \"" + name + "\"\n")
	}
	for _, target := range []string{"lua53", "lua54"} {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		os.MkdirAll(src, 0o755)
		os.WriteFile(filepath.Join(src, "lunar.config.json"), []byte(`{"outDir": "../out", "target": "`+target+`"}`), 0o644)
		os.WriteFile(filepath.Join(src, "main.lunar"), []byte(imports.String()), 0o644)
		cmd := exec.Command(compilerBin, "build")
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", target, err, out)
		}
		lunarOut := filepath.Join(dir, "out", "lunar")
		files, _ := filepath.Glob(filepath.Join(lunarOut, "*.lua"))
		if len(files) < len(stdlib.Modules)+1 {
			t.Fatalf("%s: runtime outputs %v", target, files)
		}
		for _, file := range files {
			got := strings.ReplaceAll(readFile(t, file), `"`+version.Version+`"`, `"@LUNAR_VERSION@"`)
			golden := filepath.Join("testdata", "golden", "runtime", target, filepath.Base(file)+".golden")
			if *update {
				os.MkdirAll(filepath.Dir(golden), 0o755)
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("no snapshot for %s (run with -update): %v", golden, err)
			}
			if string(want) != got {
				t.Errorf("the Lua of %s for %s differs from %s (run with -update if intended)", filepath.Base(file), target, golden)
			}
		}
	}
}

// Compiling one file writes the runtime modules it imports beside its
// output, where require finds them, and says so.
func TestSingleFileWritesRuntimeModulesBeside(t *testing.T) {
	interps := interpreters(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "game.lunar"), []byte("import * as json from \"lunar/json\"\nprint(json.version)\n"), 0o644)
	output := filepath.Join(dir, "out", "game.lua")
	cmd := exec.Command(compilerBin, "game.lunar", "-o", output)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "beside it lunar/_core.lua, lunar/json.lua") {
		t.Fatalf("%v: %s", err, out)
	}
	for _, lua := range interps {
		got, gotErr := runLua(t, lua.path, filepath.Dir(output), output)
		if gotErr != "" || strings.TrimSpace(got) != version.Version {
			t.Errorf("%s: %q %s", lua.path, got, gotErr)
		}
	}
}
