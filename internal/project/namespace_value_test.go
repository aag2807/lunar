package project

import "testing"

// A module imported as a namespace is a table at run time, so it fits
// where any value does: print(json), local m: any = json.
func TestNamespaceImportIsAValue(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"util.lunar":        "export function f(): number\n    return 1\nend\n",
		"main.lunar":        "import * as util from \"./util\"\nprint(util)\nlocal m: any = util\nlocal t: table<string, any> = util\nprint(m, t)\n",
	})
	if _, diags := open(t, Options{Dir: root}).Check(); len(diags) > 0 {
		t.Errorf("%v", messagesOf(diags))
	}
}
