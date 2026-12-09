package playground

import (
	"strings"
	"testing"
)

func TestCompileGeneratesLuaWithoutTouchingDisk(t *testing.T) {
	var s Session
	res := s.Compile("local n: number = 1 + 2\nprint(n)\n", Options{Target: "lua54"})
	if !res.OK {
		t.Fatalf("not ok: %+v", res.Diagnostics)
	}
	if !strings.Contains(res.Lua, "local n = 1 + 2") {
		t.Errorf("lua = %q", res.Lua)
	}
	if strings.Contains(res.Lua, "sourceMappingURL") {
		t.Errorf("source-map comment left in: %q", res.Lua)
	}
	if res.Target != "lua54" || res.Version == "" {
		t.Errorf("target %q version %q", res.Target, res.Version)
	}
	if len(res.LineMap) == 0 || res.LineMap[0] != 1 {
		t.Errorf("line map = %v", res.LineMap)
	}
}

func TestTypeErrorIsPositionedAndNothingIsGenerated(t *testing.T) {
	var s Session
	res := s.Compile("local ok = true\nlocal n: number = \"x\"\n", Options{})
	if res.OK || res.Lua != "" {
		t.Fatalf("expected an error, got ok=%v lua=%q", res.OK, res.Lua)
	}
	if len(res.Diagnostics) == 0 {
		t.Fatal("no diagnostics")
	}
	d := res.Diagnostics[0]
	if d.File != "main.lunar" || d.Line != 2 || d.Severity != "error" || d.Message == "" {
		t.Errorf("diagnostic = %+v", d)
	}
}

func TestSyntaxErrorIsReported(t *testing.T) {
	var s Session
	res := s.Compile("local function f(\n", Options{})
	if res.OK || len(res.Diagnostics) == 0 {
		t.Fatalf("expected a syntax error, got %+v", res)
	}
}

func TestHostDeclarationsAreSeen(t *testing.T) {
	var s Session
	decls := "declare namespace dom\n    function query(sel: string): any\nend\n"
	ok := s.Compile("local el = dom.query(\"#app\")\n", Options{Declarations: decls})
	if !ok.OK {
		t.Fatalf("with declarations: %+v", ok.Diagnostics)
	}
	bad := s.Compile("local el = dom.query(42)\n", Options{Declarations: decls})
	if bad.OK {
		t.Fatal("dom.query(42) should not check")
	}
}

func TestUTF16ColumnsAfterNonASCII(t *testing.T) {
	// "é" is two bytes but one UTF-16 unit; "😀" four bytes, two units.
	text := "ok\né😀x\n"
	if got := utf16Column(text, 2, 7); got != 4 {
		t.Errorf("utf16Column = %d, want 4", got)
	}
	x := strings.Index(text, "x")
	if got := utf16Offset(text, x); got != 6 {
		t.Errorf("utf16Offset = %d, want 6", got)
	}
	if got := byteOffset(text, 6); got != x {
		t.Errorf("byteOffset = %d, want %d", got, x)
	}
	var s Session
	src := "local s = \"é😀\"\nlocal n: number = s\n"
	res := s.Compile(src, Options{})
	if len(res.Diagnostics) == 0 || res.Diagnostics[0].Line != 2 {
		t.Fatalf("diagnostics = %+v", res.Diagnostics)
	}
}

func TestRuntimeModuleComesBackAsModule(t *testing.T) {
	var s Session
	res := s.Compile("import * as json from \"lunar/json\"\nprint(json.encode({ a = 1 }))\n", Options{Target: "lua54"})
	if !res.OK {
		t.Fatalf("not ok: %+v", res.Diagnostics)
	}
	if _, ok := res.Modules["lunar/json.lua"]; !ok {
		t.Errorf("modules = %v", keys(res.Modules))
	}
	host := s.Compile("import * as json from \"lunar/json\"\nprint(json.encode({ a = 1 }))\n", Options{HostModules: []string{"lunar/json"}})
	if _, ok := host.Modules["lunar/json.lua"]; ok || !host.OK {
		t.Errorf("host module returned anyway, or failed: %+v", host.Diagnostics)
	}
}

func TestBadTargetIsADiagnostic(t *testing.T) {
	var s Session
	res := s.Compile("print(1)\n", Options{Target: "lua51"})
	if res.OK || len(res.Diagnostics) == 0 || !strings.Contains(res.Diagnostics[0].Message, "lua51") {
		t.Fatalf("got %+v", res)
	}
}

func TestHoverDescribesLocalAndMember(t *testing.T) {
	var s Session
	src := "class Cart\n    total(): number\n        return 1\n    end\nend\nlocal cart: Cart = Cart()\nlocal t = cart.total()\n"
	s.Compile(src, Options{})
	h, ok := s.Hover(src, strings.LastIndex(src, "total")+1)
	if !ok || !strings.Contains(h.Text, "total") || !strings.Contains(h.Text, "number") {
		t.Fatalf("hover = %+v, %v", h, ok)
	}
	if src[h.Start:h.End] != "total" {
		t.Errorf("range covers %q", src[h.Start:h.End])
	}
}

func TestCompleteMembersWhileTyping(t *testing.T) {
	var s Session
	base := "class Cart\n    total(): number\n        return 1\n    end\n    add(p: number): void\n    end\nend\nlocal cart: Cart = Cart()\n"
	s.Compile(base, Options{})
	typing := base + "cart."
	items := s.Complete(typing, len(typing))
	labels := map[string]bool{}
	for _, it := range items {
		labels[it.Label] = true
	}
	if !labels["total"] || !labels["add"] {
		t.Fatalf("completions = %+v", items)
	}
	scope := s.Complete(base+"ca", len(base)+2)
	found := false
	for _, it := range scope {
		if it.Label == "cart" {
			found = true
		}
	}
	if !found {
		t.Errorf("scope completions = %+v", scope)
	}
}

func TestCompleteInsideStringOffersNothing(t *testing.T) {
	var s Session
	src := "local s = \"ca"
	if items := s.Complete(src, len(src)); len(items) != 0 {
		t.Errorf("got %+v", items)
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestModulesAreImportableButNotCompiled(t *testing.T) {
	var s Session
	opts := Options{Modules: map[string]string{
		"h.lunar": "export function h(tag: string): string\n    return tag\nend\n",
	}}
	res := s.Compile("import { h } from \"h\"\nlocal x: string = h(\"div\")\n", opts)
	if !res.OK {
		t.Fatalf("not ok: %+v", res.Diagnostics)
	}
	if !strings.Contains(res.Lua, "require(\"h\")") || len(res.Modules) != 0 {
		t.Errorf("lua %q modules %v", res.Lua, keys(res.Modules))
	}
	bad := s.Compile("import { h } from \"h\"\nlocal x: number = h(\"div\")\n", opts)
	if bad.OK {
		t.Error("a type error through an imported module was missed")
	}
}

func TestHoverIgnoresAnOlderText(t *testing.T) {
	var s Session
	orig := "local total: number = 1\nprint(total)\n"
	s.Compile(orig, Options{})
	edited := "x x\n" + orig // does not parse
	if h, ok := s.Hover(edited, strings.LastIndex(edited, "total")+1); ok {
		t.Errorf("hover on a text that does not parse answered %+v", h)
	}
	if _, ok := s.Hover(orig, strings.LastIndex(orig, "total")+1); !ok {
		t.Error("hover on the checked text failed")
	}
}

func TestColumnsAfterCarriageReturnOnlyLines(t *testing.T) {
	if got := utf16Column("a\ré😀x", 2, 7); got != 4 {
		t.Errorf("lone CR: %d, want 4", got)
	}
	if got := utf16Column("a\r\né😀x", 2, 7); got != 4 {
		t.Errorf("CRLF: %d, want 4", got)
	}
}

func TestModuleMayNotReplaceTheScript(t *testing.T) {
	var s Session
	for _, name := range []string{"main", "main.lunar", "host.d.lunar", "x.d.lunar", "../escape"} {
		res := s.Compile("print(1)\n", Options{Modules: map[string]string{name: "local x = 1\n"}})
		if res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[0].Code != "usage" {
			t.Errorf("module %q accepted: %+v", name, res.Diagnostics)
		}
	}
}

func TestCompleteOnAFreshSessionSeesGlobals(t *testing.T) {
	var s Session
	found := false
	for _, it := range s.Complete("", 0) {
		if it.Label == "print" {
			found = true
		}
	}
	if !found {
		t.Error("print not offered on a fresh session")
	}
}

func TestTemplatePositionAfterLoneCR(t *testing.T) {
	var s Session
	res := s.Compile("local n = 1\rlocal s = `a\rb ${m}`\r", Options{})
	if len(res.Diagnostics) == 0 {
		t.Fatal("no diagnostics")
	}
	if d := res.Diagnostics[0]; d.Line != 3 || d.Column != 5 {
		t.Errorf("at %d:%d, want 3:5", d.Line, d.Column)
	}
}

func TestTemplatePositionsAfterEscapes(t *testing.T) {
	cases := []struct {
		src       string
		line, col int
	}{
		{"local s = `a\\rb ${m}`\n", 1, 19},
		{"local s = `a\\nb ${m}`\n", 1, 19},
		{"local s = `\\t${m}`\n", 1, 16},
		{"local s = `a\r\nb ${m}`\r\n", 2, 5},
		{"local s = `\\` ${m}`\n", 1, 17},
	}
	for _, c := range cases {
		var s Session
		res := s.Compile(c.src, Options{})
		if len(res.Diagnostics) == 0 {
			t.Errorf("%q: no diagnostics", c.src)
			continue
		}
		if d := res.Diagnostics[0]; d.Line != c.line || d.Column != c.col {
			t.Errorf("%q: at %d:%d, want %d:%d (%s)", c.src, d.Line, d.Column, c.line, c.col, d.Message)
		}
	}
}

func TestEscapesInsideATemplateExpression(t *testing.T) {
	var s Session
	res := s.Compile("local s = `${\"a\\nb\"}!`\nprint(s)\n", Options{})
	if !res.OK {
		t.Fatalf("rejected: %+v", res.Diagnostics)
	}
	if !strings.Contains(res.Lua, `"a\nb"`) {
		t.Errorf("escape lost:\n%s", res.Lua)
	}
}

func TestModuleNamedHostAndUsageTarget(t *testing.T) {
	var s Session
	res := s.Compile("import { x } from \"host\"\nprint(x)\n", Options{Target: "lua54", Modules: map[string]string{"host": "export const x = 1\n"}})
	if !res.OK {
		t.Errorf("module 'host' refused: %+v", res.Diagnostics)
	}
	bad := s.Compile("print(1)\n", Options{Target: "lua54", Modules: map[string]string{"main": "x"}})
	if bad.Target != "lua54" {
		t.Errorf("usage error target %q", bad.Target)
	}
}

func TestTemplateEdgeCases(t *testing.T) {
	compiles := []string{
		"print(`${\"\\`\"}`)\n",                   // escaped backtick in an expression string
		"print(`${\"a\\$b\"}`)\n",                 // escaped dollar in an expression string
		"local s = `${\"a\\\r\nb\"}`\nprint(s)\n", // backslash-CRLF continuation inside ${}
		"local s = `${ `a}b` }`\nprint(s)\n",      // a brace in a nested template's text
		"local x = 1\nprint(`\\${x} ${x}`)\n",     // \${ stays text
	}
	for _, src := range compiles {
		var s Session
		if res := s.Compile(src, Options{}); !res.OK {
			t.Errorf("%q rejected: %+v", src, res.Diagnostics)
		}
	}
	// \${x} is text: the Lua keeps "${x}" and interpolates the second only
	var s Session
	res := s.Compile("local x = 1\nprint(`\\${x} ${x}`)\n", Options{})
	if !strings.Contains(res.Lua, "${x} ") {
		t.Errorf("\\${ interpolated:\n%s", res.Lua)
	}
	// a string broken by a line break inside ${} is an error, not a crash
	for _, src := range []string{"local s = `${\"a\n}`\n", "local s = `${'a\n}`\n"} {
		var s Session
		if res := s.Compile(src, Options{}); res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[0].Code == "internal" {
			t.Errorf("%q: %+v", src, res.Diagnostics)
		}
	}
	// positions after a \${ that is text
	res = s.Compile("print(`\\${name} ${m}`)\n", Options{})
	if len(res.Diagnostics) == 0 || res.Diagnostics[0].Column != 19 {
		t.Errorf("after \\${: %+v", res.Diagnostics)
	}
}

func TestSignatureWhileTypingACall(t *testing.T) {
	var s Session
	base := "class Cart\n    add(price: number, label: string): void\n    end\nend\nlocal cart: Cart = Cart()\nfunction pair(a: number, b: string): string\n    return b\nend\n"
	s.Compile(base, Options{})
	cases := []struct {
		typing, label, param string
		active               int
	}{
		{base + "pair(", "pair(", "a: number", 0},
		{base + "pair(1, ", "pair(", "b: string", 1},
		{base + "cart:add(2, ", "cart:add(", "label: string", 1},
		{base + "pair(1, \"x, y", "pair(", "b: string", 1},
	}
	for _, tc := range cases {
		sig, ok := s.Signature(tc.typing, len(tc.typing))
		if !ok || !strings.Contains(sig.Label, tc.label) || sig.Active != tc.active || len(sig.Params) <= sig.Active || sig.Params[sig.Active] != tc.param {
			t.Errorf("%q: signature = %+v, %v; want %q active %d (%s)", tc.typing[len(base):], sig, ok, tc.label, tc.active, tc.param)
			continue
		}
		if !strings.Contains(sig.Label, sig.Params[sig.Active]) {
			t.Errorf("%q: label %q does not contain its parameter %q", tc.typing[len(base):], sig.Label, sig.Params[sig.Active])
		}
	}
	if sig, ok := s.Signature(base+"local x = 1", len(base)+11); ok {
		t.Errorf("outside a call: %+v", sig)
	}
	// astral characters before the call: offsets are UTF-16
	emoji := base + "local e = \"😀\"\npair(1, "
	if sig, ok := s.Signature(emoji, utf16Len(emoji)); !ok || sig.Active != 1 {
		t.Errorf("after an emoji: %+v, %v", sig, ok)
	}
}
