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

// Command mango generates Go types, MongoDB validators and indexes from
// schema definitions.
//
// It is meant to be run by go generate. Add a directive to the file that
// declares the schemas:
//
//	//go:generate go run github.com/vedadiyan/mango/cmd/mango
//
// or, with mango registered as a tool (go get -tool
// github.com/vedadiyan/mango/cmd/mango):
//
//	//go:generate go tool mango
//
// Without file arguments, mango reads the file named by $GOFILE, which go
// generate sets. For every schema in a file it writes, next to the file:
//
//   - name.autogen.go with the Go types, setters, getters and field structs;
//   - name.schema.autogen.go with a NAME_JSON_SCHEMA constant holding the
//     MongoDB validator (unless -validator=false);
//   - name.index.autogen.go with a NameIndexes function returning the indexes
//     (unless -indexes=false).
//
// where name is the snake_case schema name. Generated code is in the package
// named by -package, else $GOPACKAGE, else the schema file's package.
//
// Usage:
//
//	mango [flags] [file ...]
//
// Flags:
//
//	-out dir         write generated files to dir instead of next to each file
//	-package name    package name of the generated code
//	-validator       generate validator constants (default true)
//	-indexes         generate index functions (default true)
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/iancoleman/strcase"
	"github.com/vedadiyan/mango/internal/codegen"
	"github.com/vedadiyan/mango/internal/codegen/generators"
)

// config holds the command line settings of a run.
type config struct {
	// out is the output directory. If empty, it is the directory of each file.
	out string
	// pkg is the package of the generated code. If empty, it is the package of
	// each file.
	pkg string
	// validator reports whether to generate validator constants.
	validator bool
	// indexes reports whether to generate index functions.
	indexes bool
	// files are the schema files to read.
	files []string
}

// main runs mango and exits with status 1 if it fails.
func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "mango:", err)
		os.Exit(1)
	}
}

// run parses args, reading defaults from getenv, and generates code for
// each schema file. Usage and flag errors are written to stderr.
func run(args []string, getenv func(string) string, stderr io.Writer) error {
	cfg, err := parseFlags(args, getenv, stderr)
	if err != nil {
		return err
	}
	for _, file := range cfg.files {
		if err := generateFile(cfg, file); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return nil
}

// parseFlags reads the settings from args, with $GOPACKAGE and $GOFILE as
// defaults. Usage and flag errors are written to stderr.
func parseFlags(args []string, getenv func(string) string, stderr io.Writer) (*config, error) {
	cfg := &config{}
	fs := flag.NewFlagSet("mango", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: mango [flags] [file ...]")
		fs.PrintDefaults()
	}
	fs.StringVar(&cfg.out, "out", "", "write generated files to `dir` instead of next to each file")
	fs.StringVar(&cfg.pkg, "package", getenv("GOPACKAGE"), "package `name` of the generated code")
	fs.BoolVar(&cfg.validator, "validator", true, "generate validator constants")
	fs.BoolVar(&cfg.indexes, "indexes", true, "generate index functions")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	cfg.files = fs.Args()
	if len(cfg.files) == 0 {
		gofile := getenv("GOFILE")
		if gofile == "" {
			fs.Usage()
			return nil, errors.New("no input files and $GOFILE is not set")
		}
		cfg.files = []string{gofile}
	}
	return cfg, nil
}

// generateFile generates code for every schema declared in file.
func generateFile(cfg *config, file string) error {
	pc, err := codegen.Parse(file)
	if err != nil {
		return err
	}
	schemas, err := codegen.GetSchemas(pc)
	if err != nil {
		return err
	}
	if len(schemas) == 0 {
		return errors.New("no schemas found")
	}

	dir := cfg.out
	if dir == "" {
		dir = filepath.Dir(file)
	}
	pkg := cfg.pkg
	if pkg == "" {
		pkg = pc.PackageName
	}

	written := make(map[string]bool)
	for _, schema := range schemas {
		if !token.IsIdentifier(schema.Name) {
			return fmt.Errorf("schema name %q is not a valid Go identifier", schema.Name)
		}
		base := filepath.Join(dir, strcase.ToSnake(schema.Name))

		if written[base] {
			return fmt.Errorf("two schemas have the name %s", schema.Name)
		}
		written[base] = true
		if err := generators.ValidateNames(schema.Name, schema.TypedParam); err != nil {
			return fmt.Errorf("%s: %w", schema.Name, err)
		}

		types, err := generators.ToGoTypeModel(schema.TypedParam, []string{schema.Name}, false)
		if err != nil {
			return fmt.Errorf("%s: %w", schema.Name, err)
		}
		source, err := generators.GoGenSource(pkg, types)
		if err != nil {
			return fmt.Errorf("%s: %w", schema.Name, err)
		}
		if err := os.WriteFile(fmt.Sprintf("%s.autogen.go", base), source, 0o644); err != nil {
			return err
		}

		if cfg.validator {
			source, err := validatorSource(pkg, schema)
			if err != nil {
				return fmt.Errorf("%s: %w", schema.Name, err)
			}
			if err := os.WriteFile(fmt.Sprintf("%s.schema.autogen.go", base), source, 0o644); err != nil {
				return err
			}
		}

		if cfg.indexes {
			if name := schema.Name + "Indexes"; types[name] != nil {
				return fmt.Errorf("%s: the object \"indexes\" and the index function have the same name %s; use -indexes=false", schema.Name, name)
			}
			source, err := indexSource(pkg, schema)
			if err != nil {
				return fmt.Errorf("%s: %w", schema.Name, err)
			}
			if err := os.WriteFile(fmt.Sprintf("%s.index.autogen.go", base), source, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// indexSource returns Go source declaring the function <Name>Indexes, which
// returns the indexes of schema.
func indexSource(pkg string, schema codegen.Schema) ([]byte, error) {
	indexes, err := generators.ToIndexes(schema.TypedParam)
	if err != nil {
		return nil, err
	}
	return generators.IndexGenSource(pkg, schema.Name, indexes)
}

// validatorSource returns Go source declaring the MongoDB validator of
// schema as the constant <NAME>_JSON_SCHEMA.
func validatorSource(pkg string, schema codegen.Schema) ([]byte, error) {
	model, err := generators.ToBsonSchema(schema.TypedParam)
	if err != nil {
		return nil, err
	}
	validator, err := generators.ToMongoValidationSchema(model)
	if err != nil {
		return nil, err
	}

	// Prefer a readable raw string; fall back to a quoted one when the
	// validator contains a backquote or carriage return.
	literal := "`" + validator + "`"
	if strings.ContainsAny(validator, "`\r") {
		literal = strconv.Quote(validator)
	}

	var buffer bytes.Buffer
	fmt.Fprintf(&buffer, "// Code generated by mango. DO NOT EDIT.\n\n")
	fmt.Fprintf(&buffer, "package %s\n\n", pkg)
	fmt.Fprintf(&buffer, "// %s_JSON_SCHEMA is the MongoDB validator of the %s schema, for use as\n", strcase.ToScreamingSnake(schema.Name), schema.Name)
	fmt.Fprintf(&buffer, "// the validator option of a collection.\n")
	fmt.Fprintf(&buffer, "const %s_JSON_SCHEMA = %s\n", strcase.ToScreamingSnake(schema.Name), literal)
	return format.Source(buffer.Bytes())
}
