package testutil

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Lua is an interpreter to run tests under, and the target it runs.
type Lua struct {
	Path    string
	Version string // "5.3", "5.4"
	Target  string // "lua53", "lua54"
}

// Interpreters returns the Lua binaries to run under: LUNAR_LUA_BINS
// (space-separated) when set, otherwise whichever of lua5.4 and lua5.3 are
// on PATH. With none the test skips, unless LUNAR_REQUIRE_LUA=1, which CI
// sets so that a missing interpreter fails instead of passing.
func Interpreters(t *testing.T) []Lua {
	t.Helper()
	names := strings.Fields(os.Getenv("LUNAR_LUA_BINS"))
	if len(names) == 0 {
		names = []string{"lua5.4", "lua5.3"}
	}
	var found []Lua
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			if os.Getenv("LUNAR_LUA_BINS") != "" {
				t.Fatalf("LUNAR_LUA_BINS names %q, which is not on PATH", name)
			}
			continue
		}
		out, err := exec.Command(path, "-e", "io.write(_VERSION)").Output()
		if err != nil {
			t.Fatalf("asking %s for its version: %v", path, err)
		}
		v := strings.TrimPrefix(string(out), "Lua ")
		found = append(found, Lua{Path: path, Version: v, Target: "lua" + strings.ReplaceAll(v, ".", "")})
	}
	if len(found) == 0 {
		if os.Getenv("LUNAR_REQUIRE_LUA") == "1" {
			t.Fatal("LUNAR_REQUIRE_LUA=1 but no Lua interpreter was found")
		}
		t.Skip("no Lua interpreter on PATH (set LUNAR_REQUIRE_LUA=1 to make this a failure)")
	}
	return found
}

// Run runs a Lua file under lua with path (a folder) first on
// package.path, and arguments after it, returning stdout, stderr and the
// error, if any.
func (lua Lua) Run(path, file string, args ...string) (string, string, error) {
	cmdArgs := append([]string{"-e", "package.path = " + quote(path+"/?.lua;"+path+"/?/init.lua;") + " .. package.path", file}, args...)
	cmd := exec.Command(lua.Path, cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// quote is s as a Lua long-bracket-free string literal.
func quote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
