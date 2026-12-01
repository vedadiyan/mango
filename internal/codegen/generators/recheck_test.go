package generators

import (
	"go/token"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func enumConsts(t *testing.T, types Types) map[string]string {
	t.Helper()
	out := map[string]string{}
	for typ, consts := range types {
		if !strings.HasPrefix(typ, "$") {
			continue
		}
		for name, v := range consts {
			if name != "$type" {
				out[name] = v[0]
			}
		}
	}
	return out
}

// Resolved
// R2: generated enum constants must hold the schema's values unchanged,
// or every value the generated code writes fails the validator's enum.
func TestR2_EnumValuesUnchanged(t *testing.T) {
	consts := enumConsts(t, model(t, `func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"status": static.Enum[static.String]{Enum: []static.String{"in progress", "done"}},
	}}
}`))
	var values []string
	for _, v := range consts {
		s, err := strconv.Unquote(v)
		if err != nil {
			t.Fatalf("value %s is not a Go string literal", v)
		}
		values = append(values, s)
	}
	sort.Strings(values)
	if want := []string{"done", "in progress"}; !slices.Equal(values, want) {
		t.Fatalf("enum values = %q, want %q (as in the validator)", values, want)
	}
}

// Invalid Test: It's a design concept
// R3: distinct enum values must not collapse into one constant.
func TestR3_EnumValuesDistinct(t *testing.T) {
	consts := enumConsts(t, model(t, `func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"status": static.Enum[static.String]{Enum: []static.String{"in progress", "in-progress", "done", "Done"}},
	}}
}`))
	if len(consts) != 4 {
		t.Fatalf("4 distinct values produced %d constants: %v", len(consts), consts)
	}
}

// G4b: numeric enum constant names must be valid identifiers.
func TestG4b_NumericEnumNames(t *testing.T) {
	consts := enumConsts(t, model(t, `func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"level": static.Enum[static.Int]{Enum: []static.Int{-1, 0, 1}},
		"ratio": static.Enum[static.Float]{Enum: []static.Float{0.5}},
	}}
}`))
	for name := range consts {
		if !token.IsIdentifier(name) {
			t.Errorf("enum constant name %q is not a valid identifier", name)
		}
	}
}

// B2b: a nullable enum must list JSON null, not the string "null".
func TestB2b_NullIsJSONNull(t *testing.T) {
	m := bsonSchema(t, `func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"labels": static.Array[static.Enum[static.String]]{AllowNull: true, Items: static.Enum[static.String]{Enum: []static.String{"a", "b"}}},
	}}
}`)
	item, _ := m.Properties["labels"].Items.(*BsonSchemaModel)
	if item == nil {
		t.Fatal("labels has no item schema")
	}
	if slices.Contains(item.Enum, any("null")) {
		t.Errorf(`enum = %v contains the string "null"; it must contain JSON null`, item.Enum)
	}
	if !slices.Contains(item.Enum, any(nil)) {
		t.Errorf("enum = %v; must include null because AllowNull is true", item.Enum)
	}
}

// Invalid Test: Experimental design concept
// G2b: generated type names must be the same on every run.
func TestG2b_DeterministicNames(t *testing.T) {
	src := `func DefineUser() (string, static.Schema) {
	return "User", static.Schema{OneOf: static.Combinator[static.OneOf]{Specs: static.OneOf{
		static.Composite{Properties: static.Properties{
			"address": static.Composite{Properties: static.Properties{
				"city": static.Scalar{Type: []static.BasicType{static.TypeString}},
			}},
		}},
	}}}
}`
	names := func() string {
		var out []string
		for name := range model(t, src) {
			out = append(out, name)
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	if a, b := names(), names(); a != b {
		t.Fatalf("type names change between runs:\n %s\n %s", a, b)
	}
}

// Resolved
// R6: genericType must not panic on an empty type name.
func TestR6_GenericTypeEmpty(t *testing.T) {
	generic := TemplateFunctions()["genericType"].(func(string) string)
	if p := catch(func() { generic("") }); p != nil {
		t.Fatalf("genericType(\"\") panicked: %v", p)
	}
}
