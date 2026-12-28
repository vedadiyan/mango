package codegen

import (
	"os"
	"path/filepath"
	"testing"
)

func catch(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

// writePkg writes the given files into a fresh package directory inside the
// module (so github.com/vedadiyan/mango/static resolves) and returns the
// path of the first file.
func writePkg(t *testing.T, files map[string]string) string {
	t.Helper()
	// testdata is ignored by the go tool but stays inside the module, so
	// the schema can import github.com/vedadiyan/mango/static.
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	first := ""
	for name, src := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if first == "" || name < filepath.Base(first) {
			first = p
		}
	}
	return first
}

func schemas(t *testing.T, src string) ([]Schema, error) {
	t.Helper()
	pc, err := Parse(writePkg(t, map[string]string{"a.go": src}))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var out []Schema
	if p := catch(func() { out, err = GetSchemas(pc) }); p != nil {
		t.Fatalf("GetSchemas panicked: %v", p)
	}
	return out, err
}

const header = "package schemas\n\nimport \"github.com/vedadiyan/mango/static\"\n\n"

// TestParse_InexactFloatConstant checks that decimal constants such as 0.1
// are accepted.
func TestParse_InexactFloatConstant(t *testing.T) {
	_, err := schemas(t, header+`func DefinePrice() static.Schema {
	return static.Schema{Properties: static.Properties{
		"price": static.Scalar{Type: []static.BasicType{static.TypeDouble}, MultipleOf: 0.1},
	}}
}`)
	if err != nil {
		t.Fatalf("MultipleOf: 0.1 rejected: %v", err)
	}
}

// TestParse_NegativeNumber checks that negative numbers are accepted.
func TestParse_NegativeNumber(t *testing.T) {
	x, err := schemas(t, header+`func DefineTemp() static.Schema {
	return static.Schema{Properties: static.Properties{
		"celsius": static.Scalar{Type: []static.BasicType{static.TypeInt}, Min: -40},
	}}
}`)

	_ = x
	if err != nil {
		t.Fatalf("Min: -40 rejected: %v", err)
	}
}

// TestParse_ImaginaryLiteralDoesNotPanic checks that an imaginary literal in
// a condition does not panic.
func TestParse_ImaginaryLiteralDoesNotPanic(t *testing.T) {
	pc, err := Parse(writePkg(t, map[string]string{"a.go": header + `func DefineX() static.Schema {
	return static.Schema{Conditions: static.Conditions{{"z": 2i}}}
}`}))
	if err != nil {
		t.Fatal(err)
	}
	if p := catch(func() { GetSchemas(pc) }); p != nil {
		t.Fatalf("GetSchemas panicked on 2i: %v", p)
	}
}

// TestIsArray_ArrayOfEnum checks that an array of enums is recognised as an
// array.
func TestIsArray_ArrayOfEnum(t *testing.T) {
	name := "github.com/vedadiyan/mango/static.Array[github.com/vedadiyan/mango/static.Enum[github.com/vedadiyan/mango/static.String]]"
	if !isArray(name) {
		t.Fatal("Array[Enum[String]] is not recognised as an array")
	}
}

// TestGetSchemas_ExplicitName checks that an explicit schema name is
// unquoted and converted to PascalCase.
func TestGetSchemas_ExplicitName(t *testing.T) {
	out, err := schemas(t, header+`func DefineUser() (string, static.Schema) {
	return "users", static.Schema{}
}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Users" {
		t.Fatalf("name = %q, want %q", out[0].Name, "Users")
	}
}

// TestGetSchemas_ValidFuncsDoNotPanic checks that functions without a body,
// or with a bare return, are skipped.
func TestGetSchemas_ValidFuncsDoNotPanic(t *testing.T) {
	cases := map[string]string{
		"no body":      "func Asm() int // implemented in assembly",
		"naked return": "func Named() (n int) { return }",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			src := header + body + "\n\nvar _ = static.Schema{}\n"
			pc, err := Parse(writePkg(t, map[string]string{"a.go": src}))
			if err != nil {
				t.Fatal(err)
			}
			if p := catch(func() { GetSchemas(pc) }); p != nil {
				t.Fatalf("GetSchemas panicked: %v", p)
			}
		})
	}
}

// TestGetSchemas_DefaultName checks that a schema named after its function
// keeps that name without the Define prefix.
func TestGetSchemas_DefaultName(t *testing.T) {
	out, err := schemas(t, header+`func DefineExport() static.Schema { return static.Schema{} }`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Export" {
		t.Fatalf("name = %q, want %q", out[0].Name, "Export")
	}
}
