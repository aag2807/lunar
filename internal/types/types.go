package types

import (
	"fmt"
	"lunar/internal/ast"
	"sort"
	"strings"
)

// Type represents a type in the Lunar type system
type Type interface {
	String() string
	Equals(other Type) bool
	IsAssignableTo(other Type) bool
}

// TypeString returns the string representation of a type
func TypeString(t Type) string {
	if t == nil {
		return "unknown"
	}
	return t.String()
}

// Basic Types

// NumberType represents the number type
type NumberType struct{}

func (t *NumberType) String() string { return "number" }
func (t *NumberType) Equals(other Type) bool {
	_, ok := other.(*NumberType)
	return ok
}
func (t *NumberType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Check if other is a union type that contains number
	if unionType, isUnion := other.(*UnionType); isUnion {
		return unionType.Contains(t)
	}
	return false
}

// StringType represents the string type
type StringType struct{}

func (t *StringType) String() string { return "string" }
func (t *StringType) Equals(other Type) bool {
	_, ok := other.(*StringType)
	return ok
}
func (t *StringType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Check if other is a union type that contains string
	if unionType, isUnion := other.(*UnionType); isUnion {
		return unionType.Contains(t)
	}
	return false
}

// BooleanType represents the boolean type
type BooleanType struct{}

func (t *BooleanType) String() string { return "boolean" }
func (t *BooleanType) Equals(other Type) bool {
	_, ok := other.(*BooleanType)
	return ok
}
func (t *BooleanType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Boolean can be assigned to TypeGuardType (any boolean expression can be a type guard body)
	if _, isTypeGuard := other.(*TypeGuardType); isTypeGuard {
		return true
	}
	// Check if other is a union type that contains boolean
	if unionType, isUnion := other.(*UnionType); isUnion {
		return unionType.Contains(t)
	}
	return false
}

// TypeGuardType is a special return type for type guard functions
// It behaves like boolean but carries information about the guarded type
type TypeGuardType struct {
	GuardedType Type // The type being guarded (e.g., "string" in "value is string")
}

func (t *TypeGuardType) String() string {
	return "boolean" // Type guards return boolean at runtime
}
func (t *TypeGuardType) Equals(other Type) bool {
	// Type guards are compatible with boolean
	if _, ok := other.(*BooleanType); ok {
		return true
	}
	if otherGuard, ok := other.(*TypeGuardType); ok {
		return t.GuardedType.Equals(otherGuard.GuardedType)
	}
	return false
}
func (t *TypeGuardType) IsAssignableTo(other Type) bool {
	// Type guards can be assigned to boolean
	if _, ok := other.(*BooleanType); ok {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	if otherGuard, ok := other.(*TypeGuardType); ok {
		return t.GuardedType.IsAssignableTo(otherGuard.GuardedType)
	}
	return false
}

// NilType represents the nil type
type NilType struct{}

func (t *NilType) String() string { return "nil" }
func (t *NilType) Equals(other Type) bool {
	_, ok := other.(*NilType)
	return ok
}
func (t *NilType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	// nil is assignable to optional types
	if opt, ok := other.(*OptionalType); ok {
		return opt != nil
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Check if other is a union type that contains nil
	if unionType, isUnion := other.(*UnionType); isUnion {
		return unionType.Contains(t)
	}
	return false
}

// VoidType represents the void type (for functions with no return)
type VoidType struct{}

func (t *VoidType) String() string { return "void" }
func (t *VoidType) Equals(other Type) bool {
	_, ok := other.(*VoidType)
	return ok
}
func (t *VoidType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	return false
}

// GenericParamType represents a generic type parameter (e.g., T in class Box<T>)
type GenericParamType struct {
	Name string // The parameter name (e.g., "T")
	// Constraint is what T has to be, in <T extends Named>, or nil.
	Constraint Type
}

func (t *GenericParamType) String() string { return t.Name }
func (t *GenericParamType) Equals(other Type) bool {
	otherParam, ok := other.(*GenericParamType)
	if !ok {
		return false
	}
	return t.Name == otherParam.Name
}
func (t *GenericParamType) IsAssignableTo(other Type) bool {
	// Generic parameters are only assignable to themselves or any
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// <T extends Named>: a T is a Named.
	if t.Constraint != nil && t.Constraint.IsAssignableTo(other) {
		return true
	}
	// T fits a union that lists it, which is what a `T?` return type is.
	if union, ok := other.(*UnionType); ok {
		for _, member := range union.Types {
			if t.IsAssignableTo(member) {
				return true
			}
		}
	}
	return false
}

// StringLiteralType represents a specific string value as a type
type StringLiteralType struct {
	Value string
}

func (t *StringLiteralType) String() string { return fmt.Sprintf("\"%s\"", t.Value) }
func (t *StringLiteralType) Equals(other Type) bool {
	otherLiteral, ok := other.(*StringLiteralType)
	if !ok {
		return false
	}
	return t.Value == otherLiteral.Value
}
func (t *StringLiteralType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// String literal is assignable to string type
	if _, isString := other.(*StringType); isString {
		return true
	}
	// Check if other is a union type that contains this literal OR the base string type
	if unionType, isUnion := other.(*UnionType); isUnion {
		// First check if the literal itself is in the union
		if unionType.Contains(t) {
			return true
		}
		// Then check if the base string type is in the union
		for _, ut := range unionType.Types {
			if _, isString := ut.(*StringType); isString {
				return true
			}
		}
	}
	return false
}

// NumberLiteralType represents a specific number value as a type
type NumberLiteralType struct {
	Value float64
}

func (t *NumberLiteralType) String() string { return fmt.Sprintf("%g", t.Value) }
func (t *NumberLiteralType) Equals(other Type) bool {
	otherLiteral, ok := other.(*NumberLiteralType)
	if !ok {
		return false
	}
	return t.Value == otherLiteral.Value
}
func (t *NumberLiteralType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Number literal is assignable to number type
	if _, isNumber := other.(*NumberType); isNumber {
		return true
	}
	// Check if other is a union type that contains this literal OR the base number type
	if unionType, isUnion := other.(*UnionType); isUnion {
		// First check if the literal itself is in the union
		if unionType.Contains(t) {
			return true
		}
		// Then check if the base number type is in the union
		for _, ut := range unionType.Types {
			if _, isNumber := ut.(*NumberType); isNumber {
				return true
			}
		}
	}
	return false
}

// BooleanLiteralType represents a specific boolean value as a type (true or false)
type BooleanLiteralType struct {
	Value bool
}

func (t *BooleanLiteralType) String() string {
	if t.Value {
		return "true"
	}
	return "false"
}
func (t *BooleanLiteralType) Equals(other Type) bool {
	otherLiteral, ok := other.(*BooleanLiteralType)
	if !ok {
		return false
	}
	return t.Value == otherLiteral.Value
}
func (t *BooleanLiteralType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Boolean literal is assignable to boolean type, and to what a type
	// guard returns, a boolean too.
	if _, isGuard := other.(*TypeGuardType); isGuard {
		return true
	}
	if _, isBoolean := other.(*BooleanType); isBoolean {
		return true
	}
	// Check if other is a union type that contains this literal OR the base boolean type
	if unionType, isUnion := other.(*UnionType); isUnion {
		// First check if the literal itself is in the union
		if unionType.Contains(t) {
			return true
		}
		// Then check if the base boolean type is in the union
		for _, ut := range unionType.Types {
			if _, isBoolean := ut.(*BooleanType); isBoolean {
				return true
			}
		}
	}
	return false
}

// AnyType represents the any type (accepts all types)
// InstanceOfType is InstanceOf<T> while T is not yet a class (a type
// parameter, or any): an instance of the class T will be. Once T is a
// class, InstanceOf<T> is that class, the type of its instances.
type InstanceOfType struct {
	Of Type
}

func (t *InstanceOfType) String() string { return "InstanceOf<" + t.Of.String() + ">" }
func (t *InstanceOfType) Equals(other Type) bool {
	o, ok := other.(*InstanceOfType)
	return ok && t.Of.Equals(o.Of)
}
func (t *InstanceOfType) IsAssignableTo(other Type) bool {
	switch other.(type) {
	case *AnyType, *UnknownType:
		return true
	}
	return t.Equals(other)
}

type AnyType struct{}

func (t *AnyType) String() string { return "any" }
func (t *AnyType) Equals(other Type) bool {
	_, ok := other.(*AnyType)
	return ok
}
func (t *AnyType) IsAssignableTo(other Type) bool {
	return true // any is assignable to any type
}

// Complex Types

// ArrayType represents an array type with element type
type ArrayType struct {
	ElementType Type
	// EmptyLiteral marks the type of a bare `{}`, which can still become a
	// record, so it may be assigned to an interface with no required members.
	EmptyLiteral bool
	// MemberSyms are the fields given to a `{}` since (M.add = ..., or
	// function M.add), for editors.
	MemberSyms map[string]*Symbol
}

func (t *ArrayType) String() string {
	switch t.ElementType.(type) {
	case *UnionType, *IntersectionType, *FunctionType:
		// (number | string)[] is an array of either; number | string[]
		// would read as a number or an array of strings.
		return fmt.Sprintf("(%s)[]", t.ElementType.String())
	}
	return fmt.Sprintf("%s[]", t.ElementType.String())
}
func (t *ArrayType) Equals(other Type) bool {
	otherArray, ok := other.(*ArrayType)
	if !ok {
		return false
	}
	return t.ElementType.Equals(otherArray.ElementType)
}
func (t *ArrayType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if fitsUnionMember(t, other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Array is covariant in its element type
	if otherArray, ok := other.(*ArrayType); ok {
		return t.ElementType.IsAssignableTo(otherArray.ElementType)
	}
	// Special case: any[] is assignable to table<K, V> for flexibility
	// This allows empty {} literals typed as any[] to be assigned to table types
	if tbl, ok := other.(*TableType); ok {
		if _, isAny := t.ElementType.(*AnyType); isAny {
			return true
		}
		// An array is a table from numbers: T[] fits table<number, V>
		// when T fits V.
		if Number.IsAssignableTo(tbl.KeyType) && t.ElementType.IsAssignableTo(tbl.ValueType) {
			return true
		}
	}
	// `{}` is a record with no fields yet: it fits an interface whose
	// members are all optional.
	if iface, ok := other.(*InterfaceType); ok && t.EmptyLiteral {
		return len(iface.requiredProperties()) == 0 && len(iface.Methods) == 0
	}
	return false
}

// TableType represents a table type with key and value types
type TableType struct {
	KeyType   Type
	ValueType Type
}

func (t *TableType) String() string {
	return fmt.Sprintf("table<%s, %s>", t.KeyType.String(), t.ValueType.String())
}
func (t *TableType) Equals(other Type) bool {
	otherTable, ok := other.(*TableType)
	if !ok {
		return false
	}
	return t.KeyType.Equals(otherTable.KeyType) && t.ValueType.Equals(otherTable.ValueType)
}
func (t *TableType) IsAssignableTo(other Type) bool {
	if fitsUnionMember(t, other) {
		return true
	}
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Table is covariant in both key and value types
	if otherTable, ok := other.(*TableType); ok {
		return t.KeyType.IsAssignableTo(otherTable.KeyType) &&
			t.ValueType.IsAssignableTo(otherTable.ValueType)
	}
	return false
}

// FunctionType represents a function type
type FunctionType struct {
	Parameters       []Type
	ReturnType       Type
	GenericParams    []string        // Generic type parameter names (e.g., ["T", "U"])
	HasRestParameter bool            // True if the last parameter is a rest parameter
	OptionalParams   []bool          // True for each parameter that is optional
	Overloads        []*FunctionType // Additional overload signatures (for method overloading)
	ParamNames       []string        // Parameter names where known, for signature help
	// Untyped is set for a function written with no annotations, as plain
	// Lua is: its calls are not held to its parameter count.
	Untyped bool
	// Async is set for a function that may pause the coroutine it runs in:
	// it is called only with await, inside another async function.
	Async bool
}

func (t *FunctionType) String() string {
	params := make([]string, len(t.Parameters))
	for i, p := range t.Parameters {
		params[i] = p.String()
	}
	async := ""
	if t.Async {
		async = "async "
	}
	return fmt.Sprintf("%s(%s) -> %s", async, strings.Join(params, ", "), t.ReturnType.String())
}
func (t *FunctionType) Equals(other Type) bool {
	otherFunc, ok := other.(*FunctionType)
	if !ok {
		return false
	}
	if len(t.Parameters) != len(otherFunc.Parameters) || t.Async != otherFunc.Async {
		return false
	}
	for i, param := range t.Parameters {
		if !param.Equals(otherFunc.Parameters[i]) {
			return false
		}
	}
	return t.ReturnType.Equals(otherFunc.ReturnType)
}
func (t *FunctionType) IsAssignableTo(other Type) bool {
	if fitsUnionMember(t, other) {
		return true
	}
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Functions are contravariant in parameters and covariant in return type
	if otherFunc, ok := other.(*FunctionType); ok {
		// Whatever calls a plain function would not await an async one,
		// which could then pause outside a coroutine. A plain function
		// does fit where an async one is expected.
		if t.Async && !otherFunc.Async {
			return false
		}
		if !t.parametersFit(otherFunc) {
			return false
		}
		// Covariance: this return type must be assignable to other's return type
		return t.ReturnType.IsAssignableTo(otherFunc.ReturnType)
	}
	return false
}

// parametersFit says whether t can be called as other is: with other's
// arguments. Lua drops the arguments a function does not take, so t may
// have fewer parameters; it may have more only where those can be left
// out (optional ones, or any of a plain Lua function's); a vararg (...)
// takes the arguments past the fixed ones. Parameters are contravariant:
// what other is passed must fit what t takes.
func (t *FunctionType) parametersFit(other *FunctionType) bool {
	own, ownRest := splitRest(t)
	theirs, theirRest := splitRest(other)
	for i, param := range own {
		switch {
		case i < len(theirs):
			if !theirs[i].IsAssignableTo(param) {
				return false
			}
		case theirRest != nil:
			if !theirRest.IsAssignableTo(param) {
				return false
			}
		case !t.Untyped && !(i < len(t.OptionalParams) && t.OptionalParams[i]):
			return false
		}
	}
	if ownRest != nil {
		for i := len(own); i < len(theirs); i++ {
			if !theirs[i].IsAssignableTo(ownRest) {
				return false
			}
		}
		if theirRest != nil && !theirRest.IsAssignableTo(ownRest) {
			return false
		}
	}
	return true
}

// splitRest is a function's fixed parameters and, for a vararg one, the
// type of each argument its rest parameter takes (nil if it has none).
func splitRest(f *FunctionType) ([]Type, Type) {
	if !f.HasRestParameter || len(f.Parameters) == 0 {
		return f.Parameters, nil
	}
	last := f.Parameters[len(f.Parameters)-1]
	if arr, ok := last.(*ArrayType); ok {
		return f.Parameters[:len(f.Parameters)-1], arr.ElementType
	}
	return f.Parameters[:len(f.Parameters)-1], Any
}

// UnionType represents a union of multiple types
type UnionType struct {
	Types []Type
}

func (t *UnionType) String() string {
	typeStrs := make([]string, 0, len(t.Types))
	for _, typ := range t.Types {
		if typ != nil {
			typeStrs = append(typeStrs, typ.String())
		}
	}
	return strings.Join(typeStrs, " | ")
}
func (t *UnionType) Equals(other Type) bool {
	otherUnion, ok := other.(*UnionType)
	if !ok {
		return false
	}
	if len(t.Types) != len(otherUnion.Types) {
		return false
	}
	// Check if all types match (order-independent)
	for _, typ := range t.Types {
		found := false
		for _, otherTyp := range otherUnion.Types {
			if typ.Equals(otherTyp) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func (t *UnionType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// A union type is assignable to another type if all its members are assignable
	for _, typ := range t.Types {
		if !typ.IsAssignableTo(other) {
			return false
		}
	}
	return true
}

// Contains checks if the union contains a specific type
func (t *UnionType) Contains(typ Type) bool {
	for _, ut := range t.Types {
		if ut.Equals(typ) {
			return true
		}
	}
	return false
}

// IntersectionType represents an intersection of multiple types (T1 & T2)
type IntersectionType struct {
	Types []Type
}

func (t *IntersectionType) String() string {
	typeStrs := make([]string, 0, len(t.Types))
	for _, typ := range t.Types {
		if typ != nil {
			typeStrs = append(typeStrs, typ.String())
		}
	}
	return strings.Join(typeStrs, " & ")
}

func (t *IntersectionType) Equals(other Type) bool {
	otherIntersection, ok := other.(*IntersectionType)
	if !ok {
		return false
	}
	if len(t.Types) != len(otherIntersection.Types) {
		return false
	}
	// Check if all types match (order-independent)
	for _, typ := range t.Types {
		found := false
		for _, otherTyp := range otherIntersection.Types {
			if typ.Equals(otherTyp) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (t *IntersectionType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// An intersection type is assignable to a type if ANY of its members is assignable
	// Because the intersection has ALL the properties/capabilities of each member
	for _, typ := range t.Types {
		if typ.IsAssignableTo(other) {
			return true
		}
	}
	return false
}

// OptionalType represents an optional type (T | nil)
type OptionalType struct {
	BaseType Type
}

func (t *OptionalType) String() string {
	return fmt.Sprintf("%s?", t.BaseType.String())
}
func (t *OptionalType) Equals(other Type) bool {
	otherOpt, ok := other.(*OptionalType)
	if !ok {
		return false
	}
	return t.BaseType.Equals(otherOpt.BaseType)
}
func (t *OptionalType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Optional type is assignable to another optional with compatible base
	if otherOpt, ok := other.(*OptionalType); ok {
		return t.BaseType.IsAssignableTo(otherOpt.BaseType)
	}
	// Optional type T? should be assignable to union T | nil
	if otherUnion, ok := other.(*UnionType); ok {
		// Check if the union represents T | nil
		hasNil := false
		hasBaseType := false
		for _, typ := range otherUnion.Types {
			if _, isNil := typ.(*NilType); isNil {
				hasNil = true
			} else if t.BaseType.Equals(typ) || t.BaseType.IsAssignableTo(typ) {
				hasBaseType = true
			}
		}
		// If union is exactly T | nil (2 types), it's compatible with T?
		if hasNil && hasBaseType && len(otherUnion.Types) == 2 {
			return true
		}
	}
	// Optional is NOT assignable to non-optional (must unwrap first)
	return false
}

// GenericTypeAlias represents a generic type alias like type Nullable<T> = T | nil
type GenericTypeAlias struct {
	Name       string
	TypeParams []string       // e.g., ["T", "U"]
	Body       ast.Expression // the type expression with type parameters
}

func (t *GenericTypeAlias) String() string {
	params := strings.Join(t.TypeParams, ", ")
	return fmt.Sprintf("%s<%s>", t.Name, params)
}
func (t *GenericTypeAlias) Equals(other Type) bool {
	otherGeneric, ok := other.(*GenericTypeAlias)
	if !ok {
		return false
	}
	if t.Name != otherGeneric.Name {
		return false
	}
	if len(t.TypeParams) != len(otherGeneric.TypeParams) {
		return false
	}
	for i, param := range t.TypeParams {
		if param != otherGeneric.TypeParams[i] {
			return false
		}
	}
	return true
}
func (t *GenericTypeAlias) IsAssignableTo(other Type) bool {
	// Generic type aliases cannot be assigned directly; they must be instantiated first
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	return false
}

// TupleType represents a tuple type
type TupleType struct {
	Elements []Type
}

func (t *TupleType) String() string {
	elemStrs := make([]string, len(t.Elements))
	for i, elem := range t.Elements {
		elemStrs[i] = elem.String()
	}
	return fmt.Sprintf("(%s)", strings.Join(elemStrs, ", "))
}
func (t *TupleType) Equals(other Type) bool {
	otherTuple, ok := other.(*TupleType)
	if !ok {
		return false
	}
	if len(t.Elements) != len(otherTuple.Elements) {
		return false
	}
	for i, elem := range t.Elements {
		if !elem.Equals(otherTuple.Elements[i]) {
			return false
		}
	}
	return true
}
func (t *TupleType) IsAssignableTo(other Type) bool {
	if fitsUnionMember(t, other) {
		return true
	}
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	if otherTuple, ok := other.(*TupleType); ok {
		if len(t.Elements) != len(otherTuple.Elements) {
			return false
		}
		for i, elem := range t.Elements {
			if !elem.IsAssignableTo(otherTuple.Elements[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// User-Defined Types

// ClassType represents a class type
type ClassType struct {
	Name               string
	Parent             *ClassType               // Parent class (single inheritance)
	Properties         map[string]Type          // Instance properties
	Methods            map[string]*FunctionType // Instance methods
	StaticProperties   map[string]Type          // Static properties
	StaticMethods      map[string]*FunctionType // Static methods
	ReadonlyProps      map[string]bool          // Readonly property names
	AbstractMethods    map[string]bool          // Abstract method names
	PropertyVisibility map[string]string        // Property visibility (public, private, protected)
	MethodVisibility   map[string]string        // Method visibility (public, private, protected)
	Constructor        *FunctionType            // Constructor signature
	Implements         []*InterfaceType
	IsAbstract         bool // Whether class is abstract
	// Schema is the class's schema when it is lunar/schema's
	// @serializable.
	Schema *ast.Schema
	// InstanceDecorator names a class decorator that returns
	// InstanceOf<T> (a singleton): the class's name then holds an instance,
	// checked as one, and cannot construct.
	InstanceDecorator string
	Ambient           bool                     // Declared with `declare class`: foreign Lua
	MemberSyms        map[string]*Symbol       // Where each member is defined, for editors
	GenericParams     []string                 // Generic type parameter names (e.g., ["T", "U"])
	IndexSignature    *IndexSignature          // [key: KeyType]: ValueType
	Getters           map[string]*FunctionType // Property getters
	Setters           map[string]*FunctionType // Property setters
	GetterVisibility  map[string]string        // Getter visibility
	SetterVisibility  map[string]string        // Setter visibility
	// GenericOrigin and TypeArgs are set on an instantiation, Box<number>:
	// the generic class it came from, and its arguments, so a Box<T>
	// inside Box becomes Box<number> when T does.
	GenericOrigin *ClassType
	TypeArgs      []Type
}

func (t *ClassType) String() string {
	return t.Name
}
func (t *ClassType) Equals(other Type) bool {
	otherClass, ok := other.(*ClassType)
	if !ok {
		return false
	}
	return t.Name == otherClass.Name
}
func (t *ClassType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// A class fits a union that has a member it fits.
	if u, ok := other.(*UnionType); ok {
		for _, member := range u.Types {
			if member != nil && t.IsAssignableTo(member) {
				return true
			}
		}
		return false
	}
	if opt, ok := other.(*OptionalType); ok {
		return t.IsAssignableTo(opt.BaseType)
	}
	// Class is assignable to its parent class (inheritance)
	if otherClass, ok := other.(*ClassType); ok {
		current := t.Parent
		for current != nil {
			if current.Equals(otherClass) {
				return true
			}
			current = current.Parent
		}
	}
	// Class is assignable to interfaces it implements, a parent implements,
	// or one of those extends, and to any interface whose shape it has.
	if otherInterface, ok := other.(*InterfaceType); ok {
		for cl := t; cl != nil; cl = cl.Parent {
			for _, impl := range cl.Implements {
				if interfaceExtends(impl, otherInterface) {
					return true
				}
			}
		}
		return classHasShape(t, otherInterface)
	}
	return false
}

// interfaceExtends says whether i is target or extends it, at any depth.
func interfaceExtends(i, target *InterfaceType) bool {
	if i.Equals(target) {
		return true
	}
	for _, parent := range i.Extends {
		if interfaceExtends(parent, target) {
			return true
		}
	}
	return false
}

// classHasShape says whether instances of cl have every field and method
// iface requires, with fitting types.
func classHasShape(cl *ClassType, iface *InterfaceType) bool {
	if iface.Name == "" || len(iface.Properties)+len(iface.Methods) == 0 {
		return false
	}
	for name, want := range iface.Properties {
		if iface.OptionalProps[name] {
			continue
		}
		got, ok := cl.GetProperty(name)
		if !ok {
			if getter, has := cl.GetGetter(name); has {
				got, ok = getter.ReturnType, true
			}
		}
		if !ok || !got.IsAssignableTo(want) {
			return false
		}
	}
	for name, want := range iface.Methods {
		got, ok := cl.GetMethod(name)
		if !ok || !got.IsAssignableTo(want) {
			return false
		}
	}
	for _, parent := range iface.Extends {
		if !classHasShape(cl, parent) && !cl.IsAssignableTo(parent) {
			return false
		}
	}
	return true
}

// fitsUnionMember says whether t fits a union or optional target because
// it fits one of its members, or an intersection because it fits them all.
func fitsUnionMember(t, other Type) bool {
	switch o := other.(type) {
	case *IntersectionType:
		for _, m := range o.Types {
			if m == nil || !t.IsAssignableTo(m) {
				return false
			}
		}
		return len(o.Types) > 0
	case *UnionType:
		for _, m := range o.Types {
			if m != nil && t.IsAssignableTo(m) {
				return true
			}
		}
	case *OptionalType:
		return t.IsAssignableTo(o.BaseType)
	}
	return false
}

// isLiteralType says whether t is a literal type such as "a" or 1.
func isLiteralType(t Type) bool {
	switch t.(type) {
	case *StringLiteralType, *NumberLiteralType, *BooleanLiteralType:
		return true
	}
	return false
}

// GetProperty returns the type of a property (checks inheritance chain)
func (t *ClassType) GetProperty(name string) (Type, bool) {
	// Check own properties first
	if typ, ok := t.Properties[name]; ok {
		return typ, true
	}
	// Check parent class
	if t.Parent != nil {
		return t.Parent.GetProperty(name)
	}
	return nil, false
}

// GetMethod returns the type of a method (checks inheritance chain)
func (t *ClassType) GetMethod(name string) (*FunctionType, bool) {
	// Check own methods first
	if typ, ok := t.Methods[name]; ok {
		return typ, true
	}
	// Check parent class
	if t.Parent != nil {
		return t.Parent.GetMethod(name)
	}
	return nil, false
}

// EffectiveConstructor is the constructor a class is built with: its own,
// or, for a subclass without one, the nearest ancestor's, returning the
// subclass. Nil means a constructor that takes no arguments.
func (t *ClassType) EffectiveConstructor() *FunctionType {
	if t.Constructor != nil {
		return t.Constructor
	}
	for p := t.Parent; p != nil; p = p.Parent {
		if p.Constructor != nil {
			inherited := *p.Constructor
			inherited.ReturnType = t
			return &inherited
		}
	}
	return nil
}

// GetGetter returns a property getter, checking the inheritance chain.
func (t *ClassType) GetGetter(name string) (*FunctionType, bool) {
	if fn, ok := t.Getters[name]; ok {
		return fn, true
	}
	if t.Parent != nil {
		return t.Parent.GetGetter(name)
	}
	return nil, false
}

// GetSetter returns a property setter, checking the inheritance chain.
func (t *ClassType) GetSetter(name string) (*FunctionType, bool) {
	if fn, ok := t.Setters[name]; ok {
		return fn, true
	}
	if t.Parent != nil {
		return t.Parent.GetSetter(name)
	}
	return nil, false
}

// MemberNames lists every member reachable on the class or its instances,
// inherited ones included, for "did you mean" suggestions.
func (t *ClassType) MemberNames() []string {
	seen := map[string]bool{}
	for c := t; c != nil; c = c.Parent {
		for _, m := range []map[string]Type{c.Properties, c.StaticProperties} {
			for name := range m {
				seen[name] = true
			}
		}
		for _, m := range []map[string]*FunctionType{c.Methods, c.StaticMethods, c.Getters, c.Setters} {
			for name := range m {
				seen[name] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// GetStaticProperty returns the type of a static property
func (t *ClassType) GetStaticProperty(name string) (Type, bool) {
	for cl := t; cl != nil; cl = cl.Parent {
		if typ, ok := cl.StaticProperties[name]; ok {
			return typ, true
		}
	}
	return nil, false
}

// GetStaticMethod returns the type of a static method, inherited ones
// included: a subclass's table falls back to its parent's.
func (t *ClassType) GetStaticMethod(name string) (*FunctionType, bool) {
	for cl := t; cl != nil; cl = cl.Parent {
		if typ, ok := cl.StaticMethods[name]; ok {
			return typ, true
		}
	}
	return nil, false
}

// IsReadonly checks if a property is readonly (including inherited properties)
func (t *ClassType) IsReadonly(name string) bool {
	// Check own properties first
	if readonly, ok := t.ReadonlyProps[name]; ok {
		return readonly
	}

	// Check parent class
	if t.Parent != nil {
		return t.Parent.IsReadonly(name)
	}

	return false
}

// IsAbstractMethod checks if a method is abstract
func (t *ClassType) IsAbstractMethod(name string) bool {
	return t.AbstractMethods[name]
}

// GetPropertyVisibility returns the visibility of a property (checks inheritance chain)
func (t *ClassType) GetPropertyVisibility(name string) string {
	// Check own properties first
	if _, ok := t.Properties[name]; ok {
		if visibility, exists := t.PropertyVisibility[name]; exists {
			return visibility
		}
		return "public" // default
	}
	// Check parent class
	if t.Parent != nil {
		return t.Parent.GetPropertyVisibility(name)
	}
	return "public" // default
}

// GetMethodVisibility returns the visibility of a method (checks inheritance chain)
func (t *ClassType) GetMethodVisibility(name string) string {
	// Check own methods first
	if _, ok := t.Methods[name]; ok {
		if visibility, exists := t.MethodVisibility[name]; exists {
			return visibility
		}
		return "public" // default
	}
	// Check parent class
	if t.Parent != nil {
		return t.Parent.GetMethodVisibility(name)
	}
	return "public" // default
}

// IsChildOf checks if this class is a child (or descendant) of another class
func (t *ClassType) IsChildOf(other *ClassType) bool {
	if other == nil {
		return false
	}
	current := t.Parent
	for current != nil {
		if current.Equals(other) {
			return true
		}
		current = current.Parent
	}
	return false
}

// InterfaceType represents an interface type
type InterfaceType struct {
	Name       string
	Methods    map[string]*FunctionType
	Properties map[string]Type
	// Open is set for the type of an unannotated table literal: like a Lua
	// table, it gains a field when one is assigned, and a field it lacks
	// reads as any. Interfaces that are written down stay closed.
	Open bool
	// Metatable is set on an open table passed to setmetatable: what its
	// metatable gives (calls, operators) is not known, so it is allowed.
	Metatable      bool
	Extends        []*InterfaceType
	IndexSignature *IndexSignature // [key: KeyType]: ValueType
	ReadonlyProps  map[string]bool // Track readonly properties (for as const)
	StaticProps    map[string]bool // Track static properties
	StaticMethods  map[string]bool // Track static methods
	// OptionalProps are the properties a table literal may leave out:
	// written `name?: T`, or typed so that they admit nil (`name: T?`).
	OptionalProps map[string]bool
	// MemberSyms records where each member is defined, for editors.
	MemberSyms map[string]*Symbol
}

// requiredProperties returns every property the interface requires,
// including those inherited through extends, with their types.
func (t *InterfaceType) requiredProperties() map[string]Type {
	required := map[string]Type{}
	var collect func(*InterfaceType, map[*InterfaceType]bool)
	collect = func(it *InterfaceType, seen map[*InterfaceType]bool) {
		if it == nil || seen[it] {
			return
		}
		seen[it] = true
		for _, parent := range it.Extends {
			collect(parent, seen)
		}
		for name, typ := range it.Properties {
			if it.OptionalProps[name] {
				delete(required, name)
				continue
			}
			required[name] = typ
		}
	}
	collect(t, map[*InterfaceType]bool{})
	return required
}

// methodType looks a method up on the interface or what it extends.
func (t *InterfaceType) methodType(name string) (*FunctionType, bool) {
	if m, ok := t.Methods[name]; ok {
		return m, true
	}
	for _, parent := range t.Extends {
		if parent == nil {
			continue
		}
		if m, ok := parent.methodType(name); ok {
			return m, true
		}
	}
	return nil, false
}

// requiredMethods returns every method the interface requires, inherited
// ones included.
func (t *InterfaceType) requiredMethods() map[string]*FunctionType {
	out := map[string]*FunctionType{}
	var collect func(*InterfaceType, map[*InterfaceType]bool)
	collect = func(it *InterfaceType, seen map[*InterfaceType]bool) {
		if it == nil || seen[it] {
			return
		}
		seen[it] = true
		for _, parent := range it.Extends {
			collect(parent, seen)
		}
		for name, m := range it.Methods {
			out[name] = m
		}
	}
	collect(t, map[*InterfaceType]bool{})
	return out
}

// propertyType looks a property up on the interface or what it extends.
func (t *InterfaceType) propertyType(name string) (Type, bool) {
	if typ, ok := t.Properties[name]; ok {
		return typ, true
	}
	for _, parent := range t.Extends {
		if parent == nil {
			continue
		}
		if typ, ok := parent.propertyType(name); ok {
			return typ, true
		}
	}
	return nil, false
}

// IndexSignature represents an index signature like [key: string]: number
type IndexSignature struct {
	KeyType   Type // Usually string or number
	ValueType Type
}

func (t *InterfaceType) String() string {
	return t.Name
}
func (t *InterfaceType) Equals(other Type) bool {
	otherInterface, ok := other.(*InterfaceType)
	if !ok {
		return false
	}
	return t.Name == otherInterface.Name
}
func (t *InterfaceType) IsAssignableTo(other Type) bool {
	if fitsUnionMember(t, other) {
		return true
	}
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// Interface is assignable to interfaces it extends
	if otherInterface, ok := other.(*InterfaceType); ok {
		for _, ext := range t.Extends {
			if ext.Equals(otherInterface) {
				return true
			}
		}

		// Structural compatibility: every property the target requires,
		// inherited ones included, must be present with a compatible type.
		// This is what lets table literals be assigned to interface types.
		required := otherInterface.requiredProperties()
		for propName, propType := range required {
			myPropType, hasProperty := t.propertyType(propName)
			if !hasProperty {
				return false // Missing required property
			}
			if !myPropType.IsAssignableTo(propType) {
				return false // Property type mismatch
			}
		}

		// An optional property that is present still has to fit.
		for propName := range otherInterface.OptionalProps {
			if myPropType, has := t.propertyType(propName); has {
				if propType, ok := otherInterface.propertyType(propName); ok && !myPropType.IsAssignableTo(propType) {
					return false
				}
			}
		}

		// Check methods (if any required)
		for methodName, methodType := range otherInterface.Methods {
			myMethodType, hasMethod := t.Methods[methodName]
			if !hasMethod {
				return false // Missing required method
			}
			if !myMethodType.IsAssignableTo(methodType) {
				return false // Method type mismatch
			}
		}

		// If we have all required properties and methods, we're compatible
		return true
	}

	// Check if this interface (table literal) is assignable to a table type
	// e.g., { john = 95, jane = 87 } should be assignable to table<string, number>
	if otherTable, ok := other.(*TableType); ok {
		// A table literal's keys are identifiers, so the target has to accept
		// string keys.
		if !String.IsAssignableTo(otherTable.KeyType) {
			return false
		}

		// Check that all property types are assignable to the table's value type
		for _, propType := range t.Properties {
			if !propType.IsAssignableTo(otherTable.ValueType) {
				return false
			}
		}

		// Methods are function-valued fields; they have to fit the value type
		// too, rather than disqualifying the table outright.
		for _, methodType := range t.Methods {
			if !methodType.IsAssignableTo(otherTable.ValueType) {
				return false
			}
		}

		return true
	}

	// Check if this interface is assignable to a union type
	// An interface is assignable to a union if it's assignable to ANY of the union's members
	if otherUnion, ok := other.(*UnionType); ok {
		for _, memberType := range otherUnion.Types {
			if t.IsAssignableTo(memberType) {
				return true
			}
		}
		return false
	}

	return false
}

// GetMethod returns the type of a method
func (t *InterfaceType) GetMethod(name string) (*FunctionType, bool) {
	// Check own methods
	if method, ok := t.Methods[name]; ok {
		return method, true
	}
	// Check extended interfaces
	for _, ext := range t.Extends {
		if method, ok := ext.GetMethod(name); ok {
			return method, true
		}
	}
	return nil, false
}

// GetProperty returns the type of a property
func (t *InterfaceType) GetProperty(name string) (Type, bool) {
	// Check own properties
	if prop, ok := t.Properties[name]; ok {
		return prop, true
	}
	// Check extended interfaces
	for _, ext := range t.Extends {
		if prop, ok := ext.GetProperty(name); ok {
			return prop, true
		}
	}
	return nil, false
}

// NamespaceType represents a namespace that contains other types and functions
type NamespaceType struct {
	Name    string
	Members map[string]Type // Types, functions, classes, etc. in the namespace
	// Ambient is set for `declare namespace`, whose members are complete,
	// so a member it does not list is an error rather than 'any'.
	Ambient bool
	// MemberSyms records where each member is defined, for editors.
	MemberSyms map[string]*Symbol
}

func (t *NamespaceType) String() string {
	return t.Name
}
func (t *NamespaceType) Equals(other Type) bool {
	otherNs, ok := other.(*NamespaceType)
	if !ok {
		return false
	}
	return t.Name == otherNs.Name
}
func (t *NamespaceType) IsAssignableTo(other Type) bool {
	// A namespace is a table of its members at run time: print(json) and
	// local m: any = json hold it as one.
	switch o := other.(type) {
	case *AnyType, *UnknownType:
		return true
	case *TableType:
		_, anyValue := o.ValueType.(*AnyType)
		return anyValue && String.IsAssignableTo(o.KeyType)
	}
	return t.Equals(other)
}

// GetMember returns a member of the namespace by name
func (t *NamespaceType) GetMember(name string) (Type, bool) {
	if member, ok := t.Members[name]; ok {
		return member, true
	}
	return nil, false
}

// EnumType represents an enum type
type EnumType struct {
	Name       string
	Members    map[string]Type
	MemberSyms map[string]*Symbol // where each member is defined, for editors
	// Strings is set when the members' values are strings; otherwise they
	// are numbers. A member is its value, so it fits that base type.
	Strings bool
	// Order is the members in the order declared; StringValues each one's
	// value when it is a string literal.
	Order        []string
	StringValues map[string]string
	// NumberValues are the members' values when they are numbers.
	NumberValues map[string]float64
}

func (t *EnumType) String() string {
	return t.Name
}
func (t *EnumType) Equals(other Type) bool {
	otherEnum, ok := other.(*EnumType)
	if !ok {
		return false
	}
	return t.Name == otherEnum.Name
}
func (t *EnumType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	// Color.Red is a number (or a string), and passes for one; not for
	// another enum.
	if _, isString := other.(*StringType); isString && t.Strings {
		return true
	}
	if _, isNumber := other.(*NumberType); isNumber && !t.Strings {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// An enum fits a union that lists it, which is what an optional enum
	// parameter (Priority?) resolves to.
	if union, ok := other.(*UnionType); ok {
		for _, member := range union.Types {
			if t.IsAssignableTo(member) {
				return true
			}
		}
	}
	return false
}

// HasMember checks if the enum has a specific member
func (t *EnumType) HasMember(name string) bool {
	_, ok := t.Members[name]
	return ok
}

// GetMemberType returns the type of an enum member
func (t *EnumType) GetMemberType(name string) (Type, bool) {
	typ, ok := t.Members[name]
	return typ, ok
}

// GenericType represents a generic type parameter
type GenericType struct {
	Name       string
	Constraint Type // Optional constraint
}

func (t *GenericType) String() string {
	if t.Constraint != nil {
		return fmt.Sprintf("%s: %s", t.Name, t.Constraint.String())
	}
	return t.Name
}
func (t *GenericType) Equals(other Type) bool {
	otherGeneric, ok := other.(*GenericType)
	if !ok {
		return false
	}
	return t.Name == otherGeneric.Name
}
func (t *GenericType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// If there's a constraint, check if it's assignable
	if t.Constraint != nil {
		return t.Constraint.IsAssignableTo(other)
	}
	return false
}

// Utility functions

// IsNumericType checks if a type is numeric
func IsNumericType(t Type) bool {
	switch typ := t.(type) {
	case *NumberType, *NumberLiteralType:
		return true
	case *EnumType:
		return !typ.Strings
	case *UnionType:
		// 1 | 2 | 3 is a number whichever it is.
		for _, m := range typ.Types {
			if m == nil || !IsNumericType(m) {
				return false
			}
		}
		return len(typ.Types) > 0
	}
	return false
}

// IsStringType checks if a type is a string
func IsStringType(t Type) bool {
	_, ok := t.(*StringType)
	if ok {
		return true
	}
	_, ok = t.(*StringLiteralType)
	return ok
}

// IsBooleanType checks if a type is boolean (or a type guard, which acts like boolean)
func IsBooleanType(t Type) bool {
	_, ok := t.(*BooleanType)
	if ok {
		return true
	}
	_, ok = t.(*TypeGuardType)
	return ok
}

// IsNilType checks if a type is nil
func IsNilType(t Type) bool {
	_, ok := t.(*NilType)
	return ok
}

// IsVoidType checks if a type is void
func IsVoidType(t Type) bool {
	_, ok := t.(*VoidType)
	return ok
}

// Commonly used type instances
var (
	Number  = &NumberType{}
	String  = &StringType{}
	Boolean = &BooleanType{}
	Nil     = &NilType{}
	Void    = &VoidType{}
	Any     = &AnyType{}
	Never   = &NeverType{}
	Unknown = &UnknownType{}
)

// NeverType represents a type that never occurs (bottom type)
// Used for functions that never return (throw/infinite loop) or impossible branches
type NeverType struct{}

func (t *NeverType) String() string { return "never" }
func (t *NeverType) Equals(other Type) bool {
	_, ok := other.(*NeverType)
	return ok
}
func (t *NeverType) IsAssignableTo(other Type) bool {
	// never is assignable to everything (it's the bottom type)
	return true
}

// UnknownType represents an unknown type (top type, safer than any)
// Values must be narrowed before use
type UnknownType struct{}

func (t *UnknownType) String() string { return "unknown" }
func (t *UnknownType) Equals(other Type) bool {
	_, ok := other.(*UnknownType)
	return ok
}
func (t *UnknownType) IsAssignableTo(other Type) bool {
	// unknown can only be assigned to unknown or any
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	return false
}

// KeyofType represents the keyof operator result
// keyof T returns a union of string literal types representing the keys of T
type KeyofType struct {
	ObjectType Type
}

func (t *KeyofType) String() string {
	return fmt.Sprintf("keyof %s", t.ObjectType.String())
}
func (t *KeyofType) Equals(other Type) bool {
	otherKeyof, ok := other.(*KeyofType)
	if !ok {
		return false
	}
	return t.ObjectType.Equals(otherKeyof.ObjectType)
}
func (t *KeyofType) IsAssignableTo(other Type) bool {
	if t.Equals(other) {
		return true
	}
	if _, isAny := other.(*AnyType); isAny {
		return true
	}
	if _, isUnknown := other.(*UnknownType); isUnknown {
		return true
	}
	// keyof resolves to a union of string literals, check if that's assignable
	// This would require resolving the keyof first, which happens during type checking
	return false
}

// GenericInterfaceType is a generic interface (interface Box<T>) before it
// is given type arguments. Instantiate builds Box<number>, once per set of
// arguments, in the checker that declared it, so the names its fields use
// resolve there even when it is imported elsewhere.
type GenericInterfaceType struct {
	Name        string
	Params      []string
	Instantiate func(args []Type) *InterfaceType
}

func (t *GenericInterfaceType) String() string {
	return t.Name + "<" + strings.Join(t.Params, ", ") + ">"
}
func (t *GenericInterfaceType) Equals(other Type) bool {
	o, ok := other.(*GenericInterfaceType)
	return ok && o.Name == t.Name
}
func (t *GenericInterfaceType) IsAssignableTo(other Type) bool {
	switch other.(type) {
	case *AnyType, *UnknownType:
		return true
	}
	return t.Equals(other)
}
