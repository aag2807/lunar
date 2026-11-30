package jsontest

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"lunar/internal/testutil"
)

var update = flag.Bool("update", false, "rewrite i_decisions.txt from the current results")

// corpus returns a folder of a corpus submodule under external/, or skips
// when it is not checked out (unless LUNAR_REQUIRE_CORPORA=1, as in CI).
func corpus(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(append([]string{"..", "..", "..", "external"}, parts...)...)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) == 0 {
		if os.Getenv("LUNAR_REQUIRE_CORPORA") == "1" {
			t.Fatalf("%s is missing: git submodule update --init", dir)
		}
		t.Skipf("%s is not checked out (git submodule update --init)", dir)
	}
	return dir
}

// JSONTestSuite: every y_ file decodes, every n_ file is refused with a
// lunar error, every i_ file finishes in under a second either way, its
// outcome recorded in i_decisions.txt. Nothing crashes.
func TestJSONTestSuite(t *testing.T) {
	dir := corpus(t, "JSONTestSuite", "test_parsing")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	list := filepath.Join(t.TempDir(), "list.txt")
	os.WriteFile(list, []byte(strings.Join(files, "\n")+"\n"), 0o644)

	for _, lua := range testutil.Interpreters(t) {
		out, errOut, err := lua.Run(runtimeDir(t, lua.Target), filepath.Join("lib", "conformance.lua"), list)
		if err != nil || errOut != "" {
			t.Fatalf("%s: %v %s", lua.Version, err, errOut)
		}
		var decisions []string
		seen := 0
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			fields := strings.Split(line, "\t")
			if len(fields) != 3 {
				t.Fatalf("%s: bad line %q", lua.Version, line)
			}
			name, result := fields[0], fields[1]
			secs, _ := strconv.ParseFloat(fields[2], 64)
			seen++
			switch {
			case strings.HasPrefix(result, "crash:"):
				t.Errorf("%s: %s crashed: %s", lua.Version, name, result)
			case secs >= 1:
				t.Errorf("%s: %s took %.2fs", lua.Version, name, secs)
			case strings.HasPrefix(name, "y_") && result != "ok":
				t.Errorf("%s: %s must decode, got %s", lua.Version, name, result)
			case strings.HasPrefix(name, "n_") && !strings.HasPrefix(result, "error:"):
				t.Errorf("%s: %s must be refused, got %s", lua.Version, name, result)
			case strings.HasPrefix(name, "i_"):
				decisions = append(decisions, name+"\t"+result)
			}
			if name == "n_structure_100000_opening_arrays.json" && result != "error:depth-limit" {
				t.Errorf("%s: the 100,000-deep file gave %s, want error:depth-limit", lua.Version, result)
			}
		}
		if seen != len(files) {
			t.Fatalf("%s: %d results for %d files", lua.Version, seen, len(files))
		}
		sort.Strings(decisions)
		got := strings.Join(decisions, "\n") + "\n"
		if *update {
			os.WriteFile("i_decisions.txt", []byte(got), 0o644)
			continue
		}
		want, err := os.ReadFile("i_decisions.txt")
		if err != nil {
			t.Fatalf("no i_decisions.txt (run with -update): %v", err)
		}
		if string(want) != got {
			t.Errorf("%s: the i_ outcomes changed (run with -update if intended)\n--- want\n%s--- got\n%s", lua.Version, want, got)
		}
	}
}
