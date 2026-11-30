package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each schema compile error is at its field (the class, for a generic
// one; the decorator, for its options), with the code type, and a
// @transient function field is not one.
func TestSchemaErrorsAreAtTheField(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "tests", "regress", "refuse", "schema_errors.lunar"))
	if err != nil {
		t.Fatal(err)
	}
	root := tree(t, map[string]string{"lunar.config.json": `{"outDir": "../build"}`, "main.lunar": string(src)})
	_, diags := open(t, Options{Dir: root}).Check()
	lines := strings.Split(string(src), "\n")
	lineOf := func(prefix string) int {
		for i, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), prefix) {
				return i + 1
			}
		}
		t.Fatalf("no line %q", prefix)
		return 0
	}
	want := map[string]int{
		"'onHit'": lineOf("onHit:"), "'pick'": lineOf("pick:"), "'holes'": lineOf("holes:"),
		"'byIndex'": lineOf("byIndex:"), "'plain'": lineOf("plain:"),
		"'Node' holds itself": lineOf("next?:"), "'Box' is generic": lineOf("class Box"),
		"@serializable takes": lineOf("@serializable({ version = v })"),
	}
	for key, line := range want {
		found := false
		for _, d := range diags {
			if strings.Contains(d.Message, key) {
				found = true
				if d.Line != line || d.Code != "type" {
					t.Errorf("%s: at %d (%s), want line %d (type)", key, d.Line, d.Code, line)
				}
			}
		}
		if !found {
			t.Errorf("no error for %s in %v", key, messagesOf(diags))
		}
	}
	callback := lineOf("callback:")
	for _, d := range diags {
		if d.Line == callback {
			t.Errorf("a @transient function field is refused: %s", d.Message)
		}
	}
}
