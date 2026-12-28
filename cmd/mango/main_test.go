// Copyright 2026 Pouya Vedadiyan. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// env returns a getenv function backed by vars.
func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

// parseGenerated parses the generated file at path.
func parseGenerated(t *testing.T, path string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("%s does not parse: %v", path, err)
	}
	return file
}

// constValue returns the string value of the constant name in file.
func constValue(t *testing.T, file *ast.File, name string) string {
	t.Helper()
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			if vs.Names[0].Name != name {
				continue
			}
			value, err := strconv.Unquote(vs.Values[0].(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			return value
		}
	}
	t.Fatalf("constant %s not found", name)
	return ""
}

// TestRun_GoGenerate checks that, run as go generate runs it, mango writes
// the Go code and validator of every schema in $GOFILE.
func TestRun_GoGenerate(t *testing.T) {
	out := t.TempDir()
	vars := map[string]string{
		"GOFILE":    filepath.Join("testdata", "user.go"),
		"GOPACKAGE": "models",
	}
	if err := run([]string{"-out", out}, env(vars), io.Discard); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"user", "audit_log"} {
		for _, suffix := range []string{".autogen.go", ".schema.autogen.go", ".index.autogen.go"} {
			path := filepath.Join(out, name+suffix)
			file := parseGenerated(t, path)
			if file.Name.Name != "models" {
				t.Errorf("%s: package %s, want models", path, file.Name.Name)
			}
			if !ast.IsGenerated(file) {
				t.Errorf("%s: missing the generated-code header", path)
			}
		}
	}

	validator := constValue(t, parseGenerated(t, filepath.Join(out, "user.schema.autogen.go")), "USER_JSON_SCHEMA")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(validator), &decoded); err != nil {
		t.Fatalf("USER_JSON_SCHEMA is not valid JSON: %v\n%s", err, validator)
	}
	if _, ok := decoded["$jsonSchema"]; !ok {
		t.Fatalf("USER_JSON_SCHEMA has no $jsonSchema:\n%s", validator)
	}

	source, err := os.ReadFile(filepath.Join(out, "user.autogen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "type User bson.D") {
		t.Fatalf("user.autogen.go does not declare User:\n%s", source)
	}
}

// TestRun_FileArgumentsAndSchemaPackage checks that file arguments are used
// instead of $GOFILE and that, without $GOPACKAGE, the schema file's
// package is used.
func TestRun_FileArgumentsAndSchemaPackage(t *testing.T) {
	out := t.TempDir()
	vars := map[string]string{"GOFILE": "missing.go"}
	if err := run([]string{"-out", out, filepath.Join("testdata", "user.go")}, env(vars), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := parseGenerated(t, filepath.Join(out, "user.autogen.go")).Name.Name; got != "schemas" {
		t.Fatalf("package %s, want schemas", got)
	}
}

// TestRun_PackageFlagOverridesEnvironment checks that -package takes
// precedence over $GOPACKAGE.
func TestRun_PackageFlagOverridesEnvironment(t *testing.T) {
	out := t.TempDir()
	vars := map[string]string{"GOFILE": filepath.Join("testdata", "user.go"), "GOPACKAGE": "models"}
	if err := run([]string{"-out", out, "-package", "dto"}, env(vars), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := parseGenerated(t, filepath.Join(out, "user.autogen.go")).Name.Name; got != "dto" {
		t.Fatalf("package %s, want dto", got)
	}
}

// TestRun_ValidatorDisabled checks that -validator=false skips the
// validator files.
func TestRun_ValidatorDisabled(t *testing.T) {
	out := t.TempDir()
	vars := map[string]string{"GOFILE": filepath.Join("testdata", "user.go")}
	if err := run([]string{"-out", out, "-validator=false"}, env(vars), io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "user.autogen.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "user.schema.autogen.go")); !os.IsNotExist(err) {
		t.Fatalf("validator file written with -validator=false: %v", err)
	}
}

// TestRun_NoInput checks that mango fails without file arguments or
// $GOFILE.
func TestRun_NoInput(t *testing.T) {
	if err := run(nil, env(nil), io.Discard); err == nil {
		t.Fatal("no error without input files")
	}
}

// TestRun_NoSchemas checks that a file without schemas is reported.
func TestRun_NoSchemas(t *testing.T) {
	err := run([]string{"-out", t.TempDir(), filepath.Join("testdata", "empty.go")}, env(nil), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "no schemas found") {
		t.Fatalf("got %v, want a no schemas found error", err)
	}
}

// TestRun_Deterministic checks that generating twice gives identical files,
// so go generate does not rewrite unchanged schemas.
func TestRun_Deterministic(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	vars := map[string]string{"GOFILE": filepath.Join("testdata", "user.go")}
	for _, out := range []string{first, second} {
		if err := run([]string{"-out", out}, env(vars), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		a, err := os.ReadFile(filepath.Join(first, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(second, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if string(a) != string(b) {
			t.Errorf("%s differs between runs", entry.Name())
		}
	}
}

// TestRun_Errors checks that every problem with the arguments, the schema
// file or the output directory is an error.
func TestRun_Errors(t *testing.T) {
	// The schema files are inside the module, so that they can import the
	// package static. The go tool ignores testdata.
	dir, err := os.MkdirTemp("testdata", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		source := "package schemas\n\nimport \"github.com/vedadiyan/mango/static\"\n\n" + body
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	// A directory with the name of the validator cannot be written to.
	blocked := t.TempDir()
	if err := os.Mkdir(filepath.Join(blocked, "user.schema.autogen.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	blockedIndexes := t.TempDir()
	if err := os.Mkdir(filepath.Join(blockedIndexes, "user.index.autogen.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	user := filepath.Join("testdata", "user.go")

	cases := map[string][]string{
		"unknown flag":        {"-unknown"},
		"missing file":        {filepath.Join(dir, "missing.go")},
		"invalid schema":      {write("variable.go", "var n = 1\n\nfunc DefineX() static.Schema { return static.Schema{Conditions: static.Conditions{{\"a\": n}}} }")},
		"invalid name":        {write("name.go", "func DefineX() (string, static.Schema) { return \"1x\", static.Schema{} }")},
		"no type":             {write("type.go", "func DefineX() static.Schema { return static.Schema{Properties: static.Properties{\"a\": static.Scalar{}}} }")},
		"unknown index key":   {write("index.go", "func DefineX() static.Schema { return static.Schema{Indexes: static.Indexes{{Keys: static.Keys{{Field: \"a\"}}}}} }")},
		"same schema twice":   {write("twice.go", "func DefineX() static.Schema { return static.Schema{} }\nfunc DefineY() (string, static.Schema) { return \"x\", static.Schema{} }")},
		"same field names":    {write("fields.go", "func DefineX() static.Schema { return static.Schema{Properties: static.Properties{\"a_b\": static.Composite{}, \"aB\": static.Composite{}}} }")},
		"function name taken": {write("taken.go", "func DefineX() static.Schema { return static.Schema{Properties: static.Properties{\"indexes\": static.Composite{}}} }")},
		"blocked indexes":     {"-out", blockedIndexes, user},
		"invalid package":     {"-package", "no name", user},
		"missing directory":   {"-out", filepath.Join(dir, "missing"), user},
		"blocked validator":   {"-out", blocked, user},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if err := run(append([]string{"-out", t.TempDir()}, args...), env(nil), io.Discard); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

// TestRun_ValidatorWithBackquote checks that a validator that a raw string
// cannot hold is quoted, and that files are written next to the schema by
// default.
func TestRun_ValidatorWithBackquote(t *testing.T) {
	dir, err := os.MkdirTemp("testdata", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "x.go")
	source := "package schemas\n\nimport \"github.com/vedadiyan/mango/static\"\n\nfunc DefineX() static.Schema { return static.Schema{Title: \"a`b\"} }\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{path}, env(nil), io.Discard); err != nil {
		t.Fatal(err)
	}
	validator := constValue(t, parseGenerated(t, filepath.Join(dir, "x.schema.autogen.go")), "X_JSON_SCHEMA")
	if !strings.Contains(validator, "a`b") {
		t.Fatalf("the title is lost:\n%s", validator)
	}
}

// TestRun_FilesTurnedOff checks that -validator=false and -indexes=false each
// leave out only their own file.
func TestRun_FilesTurnedOff(t *testing.T) {
	cases := map[string]string{"-validator=false": "user.schema.autogen.go", "-indexes=false": "user.index.autogen.go"}
	for flag, missing := range cases {
		out := t.TempDir()
		if err := run([]string{"-out", out, flag, filepath.Join("testdata", "user.go")}, env(nil), io.Discard); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"user.autogen.go", "user.schema.autogen.go", "user.index.autogen.go"} {
			if _, err := os.Stat(filepath.Join(out, name)); (err == nil) != (name != missing) {
				t.Errorf("%s: %s: %v", flag, name, err)
			}
		}
	}
}
