package generators

import (
	"encoding/json"
	"go/token"
	"os"
	"path/filepath"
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

// G2: root combinators produce type names containing a UUID.
func TestG2_RootCombinatorNames(t *testing.T) {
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

// G4: enum values aren't escaped and constant names aren't identifiers.
func TestG4_EnumEscaping(t *testing.T) {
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

// G5: a two-type union silently keeps the last type.
func TestG5_TwoTypeUnion(t *testing.T) {
	got, err := GetGoType([]string{"string", "int"}, "X")
	if err != nil {
		t.Fatal(err)
	}
	if got != AnyType {
		t.Fatalf(`GetGoType(["string","int"]) = %q; a string|int field must not be a single concrete type`, got)
	}
}

// G7: genericType rewrites built-ins, and SplitInTwo panics on "[]".
func TestG7_GenericType(t *testing.T) {
	generic := TemplateFunctions()["genericType"].(func(string) string)
	for _, in := range []string{"any", "[]any", "bson.M"} {
		if got := generic(in); got != in {
			t.Errorf("genericType(%q) = %q, want it unchanged", in, got)
		}
	}
	if p := catch(func() { generic("[]") }); p != nil {
		t.Errorf("genericType(\"[]\") panicked: %v", p)
	}
}

// G8: GoGenRender writes to the working directory with mode 0777, while
// gofmt runs in dir.
func TestG8_GoGenRenderPaths(t *testing.T) {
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

// G9: forceOptional is not passed to array properties.
func TestG9_ForceOptionalArrays(t *testing.T) {
	types := model(t, `func DefineUser() static.Schema {
	return static.Schema{OneOf: static.Combinator[static.OneOf]{Specs: static.OneOf{
		static.Composite{Properties: static.Properties{
			"tags": static.Array[static.Scalar]{Required: true, Items: static.Scalar{Type: []static.BasicType{static.TypeString}}},
		}},
	}}}
}`)
	for _, fields := range types {
		if f, ok := fields["Tags"]; ok && !strings.Contains(f[1], "omitempty") {
			t.Fatalf("Tags tag %s lacks omitempty although the spec is forced optional", f[1])
		}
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

// B1: the validator built with Conditions is invalid.
func TestB1_AndShape(t *testing.T) {
	m := bsonSchema(t, `func DefineUser() static.Schema {
	return static.Schema{
		Properties: static.Properties{"age": static.Scalar{Type: []static.BasicType{static.TypeInt}}},
		Conditions: static.Conditions{{"age": static.Condition{"$gte": 18}}},
	}
}`)
	js, err := ToMongoValidationSchema(m)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		And []json.RawMessage `json:"$and"`
	}
	if err := json.Unmarshal([]byte(js), &v); err != nil {
		t.Fatal(err)
	}
	for i, el := range v.And {
		if !strings.HasPrefix(strings.TrimSpace(string(el)), "{") {
			t.Errorf("$and[%d] is not a document: %.40s…", i, el)
		}
	}
	if len(v.And) > 0 && !strings.Contains(string(v.And[0]), `"$jsonSchema"`) {
		t.Errorf("$and[0] is a bare schema; it must be wrapped in $jsonSchema")
	}
}

// B2: a nullable enum array item only accepts null.
func TestB2_NullableEnumItems(t *testing.T) {
	m := bsonSchema(t, `func DefineTask() static.Schema {
	return static.Schema{Properties: static.Properties{
		"labels": static.Array[static.Enum[static.String]]{AllowNull: true, Items: static.Enum[static.String]{Enum: []static.String{"a", "b"}}},
	}}
}`)
	item, _ := m.Properties["labels"].Items.(*BsonSchemaModel)
	if item == nil {
		t.Fatal("labels has no item schema")
	}
	if len(item.Type) == 1 && item.Type[0] == "null" {
		t.Fatalf("item bsonType is [\"null\"] with enum %v: no enum value can pass", item.Enum)
	}
}

// B3: required properties are listed twice.
func TestB3_DuplicateRequired(t *testing.T) {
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

// B7: a nil schema panics.
func TestB7_NilSchema(t *testing.T) {
	if p := catch(func() { ToMongoValidationSchema(nil) }); p != nil {
		t.Fatalf("ToMongoValidationSchema(nil) panicked: %v", p)
	}
}

// X1: time fields fail their own validator (timestamp vs date).
func TestX1_TimeTypeMismatch(t *testing.T) {
	m := bsonSchema(t, `func DefineEvent() static.Schema {
	return static.Schema{Properties: static.Properties{
		"at": static.Scalar{Type: []static.BasicType{static.TypeTimeStamp}},
	}}
}`)
	goType, err := GetGoType([]string{"timestamp"}, "At")
	if err != nil {
		t.Fatal(err)
	}
	if bt := m.Properties["at"].Type; goType == TimeType && len(bt) > 0 && bt[0] == "Timestamp" {
		t.Fatalf("Go type is %s (stored as BSON date) but validator requires bsonType %q", goType, bt[0])
	}
}

// G1: slice aliasing in append(parents, …) is latent today. This test
// passes now and guards against a refactor that keeps a derived slice
// across a recursive call.
func TestG1_NestedNamesConsistent(t *testing.T) {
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
