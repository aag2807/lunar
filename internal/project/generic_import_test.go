package project

import "testing"

// A generic interface from another module, named through the module or
// through an alias of it, takes its type arguments, and a call infers its
// parameter from them.
func TestImportedGenericInterface(t *testing.T) {
	root := tree(t, map[string]string{
		"lunar.config.json": `{"outDir": "../build"}`,
		"core.lunar":        "export interface Box<T>\n    readonly k: string\n    readonly v?: T\nend\n",
		"main.lunar": "import * as core from \"./core\"\n" +
			"export type Box<T> = core.Box<T>\n" +
			"export function direct<T>(b: core.Box<T>): T\n    return b.v as any\nend\n" +
			"export function aliased<T>(b: Box<T>): T\n    return b.v as any\nend\n" +
			"local x: core.Box<number> = { k = \"n\", v = 1 }\n" +
			"local y: Box<number> = { k = \"n\", v = 1 }\n" +
			"local a: number = direct(x)\nlocal b: number = aliased(y)\nprint(a, b)\n",
	})
	if _, diags := open(t, Options{Dir: root}).Check(); len(diags) > 0 {
		t.Errorf("%v", messagesOf(diags))
	}
}
