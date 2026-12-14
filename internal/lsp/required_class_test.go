package lsp

import (
	"strings"
	"testing"
)

// A class a module returns, named as a type in a module that requires it,
// reaches the class: definition goes there, and renaming the class renames
// the local and every use of it, types included.
func TestRequiredClassDefinitionAndRename(t *testing.T) {
	thing := "class Thing\n    size: number = 1\nend\n\nreturn Thing\n"
	main := "local Thing = require(\"data.thing\")\n\nclass Holder\n    take(t: Thing): number\n        return t.size\n    end\n    make(): Thing\n        return Thing.new()\n    end\nend\n\nreturn Holder\n"
	root := writeTree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../out"}`,
		"data/thing.lunar":  thing,
		"main.lunar":        main,
	})
	c := newClientAt(t, root)
	c.open("main.lunar")
	if diags, _ := c.diagnosticsFor("main.lunar"); len(diags) > 0 {
		t.Fatalf("diagnostics: %+v", diags)
	}

	loc := decode[Location](t, c.request("textDocument/definition", c.pos("main.lunar", "Thing):", 1)))
	if loc.URI != c.uri("data/thing.lunar") || loc.Range.Start.Line != 0 {
		t.Errorf("definition of the type: %+v", loc)
	}

	h := decode[Hover](t, c.request("textDocument/hover", c.pos("main.lunar", "Thing):", 1)))
	if !strings.Contains(h.Contents.Value, "class Thing") {
		t.Errorf("hover on the type: %q", h.Contents.Value)
	}

	edit := decode[WorkspaceEdit](t, c.request("textDocument/rename", map[string]any{
		"textDocument": map[string]any{"uri": c.uri("main.lunar")}, "position": at(t, main, "Thing):", 1, 0), "newName": "Item"}))
	// main.lunar: the local, take's parameter type, make's return type,
	// Thing.new; data/thing.lunar: the class and its return.
	if n := len(edit.Changes[c.uri("main.lunar")]); n != 4 {
		t.Errorf("main.lunar edits: %d, want 4: %+v", n, edit.Changes[c.uri("main.lunar")])
	}
	if n := len(edit.Changes[c.uri("data/thing.lunar")]); n != 2 {
		t.Errorf("data/thing.lunar edits: %d, want 2: %+v", n, edit.Changes[c.uri("data/thing.lunar")])
	}
	for _, e := range edit.Changes[c.uri("main.lunar")] {
		if e.NewText != "Item" || strings.TrimSpace(e.NewText) == "" {
			t.Errorf("edit %+v", e)
		}
	}
}
