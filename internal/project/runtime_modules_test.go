package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lunar/stdlib"
)

// Importing a runtime module writes it, and what it imports, under lunar/
// in outDir; a build that no longer imports it removes them.
func TestRuntimeModuleIsWrittenOnlyWhileImported(t *testing.T) {
	root := tree(t, map[string]string{
		"scripts/lunar.config.json": `{"outDir": "../build"}`,
		"scripts/main.lunar":        "import * as json from \"lunar/json\"\nprint(json.version)\n",
	})
	scripts, out := filepath.Join(root, "scripts"), filepath.Join(root, "build")
	build(t, scripts)
	for _, f := range []string{"main.lua", "lunar/json.lua", "lunar/_core.lua"} {
		readFile(t, filepath.Join(out, f))
	}
	if got := readFile(t, filepath.Join(out, "main.lua")); !strings.Contains(got, `require("lunar.json")`) {
		t.Errorf("main.lua:\n%s", got)
	}

	os.WriteFile(filepath.Join(scripts, "main.lunar"), []byte("print(1)\n"), 0o644)
	build(t, scripts)
	for _, f := range []string{"lunar/json.lua", "lunar/_core.lua"} {
		if _, err := os.Stat(filepath.Join(out, f)); err == nil {
			t.Errorf("%s is still there once nothing imports it", f)
		}
	}
}

// A host module is checked but not written: the engine supplies it. What it
// imports (lunar/_core) is still written, as a native lunar.json takes its
// null from there.
func TestHostModuleIsNotWritten(t *testing.T) {
	root := tree(t, map[string]string{
		"scripts/lunar.config.json": `{"outDir": "../build", "hostModules": ["lunar/json"]}`,
		"scripts/main.lunar":        "import * as json from \"lunar/json\"\nprint(json.version)\n",
	})
	build(t, filepath.Join(root, "scripts"))
	out := filepath.Join(root, "build")
	if _, err := os.Stat(filepath.Join(out, "lunar", "json.lua")); err == nil {
		t.Error("lunar/json.lua written for a host module")
	}
	readFile(t, filepath.Join(out, "lunar", "_core.lua"))

	// The flag does the same, and an unknown name is refused.
	root2 := tree(t, map[string]string{"lunar.config.json": `{"outDir": "../b", "hostModules": ["lunar/xml"]}`, "a.lunar": "print(1)\n"})
	if _, diags := Open(Options{Dir: root2}); !diags.HasErrors() || !strings.Contains(diags[0].Message, "'lunar/xml' is not one of Lunar's built-in modules") {
		t.Errorf("unknown host module: %v", messagesOf(diags))
	}
}

// An unknown built-in module names the ones there are.
func TestUnknownRuntimeModuleListsTheModules(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"main.lunar":        "import * as xml from \"lunar/xml\"\nprint(xml)\n",
	})
	_, diags := open(t, Options{Dir: root}).Check()
	want := "Cannot find module 'lunar/xml'; Lunar's built-in modules are " + strings.Join(stdlib.Modules, ", ")
	if len(diags) == 0 || !strings.Contains(diags[0].Message, want) {
		t.Errorf("got %v", messagesOf(diags))
	}
}

// rootDir/lunar/ is where the runtime modules go, so no file of the
// project's may be there.
func TestLunarFolderUnderRootIsReserved(t *testing.T) {
	for _, file := range []string{"lunar/util.lunar", "lunar/util.lua", "lunar/api.d.lunar"} {
		root := tree(t, map[string]string{"lunar.config.json": `{"outDir": "../build"}`, "main.lunar": "print(1)\n", file: "print(2)\n"})
		_, diags := Open(Options{Dir: root})
		if !diags.HasErrors() || diags[0].Code != "config" || !strings.Contains(diags[0].Message, "the folder 'lunar/' under rootDir is reserved for Lunar's built-in modules") {
			t.Errorf("%s: %v", file, messagesOf(diags))
		}
	}
}

// A data file is loaded with no libraries, so it cannot require a runtime
// module either.
func TestDataFileCannotImportRuntimeModule(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build", "dataFiles": ["data/*.lunar"]}`,
		"data/level.lunar":  "import * as json from \"lunar/json\"\nreturn { v = json.version }\n",
	})
	_, diags := open(t, Options{Dir: root}).Check()
	found := false
	for _, d := range diags {
		if d.Code == "data-file" {
			found = true
		}
	}
	if !found {
		t.Errorf("want a data-file error, got %v", messagesOf(diags))
	}
}

// Every runtime module checks with no diagnostics, for each target.
func TestRuntimeModulesCheckClean(t *testing.T) {
	var imports strings.Builder
	for i, name := range stdlib.Modules {
		imports.WriteString("import * as m" + string(rune('a'+i)) + " from \"" + name + "\"\n")
	}
	for _, target := range []string{"lua53", "lua54"} {
		root := tree(t, map[string]string{
			"lunar.config.json": `{"outDir": "../build", "target": "` + target + `"}`,
			"main.lunar":        imports.String(),
		})
		prog, diags := open(t, Options{Dir: root}).Check()
		if len(diags) > 0 {
			t.Errorf("%s: %v", target, messagesOf(diags))
		}
		for _, name := range stdlib.Modules {
			if !prog.Has(stdlib.Prefix + name + ".lunar") {
				t.Errorf("%s: %s not loaded", target, name)
			}
		}
	}
}
