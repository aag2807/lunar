// Package playground compiles Lunar entirely in memory, for hosts with no
// file system: the WebAssembly build (cmd/lunar-wasm) behind the browser
// playground. A Session keeps the last check, so hover and completion
// answer from it without checking again.
//
// Positions cross the API the way a browser counts them: offsets and
// columns in UTF-16 code units (JavaScript string indices), lines from 1.
// Internally Lunar counts bytes; every value is converted at the boundary.
package playground

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"lunar/internal/diag"
	"lunar/internal/lsp"
	"lunar/internal/project"
	"lunar/internal/sourcemap"
	"lunar/internal/version"
)

// Root is the virtual folder the script lives in; MainFile and HostFile
// are the script and the host's declarations inside it.
const (
	Root     = "/playground"
	MainFile = Root + "/main.lunar"
	HostFile = Root + "/host.d.lunar"
)

// mainPath and hostPath are MainFile and HostFile as the project keeps
// them: clean, in the platform's own form.
var (
	mainPath = filepath.Clean(MainFile)
	hostPath = filepath.Clean(HostFile)
)

// Options says how to compile.
type Options struct {
	// Target is "lua53" (the default, as for the CLI) or "lua54".
	Target string `json:"target,omitempty"`
	// Declarations is declaration source for the globals the host
	// provides (a DOM bridge, an engine API), checked as host.d.lunar.
	Declarations string `json:"declarations,omitempty"`
	// HostModules are built-in modules (lunar/json) the host supplies:
	// checked but not returned in Modules.
	HostModules []string `json:"hostModules,omitempty"`
	// Modules are other scripts the script may import, by path relative
	// to the root ("ui/h.lunar" is imported as "ui/h"): checked when
	// imported, never compiled, since the host already runs their Lua.
	Modules map[string]string `json:"modules,omitempty"`
}

// Diagnostic is one problem, positioned in UTF-16 columns.
type Diagnostic struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"endLine"`
	EndColumn int    `json:"endColumn"`
	Severity  string `json:"severity"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

// Result is one compile.
type Result struct {
	// OK is set when there were no errors and Lua was generated.
	OK bool `json:"ok"`
	// Lua is the script's Lua, without the source-map comment.
	Lua string `json:"lua"`
	// LineMap[i] is the Lunar line (from 1) Lua line i+1 came from, or 0.
	LineMap []int `json:"lineMap"`
	// SourceMap is the v3 source map of Lua, as JSON.
	SourceMap string `json:"sourceMap"`
	// Modules are the other files the script needs at run time, by the
	// path require() finds them at: "lunar/json.lua".
	Modules map[string]string `json:"modules"`
	// Diagnostics are sorted by position.
	Diagnostics []Diagnostic `json:"diagnostics"`
	// Ms is how long the check and the code generation took.
	Ms float64 `json:"ms"`
	// Version is Lunar's version.
	Version string `json:"version"`
	// Target is the Lua version the code was generated for.
	Target string `json:"target"`
}

// Hover is a symbol's description and the UTF-16 range of its token.
type Hover struct {
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// Completion is one suggestion.
type Completion struct {
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

// Signature is the call the cursor is in: the callee's signature, its
// parameters as written in Label, and the index of the one being typed.
type Signature struct {
	Label  string   `json:"label"`
	Params []string `json:"params"`
	Active int      `json:"active"`
}

// Session compiles one script again and again, as it is edited.
type Session struct {
	prog *project.Program
	// text is what prog checked, when it parsed; failed the last text that
	// did not.
	text, failed string
	opts         Options
}

// Compile checks src and, if it has no errors, generates its Lua. The
// check is kept for Hover and Complete.
func (s *Session) Compile(src string, opts Options) Result {
	start := time.Now()
	res := Result{Modules: map[string]string{}, Diagnostics: []Diagnostic{}, LineMap: []int{}, Version: version.Version}
	target := opts.Target
	if target == "" {
		target = "lua53"
	}
	res.Target = target

	if msg := checkModules(opts.Modules); msg != "" {
		bad := InternalError("usage", msg)
		bad.Target = target
		return bad
	}
	texts := map[string]string{}
	for rel, text := range opts.Modules {
		texts[modulePath(rel)] = text
	}
	texts[mainPath], texts[hostPath] = src, opts.Declarations
	prog, diags, ok := s.check(src, opts)
	if ok {
		s.prog, s.opts, s.failed = prog, opts, ""
		s.text = ""
		for _, m := range prog.Modules {
			if m.Path == mainPath && !m.Broken {
				s.text = src
			}
		}
		if !diags.HasErrors() {
			outs, emitDiags := prog.Emit()
			diags = append(diags, emitDiags...)
			if !emitDiags.HasErrors() {
				for _, o := range outs {
					switch {
					case o.Rel == "main.lua":
						res.Lua = stripMapComment(string(o.Content))
					case o.Rel == "main.lua.map":
						res.SourceMap = string(o.Content)
					case strings.HasSuffix(o.Rel, ".lua"):
						res.Modules[o.Rel] = string(o.Content)
					}
				}
				res.LineMap = lineMap(res.SourceMap, strings.Count(res.Lua, "\n")+1)
				res.OK = true
			}
		}
	}
	diags.Sort()
	for _, d := range diags {
		res.Diagnostics = append(res.Diagnostics, convert(d, texts))
	}
	res.Ms = float64(time.Since(start).Microseconds()) / 1000
	return res
}

// check opens and checks the virtual project; ok is false when it could
// not even be opened (a bad target), with the reason in diags.
func (s *Session) check(src string, opts Options) (*project.Program, diag.List, bool) {
	sourceMap := true
	overlay := map[string]string{}
	for rel, text := range opts.Modules {
		overlay[modulePath(rel)] = text
	}
	overlay[MainFile] = src
	if strings.TrimSpace(opts.Declarations) != "" {
		overlay[HostFile] = opts.Declarations
	}
	p, diags := project.Open(project.Options{
		Dir: Root, Files: []string{MainFile}, Overlay: overlay, Virtual: true,
		Target: opts.Target, SourceMap: &sourceMap, HostModules: opts.HostModules,
	})
	if diags.HasErrors() {
		return nil, diags, false
	}
	prog, checkDiags := p.Check()
	return prog, checkDiags, true
}

// Hover describes the symbol at a UTF-16 offset of src. It answers only
// about src itself: while src does not parse there is nothing to say, as an
// older text's index would describe whatever stood at that offset before.
func (s *Session) Hover(src string, offset int) (Hover, bool) {
	s.refresh(src)
	if s.text != src {
		return Hover{}, false
	}
	info, ok := lsp.HoverAt(s.prog, mainPath, byteOffset(src, offset))
	if !ok {
		return Hover{}, false
	}
	return Hover{Text: info.Text, Start: utf16Offset(src, info.Start), End: utf16Offset(src, info.End)}, true
}

// Complete lists what may be typed at a UTF-16 offset of src.
func (s *Session) Complete(src string, offset int) []Completion {
	if s.prog == nil {
		s.refresh(src)
	}
	items := lsp.CompleteAt(s.prog, mainPath, src, byteOffset(src, offset))
	out := make([]Completion, 0, len(items))
	for _, it := range items {
		out = append(out, Completion{Label: it.Label, Kind: kindName(it.Kind), Detail: it.Detail})
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i].Kind) < rank(out[j].Kind) })
	return out
}

// Signature describes the call whose arguments hold a UTF-16 offset of src.
func (s *Session) Signature(src string, offset int) (Signature, bool) {
	if s.prog == nil {
		s.refresh(src)
	}
	info, ok := lsp.SignatureAt(s.prog, mainPath, src, byteOffset(src, offset))
	if !ok {
		return Signature{}, false
	}
	params := info.Params
	if params == nil {
		params = []string{}
	}
	return Signature{Label: info.Label, Params: params, Active: info.Active}, true
}

// refresh checks src again when it is not the text last checked, keeping
// the check if src parses, so hover answers about what is on screen. A
// text that does not parse is remembered too, so it is not checked again
// on every hover.
func (s *Session) refresh(src string) {
	if s.prog != nil && (s.text == src || s.failed == src) {
		return
	}
	if prog, _, ok := s.check(src, s.opts); ok {
		for _, m := range prog.Modules {
			if m.Path == mainPath && !m.Broken {
				s.prog, s.text = prog, src
				return
			}
		}
		if s.prog == nil {
			s.prog = prog // completion can still repair from it
		}
	}
	s.failed = src
}

// stripMapComment undoes what the project adds to Lua when it writes a
// source map, "\n--# sourceMappingURL=main.lua.map\n": the map comes back
// beside the code, and the code is then exactly what a compile without a
// map gives.
func stripMapComment(lua string) string {
	trimmed := strings.TrimSuffix(lua, "\n")
	if i := strings.LastIndexByte(trimmed, '\n'); i >= 0 && strings.HasPrefix(trimmed[i+1:], "--# sourceMappingURL=") {
		return trimmed[:i]
	}
	return lua
}

// lineMap decodes a v3 source map's mappings into, per generated line, the
// first source line it maps to (from 1), or 0.
func lineMap(mapJSON string, lines int) []int {
	out := make([]int, lines)
	var sm sourcemap.SourceMap
	if mapJSON == "" || json.Unmarshal([]byte(mapJSON), &sm) != nil {
		return out
	}
	srcLine := 0
	for gen, group := range strings.Split(sm.Mappings, ";") {
		for _, seg := range strings.Split(group, ",") {
			if seg == "" {
				continue
			}
			var fields []int
			for rest := seg; rest != ""; {
				v, n := sourcemap.DecodeVLQ(rest)
				if n <= 0 {
					break
				}
				fields = append(fields, v)
				rest = rest[n:]
			}
			if len(fields) >= 4 {
				srcLine += fields[2]
				if gen < lines && out[gen] == 0 {
					out[gen] = srcLine + 1
				}
			}
		}
	}
	return out
}

// convert positions a diagnostic in UTF-16 columns of its file's text.
func convert(d diag.Diagnostic, texts map[string]string) Diagnostic {
	text := texts[d.File]
	file := filepath.ToSlash(d.File)
	if rel, err := filepath.Rel(Root, d.File); err == nil && !strings.HasPrefix(rel, "..") {
		file = filepath.ToSlash(rel)
	}
	out := Diagnostic{File: file, Line: d.Line, Column: d.Column, EndLine: d.EndLine, EndColumn: d.EndColumn,
		Severity: d.Severity.String(), Code: d.Code, Message: d.Message}
	if text != "" {
		out.Column = utf16Column(text, d.Line, d.Column)
		out.EndColumn = utf16Column(text, d.EndLine, d.EndColumn)
	}
	if out.EndLine < out.Line || (out.EndLine == out.Line && out.EndColumn <= out.Column) {
		out.EndLine, out.EndColumn = out.Line, out.Column+1
	}
	return out
}

// utf16Column turns a 1-based byte column on a 1-based line into a 1-based
// UTF-16 column. Lines end as the lexer ends them: "\n", "\r\n" or a lone
// "\r".
func utf16Column(text string, line, col int) int {
	if line < 1 || col < 1 {
		return col
	}
	start := 0
	for l := 1; l < line; l++ {
		next := strings.IndexAny(text[start:], "\r\n")
		if next < 0 {
			return col
		}
		start += next + 1
		if text[start-1] == '\r' && start < len(text) && text[start] == '\n' {
			start++
		}
	}
	end := start + col - 1
	if end > len(text) {
		end = len(text)
	}
	return utf16Len(text[start:end]) + 1
}

// modulePath is where Options.Modules puts a script: under Root, with a
// .lunar extension.
func modulePath(rel string) string {
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	if !strings.HasSuffix(rel, ".lunar") {
		rel += ".lunar"
	}
	return filepath.Clean(Root + "/" + rel)
}

// checkModules says what is wrong with Options.Modules' paths, or "": a
// module may not leave the root, be a declaration file, or take the place
// of the script or the host's declarations.
func checkModules(modules map[string]string) string {
	names := make([]string, 0, len(modules))
	for rel := range modules {
		names = append(names, rel)
	}
	sort.Strings(names)
	for _, rel := range names {
		path := modulePath(rel)
		inside, err := filepath.Rel(filepath.Clean(Root), path)
		switch {
		case err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)):
			return "module '" + rel + "' is outside the playground root"
		case strings.HasSuffix(path, ".d.lunar"):
			return "module '" + rel + "' is a declaration file; pass declarations instead"
		case path == mainPath || path == hostPath:
			return "module '" + rel + "' would replace the script or the host declarations"
		}
	}
	return ""
}

// InternalError is the Result of a compile that could not run: the options
// did not decode, or the compiler panicked.
func InternalError(code, message string) Result {
	return Result{Modules: map[string]string{}, LineMap: []int{}, Version: version.Version, Target: "lua53",
		Diagnostics: []Diagnostic{{File: "main.lunar", Line: 1, Column: 1, EndLine: 1, EndColumn: 2,
			Severity: "error", Code: code, Message: message}}}
}

// byteOffset turns a UTF-16 offset into a byte offset of text.
func byteOffset(text string, units int) int {
	n := 0
	for i, r := range text {
		if n >= units {
			return i
		}
		n += utf16.RuneLen(r)
	}
	return len(text)
}

// utf16Offset turns a byte offset into a UTF-16 offset of text.
func utf16Offset(text string, bytes int) int {
	if bytes > len(text) {
		bytes = len(text)
	}
	return utf16Len(text[:bytes])
}

func utf16Len(s string) int {
	n := 0
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		if r == utf8.RuneError && size == 1 {
			n++
			continue
		}
		n += utf16.RuneLen(r)
	}
	return n
}

func kindName(k lsp.CompletionItemKind) string {
	switch k {
	case lsp.MethodCompletion:
		return "method"
	case lsp.FunctionCompletion:
		return "function"
	case lsp.FieldCompletion, lsp.PropertyCompletion:
		return "property"
	case lsp.ClassCompletion:
		return "class"
	case lsp.InterfaceKind:
		return "interface"
	case lsp.EnumCompletion:
		return "enum"
	case lsp.EnumMemberKind:
		return "enum-member"
	case lsp.ModuleCompletion:
		return "namespace"
	case lsp.KeywordCompletion:
		return "keyword"
	}
	return "variable"
}

// rank puts names before keywords; the order is otherwise kept.
func rank(kind string) int {
	if kind == "keyword" {
		return 1
	}
	return 0
}
