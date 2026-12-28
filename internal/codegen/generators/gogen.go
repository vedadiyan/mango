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
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/iancoleman/strcase"
	"github.com/vedadiyan/mango/internal/codegen"
	"github.com/vedadiyan/mango/static"
	"golang.org/x/tools/imports"
)

type (
	// GoBasicType names a basic Go type in generated code.
	GoBasicType string
	// GoStructType names a struct type in generated code.
	GoStructType string
	// GoArrayType names a slice or array type in generated code.
	GoArrayType string

	// Types is the model of the code to generate. It maps each type name to
	// its fields, and each field name to its Go type and struct tag.
	//
	// Keys starting with "$" describe enums: the map holds the enum's
	// constants and its underlying type under "$type".
	Types map[string]map[string][2]string

	// CombinatorType names a schema combinator.
	CombinatorType string

	// GoTypeOptions configures GetGoType.
	GoTypeOptions struct {
		// optional is "*" if the type is optional.
		optional string
	}

	// GoTypeOption configures GetGoType.
	GoTypeOption func(*GoTypeOptions)

	// GoTagOption adds options to a struct tag built by GetTags.
	GoTagOption func(*[]string)

	// Field describes a field of a generated struct.
	Field struct {
		// Name is the name of the field.
		Name string
		// Type is the Go type of the field.
		Type string
		// Tags is the struct tag of the field.
		Tags string
	}

	// GoGenModel is the data passed to the code generation template.
	GoGenModel struct {
		// PackageName is the package of the generated code.
		PackageName string
		// ImportList lists the packages to import. Unused ones are removed.
		ImportList []string
		// Fields holds the types to generate.
		Fields Types
	}

	// ConcreteType is an element type together with its array depth.
	ConcreteType struct {
		// Type is the element type.
		Type string
		// Depth is the number of array dimensions around it.
		Depth int
	}
)

const (
	// EmptyString is the empty string.
	EmptyString = ""

	// CombinatorTypeInavlid marks a value that is not a combinator.
	CombinatorTypeInavlid CombinatorType = "Invalid"
	// CombinatorTypeOneOf requires exactly one spec to match.
	CombinatorTypeOneOf CombinatorType = "OneOf"
	// CombinatorTypeAnyOf requires at least one spec to match.
	CombinatorTypeAnyOf CombinatorType = "AnyOf"
	// CombinatorTypeAllOf requires every spec to match.
	CombinatorTypeAllOf CombinatorType = "AllOf"
	// CombinatorTypeNot requires its spec not to match.
	CombinatorTypeNot CombinatorType = "Not"
)

// Go type names used in generated code.
const (
	// DateType is generated for dates.
	DateType = "time.Time"
	// TimeType is generated for MongoDB's internal timestamps.
	TimeType = "bson.Timestamp"
	// ObjectIdType is generated for object IDs.
	ObjectIdType = "bson.ObjectID"
	// BsonAType is a BSON array.
	BsonAType = "bson.A"
	// BsonEType is an element of a BSON document.
	BsonEType = "bson.E"
	// BsonDType is an ordered BSON document.
	BsonDType = "bson.D"
	// BsonMType is an unordered BSON document.
	BsonMType = "bson.M"
	// BoolType is generated for booleans.
	BoolType = "bool"
	// IntType is Go's int.
	IntType = "int"
	// Int8Type is Go's int8.
	Int8Type = "int8"
	// Int16Type is Go's int16.
	Int16Type = "int16"
	// Int32Type is generated for int.
	Int32Type = "int32"
	// Int64Type is generated for long.
	Int64Type = "int64"
	// UintType is Go's uint.
	UintType = "uint"
	// Uint8Type is Go's uint8.
	Uint8Type = "uint8"
	// Uint16Type is Go's uint16.
	Uint16Type = "uint16"
	// Uint32Type is Go's uint32.
	Uint32Type = "uint32"
	// Uint64Type is Go's uint64.
	Uint64Type = "uint64"
	// Float32Type is Go's float32.
	Float32Type = "float32"
	// Float64Type is generated for double.
	Float64Type = "float64"
	// DecimalType is generated for decimal.
	DecimalType = "bson.Decimal128"
	// Complex64Type is Go's complex64.
	Complex64Type = "complex64"
	// Complex128Type is Go's complex128.
	Complex128Type = "complex128"
	// StringType is generated for strings, regular expressions and JavaScript.
	StringType = "string"
	// ByteType is Go's byte.
	ByteType = "byte"
	// RuneType is Go's rune.
	RuneType = "rune"
	// BinaryType is generated for binary data.
	BinaryType = "[]byte"
	// AnyType is generated for fields with several or unknown types.
	AnyType = "any"
)

var (
	//go:embed gogen.go.tmpl
	goGenTemplate string

	// opaqueTypes are encoded as-is and tagged "opaque" so the codec does
	// not rewrite them.
	opaqueTypes = []string{
		DateType,
		TimeType,
		ObjectIdType,
		DecimalType,
		BsonAType,
		BsonEType,
		BsonDType,
		BsonMType,
	}

	// systemTypes are built-in and well-known types, left unchanged by the
	// genericType template function.
	systemTypes = []string{
		"any",
		"bson.M",
		"bson.A",
		"bson.D",
		BoolType,
		IntType,
		Int8Type,
		Int16Type,
		Int32Type,
		Int64Type,
		UintType,
		Uint8Type,
		Uint16Type,
		Uint32Type,
		Uint64Type,
		Float32Type,
		Float64Type,
		Complex64Type,
		Complex128Type,
		StringType,
		ByteType,
		RuneType,
		DateType,
		TimeType,
		ObjectIdType,
		DecimalType,
	}

	// invalidNameRegex matches characters that names of fields and types cannot
	// contain.
	invalidNameRegex = regexp.MustCompile(`[^A-Za-z0-9_]`)

	// specialCharRegex matches characters that names of enums cannot contain.
	specialCharRegex = regexp.MustCompile(`^[^\w_]|^[\d]|([^\w])`)
)

// TemplateFunctions returns the functions available to the code generation
// template:
//
//   - enumBaseTypes: returns the Go types that a decoded enum value may have.
//   - hasPrefix, trimPrefix: wrappers for strings.HasPrefix and TrimPrefix.
//   - genericType: replaces a non-system element type with T, keeping any
//     pointer and slice prefix (for example, []*Foo becomes []*T).
//   - arraySymbol: returns the pointer and slice prefix of a type.
//   - elementType: returns a type without its slice prefix.
//   - dict: builds a map from alternating keys and values.
func TemplateFunctions() template.FuncMap {
	splitPattern := regexp.MustCompile(`([\*\[\]]*)`)
	arrayPattern := regexp.MustCompile(`^([\*\[\]]{2,})+`)
	return template.FuncMap{
		"goValue": goValue,
		"hasPrefix": func(a, b string) bool {
			return strings.HasPrefix(a, b)
		},
		"genericType": func(in string) string {
			if len(strings.TrimSpace(in)) == 0 {
				return "any"
			}
			values := SplitInTwo(splitPattern, in)
			if !slices.Contains(systemTypes, values[1]) {
				return fmt.Sprintf("%sT", values[0])
			}
			return strings.Join(values, "")
		},
		"trimPrefix": func(in string, prefix string) string {
			return strings.TrimPrefix(in, prefix)
		},
		"arraySymbol": func(in string) string {
			return arrayPattern.FindString(in)
		},
		"elementType": func(in string) string {
			return strings.TrimPrefix(in, arrayPattern.FindString(in))
		},
		"dict": func(values ...any) map[string]any {
			result := make(map[string]any)
			for i := 0; i < len(values); i += 2 {
				result[values[i].(string)] = values[i+1]
			}
			return result
		},
		"enumBaseTypes": func(in string) []string {
			// Numbers may come back from BSON with another type than the one
			// the enum was declared with.
			if in == StringType {
				return []string{StringType}
			}
			return []string{IntType, Int32Type, Int64Type, Float64Type}
		},
	}
}

// GoGenSource renders types as gofmt-formatted Go source in package
// packageName.
func GoGenSource(packageName string, types Types) ([]byte, error) {
	importList := []string{
		"fmt",
		"github.com/vedadiyan/mango/tools",
		"go.mongodb.org/mongo-driver/v2/bson",
		"go.mongodb.org/mongo-driver/v2/x/bsonx/bsoncore",
	}
	return render(goGenTemplate, &GoGenModel{packageName, importList, types})
}

// render executes the template text with data and returns the result as
// gofmt-formatted Go source without unused imports.
func render(text string, data any) ([]byte, error) {
	tmpl, err := template.New("gogen").Funcs(TemplateFunctions()).Parse(text)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := tmpl.Execute(&buffer, data); err != nil {
		return nil, err
	}
	// Declaration errors are names that are used twice.
	if _, err := parser.ParseFile(token.NewFileSet(), EmptyString, buffer.Bytes(), parser.DeclarationErrors); err != nil {
		return nil, fmt.Errorf("the generated code is not valid: %w", err)
	}
	out, err := format.Source(buffer.Bytes())
	if err != nil {
		return nil, fmt.Errorf("formatting generated code: %w", err)
	}
	out, err = imports.Process("", out, nil)
	if err != nil {
		return nil, fmt.Errorf("formatting generated code: %w", err)
	}
	return out, nil
}

// GoGenRender renders types as Go source in package packageName and writes
// it to fileName.autogen.go in dir. It panics on failure.
func GoGenRender(dir string, fileName string, packageName string, types Types) {
	out, err := GoGenSource(packageName, types)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName+".autogen.go"), out, 0o644); err != nil {
		panic(err)
	}
}

// ToGoTypeModel builds the type model for the object schema in. parents is
// the path of enclosing type names, which prefixes generated type names. If
// forceOptional is true, all fields are optional.
func ToGoTypeModel(in codegen.TypedParam, parents []string, forceOptional bool) (Types, error) {
	schema, err := in.GetSchema()
	if err != nil {
		return nil, err
	}

	if schema == nil {
		return nil, nil
	}

	properties, err := schema.GetProperties()
	if err != nil {
		return nil, err
	}

	rootCombinators, err := in.GetRootCombinators()
	if err != nil {
		return nil, err
	}

	requiredList, err := schema.GetRequiredStringArray()
	if err != nil {
		return nil, err
	}

	out := make(Types)
	parentIdentKey := flaten(parents)
	out[parentIdentKey] = make(map[string][2]string)

	for explicitKey, value := range properties {

		explicitRequired, err := value.GetRequiredOrFalse()
		if err != nil {
			return nil, err
		}
		if slices.Contains(requiredList, explicitKey) {
			explicitRequired = true
		}

		if value.IsArray() {
			res, err := ToGoArrayType([]bool{false}, explicitKey, value, parents, WithOmitEmpty(!explicitRequired))
			if err != nil {
				return nil, err
			}
			deepCopy(out, res)
			continue
		}
		if value.IsCombinator() {
			res, err := ToGoCombinatorType(explicitKey, value, parents)
			if err != nil {
				return nil, err
			}
			deepCopy(out, res)
			continue
		}

		identKey := MakePascalCase(explicitKey)
		currentIdentSlice := append(parents, identKey)
		typeName := identKey

		if value.IsObject() {
			typeIdentSlice := objectPath(parents, identKey)
			res, err := ToGoTypeModel(value, typeIdentSlice, forceOptional)
			if err != nil {
				return nil, err
			}
			deepCopy(out, res)
			typeName = flaten(typeIdentSlice)
		}

		explicitType, err := value.GetType()
		if err != nil {
			return nil, err
		}

		constructedType := explicitType
		isEnum := false

		if explicitType == nil {
			explicitEnum, err := value.GetEnum()
			if err != nil {
				return nil, err
			}

			if explicitEnum == nil {
				return nil, fmt.Errorf("unspecified type")
			}
			isEnum = true
			constructedTypeName := strcase.ToScreamingSnake(specialCharRegex.ReplaceAllString(flaten(currentIdentSlice), ""))
			constructedType = []string{constructedTypeName}
			enumType := flaten([]string{"$", constructedTypeName})
			out[enumType] = make(map[string][2]string)

			for i, value := range explicitEnum {
				switch t := value.(type) {
				case string:
					{
						enumValue := strconv.Quote(t)
						enumKey := strcase.ToScreamingSnake(flaten([]string{constructedTypeName, "_", specialCharRegex.ReplaceAllString(t, " ")}))
						if _, ok := out[enumType][enumKey]; ok {
							out[enumType][fmt.Sprintf("%s_%d", enumKey, i)] = [2]string{enumValue}
							continue
						}
						out[enumType][enumKey] = [2]string{enumValue}
					}
				default:
					{
						enumValue := fmt.Sprintf("%v", t)
						enumKey := strcase.ToScreamingSnake(flaten([]string{constructedTypeName, "_", specialCharRegex.ReplaceAllString(fmt.Sprintf("%v", t), " ")}))
						if _, ok := out[enumType][enumKey]; ok {
							out[enumType][fmt.Sprintf("%s_%d", enumKey, i)] = [2]string{enumValue}
							continue
						}
						out[enumType][enumKey] = [2]string{enumValue}
					}
				}
			}
			out[enumType]["$type"] = [2]string{enumGoType(value.TypeName)}
		}

		goType, err := GetGoType(constructedType, objectTypeName(value, typeName), WithRequired(explicitRequired && !forceOptional))
		if err != nil {
			return nil, err
		}

		goTags := GetTags(explicitKey, WithOmitEmpty(!explicitRequired || forceOptional), WithOpaque(goType))

		if isEnum {
			goType = fmt.Sprintf("$%s", goType)
		}

		out[parentIdentKey][identKey] = [2]string{goType, goTags}
	}

	for _, rootCombinator := range rootCombinators {
		res, err := ToGoCombinatorType(EmptyString, rootCombinator, parents)
		if err != nil {
			return nil, err
		}
		deepCopy(out, res)
	}

	return out, nil
}

// ToGoArrayType builds the type model for the array field explicitKey
// described by value. dim records, for each enclosing array dimension,
// whether its elements may be null. opts configure the field's struct tag.
func ToGoArrayType(dim []bool, explicitKey string, value codegen.TypedParam, parents []string, opts ...GoTagOption) (Types, error) {
	if strings.TrimSpace(explicitKey) == EmptyString {
		return nil, fmt.Errorf("array definition requires a key")
	}

	innerSchema, err := value.GetSchema()
	if err != nil {
		return nil, err
	}

	if innerSchema == nil {
		return nil, nil
	}

	allowNull, err := innerSchema.GetAllowNull()
	if err != nil {
		return nil, err
	}

	items, err := innerSchema.GetItemsAsArray()
	if err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return nil, fmt.Errorf("expected at least one type but found zero")
	}

	identKey := MakePascalCase(explicitKey)
	parentIdentKey := flaten(parents)
	currentIdentSlice := objectPath(parents, identKey)

	out := make(Types)
	out[parentIdentKey] = make(map[string][2]string)

	if len(items) > 1 {
		out[parentIdentKey][identKey] = [2]string{"[]any", GetTags(explicitKey, opts...)}
		return out, nil
	}

	currentType := items[0]

	if currentType.IsObject() {
		res, err := ToGoTypeModel(items[0], currentIdentSlice, false)
		if err != nil {
			return nil, err
		}
		deepCopy(out, res)
	}

	if currentType.IsArray() {
		res, err := ToGoArrayType(append(dim, allowNull), explicitKey, items[0], parents, opts...)
		if err != nil {
			return nil, err
		}
		return res, nil
	}

	explicitType, err := currentType.GetType()
	if err != nil {
		return nil, err
	}

	goType, err := GetGoType(explicitType, objectTypeName(currentType, flaten(currentIdentSlice)))
	if err != nil {
		return nil, err
	}

	if allowNull {
		goType = fmt.Sprintf("*%s", goType)
	}

	goTags := GetTags(explicitKey, append(opts, WithOpaque(goType))...)

	arrayDimensions := ""
	for _, value := range dim {
		pointer := ""
		if value {
			pointer = "*"
		}
		arrayDimensions = fmt.Sprintf("%s%s[]", arrayDimensions, pointer)
	}

	out[parentIdentKey][identKey] = [2]string{fmt.Sprintf("%s%s", arrayDimensions, goType), goTags}
	return out, nil
}

// ToGoCombinatorType builds the type model for a combinator. If explicitKey
// is empty, the combinator's fields are merged into the parent type;
// otherwise they form a new type referenced by field explicitKey.
func ToGoCombinatorType(explicitKey string, value codegen.TypedParam, parents []string) (Types, error) {
	schema, err := value.GetSchema()
	if err != nil {
		return nil, err
	}

	if schema == nil {
		return nil, nil
	}

	specs, err := schema.GetSpecs()
	if err != nil {
		return nil, err
	}

	identKey := MakePascalCase(explicitKey)
	isDynamicIdent := false
	if strings.TrimSpace(identKey) == EmptyString {
		identKey = "Annonymous"
		isDynamicIdent = true
	}

	parentIdentKey := identKey
	if len(parents) > 0 {
		parentIdentKey = flaten(parents)
	}

	currentIdentSlice := objectPath(parents, identKey)
	currentIdentKey := flaten(currentIdentSlice)

	out := make(Types)
	out[parentIdentKey] = make(map[string][2]string)
	out[currentIdentKey] = make(map[string][2]string)

	for _, spec := range specs {
		innerSchema, err := spec.GetSchema()
		if err != nil {
			return nil, nil
		}

		if innerSchema == nil {
			continue
		}

		explicitObjectName, err := spec.GetObjectName()
		if err != nil {
			return nil, err
		}

		innerIdentKey := ""
		hasInnerIdentKey := false

		if explicitObjectName != nil {
			innerIdentKey = MakePascalCase(*explicitObjectName)
			hasInnerIdentKey = true
		}

		innerIdentSlice := objectPath(currentIdentSlice, innerIdentKey)

		if spec.IsArray() {
			res, err := ToGoArrayType([]bool{false}, innerIdentKey, spec, currentIdentSlice)
			if err != nil {
				return nil, err
			}
			deepCopy(out, res)
			continue
		}

		if spec.IsObject() {
			res, err := ToGoTypeModel(spec, innerIdentSlice, !hasInnerIdentKey)
			if err != nil {
				return nil, err
			}
			deepCopy(out, res)
		}

		if innerIdentKey == EmptyString {
			continue
		}

		explicitType, err := spec.GetType()
		if err != nil {
			return nil, err
		}
		explicitRequired, err := spec.GetRequiredOrFalse()
		if err != nil {
			return nil, err
		}
		goType, err := GetGoType(explicitType, objectTypeName(spec, flaten(innerIdentSlice)), WithRequired(explicitRequired))
		if err != nil {
			return nil, err
		}

		goTags := GetTags(*explicitObjectName, WithOmitEmpty(!explicitRequired), WithOpaque(goType))

		out[currentIdentKey][innerIdentKey] = [2]string{goType, goTags}
	}

	if !isDynamicIdent {
		goTags := GetTags(explicitKey)
		out[parentIdentKey][identKey] = [2]string{currentIdentKey, goTags}
		return out, nil
	}

	out[parentIdentKey] = out[currentIdentKey]
	delete(out, currentIdentKey)
	return out, nil
}

// WithRequired makes the type a pointer unless required is true.
func WithRequired(required bool) GoTypeOption {
	return func(gto *GoTypeOptions) {
		if !required {
			gto.optional = "*"
		}
	}
}

// GetGoType maps schema type names to a Go type. name is used for object
// types. A "null" type makes the result a pointer. More than two types
// yield any.
func GetGoType(in []string, name string, opts ...GoTypeOption) (string, error) {
	if len(in) > 1 {
		return "any", nil
	}

	options := GoTypeOptions{}

	for _, opt := range opts {
		opt(&options)
	}

	typ := EmptyString
	for _, i := range in {
		switch static.BasicType(i) {
		case static.TypeNil:
			{
				options.optional = "*"
			}
		case static.TypeObject:
			{
				typ = name
			}
		case static.TypeBinary:
			{
				typ = BinaryType
			}
		case static.TypeBool:
			{
				typ = BoolType
			}
		case static.TypeDouble:
			{
				typ = Float64Type
			}
		case static.TypeDecimal:
			{
				typ = DecimalType
			}
		case static.TypeInt:
			{
				typ = Int32Type
			}
		case static.TypeLong:
			{
				typ = Int64Type
			}
		case static.TypeString, static.TypeJavaScript, static.TypeRegex:
			{
				typ = StringType
			}
		case static.TypeDate:
			{
				typ = DateType
			}
		case static.TypeTimeStamp:
			{
				typ = TimeType
			}
		case static.TypeObjectId:
			{
				typ = ObjectIdType
			}
		default:
			{
				typ = i
			}
		}
	}

	if strings.TrimSpace(typ) == EmptyString {
		return AnyType, nil
	}

	return fmt.Sprintf("%s%s", options.optional, typ), nil
}

// objectPath returns parents followed by the name for the type of the object
// name. The code generated for a field and a type already uses some names, for
// example the function XName for a field X, so these get the suffix Object.
func objectPath(parents []string, name string) []string {
	switch name {
	case "Type":
		{
			name += "Object"
		}
	case "Name", "Specs", "BsonE":
		{
			// The type of the schema itself does not belong to a field.
			if len(parents) > 1 {
				name += "Object"
			}
		}
	}
	return append(slices.Clone(parents), name)
}

// objectTypeName returns the Go type for objects described by value: name if
// value declares their properties, or else a document with any fields.
func objectTypeName(value codegen.TypedParam, name string) string {
	if value.IsObject() {
		return name
	}
	return BsonDType
}

// enumGoType returns the Go type for the values of the enum named by the
// fully qualified type name in.
func enumGoType(in string) string {
	switch in {
	case codegen.EnumIntType:
		{
			return Int64Type
		}
	case codegen.EnumIntFloat:
		{
			return Float64Type
		}
	default:
		{
			return StringType
		}
	}
}

// WithOmitEmpty adds the omitempty option if val is true.
func WithOmitEmpty(val bool) GoTagOption {
	return func(s *[]string) {
		if val {
			*s = append(*s, "omitempty")
		}
	}
}

// WithOpaque adds the opaque option if goTypeName is an opaque type.
func WithOpaque(goTypeName string) GoTagOption {
	return func(s *[]string) {
		if slices.Contains(opaqueTypes, strings.TrimLeft(goTypeName, "*")) {
			*s = append(*s, "opaque")
		}
	}
}

// GetTags returns the bson and json struct tags for the field explicitName.
// Both use the same name, except that "_id" becomes "id" in JSON.
func GetTags(explicitName string, opts ...GoTagOption) string {
	tags := make([]string, 0)
	tags = append(tags, explicitName)

	for _, opt := range opts {
		opt(&tags)
	}

	jsonTags := []string{explicitName}
	if explicitName == "_id" {
		jsonTags[0] = "id"
	}
	// The other options only have a meaning for BSON.
	if slices.Contains(tags[1:], "omitempty") {
		jsonTags = append(jsonTags, "omitempty")
	}

	return fmt.Sprintf("`bson:\"%s\" json:\"%s\"`", strings.Join(tags, ","), strings.Join(jsonTags, ","))
}

// deepCopy merges src into dest. Fields of a type present in both are
// merged, with src taking precedence.
func deepCopy(dest Types, src Types) {
	for key, value := range src {
		if _, ok := dest[key]; !ok {
			dest[key] = value
			continue
		}
		for name, field := range value {
			if existing, ok := dest[key][name]; ok && existing[0] != field[0] && name != "$type" {
				// Specs of a combinator can have a field with different types.
				field = [2]string{AnyType, strings.Replace(field[1], ",opaque", "", 1)}
			}
			dest[key][name] = field
		}
	}
}

// flaten concatenates in into a single identifier.
func flaten(in []string) string {
	out := bytes.NewBufferString("")

	for _, value := range in {
		out.WriteString(value)
	}

	return out.String()
}

// MakePascalCase converts str to PascalCase.
func MakePascalCase(str string) string {
	out := invalidNameRegex.ReplaceAllString(strcase.ToCamel(str), "")
	if out == EmptyString {
		return EmptyString
	}
	// Exported names start with an upper case letter.
	if first := out[0]; first >= 'a' && first <= 'z' {
		return strcase.ToCamel(out)
	}
	if first := out[0]; first < 'A' || first > 'Z' {
		return "X" + out
	}
	return out
}

// GetCombinatorType returns the combinator named by the fully qualified type
// name in, and reports whether in names a combinator.
func GetCombinatorType(in string) (CombinatorType, bool) {
	_, str, _ := strings.CutLast(strings.TrimFunc(in, func(r rune) bool { return r == '[' || r == ']' }), ".")
	typ := CombinatorType(str)
	switch typ {
	case CombinatorTypeOneOf, CombinatorTypeAnyOf, CombinatorTypeAllOf, CombinatorTypeNot:
		{
			return typ, true
		}
	default:
		{
			return CombinatorType(""), false
		}
	}
}

// SplitInTwo splits s into its leading pointer and slice prefix (matched by
// re) and the remaining element type.
func SplitInTwo(re *regexp.Regexp, s string) []string {
	n := 2

	if len(s) == 0 {
		return []string{""}
	}

	matches := re.FindAllStringIndex(s, n)

	strings := make([]string, 0, len(matches))

	for i := range len(matches) - 1 {
		match := matches[i]
		if n > 0 && len(strings) >= n-1 {
			break
		}

		strings = append(strings, s[match[0]:match[1]])
	}

	if len(matches) == 1 {
		x := s[matches[0][0]:]
		return []string{x, "any"}
	}

	finalMatch := matches[len(matches)-1]
	strings = append(strings, s[finalMatch[0]-1:])

	return strings
}
