package types

import (
	"lunar/internal/ast"
	"lunar/internal/lexer"
)

// RequireResolver returns the project module that require(name) loads,
// with what it returns, or nil when name is no Lunar module of the
// project (a plain .lua file, a missing one) or its type is not known.
type RequireResolver func(name string) *ModuleInfo

// SetRequireResolver installs how this checker finds the modules a
// require names. Without one, require returns 'any', as declared.
func (c *Checker) SetRequireResolver(r RequireResolver) {
	c.requireResolver = r
}

// RequireLiteral returns the module name a call require("name") gives,
// when the call is written that way: the global require, one string
// literal. It does not say whether require is the standard library's.
func RequireLiteral(expr ast.Expression) (string, lexer.Token, bool) {
	call, ok := expr.(*ast.CallExpression)
	if !ok || call.IsOptional || len(call.Arguments) != 1 {
		return "", lexer.Token{}, false
	}
	fn, ok := call.Function.(*ast.Identifier)
	if !ok || fn.Value != "require" {
		return "", lexer.Token{}, false
	}
	lit, ok := call.Arguments[0].(*ast.StringLiteral)
	if !ok {
		return "", lexer.Token{}, false
	}
	return lit.Value, call.Token, true
}

// TopLevelRequire returns the module a statement `local X = require("name")`
// loads: one name, one call, no type written, no attribute but <const>.
func TopLevelRequire(stmt ast.Statement) (*ast.VariableDeclaration, string, lexer.Token, bool) {
	decl, ok := stmt.(*ast.VariableDeclaration)
	if !ok || len(decl.Names) != 1 || len(decl.Values) != 1 || decl.IsTupleDestructuring {
		return nil, "", lexer.Token{}, false
	}
	if len(decl.Types) > 0 && decl.Types[0] != nil {
		return nil, "", lexer.Token{}, false
	}
	if a := attribOf(decl, 0); a != "" && a != "const" {
		return nil, "", lexer.Token{}, false
	}
	name, tok, ok := RequireLiteral(decl.Values[0])
	if !ok {
		return nil, "", lexer.Token{}, false
	}
	return decl, name, tok, true
}

// DeclaresRequire says whether a file's top level defines a require of its
// own (a local, a function, an assignment): its require calls are then
// not Lua's, and nothing is taken from them.
func DeclaresRequire(statements []ast.Statement) bool {
	for _, stmt := range statements {
		switch n := stmt.(type) {
		case *ast.VariableDeclaration:
			for _, name := range n.Names {
				if name.Value == "require" {
					return true
				}
			}
		case *ast.FunctionDeclaration:
			if n.Name != nil && n.Name.Value == "require" {
				return true
			}
		case *ast.AssignmentStatement:
			for _, target := range n.Targets {
				if id, ok := target.(*ast.Identifier); ok && id.Value == "require" {
					return true
				}
			}
		}
	}
	return false
}

// requiredModule is the module a require call loads, when it is a call of
// the standard library's require with a literal naming a project module
// whose type is known.
func (c *Checker) requiredModule(call *ast.CallExpression) *ModuleInfo {
	if c.requireResolver == nil {
		return nil
	}
	name, _, ok := RequireLiteral(call)
	if !ok {
		return nil
	}
	// A local or a function of the file named require is not Lua's.
	if sym := c.env.lookupSym("require"); sym == nil || !sym.Ambient() {
		return nil
	}
	info := c.requireResolver(name)
	if info == nil || info.Broken || info.Returns == nil || info.Returns == Any {
		return nil
	}
	return info
}

// checkRequireCall types require("name") by what the module returns. It
// reports whether it did; otherwise the call is checked as any other.
func (c *Checker) checkRequireCall(node *ast.CallExpression) (Type, bool) {
	info := c.requiredModule(node)
	if info == nil {
		return nil, false
	}
	c.checkExpression(node.Function)
	for _, arg := range node.Arguments {
		c.checkExpression(arg)
	}
	return info.Returns, true
}

// bindRequiredClasses makes each top-level `local X = require("name")`
// whose module returns a class a type name for the whole file, before any
// type is resolved, as an imported class is: X written as a type is an
// instance of that class. The local itself is bound where it is declared.
func (c *Checker) bindRequiredClasses(statements []ast.Statement) {
	if DeclaresRequire(statements) {
		return
	}
	for _, stmt := range statements {
		decl, _, _, ok := TopLevelRequire(stmt)
		if !ok {
			continue
		}
		info := c.requiredModule(decl.Values[0].(*ast.CallExpression))
		if info == nil {
			continue
		}
		class, ok := info.Returns.(*ClassType)
		if !ok {
			continue
		}
		name := decl.Names[0]
		if c.isTypeName(name.Value) {
			continue
		}
		c.classes[name.Value] = class
		if name.Value != class.Name {
			if c.classAliases == nil {
				c.classAliases = map[string]*ClassType{}
			}
			c.classAliases[name.Value] = class
		}

		// Named like its class, the local is that class to an editor, as
		// an imported name is: a rename of the class renames it too.
		// Under another name it is a definition of its own.
		var sym *Symbol
		if info.ReturnSym != nil && info.ReturnSym.Kind == SymClass && name.Value == class.Name {
			sym = info.ReturnSym
		} else {
			sym = &Symbol{Name: name.Value, Kind: SymVariable, Type: class, Decl: name.Token, ScopeEnd: c.scopeEnd}
		}
		c.typeSyms[name.Value] = sym
		if c.requiredLocals == nil {
			c.requiredLocals = map[*ast.VariableDeclaration]*Symbol{}
		}
		c.requiredLocals[decl] = sym
	}
}

// isTypeName says whether name already names a type in this file.
func (c *Checker) isTypeName(name string) bool {
	if _, ok := c.classes[name]; ok {
		return true
	}
	if _, ok := c.interfaces[name]; ok {
		return true
	}
	if _, ok := c.enums[name]; ok {
		return true
	}
	_, ok := c.typeAliases[name]
	return ok
}

// defineRequiredLocal records the declaration of a local that
// bindRequiredClasses bound as a type, with the symbol it was given there.
func (c *Checker) defineRequiredLocal(tok lexer.Token, sym *Symbol) {
	if sym.Decl.File == tok.File && sym.Decl.Offset == tok.Offset {
		c.index.Symbols = append(c.index.Symbols, sym)
		c.index.Occurrences = append(c.index.Occurrences, Occurrence{Tok: tok, Sym: sym, Decl: true})
	} else {
		c.reference(tok, sym)
	}
	c.env.defineSym(tok.Literal, sym)
}

// ModuleReturn is the type of the value the module returns from its chunk
// and, when that is a name, where the name is defined: one value, or the
// same class from every return. Anything else is 'any'.
func (c *Checker) ModuleReturn() (Type, *Symbol) {
	var typ Type
	var sym *Symbol
	for _, ret := range c.chunkReturns {
		if len(ret.ReturnValues) != 1 {
			return Any, nil
		}
		t, ok := c.exprTypes[ret.ReturnValues[0]]
		if !ok {
			return Any, nil
		}
		if typ == nil {
			typ, sym = t, c.symbolOf(ret.ReturnValues[0])
			continue
		}
		class, isClass := typ.(*ClassType)
		if !isClass || t != Type(class) {
			return Any, nil
		}
	}
	if typ == nil {
		return Any, nil
	}
	return typ, sym
}

// symbolOf is what a name used as a value refers to, from the index.
func (c *Checker) symbolOf(expr ast.Expression) *Symbol {
	ident, ok := expr.(*ast.Identifier)
	if !ok {
		return nil
	}
	for _, o := range c.index.Occurrences {
		if o.Tok.File == ident.Token.File && o.Tok.Offset == ident.Token.Offset {
			return o.Sym
		}
	}
	return nil
}
