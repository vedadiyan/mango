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

// Resolved
// P1: decimal constants that float64 can't represent exactly are rejected.
func TestP1_InexactFloat(t *testing.T) {
	_, err := schemas(t, header+`func DefinePrice() static.Schema {
	return static.Schema{Properties: static.Properties{
		"price": static.Scalar{Type: []static.BasicType{static.TypeDouble}, MultipleOf: 0.1},
	}}
}`)
	if err != nil {
		t.Fatalf("MultipleOf: 0.1 rejected: %v", err)
	}
}

// Resolved
// P2: negative numbers are rejected.
func TestP2_NegativeNumber(t *testing.T) {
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

// Resolved
// P3: an imaginary literal panics.
func TestP3_ImaginaryLiteral(t *testing.T) {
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

// Unsupported
// P4: complex constants always fail to parse.
func TestP4_ComplexConstant(t *testing.T) {
	_, err := schemas(t, header+`const z = 1 + 2i

func DefineX() static.Schema {
	return static.Schema{Conditions: static.Conditions{{"z": z}}}
}`)
	if err != nil {
		t.Fatalf("complex constant rejected: %v", err)
	}
}

// Unsupported
// P5: only one file is type-checked, so cross-file references fail.
func TestP5_MultiFilePackage(t *testing.T) {
	path := writePkg(t, map[string]string{
		"a.go": header + `func DefineUser() static.Schema {
	return static.Schema{Properties: static.Properties{
		"name": static.Scalar{Type: []static.BasicType{static.TypeString}, MaxLen: maxName},
	}}
}`,
		"b.go": "package schemas\n\nconst maxName = 64\n",
	})
	if _, err := Parse(path); err != nil {
		t.Fatalf("Parse failed on a two-file package: %v", err)
	}
}

// Resolved
// P6: arrays of enums are not recognised as arrays.
func TestP6_ArrayOfEnum(t *testing.T) {
	name := "github.com/vedadiyan/mango/static.Array[github.com/vedadiyan/mango/static.Enum[github.com/vedadiyan/mango/static.String]]"
	if !isArray(name) {
		t.Fatal("Array[Enum[String]] is not recognised as an array")
	}
}

// Resolved
// S1: explicit schema names keep their quotes.
func TestS1_NameKeepsQuotes(t *testing.T) {
	out, err := schemas(t, header+`func DefineUser() (string, static.Schema) {
	return "users", static.Schema{}
}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "users" {
		t.Fatalf("name = %q, want %q", out[0].Name, "users")
	}
}

// Unsupported
// S2: an ordinary exported constructor aborts schema discovery.
func TestS2_UnrelatedConstructor(t *testing.T) {
	out, err := schemas(t, header+`type Config struct{ N int }

func NewConfig() Config { return Config{N: 1} }

func DefineUser() static.Schema { return static.Schema{} }`)
	if err != nil {
		t.Fatalf("unrelated constructor aborted discovery: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("found %d schemas, want 1", len(out))
	}
}

// Resolved
// S3: valid functions make discovery panic.
func TestS3_PanicsOnValidFuncs(t *testing.T) {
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

// Unsupported
// S4: methods are picked up as schema definitions.
func TestS4_MethodsIncluded(t *testing.T) {
	out, err := schemas(t, header+`type svc struct{}

func (svc) DefineUser() static.Schema { return static.Schema{} }`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("method svc.DefineUser was collected as a schema")
	}
}
