package generators

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"

	"github.com/vedadiyan/mango/internal/codegen"
)

// TestGenerate_ExampleSchema runs the full pipeline on testdata/export.go:
// it generates Go code and a validator for every schema, then checks that
// the Go code parses and the validator is valid JSON.
func TestGenerate_ExampleSchema(t *testing.T) {
	pc, err := codegen.Parse(filepath.Join("testdata", "export.go"))
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := codegen.GetSchemas(pc)
	if err != nil {
		t.Fatal(err)
	}
	if len(schemas) == 0 {
		t.Fatal("no schemas found in testdata/export.go")
	}

	dir := t.TempDir()
	for _, s := range schemas {
		model, err := ToBsonSchema(s.TypedParam)
		if err != nil {
			t.Fatalf("%s: ToBsonSchema: %v", s.Name, err)
		}
		validator, err := ToMongoValidationSchema(model)
		if err != nil {
			t.Fatalf("%s: ToMongoValidationSchema: %v", s.Name, err)
		}
		if !json.Valid([]byte(validator)) {
			t.Fatalf("%s: validator is not valid JSON:\n%s", s.Name, validator)
		}

		types, err := ToGoTypeModel(s.TypedParam, []string{s.Name}, false)
		if err != nil {
			t.Fatalf("%s: ToGoTypeModel: %v", s.Name, err)
		}
		GoGenRender(dir, s.Name, "export", types)

		file := filepath.Join(dir, s.Name+".autogen.go")
		if _, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.AllErrors); err != nil {
			t.Fatalf("%s: generated code does not parse: %v", s.Name, err)
		}
	}
}
