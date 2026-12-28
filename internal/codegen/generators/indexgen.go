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

package generators

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/vedadiyan/mango/internal/codegen"
	"github.com/vedadiyan/mango/static"
)

type (
	// IndexGenModel is the input of the template for indexes.
	IndexGenModel struct {
		// PackageName is the package of the generated code.
		PackageName string
		// ImportList lists the packages to import. Unused ones are removed.
		ImportList []string
		// SchemaName is the name of the schema.
		SchemaName string
		// Indexes holds the indexes to generate.
		Indexes []codegen.Index
	}

	// indexCollector collects the indexes and field paths of a schema.
	indexCollector struct {
		// indexes holds the indexes that are set on fields.
		indexes []codegen.Index
		// fields holds the paths of all fields. The value is true if the field
		// can have fields that the schema does not declare.
		fields map[string]bool
	}
)

const (
	// WILDCARD stands for all fields in the path of an index key.
	WILDCARD = "$**"
	// MAX_WEIGHT is the highest weight of a field in a text index.
	MAX_WEIGHT = 99999
	// MAX_BITS is the highest precision of a 2d index.
	MAX_BITS = 32
	// MAX_COORDINATE is the default for the highest coordinate of a 2d index,
	// and its negative the default for the lowest.
	MAX_COORDINATE = 180
)

// indexGenTemplate is the template for indexes.
//
//go:embed indexgen.go.tmpl
var indexGenTemplate string

// IndexGenSource renders a function that returns indexes, named after the
// schema schemaName, as gofmt-formatted Go source in package packageName.
func IndexGenSource(packageName string, schemaName string, indexes []codegen.Index) ([]byte, error) {
	importList := []string{
		"go.mongodb.org/mongo-driver/v2/bson",
		"go.mongodb.org/mongo-driver/v2/mongo",
		"go.mongodb.org/mongo-driver/v2/mongo/options",
	}
	return render(indexGenTemplate, &IndexGenModel{packageName, importList, schemaName, indexes})
}

// ToIndexes returns the indexes of the schema in: those of its fields, sorted
// by path, and then its Indexes. It returns an error if an index has a field
// that the schema does not declare, or if MongoDB would refuse it.
func ToIndexes(in codegen.TypedParam) ([]codegen.Index, error) {
	schema, err := in.GetSchema()
	if err != nil || schema == nil {
		return nil, err
	}
	c := &indexCollector{fields: map[string]bool{"_id": false}}
	if err := c.collect(in, ""); err != nil {
		return nil, err
	}
	indexes, err := schema.GetIndexes()
	if err != nil {
		return nil, err
	}
	out := append(c.indexes, indexes...)
	text := false
	for _, index := range out {
		fields := slices.Sorted(maps.Keys(index.Weights))
		for _, key := range index.Keys {
			fields = append(fields, key.Field)
		}
		for _, field := range fields {
			if !c.has(field) {
				return nil, fmt.Errorf("an index has the field %q, which the schema does not declare", field)
			}
		}
		if err := validateIndex(index); err != nil {
			return nil, fmt.Errorf("index of %q: %w", index.Keys[0].Field, err)
		}
		if index.HasType(static.IndexText) {
			if text {
				return nil, fmt.Errorf("a collection can only have one text index; list its fields in one index of the schema")
			}
			text = true
		}
	}
	return out, nil
}

// collect adds the index of the field in at path, and everything below it.
// Array items, and the specs of combinators without an ObjectName, have the
// path of their field.
func (c *indexCollector) collect(in codegen.TypedParam, path string) error {
	schema, err := in.GetSchema()
	if err != nil || schema == nil {
		return err
	}
	if path != "" {
		index, err := in.GetIndex()
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if index != nil {
			index.Keys = []codegen.IndexKey{{Field: path, Order: index.Key.Order, Type: index.Key.Type}}
			c.indexes = append(c.indexes, *index)
		}
		typ, err := in.GetType()
		if err != nil {
			return err
		}
		additional, err := in.GetAdditionalProperties()
		if err != nil {
			return err
		}
		open := additional != nil && *additional || !in.IsObject() && slices.Contains(typ, string(static.TypeObject))
		c.fields[path] = c.fields[path] || open
	}

	properties, err := schema.GetProperties()
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		if err := c.collect(properties[name], strings.TrimPrefix(path+"."+name, ".")); err != nil {
			return err
		}
	}

	items, err := schema.GetItemsAsArray()
	if err != nil {
		return err
	}
	specs, err := schema.GetSpecs()
	if err != nil {
		return err
	}
	combinators, err := in.GetRootCombinators()
	if err != nil {
		return err
	}
	for _, value := range slices.Concat(items, combinators) {
		if err := c.collect(value, path); err != nil {
			return err
		}
	}
	for _, spec := range specs {
		name, err := spec.GetObjectName()
		if err != nil {
			return err
		}
		specPath := path
		if name != nil {
			specPath = strings.TrimPrefix(path+"."+*name, ".")
		}
		if err := c.collect(spec, specPath); err != nil {
			return err
		}
	}
	return nil
}

// has reports whether documents can have a field at path.
func (c *indexCollector) has(path string) bool {
	if path == WILDCARD {
		return true
	}
	path = strings.TrimSuffix(path, "."+WILDCARD)
	if _, ok := c.fields[path]; ok {
		return true
	}
	for i, r := range path {
		if r == '.' && c.fields[path[:i]] {
			return true
		}
	}
	return false
}

// validateIndex returns an error if MongoDB would refuse index.
func validateIndex(index codegen.Index) error {
	unique := index.Unique != nil && *index.Unique
	if index.ExpireAfterSeconds != nil && len(index.Keys) != 1 {
		return fmt.Errorf("ExpireAfterSeconds needs an index of a single field")
	}
	if err := validateKeyTypes(index.Keys); err != nil {
		return err
	}
	if unique && index.HasType(static.IndexHashed) {
		return fmt.Errorf("a hashed index cannot be unique")
	}

	if !index.HasType(static.IndexText) && (index.Weights != nil || index.DefaultLanguage != "" || index.LanguageOverride != "") {
		return fmt.Errorf("only a text index can have Weights, DefaultLanguage and LanguageOverride")
	}
	for _, field := range slices.Sorted(maps.Keys(index.Weights)) {
		if weight, ok := index.Weights[field].(int64); !ok || weight < 1 || weight > MAX_WEIGHT {
			return fmt.Errorf("the weight of %q must be between 1 and %d, got %v", field, MAX_WEIGHT, index.Weights[field])
		}
	}

	if !index.HasType(static.Index2D) && (index.Min != nil || index.Max != nil || index.Bits != nil) {
		return fmt.Errorf("only a 2d index can have Min, Max and Bits")
	}
	if index.Bits != nil && (*index.Bits < 1 || *index.Bits > MAX_BITS) {
		return fmt.Errorf("the Bits must be between 1 and %d, got %d", MAX_BITS, *index.Bits)
	}
	low, high := float64(-MAX_COORDINATE), float64(MAX_COORDINATE)
	if index.Min != nil {
		low = *index.Min
	}
	if index.Max != nil {
		high = *index.Max
	}
	if low >= high {
		return fmt.Errorf("the Min must be less than the Max, got %v and %v", low, high)
	}
	return validateWildcard(index, unique)
}

// validateKeyTypes returns an error if MongoDB does not allow the types of
// keys in one index.
func validateKeyTypes(keys []codegen.IndexKey) error {
	first := -1
	for i, key := range keys {
		if key.Type == "" {
			continue
		}
		if first == -1 {
			first = i
			if key.Type == string(static.Index2D) && i != 0 {
				return fmt.Errorf("the 2d field must be the first key")
			}
			continue
		}
		if key.Type != keys[first].Type {
			return fmt.Errorf("an index cannot have both the types %s and %s", keys[first].Type, key.Type)
		}
		switch static.IndexType(key.Type) {
		case static.Index2D, static.IndexHashed:
			{
				return fmt.Errorf("an index can only have one %s field", key.Type)
			}
		case static.IndexText:
			{
				if keys[i-1].Type != key.Type {
					return fmt.Errorf("the text fields must be next to each other")
				}
			}
		}
	}
	return nil
}

// validateWildcard returns an error if index has a wildcard that MongoDB does
// not allow.
func validateWildcard(index codegen.Index, unique bool) error {
	wildcard := ""
	for _, key := range index.Keys {
		if key.Field != WILDCARD && !strings.HasSuffix(key.Field, "."+WILDCARD) {
			continue
		}
		if key.Field == WILDCARD && key.Type == string(static.IndexText) {
			continue
		}
		if key.Type != "" {
			return fmt.Errorf("%q cannot have the type %s", key.Field, key.Type)
		}
		if wildcard != "" {
			return fmt.Errorf("an index can only have one wildcard")
		}
		wildcard = key.Field
	}
	if wildcard == "" {
		return nil
	}
	if unique || index.Sparse != nil && *index.Sparse || index.ExpireAfterSeconds != nil {
		return fmt.Errorf("an index with a wildcard cannot be unique, sparse or expiring")
	}
	parent := strings.TrimSuffix(wildcard, WILDCARD)
	for _, key := range index.Keys {
		if key.Type != "" {
			return fmt.Errorf("an index with a wildcard cannot have the type %s", key.Type)
		}
		if key.Field != wildcard && strings.HasPrefix(key.Field+".", parent) {
			return fmt.Errorf("%q already contains %q", wildcard, key.Field)
		}
	}
	return nil
}

// goValue returns the Go source of a plain value of a query. Documents are
// written as bson.D, sorted by key, and lists as bson.A.
func goValue(v any) string {
	switch t := v.(type) {
	case map[string]any:
		{
			out := &strings.Builder{}
			out.WriteString("bson.D{")
			for _, key := range slices.Sorted(maps.Keys(t)) {
				fmt.Fprintf(out, "{Key: %q, Value: %s},", key, goValue(t[key]))
			}
			out.WriteString("}")
			return out.String()
		}
	case []any:
		{
			out := &strings.Builder{}
			out.WriteString("bson.A{")
			for _, value := range t {
				fmt.Fprintf(out, "%s,", goValue(value))
			}
			out.WriteString("}")
			return out.String()
		}
	case string:
		{
			return strconv.Quote(t)
		}
	case float64:
		{
			return fmt.Sprintf("float64(%v)", t)
		}
	case nil:
		{
			return "nil"
		}
	default:
		{
			return fmt.Sprint(t)
		}
	}
}
