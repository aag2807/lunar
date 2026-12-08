package project

import (
	"strings"
	"testing"
)

// A virtual project reads only its overlay: imports between overlay files
// resolve, overlay declarations are seen, and nothing on disk is.
func TestVirtualProjectReadsOnlyTheOverlay(t *testing.T) {
	root := "/virtual"
	overlay := map[string]string{
		root + "/main.lunar":    "import { double } from \"./util\"\nlocal n: number = double(host())\n",
		root + "/util.lunar":    "export function double(x: number): number\n    return x * 2\nend\n",
		root + "/host.d.lunar":  "declare function host(): number\n",
		"/elsewhere/skip.lunar": "this is not lunar",
	}
	p, diags := Open(Options{Dir: root, Files: []string{root + "/main.lunar"}, Overlay: overlay, Virtual: true, Target: "lua54"})
	if diags.HasErrors() {
		t.Fatalf("open: %v", diags)
	}
	if len(p.DeclFiles) != 1 || len(p.Sources) != 1 {
		t.Fatalf("decls %v sources %v", p.DeclFiles, p.Sources)
	}
	prog, diags := p.Check()
	if diags.HasErrors() {
		t.Fatalf("check: %v", diags)
	}
	outs, diags := prog.Emit()
	if diags.HasErrors() {
		t.Fatalf("emit: %v", diags)
	}
	var main string
	for _, o := range outs {
		if o.Rel == "main.lua" {
			main = string(o.Content)
		}
	}
	if !strings.Contains(main, "require(\"util\")") {
		t.Errorf("main.lua = %q", main)
	}
}

func TestVirtualProjectMissingImportIsAnError(t *testing.T) {
	root := "/virtual"
	overlay := map[string]string{root + "/main.lunar": "import { x } from \"./nope\"\n"}
	p, diags := Open(Options{Dir: root, Files: []string{root + "/main.lunar"}, Overlay: overlay, Virtual: true})
	if diags.HasErrors() {
		t.Fatalf("open: %v", diags)
	}
	if _, diags := p.Check(); !diags.HasErrors() {
		t.Fatal("expected a missing-module error")
	}
}

func TestVirtualProjectRejectsRelativeRootAndUnknownFile(t *testing.T) {
	if _, diags := Open(Options{Dir: "relative", Overlay: map[string]string{}, Virtual: true}); !diags.HasErrors() {
		t.Error("relative Dir accepted")
	}
	if _, diags := Open(Options{Dir: "/v", Files: []string{"/v/missing.lunar"}, Overlay: map[string]string{}, Virtual: true}); !diags.HasErrors() {
		t.Error("a file not in the overlay accepted")
	}
}
