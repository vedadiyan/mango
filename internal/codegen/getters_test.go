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

package codegen

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// first returns the raw schema of the only schema declared by src.
func first(t *testing.T, src string) TypedParam {
	t.Helper()
	out, err := schemas(t, header+src)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("%d schemas, want 1", len(out))
	}
	return out[0].TypedParam
}

// deref returns the value that the pointer v points to, or nil.
func deref(v any) any {
	value := reflect.ValueOf(v)
	if value.Kind() != reflect.Pointer {
		return v
	}
	if value.IsNil() {
		return nil
	}
	return value.Elem().Interface()
}

// getters calls every getter of p and returns the results by name. Pointers
// are followed.
func getters(t *testing.T, p TypedParam) (map[string]any, map[string]error) {
	t.Helper()
	receivers := []reflect.Value{reflect.ValueOf(p)}
	if schema, ok := p.Value.(RawSchema); ok {
		receivers = append(receivers, reflect.ValueOf(schema))
	}
	values, errs := map[string]any{}, map[string]error{}
	for _, receiver := range receivers {
		for method, fn := range receiver.Methods() {
			if !strings.HasPrefix(method.Name, "Get") || fn.Type().NumIn() != 0 || fn.Type().NumOut() != 2 {
				continue
			}
			out := fn.Call(nil)
			values[method.Name] = deref(out[0].Interface())
			errs[method.Name], _ = out[1].Interface().(error)
		}
	}
	return values, errs
}

// property returns the property name of the schema p.
func property(t *testing.T, p TypedParam, name string) TypedParam {
	t.Helper()
	schema, err := p.GetSchema()
	if err != nil {
		t.Fatal(err)
	}
	properties, err := schema.GetProperties()
	if err != nil {
		t.Fatal(err)
	}
	out, ok := properties[name]
	if !ok {
		t.Fatalf("no property %q", name)
	}
	return out
}

// TestGetters_Values checks that every getter returns the value of its
// field.
func TestGetters_Values(t *testing.T) {
	p := first(t, `const limit = 10
const ratio = 0.5
const strict = true

func DefineX() static.Schema {
	return static.Schema{
		Title: "T", Description: "D",
		Properties: static.Properties{
			"scalar": static.Scalar{Title: "S", Type: []static.BasicType{static.TypeInt}, Required: strict, Min: -1, Max: limit, ExclusiveMin: true, ExclusiveMax: true, MultipleOf: ratio, MinLen: 1, MaxLen: 2, Pattern: `+"`^a`"+`, ObjectName: "name"},
			"array": static.Array[static.Scalar]{MinItems: 1, MaxItems: 2, UniqueItems: true, AdditionalItems: true, AllowNull: true, Items: static.Scalar{}},
			"object": static.Composite{Required: []string{"a", "b"}, MinProperties: 1, MaxProperties: 2, AdditionalProperties: true},
			"enum": static.Enum[static.Int]{Enum: []static.Int{1, -2}},
			"choice": static.Combinator[static.AnyOf]{Specs: static.AnyOf{static.Scalar{}, static.Composite{}}},
		},
		Dependencies: static.Dependencies{"a": {"b", "c"}},
		Conditions: static.Conditions{{"a": 1}},
	}
}`)
	cases := map[string]map[string]any{
		"": {
			"GetTitle": "T", "GetDescription": "D",
			"GetDependencies": map[string][]string{"a": {"b", "c"}},
			"GetConditions":   map[string]any{"a": int64(1)},
		},
		"scalar": {
			"GetTitle": "S", "GetType": []string{"int"}, "GetRequired": true, "GetRequiredOrFalse": true,
			"GetMin": int64(-1), "GetMax": int64(10), "GetExclusiveMin": true, "GetExclusiveMax": true,
			"GetMultipleOf": 0.5, "GetMinLen": int64(1), "GetMaxLen": int64(2), "GetPattern": "^a", "GetObjectName": "name",
			"GetEnum": []any(nil), "GetAllowNull": false,
		},
		"array": {
			"GetType": []string{"array"}, "GetMinItems": int64(1), "GetMaxItems": int64(2),
			"GetUniqueItems": true, "GetAdditionalItems": true, "GetAllowNull": true,
			"GetItems":        TypedParam{ScalarType, RawSchema{}},
			"GetItemsAsArray": Items{{ScalarType, RawSchema{}}},
		},
		"object": {
			"GetType": []string{"object"}, "GetRequiredStringArray": []string{"a", "b"}, "GetRequiredOrFalse": false,
			"GetMinProperties": int64(1), "GetMaxProperties": int64(2), "GetAdditionalProperties": true,
		},
		"enum":   {"GetType": []string(nil), "GetEnum": []any{int64(1), int64(-2)}},
		"choice": {"GetType": []string{"anyof"}, "GetSpecs": Items{{ScalarType, RawSchema{}}, {CompositeType, RawSchema{}}}},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			param := p
			if name != "" {
				param = property(t, p, name)
			}
			values, errs := getters(t, param)
			for getter, value := range want {
				if errs[getter] != nil || !reflect.DeepEqual(values[getter], value) {
					t.Errorf("%s = %#v, %v; want %#v", getter, values[getter], errs[getter], value)
				}
			}
		})
	}
}

// TestGetters_Unset checks that getters return no value and no error if
// their field is not set.
func TestGetters_Unset(t *testing.T) {
	values, errs := getters(t, TypedParam{ScalarType, RawSchema{}})
	if len(values) < 30 {
		t.Fatalf("only %d getters found", len(values))
	}
	for name, err := range errs {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, value := range values {
		if v := reflect.ValueOf(value); name != "GetSchema" && v.IsValid() && !v.IsZero() && v.Kind() != reflect.Slice {
			t.Errorf("%s = %#v, want no value", name, value)
		}
	}
}

// TestGetters_WrongType checks that getters report fields that hold another
// type, and values that are no schema.
func TestGetters_WrongType(t *testing.T) {
	type unknown struct{}
	schema := RawSchema{}
	for _, field := range []string{
		"Title", "Description", "Type", "Required", "Min", "Max", "ExclusiveMin", "ExclusiveMax", "MultipleOf", "MinLen",
		"MaxLen", "Pattern", "MinItems", "MaxItems", "UniqueItems", "MinProperties", "MaxProperties", "AdditionalItems",
		"AdditionalProperties", "Enum", "OneOf", "AnyOf", "AllOf", "Not", "Properties", "Conditions", "ObjectName",
		"AllowNull", "Items", "Specs", "Dependencies",
	} {
		schema[field] = unknown{}
	}
	lenient := map[string]bool{"GetSchema": true, "GetRequiredOrFalse": true, "GetRequiredStringArray": true}
	_, errs := getters(t, TypedParam{ScalarType, schema})
	for name, err := range errs {
		if err == nil && !lenient[name] {
			t.Errorf("%s: no error for a value of another type", name)
		}
	}

	_, errs = getters(t, TypedParam{ScalarType, unknown{}})
	for name, err := range errs {
		if err == nil {
			t.Errorf("%s: no error for a value that is no schema", name)
		}
	}
}

// TestGetters_WrongElements checks that getters of lists and maps report
// elements of another type.
func TestGetters_WrongElements(t *testing.T) {
	list := func(elements ...any) TypedParam { return TypedParam{"", elements} }
	cases := []struct {
		getter, field string
		value         any
	}{
		{"GetType", "Type", TypedParam{"", 1}},
		{"GetType", "Type", list(1)},
		{"GetEnum", "Enum", TypedParam{"", 1}},
		{"GetRequiredStringArray", "Required", TypedParam{"", 1}},
		{"GetRequiredStringArray", "Required", list(1)},
		{"GetProperties", "Properties", TypedParam{"", 1}},
		{"GetProperties", "Properties", TypedParam{"", RawSchema{"a": 1}}},
		{"GetConditions", "Conditions", TypedParam{"", 1}},
		{"GetConditions", "Conditions", list(1)},
		{"GetItems", "Items", list(1)},
		{"GetItemsAsArray", "Items", list(1)},
		{"GetSpecs", "Specs", TypedParam{"", 1}},
		{"GetSpecs", "Specs", list(1)},
		{"GetDependencies", "Dependencies", TypedParam{"", 1}},
		{"GetDependencies", "Dependencies", TypedParam{"", RawSchema{"a": 1}}},
		{"GetDependencies", "Dependencies", TypedParam{"", RawSchema{"a": TypedParam{"", 1}}}},
		{"GetDependencies", "Dependencies", TypedParam{"", RawSchema{"a": list(1)}}},
		{"GetRootCombinators", "AnyOf", 1},
		{"GetRootCombinators", "AllOf", 1},
		{"GetRootCombinators", "Not", 1},
	}
	for _, c := range cases {
		_, errs := getters(t, TypedParam{ScalarType, RawSchema{c.field: c.value}})
		if errs[c.getter] == nil {
			t.Errorf("%s: no error for %s = %v", c.getter, c.field, c.value)
		}
	}
}

// TestGetItems_List checks that a list of item schemas is returned as Items.
func TestGetItems_List(t *testing.T) {
	want := Items{{ScalarType, nil}, {CompositeType, nil}}
	schema := RawSchema{"Items": TypedParam{"", []any{want[0], want[1]}}}
	if got, err := schema.GetItems(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("GetItems = %v, %v; want %v", got, err, want)
	}
	if got, err := schema.GetItemsAsArray(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("GetItemsAsArray = %v, %v; want %v", got, err, want)
	}
}

// TestTypedParam_Kinds checks how the types of the schema are recognised.
func TestTypedParam_Kinds(t *testing.T) {
	cases := []struct {
		typeName                  string
		combinator, array, object bool
		names                     []string
	}{
		{ScalarType, false, false, false, nil},
		{CompositeType, false, false, true, []string{"object"}},
		{OneOf, true, false, false, []string{"oneof"}},
		{AnyOf, true, false, false, []string{"anyof"}},
		{AllOf, true, false, false, []string{"allof"}},
		{Not, true, false, false, []string{"not"}},
		{"github.com/vedadiyan/mango/static.Array[" + ScalarType + "]", false, true, false, []string{"array"}},
	}
	for _, c := range cases {
		p := TypedParam{c.typeName, RawSchema{}}
		names, err := p.GetType()
		if err != nil {
			t.Errorf("%s: %v", c.typeName, err)
		}
		if p.IsCombinator() != c.combinator || p.IsArray() != c.array || p.IsObject() != c.object || !reflect.DeepEqual(names, c.names) {
			t.Errorf("%s: combinator %t, array %t, object %t, type %v", c.typeName, p.IsCombinator(), p.IsArray(), p.IsObject(), names)
		}
	}
}

// TestGetRootCombinators_Order checks that all combinators of a schema are
// returned in a fixed order.
func TestGetRootCombinators_Order(t *testing.T) {
	p := first(t, `func DefineX() static.Schema {
	return static.Schema{
		Not:   static.Combinator[static.Not]{Specs: static.Not{{Required: []string{"a"}}}},
		AllOf: static.Combinator[static.AllOf]{Specs: static.AllOf{static.Scalar{}}},
		AnyOf: static.Combinator[static.AnyOf]{Specs: static.AnyOf{static.Scalar{}}},
		OneOf: static.Combinator[static.OneOf]{Specs: static.OneOf{static.Scalar{}}},
	}
}`)
	combinators, err := p.GetRootCombinators()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range combinators {
		got = append(got, c.TypeName)
	}
	if want := []string{OneOf, AnyOf, AllOf, Not}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestParse_Values checks the values of literals and constants.
func TestParse_Values(t *testing.T) {
	cases := map[string]any{
		`"a"`: "a", `'a'`: "a", `1`: int64(1), `-1`: int64(-1), `1.5`: 1.5, `-1.5`: -1.5, `true`: true, `c`: "x", `static.TypeInt`: "int", `n`: int64(7), `f`: 0.25,
		`[]int{1, 2}`:              []any{int64(1), int64(2)},
		`static.Condition{"b": 1}`: map[string]any{"b": int64(1)},
	}
	for src, want := range cases {
		t.Run(src, func(t *testing.T) {
			p := first(t, `const (
	c = "x"
	n = 7
	f = 0.25
)

func DefineX() static.Schema { return static.Schema{Conditions: static.Conditions{{"a": `+src+`}}} }`)
			schema, err := p.GetSchema()
			if err != nil {
				t.Fatal(err)
			}
			got, err := schema.GetConditions()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got["a"], want) {
				t.Fatalf("got %#v, want %#v", got["a"], want)
			}
		})
	}
}

// TestGetSchemas_Errors checks that schemas that cannot be read from the
// source are reported.
func TestGetSchemas_Errors(t *testing.T) {
	condition := func(value string) string {
		return `func DefineX() static.Schema { return static.Schema{Conditions: static.Conditions{{"a": ` + value + `}}} }`
	}
	cases := map[string]string{
		"variable":         "var v = 1\n" + condition("v"),
		"variable in list": "var v = 1\n" + condition("[]int{v}"),
		"variable in map":  "var v = 1\n" + condition("static.Condition{\"b\": v}"),
		"variable as key":  "var v = \"a\"\nfunc DefineX() static.Schema { return static.Schema{Properties: static.Properties{v: static.Scalar{}}} }",
		"negated variable": "var v = 1\n" + condition("-v"),
		"call":             condition("len(\"a\")"),
		"function":         "func f() {}\n" + condition("f"),
		"operator":         condition("!true"),
		"complex number":   condition("2i"),
		"negated complex":  condition("-2i"),
		"huge constant":    "const h uint64 = 1 << 63\n" + condition("h"),
		"key is no text":   condition("map[int]int{1: 2}"),
		"no keys":          `func DefineX() static.Schema { return static.Schema{"a", "b", nil, nil, nil, static.Combinator[static.OneOf]{}, static.Combinator[static.AnyOf]{}, static.Combinator[static.AllOf]{}, static.Combinator[static.Not]{}} }`,
		"name of a call":   `func n() string { return "" }` + "\n" + `func DefineX() (string, static.Schema) { return n(), static.Schema{} }`,
		"name of variable": `var n = ""` + "\n" + `func DefineX() (string, static.Schema) { return n, static.Schema{} }`,
		"name is a number": `func DefineX() (int, static.Schema) { return 1, static.Schema{} }`,
		"another type":     `func DefineX() static.Scalar { return static.Scalar{} }`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := schemas(t, header+src); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

// TestGetSchemas_OtherFunctionsSkipped checks that functions that do not
// look like a definition are ignored.
func TestGetSchemas_OtherFunctionsSkipped(t *testing.T) {
	out, err := schemas(t, header+`func private() static.Schema { return static.Schema{} }
func Nothing() { println() }
func Three() (int, int, int) { return 1, 2, 3 }
func Panics() static.Schema { panic("x") }
func Indirect() static.Schema { return private() }
const name = "named"
func DefineX() (string, static.Schema) { return name, static.Schema{} }`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Named" || out[0].Package != "schemas" {
		t.Fatalf("got %+v, want only the schema Named", out)
	}
}

// TestParse_InvalidFiles checks that files that do not exist, do not parse
// or do not compile are an error.
func TestParse_InvalidFiles(t *testing.T) {
	if _, err := Parse(filepath.Join(t.TempDir(), "missing.go")); err == nil {
		t.Error("no error for a missing file")
	}
	for name, src := range map[string]string{
		"syntax": "package schemas\nfunc {",
		"types":  "package schemas\nvar a int = \"\"",
	} {
		if _, err := Parse(writePkg(t, map[string]string{"a.go": src})); err == nil {
			t.Errorf("no error for invalid %s", name)
		}
	}
}

// TestParseCondition_Conflicts checks that conditions on the same field are
// only merged if they are different operators.
func TestParseCondition_Conflicts(t *testing.T) {
	operator := func(name string) RawSchema { return RawSchema{"a": RawSchema{name: 1}} }
	cases := map[string][]any{
		"two values":     {RawSchema{"a": 1}, RawSchema{"a": 2}},
		"no operator":    {operator("$gt"), operator("b")},
		"empty document": {operator("$gt"), RawSchema{"a": RawSchema{}}},
		"same operator":  {operator("$gt"), operator("$gt")},
	}
	for name, conditions := range cases {
		if _, err := parseCondition(conditions); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	got, err := parseCondition([]any{&TypedParam{"", RawSchema{"a": []any{(*TypedParam)(nil)}}}})
	if want := map[string]any{"a": []any{nil}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}

// TestParserContext_InvalidNodes checks that nodes that the type checker does
// not know are an error.
func TestParserContext_InvalidNodes(t *testing.T) {
	pc := &ParserContext{Info: &types.Info{}}
	word := &ast.BasicLit{Kind: token.IDENT, Value: "x"}
	cases := map[string]ast.Expr{
		"literal":         word,
		"negated literal": &Negative{word},
		"identifier":      &ast.Ident{Name: "x"},
		"composite":       &ast.CompositeLit{},
	}
	for name, node := range cases {
		if _, err := pc.ParseExpr(node, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
