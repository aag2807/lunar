package codegen

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"lunar/internal/ast"
)

// schemaLiteral writes a schema the checker built (for schemaOf<T>() and
// @serializable) as the table lunar/schema reads:
// { k = "object", name = "SaveGame", fields = { { name = "map", t = { k =
// "string" }, default = "docks" }, ... } }. A class is reached through a
// function, as it may be declared later in the module than the schema.
func (g *Generator) schemaLiteral(s *ast.Schema) string {
	parts := []string{`k = "` + s.Kind + `"`}
	switch s.Kind {
	case "object":
		if s.Name != "" {
			parts = append(parts, `name = "`+g.escapeLuaString(s.Name)+`"`)
		}
		if s.Version != nil {
			parts = append(parts, "version = "+g.generateExpression(s.Version))
		}
		fields := make([]string, len(s.Fields))
		for i, f := range s.Fields {
			fields[i] = g.schemaField(f)
		}
		parts = append(parts, "fields = { "+strings.Join(fields, ", ")+" }")
	case "class":
		parts = append(parts, "class = function() return "+s.Class+" end")
	case "array", "map":
		parts = append(parts, "of = "+g.schemaLiteral(s.Of))
	case "union":
		members := make([]string, len(s.Members))
		for i, m := range s.Members {
			members[i] = g.schemaLiteral(m)
		}
		parts = append(parts, "of = { "+strings.Join(members, ", ")+" }")
	case "enum":
		values := make([]string, len(s.Values))
		for i, v := range s.Values {
			values[i] = g.schemaValue(v)
		}
		parts = append(parts, "values = { "+strings.Join(values, ", ")+" }")
	case "literal":
		parts = append(parts, "value = "+g.schemaValue(s.Values[0]))
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func (g *Generator) schemaField(f *ast.SchemaField) string {
	parts := []string{`name = "` + g.escapeLuaString(f.Name) + `"`}
	if f.Type != nil {
		parts = append(parts, "t = "+g.schemaLiteral(f.Type))
	}
	if f.Default != nil {
		parts = append(parts, "default = "+g.generateExpression(f.Default))
	}
	if f.Optional {
		parts = append(parts, "optional = true")
	}
	if f.Transient {
		parts = append(parts, "transient = true")
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// schemaValue writes an enum's or a literal's value.
func (g *Generator) schemaValue(v any) string {
	switch x := v.(type) {
	case string:
		return `"` + g.escapeLuaString(x) + `"`
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'g', 17, 64)
	}
	return fmt.Sprint(v)
}
