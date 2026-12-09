package lsp

import (
	"lunar/internal/project"
	"lunar/internal/types"
)

// Hover and completion for embedders that check a program themselves and
// run no language server, such as the WebAssembly build behind the
// browser playground. Offsets are byte offsets into the module's text.

// HoverInfo is what HoverAt found: the symbol rendered the way it would
// be declared, and the byte range of the token it describes.
type HoverInfo struct {
	Text       string
	Start, End int
}

// HoverAt describes the symbol whose token covers offset in path, looking
// in the module's own index and then in the declarations.
func HoverAt(prog *project.Program, path string, offset int) (HoverInfo, bool) {
	if prog == nil {
		return HoverInfo{}, false
	}
	var occ types.Occurrence
	found := false
	for _, m := range prog.Modules {
		if m.Path == path && m.Index != nil {
			occ, found = m.Index.At(path, offset)
			break
		}
	}
	if !found && prog.DeclIndex != nil {
		occ, found = prog.DeclIndex.At(path, offset)
	}
	if !found || occ.Sym == nil {
		return HoverInfo{}, false
	}
	sym := occ.Sym
	// As in the server's hover: a member used on an instance shows the
	// instance's type, a generic call its instantiated one.
	if occ.Type != nil && (sym.Kind == types.SymProperty || sym.Kind == types.SymMethod || sym.Kind == types.SymFunction) {
		shown := *sym
		shown.Type = occ.Type
		sym = &shown
	}
	return HoverInfo{Text: describe(sym), Start: occ.Tok.Offset, End: occ.Tok.End}, true
}

// CompleteAt lists what may be typed at offset in text, the current text
// of path. prog is the last check; while text does not parse (the usual
// case: "player." is not a statement), the line being typed is blanked
// and checked again, as the server does. Inside strings and comments it
// offers nothing.
func CompleteAt(prog *project.Program, path, text string, offset int) []CompletionItem {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	if inCommentOrString(text, offset) {
		return []CompletionItem{}
	}
	if offset > 0 && (text[offset-1] == '"' || text[offset-1] == '\'') {
		return []CompletionItem{}
	}
	var ix *types.Index
	if prog != nil {
		var m *project.Module
		for _, mod := range prog.Modules {
			if mod.Path == path {
				m = mod
				break
			}
		}
		if m != nil && !m.Broken && m.Source == text {
			ix = m.Index
		} else if prog.Has(path) {
			ix = repairIndex(prog, path, text, offset, offset)
		}
		if ix == nil && m != nil {
			ix = m.Index
		}
	}
	return completeWith(ix, path, text, offset)
}

// SignatureInfo is the call SignatureAt found: the callee's signature,
// its parameters as they appear in Label, and the one being typed.
type SignatureInfo struct {
	Label  string
	Params []string
	Active int
}

// SignatureAt finds the call whose argument list holds offset in text, the
// current text of path, as the server's signature help does. prog is the
// last check; when text has changed since, the lines being typed are
// blanked and checked again to resolve the callee.
func SignatureAt(prog *project.Program, path, text string, offset int) (SignatureInfo, bool) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	indexAt := func(open int) *types.Index {
		if prog == nil {
			return nil
		}
		var m *project.Module
		for _, mod := range prog.Modules {
			if mod.Path == path {
				m = mod
				break
			}
		}
		if m != nil && !m.Broken && m.Source == text {
			return m.Index
		}
		if prog.Has(path) {
			if ix := repairIndex(prog, path, text, open, offset); ix != nil {
				return ix
			}
		}
		if m != nil {
			return m.Index
		}
		return nil
	}
	fn, name, active := callWith(path, text, offset, indexAt)
	if fn == nil {
		return SignatureInfo{}, false
	}
	params := paramLabels(fn)
	if active >= len(params) && len(params) > 0 {
		active = len(params) - 1
	}
	return SignatureInfo{Label: asyncPrefix(fn) + signature(name, fn), Params: params, Active: active}, true
}
