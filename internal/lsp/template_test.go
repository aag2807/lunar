package lsp

import (
	"strings"
	"testing"
)

// A name used inside ${...} is an occurrence in the file, at its place.
func TestRenameInsideATemplate(t *testing.T) {
	c := newClient(t)
	c.open("main.lunar")
	text := "local name = \"ada\"\nprint(`hi ${name}`)\n"
	c.change("main.lunar", text)
	c.diagnosticsFor("main.lunar")
	edit := decode[WorkspaceEdit](t, c.request("textDocument/rename", map[string]any{
		"textDocument": map[string]any{"uri": c.uri("main.lunar")}, "position": at(t, text, "name", 1, 0), "newName": "who"}))
	for uri := range edit.Changes {
		if !strings.HasPrefix(uri, "file:///") {
			t.Errorf("edit for %q", uri)
		}
	}
	edits := edit.Changes[c.uri("main.lunar")]
	if len(edits) != 2 || edits[1].Range.Start.Line != 1 || edits[1].Range.Start.Character != 12 {
		t.Errorf("edits %+v", edits)
	}
}

// Escapes before ${...} take two characters in the file and one in the
// string: the rename lands on the name, not beside it.
func TestRenameInsideATemplateAfterEscapes(t *testing.T) {
	for _, esc := range []string{`\t`, `\r`, `\n`, "\\`"} {
		c := newClient(t)
		c.open("main.lunar")
		text := "local name = \"ada\"\nprint(`" + esc + "${name}`)\n"
		c.change("main.lunar", text)
		c.diagnosticsFor("main.lunar")
		edit := decode[WorkspaceEdit](t, c.request("textDocument/rename", map[string]any{
			"textDocument": map[string]any{"uri": c.uri("main.lunar")}, "position": at(t, text, "name", 1, 0), "newName": "who"}))
		edits := edit.Changes[c.uri("main.lunar")]
		if len(edits) != 2 || edits[1].Range.Start.Line != 1 || edits[1].Range.Start.Character != 11 || edits[1].Range.End.Character != 15 {
			t.Errorf("%s: edits %+v", esc, edits)
		}
	}
}

// A \${ is text, so it is not an occurrence; the real ${name} after it is.
func TestRenameAfterEscapedInterpolation(t *testing.T) {
	c := newClient(t)
	c.open("main.lunar")
	text := "local name = \"ada\"\nprint(`\\${name} ${name}`)\n"
	c.change("main.lunar", text)
	c.diagnosticsFor("main.lunar")
	edit := decode[WorkspaceEdit](t, c.request("textDocument/rename", map[string]any{
		"textDocument": map[string]any{"uri": c.uri("main.lunar")}, "position": at(t, text, "name", 1, 0), "newName": "who"}))
	edits := edit.Changes[c.uri("main.lunar")]
	if len(edits) != 2 || edits[1].Range.Start.Line != 1 || edits[1].Range.Start.Character != 18 {
		t.Errorf("edits %+v", edits)
	}
}
