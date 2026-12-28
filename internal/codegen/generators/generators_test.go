package generators

import (
	"bytes"
	"encoding/json"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/vedadiyan/mango/internal/codegen"
)

func catch(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

const header = "package schemas\n\nimport \"github.com/vedadiyan/mango/static\"\n\n"

// load parses src and returns its first schema definition.
func load(t *testing.T, src string) codegen.Schema {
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
	path := filepath.Join(dir, "a.go")
	if err := os.WriteFile(path, []byte(header+src), 0o644); err != nil {
		t.Fatal(err)
	}
	pc, err := codegen.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := codegen.GetSchemas(pc)
	if err != nil || len(out) == 0 {
		t.Fatalf("GetSchemas: %v (%d schemas)", err, len(out))
	}
	return out[0]
}

func model(t *testing.T, src string) Types {
	t.Helper()
	s := load(t, src)
	types, err := ToGoTypeModel(s.TypedParam, []string{s.Name}, false)
	if err != nil {
		t.Fatalf("ToGoTypeModel: %v", err)
	}
	return types
}

// TestToGoTypeModel_RootCombinatorNamesValid checks that types generated for
// a root combinator have valid Go names.
func TestToGoTypeModel_RootCombinatorNamesValid(t *testing.T) {
	types := model(t, `func DefineUser() static.Schema {
	return static.Schema{OneOf: static.Combinator[static.OneOf]{Specs: static.OneOf{
		static.Composite{Properties: static.Properties{
			"address": static.Composite{Properties: static.Properties{
				"city": static.Scalar{Type: []static.BasicType{static.TypeString}},
			}},
		}},
	}}}
}`)
	for name := range types {
		if name = strings.TrimPrefix(name, "$"); !token.IsIdentifier(name) {
			t.Errorf("generated type name %q is not a valid Go identifier", name)
		}
	}
}

// TestToGoTypeModel_EnumConstantsValid checks that string enum constants
// have valid names and valid Go string values.
func TestToGoTypeModel_EnumConstantsValid(t *testing.T) {
	types := model(t, `func DefineTask() static.Schema {
	return static.Schema{Properties: static.Properties{
		"status": static.Enum[static.String]{Enum: []static.String{"in progress", "say \"hi\""}},
	}}
}`)
	for typ, consts := range types {
		if !strings.HasPrefix(typ, "$") {
			continue
		}
		for name, v := range consts {
			if name == "$type" {
				continue
			}
			if !token.IsIdentifier(name) {
				t.Errorf("enum constant name %q is not a valid identifier", name)
			}
			if _, err := strconv.Unquote(v[0]); err != nil {
				t.Errorf("enum value %s is not a valid Go string literal", v[0])
			}
		}
	}
}

// TestGetGoType_TwoTypeUnion checks that a union of two non-null types
// becomes any.
func TestGetGoType_TwoTypeUnion(t *testing.T) {
	got, err := GetGoType([]string{"string", "int"}, "X")
	if err != nil {
		t.Fatal(err)
	}
	if got != AnyType {
		t.Fatalf(`GetGoType(["string","int"]) = %q; a string|int field must not be a single concrete type`, got)
	}
}

// TestGenericType_BuiltinsUnchanged checks that built-in and well-known
// types are left unchanged.
func TestGenericType_BuiltinsUnchanged(t *testing.T) {
	generic := TemplateFunctions()["genericType"].(func(string) string)
	for _, in := range []string{"any", "[]any", "bson.M"} {
		if got := generic(in); got != in {
			t.Errorf("genericType(%q) = %q, want it unchanged", in, got)
		}
	}
	if p := catch(func() { generic("[][][]") }); p != nil {
		t.Errorf("genericType(\"[]\") panicked: %v", p)
	}
}

// TestGoGenRender_WritesToDir checks that the output is written to dir and
// is not group or world writable.
func TestGoGenRender_WritesToDir(t *testing.T) {
	dir := t.TempDir()
	defer os.Remove("x.autogen.go")
	if p := catch(func() { GoGenRender(dir, "x", "x", Types{}) }); p != nil {
		t.Fatalf("GoGenRender panicked: %v", p)
	}
	info, err := os.Stat(filepath.Join(dir, "x.autogen.go"))
	if err != nil {
		t.Fatalf("output not written to dir: %v", err)
	}
	if info.Mode().Perm()&0o022 != 0 {
		t.Errorf("output file mode %v is group/world-writable", info.Mode().Perm())
	}
}

func bsonSchema(t *testing.T, src string) *BsonSchemaModel {
	t.Helper()
	s := load(t, src)
	out, err := ToBsonSchema(s.TypedParam)
	if err != nil {
		t.Fatalf("ToBsonSchema: %v", err)
	}
	return out
}

// TestToBsonSchema_RequiredNotDuplicated checks that a property marked
// required in two places is listed once.
func TestToBsonSchema_RequiredNotDuplicated(t *testing.T) {
	m := bsonSchema(t, `func DefineUser() static.Schema {
	return static.Schema{Properties: static.Properties{
		"profile": static.Composite{
			Required: []string{"name"},
			Properties: static.Properties{"name": static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true}},
		},
	}}
}`)
	seen := map[string]bool{}
	for _, r := range m.Properties["profile"].Required {
		if seen[r] {
			t.Fatalf("required lists %q twice: %v", r, m.Properties["profile"].Required)
		}
		seen[r] = true
	}
}

// TestToMongoValidationSchema_NilSchema checks that a nil schema returns an
// error instead of panicking.
func TestToMongoValidationSchema_NilSchema(t *testing.T) {
	if p := catch(func() { ToMongoValidationSchema(nil) }); p != nil {
		t.Fatalf("ToMongoValidationSchema(nil) panicked: %v", p)
	}
}

// TestTimeTypes_GoTypeMatchesBsonType checks that the Go type generated for
// a time field matches its bsonType.
func TestTimeTypes_GoTypeMatchesBsonType(t *testing.T) {
	m := bsonSchema(t, `func DefineEvent() static.Schema {
	return static.Schema{Properties: static.Properties{
		"at": static.Scalar{Type: []static.BasicType{static.TypeTimeStamp}},
	}}
}`)
	goType, err := GetGoType([]string{"timestamp"}, "At")
	if err != nil {
		t.Fatal(err)
	}
	if bt := m.Properties["at"].Type; goType == TimeType && len(bt) > 0 && *bt[0] == "Timestamp" {
		t.Fatalf("Go type is %s (stored as BSON date) but validator requires bsonType %q", goType, *bt[0])
	}
}

// TestToGoTypeModel_NestedNamesConsistent checks that every field referring
// to a nested type names a type that exists.
func TestToGoTypeModel_NestedNamesConsistent(t *testing.T) {
	scalar := `static.Scalar{Type: []static.BasicType{static.TypeString}}`
	obj := func(props ...string) string {
		return "static.Composite{Properties: static.Properties{" + strings.Join(props, ",") + "}}"
	}
	types := model(t, `func DefineUser() static.Schema { return static.Schema{Properties: static.Properties{`+
		`"a": `+obj(`"x": `+obj(`"p": `+scalar), `"y": `+obj(`"q": `+scalar), `"z": `+obj(`"r": `+scalar))+`,`+
		`"b": `+obj(`"w": `+obj(`"s": `+scalar))+`}}}`)
	for typ, fields := range types {
		for name, f := range fields {
			ref := strings.TrimPrefix(f[0], "*")
			if !strings.HasPrefix(ref, "User") {
				continue
			}
			if _, ok := types[ref]; !ok {
				t.Errorf("%s.%s refers to missing type %s", typ, name, ref)
			}
			if want := typ + name; ref != want {
				t.Errorf("%s.%s has type %s, want %s", typ, name, ref, want)
			}
		}
	}
}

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

// TestToGoTypeModel_EnumValuesUnchanged checks that enum constants hold the
// schema's values unchanged.
func TestToGoTypeModel_EnumValuesUnchanged(t *testing.T) {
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

// Rsolved but needs retest
// TestToGoTypeModel_EnumValuesDistinct checks that distinct enum values
// produce distinct constants.
func TestToGoTypeModel_EnumValuesDistinct(t *testing.T) {
	consts := enumConsts(t, model(t, `func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"status": static.Enum[static.String]{Enum: []static.String{"in progress", "in-progress", "done", "Done"}},
	}}
}`))
	if len(consts) != 4 {
		t.Fatalf("4 distinct values produced %d constants: %v", len(consts), consts)
	}
}

// TestToGoTypeModel_NumericEnumNamesValid checks that numeric enum constants
// have valid names.
func TestToGoTypeModel_NumericEnumNamesValid(t *testing.T) {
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

// TestToBsonSchema_NullableEnumIncludesNull checks that a nullable enum
// lists JSON null, not the string "null".
func TestToBsonSchema_NullableEnumIncludesNull(t *testing.T) {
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

// TestToGoTypeModel_DeterministicNames checks that generated type names are
// the same on every run.
func TestToGoTypeModel_DeterministicNames(t *testing.T) {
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

// TestGenericType_EmptyName checks that an empty type name does not panic.
func TestGenericType_EmptyName(t *testing.T) {
	generic := TemplateFunctions()["genericType"].(func(string) string)
	if p := catch(func() { generic("") }); p != nil {
		t.Fatalf("genericType(\"\") panicked: %v", p)
	}
}

// TestToMongoValidationSchema_Conditions checks that the schema is always
// under $jsonSchema, and that every condition is a separate entry of $and, so
// that conditions cannot replace each other or the schema.
func TestToMongoValidationSchema_Conditions(t *testing.T) {
	cases := map[string]struct{ conditions, want string }{
		"none":             {``, ``},
		"one":              {`{"age": static.Condition{"$lt": 18}}`, `{"age":{"$lt":18}}`},
		"same field":       {`{"age": static.Condition{"$gte": 18}}, {"age": static.Condition{"$lt": 65}}`, `{"age":{"$gte":18}},{"age":{"$lt":65}}`},
		"same operator":    {`{"a": static.Condition{"$ne": 1}}, {"a": static.Condition{"$ne": 2}}`, `{"a":{"$ne":1}},{"a":{"$ne":2}}`},
		"value and list":   {`{"a": "x"}, {"a": static.Condition{"$in": []string{"x", "y"}}}`, `{"a":"x"},{"a":{"$in":["x","y"]}}`},
		"two $or":          {`{"$or": []static.Condition{{"a": 1}, {"b": 2}}}, {"$or": []static.Condition{{"c": 3}, {"d": 4}}}`, `{"$or":[{"a":1},{"b":2}]},{"$or":[{"c":3},{"d":4}]}`},
		"two $expr":        {`{"$expr": static.Condition{"$gt": []string{"$a", "$b"}}}, {"$expr": static.Condition{"$lt": []string{"$c", "$d"}}}`, `{"$expr":{"$gt":["$a","$b"]}},{"$expr":{"$lt":["$c","$d"]}}`},
		"another schema":   {`{"$jsonSchema": static.Condition{"title": "other"}}`, `{"$jsonSchema":{"title":"other"}}`},
		"$and by the user": {`{"$and": []static.Condition{{"a": 1}, {"b": 2}}}`, `{"$and":[{"a":1},{"b":2}]}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			validator, err := ToMongoValidationSchema(bsonSchema(t, `func DefineX() static.Schema {
	return static.Schema{Title: "T", Conditions: static.Conditions{`+c.conditions+`}}
}`))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := json.Compact(&out, []byte(validator)); err != nil {
				t.Fatal(err)
			}
			want := `{"$jsonSchema":{"title":"T"}}`
			if c.want != "" {
				want = `{"$and":[` + c.want + `],"$jsonSchema":{"title":"T"}}`
			}
			if out.String() != want {
				t.Errorf("got %s, want %s", out.String(), want)
			}
		})
	}
}

// TestToBsonSchema_NullableItemsBsonType checks that nullable array items,
// including nested arrays, list the type name "null" in bsonType, never a
// JSON null.
func TestToBsonSchema_NullableItemsBsonType(t *testing.T) {
	m := bsonSchema(t, `func DefineTask() (string, static.Schema) {
	return "Task", static.Schema{Properties: static.Properties{
		"tags": static.Array[static.Scalar]{AllowNull: true, Items: static.Scalar{Type: []static.BasicType{static.TypeString}}},
		"grid": static.Array[static.Array[static.Scalar]]{AllowNull: true, Items: static.Array[static.Scalar]{AllowNull: true, Items: static.Scalar{Type: []static.BasicType{static.TypeInt}}}},
	}}
}`)
	for _, name := range []string{"tags", "grid"} {
		b, err := json.Marshal(m.Properties[name])
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), ",null]") {
			t.Errorf("%s: bsonType contains JSON null: %s", name, b)
		}
		if !strings.Contains(string(b), `"null"]`) {
			t.Errorf(`%s: nullable items must list "null" in bsonType: %s`, name, b)
		}
	}
}
