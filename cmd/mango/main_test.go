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
		for _, suffix := range []string{".autogen.go", ".validator.autogen.go"} {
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

	validator := constValue(t, parseGenerated(t, filepath.Join(out, "user.validator.autogen.go")), "UserJSONSchema")
	var decoded map[string]any
	if err := json.Unmarshal([]byte(validator), &decoded); err != nil {
		t.Fatalf("UserJSONSchema is not valid JSON: %v\n%s", err, validator)
	}
	if _, ok := decoded["$jsonSchema"]; !ok {
		t.Fatalf("UserJSONSchema has no $jsonSchema:\n%s", validator)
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
	if _, err := os.Stat(filepath.Join(out, "user.validator.autogen.go")); !os.IsNotExist(err) {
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
