package lsp

import (
	"os"
	"strings"
	"testing"
)

// lunar/json's members complete, hover and help with their signatures, and
// go to definition opens its bundled source.
func TestRuntimeModuleInTheEditor(t *testing.T) {
	text := "import * as json from \"lunar/json\"\nlocal v = json.decode(\"[1]\")\nlocal s = json.\n"
	labels := completeAt(t, text, "local s = json.")
	if !has(labels, "decode", "encode", "tryDecode", "null", "isNull", "events") {
		t.Errorf("completion on json.: %v", labels)
	}

	text = "import * as json from \"lunar/json\"\nlocal v = json.decode(\"[1]\")\nprint(v)\n"
	root := writeTree(t, map[string]string{"lunar.config.json": `{"outDir": "../out"}`, "main.lunar": text})
	c := newClientAt(t, root)
	c.open("main.lunar")
	c.change("main.lunar", text)
	if d, _ := c.diagnosticsFor("main.lunar"); len(d) != 0 {
		t.Errorf("diagnostics: %v", d)
	}
	h := decode[Hover](t, c.request("textDocument/hover", c.pos("main.lunar", "decode", 1)))
	if !strings.Contains(h.Contents.Value, "decode(text: string, opts?: DecodeOptions)") {
		t.Errorf("hover on json.decode: %q", h.Contents.Value)
	}
	loc := decode[Location](t, c.request("textDocument/definition", c.pos("main.lunar", "decode", 1)))
	if !strings.HasSuffix(loc.URI, "lunar/json.lunar") {
		t.Fatalf("definition of json.decode: %+v", loc)
	}
	data, err := os.ReadFile(uriToPath(loc.URI))
	if err != nil || !strings.Contains(string(data), "export function decode(") {
		t.Errorf("the bundled source is not at %s: %v", loc.URI, err)
	}
}

// schemaOf<SaveGame>() is a Schema<SaveGame>: hover says so, on the call
// and on what holds it.
func TestHoverShowsSchemaOfType(t *testing.T) {
	text := "import { schemaOf } from \"lunar/schema\"\ninterface SaveGame\n    map: string\nend\nlocal s = schemaOf<SaveGame>()\nprint(s)\n"
	root := writeTree(t, map[string]string{"lunar.config.json": `{"outDir": "../out"}`, "main.lunar": text})
	c := newClientAt(t, root)
	c.open("main.lunar")
	c.change("main.lunar", text)
	if d, _ := c.diagnosticsFor("main.lunar"); len(d) != 0 {
		t.Fatalf("diagnostics: %v", d)
	}
	for _, word := range []string{"s = schemaOf", "schemaOf<SaveGame>"} {
		h := decode[Hover](t, c.request("textDocument/hover", c.pos("main.lunar", word, 1)))
		if !strings.Contains(h.Contents.Value, "Schema<SaveGame>") {
			t.Errorf("hover on %q: %q", word, h.Contents.Value)
		}
	}
}
