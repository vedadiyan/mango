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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vedadiyan/mango/internal/codegen"
	"github.com/vedadiyan/mango/static"
)

// indexSource returns the code generated for the indexes of the schema
// declared by src.
func indexSource(t *testing.T, src string) (string, error) {
	t.Helper()
	indexes, err := ToIndexes(load(t, src).TypedParam)
	if err != nil {
		return "", err
	}
	out, err := IndexGenSource("models", "X", indexes)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), nil
}

// compact removes what only depends on the formatting of source: spaces, and
// commas at the end of lists.
func compact(source string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(strings.ReplaceAll(source, " ", "")), ""), ",}", "}")
}

// TestIndexGenSource_Indexes checks the code that is generated for the
// indexes of fields and of the schema.
func TestIndexGenSource_Indexes(t *testing.T) {
	const text = `static.Scalar{Type: []static.BasicType{static.TypeString}, `
	field := func(value string) string { return `Properties: static.Properties{"a": ` + value + `}` }
	keys := func(options string) string {
		return `Properties: static.Properties{"a": ` + text + `}, "b": ` + text + `}}, Indexes: static.Indexes{{Keys: static.Keys{{Field: "a"}, {Field: "b", Order: -1}}` + options + `}}`
	}
	const (
		a  = `{Keys: bson.D{{Key: "a", Value: 1}}, Options: options.Index()`
		ab = `{Keys: bson.D{{Key: "a", Value: 1}, {Key: "b", Value: -1}}, Options: options.Index()`
	)
	cases := map[string]struct{ schema, want string }{
		"none":            {field(text + `}`), ``},
		"default":         {field(text + `Index: static.Index{}}`), a + `}`},
		"descending":      {field(text + `Index: static.Index{Order: -1}}`), strings.Replace(a, "1", "-1", 1) + `}`},
		"all options":     {field(text + `Index: static.Index{Order: 1, Name: "n", Unique: true, Sparse: true, ExpireAfterSeconds: 5}}`), a + `.SetName("n").SetUnique(true).SetSparse(true).SetExpireAfterSeconds(5)}`},
		"expires at once": {field(text + `Index: static.Index{ExpireAfterSeconds: 0}}`), a + `.SetExpireAfterSeconds(0)}`},
		"false":           {field(text + `Index: static.Index{Unique: false}}`), a + `.SetUnique(false)}`},
		"filter": {field(text + `Index: static.Index{Filter: static.Condition{"b": static.Condition{"$in": []any{"x", 1, 2.0, true, "\""}}, "a": static.Condition{"$exists": true}}}}`),
			a + `.SetPartialFilterExpression(bson.D{{Key: "a", Value: bson.D{{Key: "$exists", Value: true}}}, {Key: "b", Value: bson.D{{Key: "$in", Value: bson.A{"x", 1, float64(2), true, "\""}}}}})}`},
		"type": {field(text + `Index: static.Index{Type: static.IndexHashed}}`), strings.Replace(a, "1", `"hashed"`, 1) + `}`},
		"text": {field(text + `Index: static.Index{Type: static.IndexText, Weights: static.Weights{"a": 3}, DefaultLanguage: "german", LanguageOverride: "l"}}`),
			strings.Replace(a, "1", `"text"`, 1) + `.SetWeights(bson.D{{Key: "a", Value: 3}}).SetDefaultLanguage("german").SetLanguageOverride("l")}`},
		"2d":           {field(text + `Index: static.Index{Type: static.Index2D, Min: -5, Max: 1.5, Bits: 3}}`), strings.Replace(a, "1", `"2d"`, 1) + `.SetMin(-5).SetMax(1.5).SetBits(3)}`},
		"enum":         {field(`static.Enum[static.Int]{Enum: []static.Int{1}, Index: static.Index{}}`), a + `}`},
		"array":        {field(`static.Array[static.Scalar]{Index: static.Index{}, Items: ` + text + `}}`), a + `}`},
		"array item":   {field(`static.Array[static.Scalar]{Items: ` + text + `Index: static.Index{}}}`), a + `}`},
		"in object":    {field(`static.Composite{Properties: static.Properties{"b": ` + text + `Index: static.Index{}}}}`), strings.Replace(a, `"a"`, `"a.b"`, 1) + `}`},
		"in list":      {field(`static.Array[static.Composite]{Items: static.Composite{Properties: static.Properties{"b": ` + text + `Index: static.Index{}}}}}`), strings.Replace(a, `"a"`, `"a.b"`, 1) + `}`},
		"in spec":      {field(`static.Combinator[static.OneOf]{Specs: static.OneOf{static.Composite{Properties: static.Properties{"b": ` + text + `Index: static.Index{}}}}}}`), strings.Replace(a, `"a"`, `"a.b"`, 1) + `}`},
		"several keys": {keys(``), ab + `}`},
		"with options": {keys(`, Unique: true, Name: "n"`), ab + `.SetName("n").SetUnique(true)}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := indexSource(t, `func DefineX() static.Schema { return static.Schema{`+c.schema+`} }`)
			if err != nil {
				t.Fatal(err)
			}
			if want := `[]mongo.IndexModel{` + c.want + `}`; !strings.Contains(compact(got), compact(want)) {
				t.Fatalf("got\n%s\nwant %s", got, want)
			}
		})
	}
}

// TestIndexGenSource_Compiles checks that the code generated for indexes with
// every option compiles.
func TestIndexGenSource_Compiles(t *testing.T) {
	source, err := indexSource(t, `func DefineX() static.Schema {
	return static.Schema{Indexes: static.Indexes{
		{Keys: static.Keys{{Field: "_id"}}},
		{
			Keys: static.Keys{{Field: "_id", Order: -1}}, Name: "n", Unique: true, Sparse: true, ExpireAfterSeconds: 5,
			Filter: static.Condition{"a": static.Condition{"$in": []any{"x", 1, 2.5, true}}},
		},
		{Keys: static.Keys{{Field: "$**", Type: static.IndexText}}, Weights: static.Weights{"_id": 2}, DefaultLanguage: "german", LanguageOverride: "l"},
		{Keys: static.Keys{{Field: "_id", Type: static.Index2D}}, Min: -1, Max: 0.5, Bits: 2},
	}}
}`)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "x.index.autogen.go")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := codegen.Parse(path); err != nil {
		t.Fatalf("generated code does not compile: %v", err)
	}
}

// TestToIndexes_Keys checks which fields an index can have: _id, those that
// the schema declares, and those below fields with undeclared content.
func TestToIndexes_Keys(t *testing.T) {
	cases := map[string]bool{
		"_id": true, "a": true, "a.b": true, "list.c": true, "object.any.thing": true, "open.any": true, "choice.named": true, "choice.plain": true,
		"$**": true, "a.$**": true, "object.any.$**": true, "x.$**": false,
		"choice.any": false, "x": false, "a.x": false, "list.x": false, "b": false, "objectx": false,
	}
	for key, want := range cases {
		_, err := indexSource(t, `func DefineX() static.Schema {
	return static.Schema{
		Properties: static.Properties{
			"a":      static.Composite{Properties: static.Properties{"b": static.Scalar{}}},
			"list":   static.Array[static.Composite]{Items: static.Composite{Properties: static.Properties{"c": static.Scalar{}}}},
			"object": static.Scalar{Type: []static.BasicType{static.TypeObject}},
			"open":   static.Composite{AdditionalProperties: true},
			"choice": static.Combinator[static.OneOf]{Specs: static.OneOf{static.Scalar{ObjectName: "named"}, static.Composite{Properties: static.Properties{"plain": static.Scalar{}}}}},
		},
		Indexes: static.Indexes{{Keys: static.Keys{{Field: "`+key+`"}}}},
	}
}`)
		if (err == nil) != want {
			t.Errorf("%s: got %v, want accepted %t", key, err, want)
		}
	}
}

// TestToIndexes_Order checks that the indexes of fields are sorted by path
// and come before those of the schema.
func TestToIndexes_Order(t *testing.T) {
	indexes, err := ToIndexes(load(t, `func DefineX() static.Schema {
	return static.Schema{
		Indexes: static.Indexes{{Keys: static.Keys{{Field: "c"}, {Field: "a"}}}, {Keys: static.Keys{{Field: "a"}, {Field: "b"}}}},
		Properties: static.Properties{
			"c": static.Scalar{Index: static.Index{}}, "a": static.Scalar{Index: static.Index{}}, "b": static.Scalar{Index: static.Index{}},
		},
	}
}`).TypedParam)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, index := range indexes {
		var fields []string
		for _, key := range index.Keys {
			fields = append(fields, key.Field)
		}
		got = append(got, strings.Join(fields, "+"))
	}
	if want := "a b c c+a a+b"; strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

// TestToIndexes_Invalid checks that indexes that MongoDB would not accept are
// an error, wherever they are.
func TestToIndexes_Invalid(t *testing.T) {
	field := func(index string) string {
		return `Properties: static.Properties{"a": static.Scalar{Index: static.Index{` + index + `}}}`
	}
	cases := map[string]string{
		"order":             field(`Order: 2`),
		"keys of a field":   field(`Keys: static.Keys{{Field: "a"}}`),
		"negative time":     field(`ExpireAfterSeconds: -1`),
		"time too long":     field(`ExpireAfterSeconds: 2147483648`),
		"no keys":           `Indexes: static.Indexes{{Unique: true}}`,
		"order of keys":     `Indexes: static.Indexes{{Order: -1, Keys: static.Keys{{Field: "_id"}}}}`,
		"key order":         `Indexes: static.Indexes{{Keys: static.Keys{{Field: "_id", Order: 3}}}}`,
		"unknown type":      field(`Type: "geo"`),
		"order and type":    field(`Order: 1, Type: static.IndexText`),
		"type of keys":      `Indexes: static.Indexes{{Type: static.IndexText, Keys: static.Keys{{Field: "_id"}}}}`,
		"unknown weight":    field(`Type: static.IndexText, Weights: static.Weights{"x": 1}`),
		"two text indexes":  `Properties: static.Properties{"a": static.Scalar{Index: static.Index{Type: static.IndexText}}, "b": static.Scalar{Index: static.Index{Type: static.IndexText}}}`,
		"key without field": `Indexes: static.Indexes{{Keys: static.Keys{{Order: 1}}}}`,
	}
	for name, schema := range cases {
		if _, err := indexSource(t, `func DefineX() static.Schema { return static.Schema{`+schema+`} }`); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestToIndexes_Malformed checks that values that the parser would not return
// are an error.
func TestToIndexes_Malformed(t *testing.T) {
	param := func(field string, value any) codegen.TypedParam {
		return codegen.TypedParam{TypeName: codegen.ScalarType, Value: codegen.RawSchema{field: value}}
	}
	below := func(value codegen.TypedParam) codegen.TypedParam {
		return param("Properties", codegen.TypedParam{Value: codegen.RawSchema{"a": value}})
	}
	list := func(value any) codegen.TypedParam { return codegen.TypedParam{Value: []any{value}} }
	cases := map[string]codegen.TypedParam{
		"schema": {TypeName: codegen.ScalarType, Value: 1}, "field": below(codegen.TypedParam{Value: 1}), "type": below(param("Type", 1)),
		"additional": below(param("AdditionalProperties", 1)), "indexes": param("Indexes", 1), "keys": param("Indexes", list(param("Keys", 1))),
	}
	for _, field := range []string{"Properties", "Items", "Specs", "OneOf"} {
		cases[field] = below(param(field, 1))
	}
	for _, field := range []string{"Type", "Field", "Weights", "DefaultLanguage", "LanguageOverride", "Min", "Max", "Bits", "Filter", "Name", "Unique", "Sparse", "ExpireAfterSeconds", "Order", "Keys"} {
		cases["index "+field] = below(param("Index", param(field, struct{}{})))
	}
	for name, value := range map[string]any{"list": codegen.TypedParam{Value: 1}, "key": list(1), "key value": list(codegen.TypedParam{Value: 1}), "key field": list(param("Field", 1)), "key order": list(codegen.TypedParam{Value: codegen.RawSchema{"Field": "_id", "Order": "1"}})} {
		cases["keys "+name] = param("Indexes", list(param("Keys", value)))
	}
	for name, in := range cases {
		if _, err := ToIndexes(in); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if indexes, err := ToIndexes(codegen.TypedParam{}); err == nil && indexes != nil {
		t.Errorf("got %v for no schema", indexes)
	}
}

// TestValidateIndex_Rules checks that indexes are accepted if and only if
// MongoDB 8 accepts them.
func TestValidateIndex_Rules(t *testing.T) {
	yes, no := new(true), new(false)
	key := func(field string, typ ...static.IndexType) codegen.IndexKey {
		if len(typ) != 0 {
			return codegen.IndexKey{Field: field, Type: string(typ[0])}
		}
		return codegen.IndexKey{Field: field, Order: 1}
	}
	keys := func(keys ...codegen.IndexKey) []codegen.IndexKey { return keys }
	text, sphere := key("a", static.IndexText), key("a", static.Index2DSphere)
	flat, hashed := key("a", static.Index2D), key("a", static.IndexHashed)
	a, b, all, below := key("a"), key("b"), key("$**"), key("a.$**")
	weight := func(v any) map[string]any { return map[string]any{"a": v} }

	valid := map[string]codegen.Index{
		"compound":                {Keys: keys(a, b), Unique: yes, Sparse: yes},
		"expiring":                {Keys: keys(a), ExpireAfterSeconds: new(int64(0))},
		"text and field":          {Keys: keys(b, text, key("c", static.IndexText)), Weights: weight(int64(MAX_WEIGHT)), Unique: yes},
		"two 2dsphere apart":      {Keys: keys(sphere, b, key("c", static.Index2DSphere))},
		"2d first":                {Keys: keys(flat, b), Bits: new(int64(MAX_BITS)), Min: new(-1.0), Max: new(1.0)},
		"hashed and field":        {Keys: keys(b, hashed), Unique: no},
		"wildcard":                {Keys: keys(all), Unique: no, Sparse: no},
		"wildcard below, field":   {Keys: keys(b, below, key("ab"))},
		"text wildcard and field": {Keys: keys(b, key("$**", static.IndexText)), Unique: yes},
	}
	for name, index := range valid {
		if err := validateIndex(index); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	invalid := map[string]codegen.Index{
		"expiring with two fields":  {Keys: keys(a, b), ExpireAfterSeconds: new(int64(1))},
		"two types":                 {Keys: keys(text, key("b", static.IndexHashed))},
		"text apart":                {Keys: keys(text, b, key("c", static.IndexText))},
		"2d not first":              {Keys: keys(b, flat)},
		"two 2d":                    {Keys: keys(flat, key("b", static.Index2D))},
		"two hashed":                {Keys: keys(hashed, b, key("c", static.IndexHashed))},
		"unique hashed":             {Keys: keys(hashed), Unique: yes},
		"weights without text":      {Keys: keys(a), Weights: weight(int64(1))},
		"language without text":     {Keys: keys(a), DefaultLanguage: "german"},
		"override without text":     {Keys: keys(a), LanguageOverride: "l"},
		"weight too low":            {Keys: keys(text), Weights: weight(int64(0))},
		"weight too high":           {Keys: keys(text), Weights: weight(int64(MAX_WEIGHT + 1))},
		"weight is no number":       {Keys: keys(text), Weights: weight("1")},
		"bits without 2d":           {Keys: keys(sphere), Bits: new(int64(1))},
		"no bits":                   {Keys: keys(flat), Bits: new(int64(0))},
		"too many bits":             {Keys: keys(flat), Bits: new(int64(MAX_BITS + 1))},
		"min above default max":     {Keys: keys(flat), Min: new(200.0)},
		"min is max":                {Keys: keys(flat), Min: new(1.0), Max: new(1.0)},
		"unique wildcard":           {Keys: keys(all), Unique: yes},
		"sparse wildcard":           {Keys: keys(below), Sparse: yes},
		"expiring wildcard":         {Keys: keys(all), ExpireAfterSeconds: new(int64(1))},
		"two wildcards":             {Keys: keys(below, key("b.$**"))},
		"hashed wildcard":           {Keys: keys(key("$**", static.IndexHashed))},
		"text wildcard below":       {Keys: keys(key("a.$**", static.IndexText))},
		"wildcard and other type":   {Keys: keys(key("b", static.IndexHashed), below)},
		"wildcard and field":        {Keys: keys(b, all)},
		"wildcard and field below":  {Keys: keys(key("a.b"), below)},
		"wildcard and its document": {Keys: keys(a, below)},
	}
	for name, index := range invalid {
		if err := validateIndex(index); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
