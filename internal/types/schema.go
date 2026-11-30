package types

import (
	"fmt"
	"sort"

	"lunar/internal/ast"
	"lunar/internal/lexer"
)

// lunar/schema gives three names a meaning at compile time: schemaOf<T>()
// is replaced by the schema of T, @serializable passes its class's schema
// to the decorator, and @transient marks a field of one as not saved. The
// checker builds the schema (an ast.Schema) from the types; the code
// generator writes it as the table the runtime reads.

const schemaModule = "<stdlib>/lunar/schema.lunar"

// importOrigin is where an imported name came from: the module and the
// export, and the type it was bound to, so a later local of the same name
// is not taken for it.
type importOrigin struct {
	module, export string
	typ            Type
}

// recordImport notes where a name an import binds came from.
func (c *Checker) recordImport(name, module, export string, typ Type) {
	if c.imports == nil {
		c.imports = map[string]importOrigin{}
	}
	c.imports[name] = importOrigin{module: module, export: export, typ: typ}
}

// schemaName says whether e names lunar/schema's export: serializable, or
// schema.serializable through `import * as schema`, while that name is
// still the import.
func (c *Checker) schemaName(e ast.Expression, export string) bool {
	switch n := e.(type) {
	case *ast.Identifier:
		o, ok := c.imports[n.Value]
		if !ok || o.module != schemaModule || o.export != export {
			return false
		}
		t, _ := c.env.Get(n.Value)
		return t == o.typ
	case *ast.DotExpression:
		ns, ok := n.Left.(*ast.Identifier)
		right, ok2 := n.Right.(*ast.Identifier)
		if !ok || !ok2 || right.Value != export {
			return false
		}
		o, ok := c.imports[ns.Value]
		if !ok || o.module != schemaModule || o.export != "*" {
			return false
		}
		t, _ := c.env.Get(ns.Value)
		return t == o.typ
	}
	return false
}

// checkSchemaOf replaces schemaOf<T>() with the schema of T.
func (c *Checker) checkSchemaOf(node *ast.CallExpression) {
	g, ok := node.Function.(*ast.GenericType)
	if !ok || len(g.TypeArguments) != 1 || !c.schemaName(g.BaseType, "schemaOf") {
		return
	}
	t := c.resolveTypeExpression(g.TypeArguments[0])
	b := &schemaBuilder{c: c, tok: node.Token, visiting: map[Type]bool{}}
	var s *ast.Schema
	switch typ := t.(type) {
	case *ClassType:
		s = c.classSchema(typ, nil, b)
	default:
		b.owner = t.String()
		s, _ = b.of(t)
	}
	if !b.failed {
		node.Schema = s
	}
}

// checkSerializable builds the schema of a class decorated with
// lunar/schema's serializable, for the decorator call, and checks its
// options: a literal { version = <integer> }.
func (c *Checker) checkSerializable(node *ast.ClassDeclaration, ct *ClassType) {
	for _, d := range node.Decorators {
		if !c.schemaName(d.Name, "serializable") {
			continue
		}
		var version ast.Expression
		if len(d.Arguments) > 0 {
			var ok bool
			if version, ok = serializableVersion(d.Arguments); !ok {
				c.addError("@serializable takes a literal options table, { version = 2 }, with an integer version", d.Token)
				continue
			}
		}
		if len(node.GenericParams) > 0 {
			c.addError(fmt.Sprintf("'%s' is generic, and a generic class cannot be @serializable", node.Name.Value), node.Name.Token)
			continue
		}
		b := &schemaBuilder{c: c, tok: node.Name.Token, visiting: map[Type]bool{}}
		s := c.classSchema(ct, version, b)
		if !b.failed {
			d.Schema = s
			ct.Schema = s
		}
	}
}

// serializableVersion reads { version = 2 } (or {}), and says whether the
// arguments are that.
func serializableVersion(args []ast.Expression) (ast.Expression, bool) {
	if len(args) != 1 {
		return nil, false
	}
	t, ok := args[0].(*ast.TableLiteral)
	if !ok || len(t.Values) > 0 {
		return nil, false
	}
	var version ast.Expression
	for _, e := range t.Entries {
		key, isName := e.Key.(*ast.Identifier)
		if !isName {
			if s, isStr := e.Key.(*ast.StringLiteral); isStr {
				key = &ast.Identifier{Value: s.Value}
			} else {
				return nil, false
			}
		}
		n, isNum := e.Value.(*ast.NumberLiteral)
		if key.Value != "version" || !isNum || n.Value != float64(int64(n.Value)) {
			return nil, false
		}
		version = e.Value
	}
	return version, true
}

// isSerializable says whether a class is @serializable: its schema is
// built, or, declared in this module, its decorators say so (it may come
// later in the file).
func (c *Checker) isSerializable(ct *ClassType) bool {
	if ct.Schema != nil {
		return true
	}
	if decl := c.classDecls[ct.Name]; decl != nil && c.classes[ct.Name] == ct {
		for _, d := range decl.Decorators {
			if c.schemaName(d.Name, "serializable") {
				return true
			}
		}
	}
	return false
}

// classSchema is the object schema of a class: its parent's fields first,
// then its own instance fields in the order they are declared.
func (c *Checker) classSchema(ct *ClassType, version ast.Expression, b *schemaBuilder) *ast.Schema {
	s := &ast.Schema{Kind: "object", Name: ct.Name, Version: version}
	if ct.Parent != nil {
		if ct.Parent.Schema != nil {
			s.Fields = append(s.Fields, ct.Parent.Schema.Fields...)
		} else if decl := c.classDecls[ct.Parent.Name]; decl != nil {
			s.Fields = append(s.Fields, c.classSchema(ct.Parent, nil, b).Fields...)
		}
	}
	decl := c.classDecls[ct.Name]
	if decl == nil {
		// Declared elsewhere: its fields, in name order.
		names := make([]string, 0, len(ct.Properties))
		for name := range ct.Properties {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			b.owner, b.field = ct.Name, name
			t, optional := b.of(ct.Properties[name])
			s.Fields = append(s.Fields, &ast.SchemaField{Name: name, Type: t, Optional: optional})
		}
		return s
	}
	for _, prop := range decl.Properties {
		if prop == nil || prop.Name == nil || prop.IsStatic {
			continue
		}
		name := prop.Name.Value
		f := &ast.SchemaField{Name: name, Default: c.schemaDefault(prop)}
		transient := false
		for _, d := range prop.Decorators {
			if c.schemaName(d.Name, "transient") {
				transient = true
			}
		}
		if transient {
			f.Transient = true
		} else {
			b.owner, b.field, b.tok = ct.Name, name, prop.Name.Token
			f.Type, f.Optional = b.of(ct.Properties[name])
			f.Optional = f.Optional || prop.IsOptional
		}
		s.Fields = append(s.Fields, f)
	}
	return s
}

// schemaDefault is a field's initial value when it is a literal, a table
// of literals or an enum member: what a load fills in when the field is
// missing.
func (c *Checker) schemaDefault(prop *ast.PropertyDeclaration) ast.Expression {
	if isNilNode(prop.Value) {
		return nil
	}
	if literalExpression(prop.Value) {
		return prop.Value
	}
	if dot, ok := prop.Value.(*ast.DotExpression); ok {
		if _, isEnum := c.typeOf(dot).(*EnumType); isEnum {
			return prop.Value
		}
	}
	return nil
}

// literalExpression says whether e is a literal: a number (negative too),
// a string, a boolean, nil, or a table of literals.
func literalExpression(e ast.Expression) bool {
	switch n := e.(type) {
	case *ast.NumberLiteral, *ast.StringLiteral, *ast.BooleanLiteral, *ast.NilLiteral:
		return !isNilNode(n)
	case *ast.PrefixExpression:
		_, num := n.Right.(*ast.NumberLiteral)
		return n.Operator == "-" && num
	case *ast.TableLiteral:
		for _, entry := range n.Entries {
			if _, named := entry.Key.(*ast.Identifier); entry.Key != nil && !named && !literalExpression(entry.Key) {
				return false
			}
			if !literalExpression(entry.Value) {
				return false
			}
		}
		return true
	}
	return false
}

// schemaBuilder builds the schema of a field's type, reporting what saved
// data cannot hold at the field.
type schemaBuilder struct {
	c            *Checker
	tok          lexer.Token
	owner, field string
	visiting     map[Type]bool
	failed       bool
}

func (b *schemaBuilder) fail(format string, args ...any) *ast.Schema {
	what := fmt.Sprintf(format, args...)
	if b.field != "" {
		what = fmt.Sprintf("Field '%s' of '%s': %s", b.field, b.owner, what)
	}
	b.c.addError(what, b.tok)
	b.failed = true
	return &ast.Schema{Kind: "any"}
}

// of is the schema of a field's type, and whether nil is allowed (the field
// may be absent).
func (b *schemaBuilder) of(t Type) (*ast.Schema, bool) {
	optional := false
	if base, admitsNil := removeNil(t); admitsNil {
		optional = true
		t = base
	}
	return b.typeSchema(t), optional
}

func (b *schemaBuilder) typeSchema(t Type) *ast.Schema {
	switch typ := t.(type) {
	case *NumberType:
		return &ast.Schema{Kind: "number"}
	case *StringType:
		return &ast.Schema{Kind: "string"}
	case *BooleanType:
		return &ast.Schema{Kind: "boolean"}
	case *AnyType, *UnknownType:
		return &ast.Schema{Kind: "any"}
	case *StringLiteralType:
		return &ast.Schema{Kind: "literal", Values: []any{typ.Value}}
	case *NumberLiteralType:
		return &ast.Schema{Kind: "literal", Values: []any{typ.Value}}
	case *BooleanLiteralType:
		return &ast.Schema{Kind: "literal", Values: []any{typ.Value}}
	case *EnumType:
		s := &ast.Schema{Kind: "enum"}
		for _, name := range typ.Order {
			if v, ok := typ.StringValues[name]; ok {
				s.Values = append(s.Values, v)
			} else {
				s.Values = append(s.Values, typ.NumberValues[name])
			}
		}
		return s
	case *UnionType:
		return b.unionSchema(typ)
	case *ArrayType:
		if _, admitsNil := removeNil(typ.ElementType); admitsNil {
			return b.fail("an array of '%s' cannot be saved, as JSON arrays have no holes; use json.null or leave the element type without ?", typ.ElementType.String())
		}
		return &ast.Schema{Kind: "array", Of: b.typeSchema(typ.ElementType)}
	case *TableType:
		if IsNumericType(typ.KeyType) {
			return b.fail("'%s' cannot be saved: a table keyed by numbers is an array, %s[]", typ.String(), typ.ValueType.String())
		}
		if !String.IsAssignableTo(typ.KeyType) {
			return b.fail("'%s' cannot be saved: object keys are strings", typ.String())
		}
		return &ast.Schema{Kind: "map", Of: b.typeSchema(typ.ValueType)}
	case *InterfaceType:
		return b.interfaceSchema(typ)
	case *ClassType:
		if len(typ.TypeArgs) > 0 || typ.GenericOrigin != nil {
			return b.fail("'%s' is generic, and a generic class cannot be saved", typ.Name)
		}
		if !b.c.isSerializable(typ) {
			return b.fail("'%s' is used in saved data but is not @serializable", typ.Name)
		}
		return &ast.Schema{Kind: "class", Class: b.c.classRef(typ)}
	case *FunctionType:
		return b.fail("a function cannot be saved; mark the field @transient")
	}
	return b.fail("'%s' cannot be saved", t.String())
}

// unionSchema is an enum for a union of literals of one kind, and a union
// of the primitives otherwise; a class or object in a union is refused, as
// a load could not tell which one it is.
func (b *schemaBuilder) unionSchema(u *UnionType) *ast.Schema {
	var strs, nums []any
	literals := true
	for _, m := range u.Types {
		switch v := m.(type) {
		case *StringLiteralType:
			strs = append(strs, v.Value)
		case *NumberLiteralType:
			nums = append(nums, v.Value)
		default:
			literals = false
		}
	}
	if literals && (len(strs) == 0 || len(nums) == 0) {
		return &ast.Schema{Kind: "enum", Values: append(strs, nums...)}
	}
	s := &ast.Schema{Kind: "union"}
	for _, m := range u.Types {
		switch m.(type) {
		case *ClassType, *InterfaceType, *ArrayType, *TableType:
			return b.fail("a union holding '%s' cannot be saved, as a load could not tell which member it is; use one type", m.String())
		}
		s.Members = append(s.Members, b.typeSchema(m))
	}
	return s
}

// interfaceSchema is an object schema for an interface's shape, its
// fields in name order; an interface that holds itself is refused.
func (b *schemaBuilder) interfaceSchema(i *InterfaceType) *ast.Schema {
	if b.visiting[i] {
		return b.fail("'%s' holds itself, which an interface cannot be saved as; make it a @serializable class", i.Name)
	}
	b.visiting[i] = true
	defer delete(b.visiting, i)
	s := &ast.Schema{Kind: "object", Name: i.Name}
	props := map[string]Type{}
	var collect func(*InterfaceType)
	collect = func(it *InterfaceType) {
		for name, t := range it.Properties {
			if _, seen := props[name]; !seen {
				props[name] = t
			}
		}
		for _, parent := range it.Extends {
			collect(parent)
		}
	}
	collect(i)
	names := make([]string, 0, len(props))
	for name := range props {
		if !i.StaticProps[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	owner, field, tok := b.owner, b.field, b.tok
	for _, name := range names {
		b.owner, b.field = i.Name, name
		// An error about a field is at the field, where it is declared.
		if sym := i.MemberSyms[name]; sym != nil && sym.Decl.Line > 0 {
			b.tok = sym.Decl
		}
		t, optional := b.of(props[name])
		s.Fields = append(s.Fields, &ast.SchemaField{Name: name, Type: t, Optional: optional || i.OptionalProps[name]})
		b.tok = tok
	}
	b.owner, b.field = owner, field
	return s
}

// classRef is how Lua code in this module reaches a class: its name, or
// ns.Name through a namespace import.
func (c *Checker) classRef(ct *ClassType) string {
	if t, ok := c.env.Get(ct.Name); ok && t == Type(ct) {
		return ct.Name
	}
	for name, o := range c.imports {
		if ns, ok := o.typ.(*NamespaceType); ok && o.export == "*" && ns.Members[ct.Name] == Type(ct) {
			return name + "." + ct.Name
		}
	}
	return ct.Name
}

// setEnumNumber records a numeric enum member's value.
func setEnumNumber(e *EnumType, name string, v float64) {
	if e.NumberValues == nil {
		e.NumberValues = map[string]float64{}
	}
	e.NumberValues[name] = v
}

// numberLiteral reads a number literal, possibly negated.
func numberLiteral(e ast.Expression) (float64, bool) {
	switch n := e.(type) {
	case *ast.NumberLiteral:
		return n.Value, n != nil
	case *ast.PrefixExpression:
		if n.Operator == "-" {
			if v, ok := numberLiteral(n.Right); ok {
				return -v, true
			}
		}
	}
	return 0, false
}
