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
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vedadiyan/mango/internal/codegen"
)

// everyField declares a schema with every kind of field.
const everyField = `func DefineOrder() static.Schema {
	return static.Schema{
		Title: "Order", Description: "An order",
		Properties: static.Properties{
			"_id":     static.Scalar{Type: []static.BasicType{static.TypeObjectId}, Required: true},
			"name":    static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true, MinLen: 1, MaxLen: 10, Pattern: "^a"},
			"age":     static.Scalar{Type: []static.BasicType{static.TypeInt}, Min: 0, Max: 5, ExclusiveMin: true, ExclusiveMax: true},
			"price":   static.Scalar{Type: []static.BasicType{static.TypeDouble}, MultipleOf: 0.5},
			"total":   static.Scalar{Type: []static.BasicType{static.TypeDecimal}, MultipleOf: 5},
			"extra":   static.Scalar{Type: []static.BasicType{static.TypeObject}},
			"ratio":   static.Enum[static.Float]{Enum: []static.Float{1, 0.5}},
			"ids":     static.Array[static.Scalar]{Required: true, Items: static.Scalar{Type: []static.BasicType{static.TypeObjectId}}},
			"grid":    static.Array[static.Array[static.Scalar]]{Required: true, Items: static.Array[static.Scalar]{Items: static.Scalar{Type: []static.BasicType{static.TypeInt}}}},
			"at":      static.Scalar{Type: []static.BasicType{static.TypeDate}, Required: true},
			"ts":      static.Scalar{Type: []static.BasicType{static.TypeTimeStamp}},
			"ok":      static.Scalar{Type: []static.BasicType{static.TypeBool}},
			"big":     static.Scalar{Type: []static.BasicType{static.TypeLong}},
			"bin":     static.Scalar{Type: []static.BasicType{static.TypeBinary}},
			"mix":     static.Scalar{Type: []static.BasicType{static.TypeString, static.TypeInt}},
			"none":    static.Scalar{Type: []static.BasicType{static.TypeNil}},
			"status":  static.Enum[static.String]{Enum: []static.String{"new", "in progress"}, Required: true},
			"level":   static.Enum[static.Int]{Enum: []static.Int{-1, 1}},
			"address": static.Composite{
				Required: []string{"city"}, MinProperties: 1, MaxProperties: 2, AdditionalProperties: true,
				Properties: static.Properties{"city": static.Scalar{Type: []static.BasicType{static.TypeString}}},
			},
			"customer": static.Composite{Properties: static.Properties{
				"name": static.Composite{Properties: static.Properties{"first": static.Scalar{Type: []static.BasicType{static.TypeString}}}},
				"type": static.Composite{Properties: static.Properties{"name": static.Scalar{Type: []static.BasicType{static.TypeString}}}},
			}},
			"2nd-choice": static.Enum[static.String]{Enum: []static.String{"say \"hi\"", "back\\slash"}},
			"tags":  static.Array[static.Scalar]{Items: static.Scalar{Type: []static.BasicType{static.TypeString}}, MinItems: 1, MaxItems: 3, UniqueItems: true, AdditionalItems: true},
			"dates": static.Array[static.Scalar]{AllowNull: true, Items: static.Scalar{Type: []static.BasicType{static.TypeDate}}},
			"lines": static.Array[static.Composite]{Required: true, Items: static.Composite{Properties: static.Properties{"sku": static.Scalar{Type: []static.BasicType{static.TypeString}}}}},
			"pay": static.Combinator[static.OneOf]{Specs: static.OneOf{
				static.Composite{ObjectName: "card", Properties: static.Properties{"number": static.Scalar{Type: []static.BasicType{static.TypeString}}}},
				static.Scalar{ObjectName: "cash", Type: []static.BasicType{static.TypeDouble}},
				static.Array[static.Scalar]{ObjectName: "coupons", Items: static.Scalar{Type: []static.BasicType{static.TypeString}}},
				static.Scalar{Type: []static.BasicType{static.TypeBool}},
			}},
		},
		Dependencies: static.Dependencies{"price": {"name"}},
		AnyOf: static.Combinator[static.AnyOf]{Specs: static.AnyOf{static.Composite{Required: []string{"age"}}}},
		AllOf: static.Combinator[static.AllOf]{Specs: static.AllOf{static.Composite{Required: []string{"name"}}}},
		Not:   static.Combinator[static.Not]{Specs: static.Not{{Required: []string{"ok"}}}},
	}
}`

// TestToBsonSchema_EveryField checks the schema that is generated for every
// kind of field.
func TestToBsonSchema_EveryField(t *testing.T) {
	const want = `{
		"title": "Order", "description": "An order",
		"required": ["_id", "at", "grid", "ids", "lines", "name", "status"],
		"dependencies": {"price": ["name"]},
		"anyOf": [{"required": ["age"], "bsonType": ["object"]}],
		"allOf": [{"required": ["name"], "bsonType": ["object"]}],
		"not": {"required": ["ok"]},
		"properties": {
			"_id": {"bsonType": ["objectId"]},
			"name": {"bsonType": ["string"], "minLength": 1, "maxLength": 10, "pattern": "^a"},
			"age": {"bsonType": ["int"], "minimum": 0, "maximum": 5, "exclusiveMinimum": true, "exclusiveMaximum": true},
			"price": {"bsonType": ["double"], "multipleOf": 0.5},
			"total": {"bsonType": ["decimal"], "multipleOf": 5},
			"extra": {"bsonType": ["object"]},
			"ratio": {"enum": [1, 0.5]},
			"ids": {"bsonType": ["array"], "items": {"bsonType": ["objectId"]}},
			"grid": {"bsonType": ["array"], "items": {"bsonType": ["array"], "items": {"bsonType": ["int"]}}},
			"at": {"bsonType": ["date"]},
			"ts": {"bsonType": ["timestamp"]},
			"ok": {"bsonType": ["bool"]},
			"big": {"bsonType": ["long"]},
			"bin": {"bsonType": ["binData"]},
			"mix": {"bsonType": ["string", "int"]},
			"none": {"bsonType": ["null"]},
			"status": {"enum": ["new", "in progress"]},
			"level": {"enum": [-1, 1]},
			"address": {
				"bsonType": ["object"], "required": ["city"], "minProperties": 1, "maxProperties": 2, "additionalProperties": true,
				"properties": {"city": {"bsonType": ["string"]}}
			},
			"customer": {"bsonType": ["object"], "properties": {
				"name": {"bsonType": ["object"], "properties": {"first": {"bsonType": ["string"]}}},
				"type": {"bsonType": ["object"], "properties": {"name": {"bsonType": ["string"]}}}
			}},
			"2nd-choice": {"enum": ["say \"hi\"", "back\\slash"]},
			"tags": {"bsonType": ["array"], "minItems": 1, "maxItems": 3, "uniqueItems": true, "additionalItems": true, "items": {"bsonType": ["string"]}},
			"dates": {"bsonType": ["array"], "items": {"bsonType": ["date", "null"]}},
			"lines": {"bsonType": ["array"], "items": {"bsonType": ["object"], "properties": {"sku": {"bsonType": ["string"]}}}},
			"pay": {"oneOf": [
				{"bsonType": ["object"], "required": ["card"], "properties": {"card": {"bsonType": ["object"], "properties": {"number": {"bsonType": ["string"]}}}}},
				{"bsonType": ["object"], "required": ["cash"], "properties": {"cash": {"bsonType": ["double"]}}},
				{"bsonType": ["object"], "required": ["coupons"], "properties": {"coupons": {"bsonType": ["array"], "items": {"bsonType": ["string"]}}}},
				{"bsonType": ["bool"]}
			]}
		}
	}`
	data, err := json.Marshal(bsonSchema(t, everyField))
	if err != nil {
		t.Fatal(err)
	}
	var got, expected any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("got %s\nwant %s", data, want)
	}
}

// TestGoGenSource_Compiles checks that the code generated for every kind of
// field compiles.
func TestGoGenSource_Compiles(t *testing.T) {
	source, err := GoGenSource("models", model(t, everyField))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "order.autogen.go")
	if err := os.WriteFile(path, source, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := codegen.Parse(path); err != nil {
		t.Fatalf("generated code does not compile: %v", err)
	}
}

// roundTrip stores a document with every field, reads it back, and compares
// what the getters and the field structs return with what was stored.
const roundTrip = `package main

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/vedadiyan/mango/codec"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type fields struct {
	OrderAtSpecs
	OrderBinSpecs
	OrderTotalSpecs
	OrderExtraSpecs
	OrderIdsSpecs
	OrderDatesSpecs
	OrderGridSpecs
}

func check(name string, got any, err error, want any) {
	if err != nil || !reflect.DeepEqual(got, want) {
		fmt.Printf("%s = %v, %v; want %v\n", name, got, err, want)
		defer os.Exit(1)
	}
}

// text returns v as JSON. Documents inside other documents are read as bson.D,
// not as their generated type.
func text(v any) string {
	out, err := bson.MarshalExtJSON(v, true, false)
	check("MarshalExtJSON", nil, err, nil)
	return string(out)
}

func main() {
	at := time.Date(2026, 12, 28, 1, 2, 3, 0, time.UTC)
	bin, total, extra := []byte("ab"), bson.NewDecimal128(1, 2), bson.D{{Key: "a", Value: "b"}}
	level, ratio, sku := ORDER_LEVEL(1), ORDER_RATIO(0.5), "s"
	ids, dates, grid := []bson.ObjectID{bson.NewObjectID()}, []*time.Time{&at, nil}, [][]int32{{1, 2}, {3}}
	lines := []OrderLines{NewOrderLines().SetSku(&sku)}
	address := NewOrderAddress().SetCity("Rome")
	choice := ORDER_X_2_ND_CHOICE("say \"hi\"")
	customer := NewOrderCustomer().SetName(NewOrderCustomerNameObject().SetFirst(&sku)).
		SetType(NewOrderCustomerTypeObject().SetName(&sku))
	card := NewOrderPay().SetCard(NewOrderPayCard().SetNumber(&sku))

	data, err := bson.Marshal(NewOrder().SetAt(at).SetBin(&bin).SetTotal(&total).SetExtra(&extra).SetIds(ids).SetDates(dates).
		SetGrid(grid).SetStatus("new").SetLevel(&level).SetRatio(&ratio).SetLines(lines).SetAddress(address).
		SetCustomer(customer).SetX2NdChoice(&choice).SetPay(card))
	check("Marshal", nil, err, nil)
	_, err = bson.Raw(data).LookupErr("grid")
	check("grid", nil, err, nil)

	var order Order
	check("Unmarshal", nil, bson.Unmarshal(data, &order), nil)
	{ got, err := order.GetAt(); check("GetAt", got, err, at) }
	{ got, err := order.GetBin(); check("GetBin", got, err, &bin) }
	{ got, err := order.GetTotal(); check("GetTotal", got, err, &total) }
	{ got, err := order.GetExtra(); check("GetExtra", got, err, &extra) }
	{ got, err := order.GetIds(); check("GetIds", got, err, ids) }
	{ got, err := order.GetDates(); check("GetDates", got, err, dates) }
	{ got, err := order.GetGrid(); check("GetGrid", got, err, grid) }
	{ got, err := order.GetStatus(); check("GetStatus", got, err, ORDER_STATUS_NEW) }
	{ got, err := order.GetLevel(); check("GetLevel", got, err, &level) }
	{ got, err := order.GetRatio(); check("GetRatio", got, err, &ratio) }
	{ got, err := order.GetLines(); check("GetLines", got, err, lines) }
	{ got, err := order.GetAddress(); check("GetAddress", got, err, address) }
	{ got, err := order.GetCustomer(); check("GetCustomer", text(got), err, text(customer)) }
	{ got, err := order.GetPay(); check("GetPay", text(got), err, text(card)) }
	{ got, err := order.GetX2NdChoice(); check("GetX2NdChoice", got, err, &choice) }

	// The driver can be set to decode documents to bson.M.
	var values Order
	decoder := bson.NewDecoder(bson.NewDocumentReader(bytes.NewReader(data)))
	decoder.DefaultDocumentM()
	check("Decode to bson.M", nil, decoder.Decode(&values), nil)
	{ got, err := values.GetAddress(); check("GetAddress of bson.M", got, err, address) }
	{ got, err := values.GetLines(); check("GetLines of bson.M", got, err, lines) }

	c, err := codec.NewAutoInlinerCodec[fields]()
	check("NewAutoInlinerCodec", nil, err, nil)
	want := fields{
		OrderAtSpecs{at}, OrderBinSpecs{&bin}, OrderTotalSpecs{&total}, OrderExtraSpecs{&extra},
		OrderIdsSpecs{ids}, OrderDatesSpecs{dates}, OrderGridSpecs{grid},
	}
	got, err := c.Decode(data)
	check("Decode", got, err, &want)
	data, err = c.Encode(&want)
	check("Encode", nil, err, nil)
	got, err = c.Decode(data)
	check("Decode of Encode", got, err, &want)
}
`

// TestGoGenSource_RoundTrip checks that documents are the same after storing
// and reading them, by running a program with the generated code.
func TestGoGenSource_RoundTrip(t *testing.T) {
	source, err := GoGenSource("main", model(t, everyField))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for name, content := range map[string][]byte{"order.autogen.go": source, "main.go": []byte(roundTrip)} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestToGoTypeModel_NestedArrayTags checks that the tags of a nested array
// only depend on the outer array.
func TestToGoTypeModel_NestedArrayTags(t *testing.T) {
	const list = "static.Array[static.Scalar]{Required: true, Items: static.Scalar{Type: []static.BasicType{static.TypeObject}}}"
	types := model(t, `func DefineX() static.Schema {
	return static.Schema{Properties: static.Properties{
		"a_b": static.Array[static.Array[static.Array[static.Scalar]]]{Items: static.Array[static.Array[static.Scalar]]{Required: true, Items: `+list+`}},
	}}
}`)
	if got, want := types["X"]["AB"], ([2]string{"[][][]bson.D", "`bson:\"a_b,omitempty,opaque\" json:\"a_b,omitempty\"`"}); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestToGoTypeModel_GoTypes checks the Go type and tags of every kind of
// field.
func TestToGoTypeModel_GoTypes(t *testing.T) {
	types := model(t, everyField)
	want := map[string][2]string{
		"Id":      {"bson.ObjectID", "`bson:\"_id,opaque\" json:\"id\"`"},
		"Name":    {"string", "`bson:\"name\" json:\"name\"`"},
		"Age":     {"*int32", "`bson:\"age,omitempty\" json:\"age,omitempty\"`"},
		"Price":   {"*float64", "`bson:\"price,omitempty\" json:\"price,omitempty\"`"},
		"Total":   {"*bson.Decimal128", "`bson:\"total,omitempty,opaque\" json:\"total,omitempty\"`"},
		"Extra":   {"*bson.D", "`bson:\"extra,omitempty,opaque\" json:\"extra,omitempty\"`"},
		"Ratio":   {"$*ORDER_RATIO", "`bson:\"ratio,omitempty\" json:\"ratio,omitempty\"`"},
		"Ids":     {"[]bson.ObjectID", "`bson:\"ids,opaque\" json:\"ids\"`"},
		"Dates":   {"[]*time.Time", "`bson:\"dates,omitempty,opaque\" json:\"dates,omitempty\"`"},
		"Grid":    {"[][]int32", "`bson:\"grid\" json:\"grid\"`"},
		"At":      {"time.Time", "`bson:\"at,opaque\" json:\"at\"`"},
		"Ts":      {"*bson.Timestamp", "`bson:\"ts,omitempty,opaque\" json:\"ts,omitempty\"`"},
		"Ok":      {"*bool", "`bson:\"ok,omitempty\" json:\"ok,omitempty\"`"},
		"Big":     {"*int64", "`bson:\"big,omitempty\" json:\"big,omitempty\"`"},
		"Mix":     {"any", "`bson:\"mix,omitempty\" json:\"mix,omitempty\"`"},
		"None":    {"any", "`bson:\"none,omitempty\" json:\"none,omitempty\"`"},
		"Status":  {"$ORDER_STATUS", "`bson:\"status\" json:\"status\"`"},
		"Level":   {"$*ORDER_LEVEL", "`bson:\"level,omitempty\" json:\"level,omitempty\"`"},
		"Address": {"*OrderAddress", "`bson:\"address,omitempty\" json:\"address,omitempty\"`"},
		"Tags":    {"[]string", "`bson:\"tags,omitempty\" json:\"tags,omitempty\"`"},
		"Lines":   {"[]OrderLines", "`bson:\"lines\" json:\"lines\"`"},
		"Pay":     {"OrderPay", "`bson:\"pay\" json:\"pay\"`"},
	}
	for name, field := range want {
		if got := types["Order"][name]; got != field {
			t.Errorf("%s = %v, want %v", name, got, field)
		}
	}
	for _, name := range []string{"Card", "Cash", "Coupons"} {
		if _, ok := types["OrderPay"][name]; !ok {
			t.Errorf("OrderPay has no field %s", name)
		}
	}
}

// TestGetGoType_Types checks the Go type of each BSON type.
func TestGetGoType_Types(t *testing.T) {
	cases := map[string]string{
		"object": "Name", "decimal": "bson.Decimal128", "binData": "[]byte", "bool": "bool", "double": "float64", "int": "int32", "long": "int64",
		"string": "string", "javascript": "string", "regex": "string", "date": "time.Time", "timestamp": "bson.Timestamp",
		"objectId": "bson.ObjectID", "null": "any", "Other": "Other",
	}
	for typ, want := range cases {
		if got, err := GetGoType([]string{typ}, "Name", WithRequired(true)); err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", typ, got, err, want)
		}
	}
}

// TestGetCombinatorType_Names checks that only combinators are recognised.
func TestGetCombinatorType_Names(t *testing.T) {
	for in, want := range map[string]CombinatorType{
		codegen.OneOf: CombinatorTypeOneOf, codegen.AnyOf: CombinatorTypeAnyOf,
		codegen.AllOf: CombinatorTypeAllOf, codegen.Not: CombinatorTypeNot, codegen.ScalarType: "",
	} {
		if got, ok := GetCombinatorType(in); got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %t", in, got, ok)
		}
	}
}

// TestToGoTypeModel_Errors checks that schemas without a Go type are an
// error, wherever they are.
func TestToGoTypeModel_Errors(t *testing.T) {
	cases := map[string]string{
		"no type":        `static.Scalar{}`,
		"no item type":   `static.Array[static.Scalar]{}`,
		"in object":      `static.Composite{Properties: static.Properties{"b": static.Scalar{}}}`,
		"in array":       `static.Array[static.Composite]{Items: static.Composite{Properties: static.Properties{"b": static.Scalar{}}}}`,
		"in inner array": `static.Array[static.Array[static.Scalar]]{Items: static.Array[static.Scalar]{}}`,
		"in combinator":  `static.Combinator[static.OneOf]{Specs: static.OneOf{static.Composite{Properties: static.Properties{"b": static.Scalar{}}}}}`,
		"array in combinator without a name": `static.Combinator[static.OneOf]{Specs: static.OneOf{
			static.Array[static.Scalar]{Items: static.Scalar{Type: []static.BasicType{static.TypeInt}}}}}`,
	}
	for name, property := range cases {
		t.Run(name, func(t *testing.T) {
			s := load(t, `func DefineX() static.Schema { return static.Schema{Properties: static.Properties{"a": `+property+`}} }`)
			if _, err := ToGoTypeModel(s.TypedParam, []string{s.Name}, false); err == nil {
				t.Fatal("no error")
			}
		})
	}

	s := load(t, `func DefineX() static.Schema {
	return static.Schema{AnyOf: static.Combinator[static.AnyOf]{Specs: static.AnyOf{static.Composite{Properties: static.Properties{"b": static.Scalar{}}}}}}
}`)
	if _, err := ToGoTypeModel(s.TypedParam, []string{s.Name}, false); err == nil {
		t.Error("no error for a combinator of the schema itself")
	}
}

// TestGenerators_MalformedSchemas checks that values that the parser would
// not return are an error in every generator.
func TestGenerators_MalformedSchemas(t *testing.T) {
	scalar := func(field string, value any) codegen.TypedParam {
		return codegen.TypedParam{TypeName: codegen.ScalarType, Value: codegen.RawSchema{field: value}}
	}
	for _, field := range []string{
		"Title", "Description", "Properties", "Items", "Specs", "Dependencies", "Conditions", "Type", "Min", "Max",
		"ExclusiveMin", "ExclusiveMax", "MinLen", "MaxLen", "Pattern", "AllowNull", "MinItems", "MaxItems", "UniqueItems",
		"AdditionalItems", "AdditionalProperties", "MaxProperties", "MinProperties", "MultipleOf", "Enum", "OneOf",
	} {
		if _, err := ToBsonSchema(scalar(field, struct{}{})); err == nil {
			t.Errorf("ToBsonSchema: no error for the field %s", field)
		}
	}
	wrong := codegen.TypedParam{TypeName: codegen.ScalarType, Value: 1}
	if _, err := ToBsonSchema(wrong); err == nil {
		t.Error("ToBsonSchema: no error for a number")
	}

	names := codegen.TypedParam{Value: []any{1}}
	if _, err := ToBsonSchema(scalar("Required", names)); err == nil {
		t.Error("ToBsonSchema: no error for a required number")
	}
	for name, in := range map[string]codegen.TypedParam{
		"number": wrong, "properties": scalar("Properties", 1), "combinator": scalar("OneOf", 1), "required": scalar("Required", names),
	} {
		if _, err := ToGoTypeModel(in, []string{"X"}, false); err == nil {
			t.Errorf("ToGoTypeModel: no error for %s", name)
		}
	}
	for name, in := range map[string]codegen.TypedParam{"number": wrong, "null": scalar("AllowNull", 1), "items": scalar("Items", 1)} {
		if _, err := ToGoArrayType(nil, "a", in, nil); err == nil {
			t.Errorf("ToGoArrayType: no error for %s", name)
		}
	}
	for name, in := range map[string]codegen.TypedParam{"number": wrong, "specs": scalar("Specs", 1)} {
		if _, err := ToGoCombinatorType("a", in, nil); err == nil {
			t.Errorf("ToGoCombinatorType: no error for %s", name)
		}
	}

	// Errors of nested schemas are returned too.
	nested := map[string]codegen.TypedParam{
		"property": scalar("Properties", codegen.TypedParam{Value: codegen.RawSchema{"a": wrong}}),
		"item":     scalar("Items", wrong),
		"items":    scalar("Items", codegen.TypedParam{Value: []any{wrong}}),
		"root":     scalar("AnyOf", codegen.TypedParam{TypeName: codegen.AnyOf, Value: codegen.RawSchema{"Specs": codegen.TypedParam{Value: []any{wrong}}}}),
	}
	for _, kind := range []string{codegen.OneOf, codegen.AnyOf, codegen.AllOf, codegen.Not} {
		nested[kind] = codegen.TypedParam{TypeName: kind, Value: codegen.RawSchema{"Specs": codegen.TypedParam{Value: []any{wrong}}}}
	}
	for name, in := range nested {
		if _, err := ToBsonSchema(in); err == nil {
			t.Errorf("ToBsonSchema: no error in %s", name)
		}
	}
}

// TestItemLists_AllowAnyType checks arrays with a list of item schemas: they
// have the Go type []any and one schema per position.
func TestItemLists_AllowAnyType(t *testing.T) {
	text := codegen.TypedParam{TypeName: codegen.ScalarType, Value: codegen.RawSchema{"Type": codegen.TypedParam{Value: []any{"string"}}}}
	number := codegen.TypedParam{TypeName: codegen.ScalarType, Value: codegen.RawSchema{"Type": codegen.TypedParam{Value: []any{"int"}}}}
	list := codegen.TypedParam{TypeName: "github.com/vedadiyan/mango/static.Array[" + codegen.ScalarType + "]", Value: codegen.RawSchema{"Items": codegen.TypedParam{Value: []any{text, number}}}}

	types, err := ToGoArrayType([]bool{false}, "a", list, []string{"X"})
	if err != nil {
		t.Fatal(err)
	}
	if got := types["X"]["A"][0]; got != "[]any" {
		t.Errorf("Go type %s, want []any", got)
	}
	schema, err := ToBsonSchema(list, WithNullableItems(true))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"bsonType":["array","null"],"items":[{"bsonType":["string"]},{"bsonType":["int"]}]}`; string(data) != want {
		t.Errorf("got %s, want %s", data, want)
	}
}

// TestGoGenSource_InvalidName checks that code that is not valid Go is an
// error, and that GoGenRender panics then and if it cannot write the file.
func TestGoGenSource_InvalidName(t *testing.T) {
	if _, err := GoGenSource("no name", Types{}); err == nil {
		t.Error("no error for an invalid package name")
	}
	if catch(func() { GoGenRender(t.TempDir(), "x", "no name", Types{}) }) == nil {
		t.Error("no panic for an invalid package name")
	}
	if catch(func() { GoGenRender(filepath.Join(t.TempDir(), "missing"), "x", "x", Types{}) }) == nil {
		t.Error("no panic for a missing directory")
	}
}

// TestValidateNames_Clashes checks that fields that would have the same Go
// name are an error, and that similar names that do not clash are accepted.
func TestValidateNames_Clashes(t *testing.T) {
	const text = `static.Scalar{Type: []static.BasicType{static.TypeString}}`
	object := func(fields string) string { return `static.Composite{Properties: static.Properties{` + fields + `}}` }
	cases := map[string]struct {
		properties string
		valid      bool
	}{
		"different":         {`"a_b": ` + text + `, "b": ` + object(`"a": `+text) + `, "c": ` + object(`"a": `+text), true},
		"same in two specs": {`"a": static.Combinator[static.OneOf]{Specs: static.OneOf{` + object(`"b": `+text) + `, ` + object(`"b": `+text) + `}}`, true},
		"same name":         {`"a_b": ` + text + `, "aB": ` + text, false},
		"same function":     {`"a": ` + text + `, "a_if_present": ` + text, false},
		"same type":         {`"a_b": ` + object(``) + `, "a": ` + object(`"b": `+object(``)), false},
		"same in list":      {`"l": static.Array[static.Composite]{Items: ` + object(`"a_b": `+text+`, "aB": `+text) + `}`, false},
		"same in specs":     {`"a": static.Combinator[static.OneOf]{Specs: static.OneOf{` + object(`"b_c": `+text) + `, ` + object(`"bC": `+text) + `}}`, false},
		"same object name":  {`"a": static.Combinator[static.OneOf]{Specs: static.OneOf{static.Scalar{ObjectName: "b_c"}, static.Scalar{ObjectName: "bC"}}}`, false},
		"no name":           {`"$": ` + text, false},
	}
	for name, c := range cases {
		s := load(t, `func DefineX() static.Schema { return static.Schema{Properties: static.Properties{`+c.properties+`}} }`)
		if err := ValidateNames(s.Name, s.TypedParam); (err == nil) != c.valid {
			t.Errorf("%s: got %v, want accepted %t", name, err, c.valid)
		}
	}

	s := load(t, `func DefineX() static.Schema {
	return static.Schema{
		Properties: static.Properties{"a_b": `+text+`},
		AnyOf: static.Combinator[static.AnyOf]{Specs: static.AnyOf{static.Composite{Properties: static.Properties{"aB": `+text+`}}}},
	}
}`)
	if err := ValidateNames(s.Name, s.TypedParam); err == nil {
		t.Error("no error for a field of a spec of the schema itself")
	}
}

// TestValidateNames_Malformed checks that values that the parser would not
// return are an error.
func TestValidateNames_Malformed(t *testing.T) {
	param := func(typ string, field string, value any) codegen.TypedParam {
		return codegen.TypedParam{TypeName: typ, Value: codegen.RawSchema{field: value}}
	}
	below := func(value codegen.TypedParam) codegen.TypedParam {
		return param(codegen.ScalarType, "Properties", codegen.TypedParam{Value: codegen.RawSchema{"a": value}})
	}
	const array = "github.com/vedadiyan/mango/static.Array[" + codegen.ScalarType + "]"
	for name, in := range map[string]codegen.TypedParam{
		"schema":     {Value: 1},
		"properties": param(codegen.ScalarType, "Properties", 1),
		"combinator": param(codegen.ScalarType, "OneOf", 1),
		"array":      below(codegen.TypedParam{TypeName: array, Value: 1}),
		"items":      below(param(array, "Items", 1)),
		"specs":      below(param(codegen.OneOf, "Specs", 1)),
		"value":      below(codegen.TypedParam{TypeName: codegen.OneOf, Value: 1}),
		"name":       below(param(codegen.OneOf, "Specs", codegen.TypedParam{Value: []any{param(codegen.ScalarType, "ObjectName", 1)}})),
	} {
		if err := ValidateNames("X", in); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	list := codegen.TypedParam{Value: []any{codegen.TypedParam{}, codegen.TypedParam{}}}
	if err := ValidateNames("X", below(param(array, "Items", list))); err != nil {
		t.Errorf("list of item schemas: %v", err)
	}
}

// TestMakePascalCase_Names checks that every result is an exported Go name.
func TestMakePascalCase_Names(t *testing.T) {
	for in, want := range map[string]string{
		"name": "Name", "user_id": "UserId", "firstName": "FirstName", "first-name": "FirstName", "_id": "Id", "2fa": "X2Fa",
		"$size": "Size", "größe": "Gre", "": "", "$": "", "名": "",
	} {
		if got := MakePascalCase(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// TestToGoTypeModel_SpecsWithDifferentTypes checks that a field that has
// another type in each spec can hold any value.
func TestToGoTypeModel_SpecsWithDifferentTypes(t *testing.T) {
	spec := func(typ string) string {
		return `static.Composite{Properties: static.Properties{"v": static.Scalar{Type: []static.BasicType{static.` + typ + `}}}}`
	}
	types := model(t, `func DefineX() static.Schema {
	return static.Schema{Properties: static.Properties{
		"a": static.Combinator[static.OneOf]{Specs: static.OneOf{`+spec("TypeString")+`, `+spec("TypeDate")+`, `+spec("TypeString")+`}},
	}}
}`)
	if got, want := types["XA"]["V"], ([2]string{"any", "`bson:\"v,omitempty\" json:\"v,omitempty\"`"}); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestGoGenSource_NameUsedTwice checks that code with a name that is declared
// twice is an error.
func TestGoGenSource_NameUsedTwice(t *testing.T) {
	types := model(t, `func DefineX() static.Schema {
	return static.Schema{Properties: static.Properties{
		"status":      static.Enum[static.String]{Enum: []static.String{"type"}},
		"status_type": static.Enum[static.String]{Enum: []static.String{"a"}},
	}}
}`)
	if _, err := GoGenSource("models", types); err == nil {
		t.Error("no error")
	}
}
