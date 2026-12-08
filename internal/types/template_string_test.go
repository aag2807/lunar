package types

import (
	"lunar/internal/lexer"
	"lunar/internal/parser"
	"testing"
)

func TestTemplateStringBasic(t *testing.T) {
	input := `
local name = "World"
local greeting: string = ` + "`Hello ${name}`" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringWithNumber(t *testing.T) {
	input := `
local age = 25
local message: string = ` + "`You are ${age} years old`" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringMultipleExpressions(t *testing.T) {
	input := `
local firstName = "John"
local lastName = "Doe"
local age = 30
local bio: string = ` + "`${firstName} ${lastName} is ${age} years old`" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringNoInterpolation(t *testing.T) {
	input := `
local message: string = ` + "`Just a plain string`" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringWithExpression(t *testing.T) {
	input := `
local x = 5
local y = 10
local result: string = ` + "`${x} + ${y} = ${x + y}`" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringInFunctionCall(t *testing.T) {
	input := `
function greet(message: string): void
	print(message)
end

local name = "Alice"
greet(` + "`Hello, ${name}!`" + `)
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringNested(t *testing.T) {
	input := `
local obj = {name = "Test", value = 42}
local result: string = ` + "`Object: ${obj.name} with value ${obj.value}`" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

func TestTemplateStringEmpty(t *testing.T) {
	input := `
local empty: string = ` + "``" + `
`

	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()

	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}

	checker := NewChecker()
	errors := checker.Check(statements)

	if len(errors) > 0 {
		t.Errorf("Expected no type errors, got %d:", len(errors))
		for _, err := range errors {
			t.Errorf("  %s", err.Message)
		}
	}
}

// ${#xs} is a length: a template's expression is lexed as a fragment, not
// as a chunk whose first line may be a "#!" line.
func TestTemplateStringLengthOperator(t *testing.T) {
	input := "local xs: number[] = { 1, 2 }\nlocal s: string = `${#xs} items, first ${xs[1]}`\n"
	l := lexer.New(input)
	p := parser.New(l)
	statements := p.Parse()
	if len(p.Errors()) > 0 {
		t.Fatalf("Parser errors: %v", p.Errors())
	}
	if errs := NewChecker().Check(statements); len(errs) > 0 {
		t.Fatalf("type errors: %v", errs[0].Message)
	}
}
