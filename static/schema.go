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

// Package static defines the types used to declare MongoDB schemas in Go.
//
// Schemas are declared as composite literals returned from exported
// functions. They are never evaluated at run time: the code generator reads
// them from source and produces Go types and a $jsonSchema validator.
//
//	func DefineUser() static.Schema {
//		return static.Schema{
//			Properties: static.Properties{
//				"name": static.Scalar{Type: []static.BasicType{static.TypeString}, Required: true},
//			},
//		}
//	}
//
// Because values are read statically, fields must be set using literals or
// constants.
package static

type (
	// Type is implemented by every schema node that can appear as a
	// property, array item or combinator spec. It cannot be implemented
	// outside this package.
	Type interface {
		typ()
	}

	// Index describes an index. As the Index of a field it indexes that field,
	// and static.Index{} is an ascending index. In the Indexes of a Schema, Keys
	// lists the fields.
	Index struct {
		// Keys lists the fields of an index in the Indexes of a Schema.
		Keys Keys
		// Order is 1 for an ascending and -1 for a descending index of a field.
		// The default is 1.
		Order int
		// Type is the type of the index of a field, if it has no Order.
		Type IndexType
		// Name is the name of the index. MongoDB needs different names for
		// indexes with the same keys.
		Name string
		// Unique rejects documents with values that already exist.
		Unique bool
		// Sparse leaves out documents without the fields.
		Sparse bool
		// ExpireAfterSeconds makes MongoDB delete a document this long after the
		// date in the field. If it is 0, the date is when the document is deleted.
		// Leave it out to keep documents.
		ExpireAfterSeconds int
		// Filter is a query that documents must match to be in the index.
		Filter Condition
		// Weights sets how much the fields of a text index count in the score of
		// a result, from 1 to 99999. The default is 1.
		Weights Weights
		// DefaultLanguage is the language of a text index, such as "german". The
		// default is English.
		DefaultLanguage string
		// LanguageOverride is the field that holds the language of a document in
		// a text index. The default is "language".
		LanguageOverride string
		// Min is the lowest coordinate of a 2d index. The default is -180.
		Min float64
		// Max is the highest coordinate of a 2d index. The default is 180.
		Max float64
		// Bits is the precision of a 2d index, from 1 to 32. The default is 26.
		Bits int
		// Background has no effect: MongoDB ignores it since version 4.2.
		Background bool
	}

	// Key is a field of an index.
	Key struct {
		// Field is the path of the field, such as "address.city". "$**" stands
		// for all fields, and "address.$**" for all fields below address.
		Field string
		// Order is 1 for ascending and -1 for descending. The default is 1.
		Order int
		// Type is the type of the index for this field, if it has no Order.
		Type IndexType
	}

	// Keys lists the fields of an index, in this order.
	Keys []Key

	// Indexes is a list of indexes.
	Indexes []Index

	// IndexType is a type of index other than ascending and descending.
	IndexType string

	// Weights maps fields of a text index to their weights.
	Weights map[string]int

	// Scalar describes a field holding a single value of one or more basic
	// types.
	Scalar struct {
		// Title is a short name for the schema.
		Title string
		// Description explains the schema.
		Description string
		// Type lists the allowed BSON types.
		Type []BasicType
		// Required makes the field mandatory.
		Required bool
		// Min is the minimum of a number.
		Min int
		// Max is the maximum of a number.
		Max int
		// ExclusiveMin excludes Min itself.
		ExclusiveMin bool
		// ExclusiveMax excludes Max itself.
		ExclusiveMax bool
		// MultipleOf is a number that the value must be a multiple of.
		MultipleOf float64
		// MinLen is the minimum length of a string.
		MinLen uint
		// MaxLen is the maximum length of a string.
		MaxLen int
		// Pattern is a regular expression that a string must match.
		Pattern string
		// Index creates an index of the field.
		Index Index

		// ObjectName is the field that holds the value, if the scalar is a spec of
		// a combinator. It has no effect elsewhere.
		ObjectName string
	}

	// Enum describes a field restricted to a fixed set of values.
	Enum[T Int | Float | String] struct {
		// Title is a short name for the schema.
		Title string
		// Description explains the schema.
		Description string
		// Required makes the field mandatory.
		Required bool
		// Enum lists the allowed values.
		Enum []T
		// Index creates an index of the field.
		Index Index
	}

	// Composite describes a nested object.
	Composite struct {
		// Title is a short name for the schema.
		Title string
		// Description explains the schema.
		Description string

		// Required is either a bool, marking the object itself as required,
		// or a []string listing its required properties.
		Required any

		// Properties maps the fields of an object to their schemas.
		Properties Properties
		// Dependencies maps a field to the fields that must be present with it.
		Dependencies Dependencies
		// MaxProperties is the maximum number of fields.
		MaxProperties int
		// MinProperties is the minimum number of fields.
		MinProperties int
		// AdditionalProperties allows fields that Properties does not list.
		AdditionalProperties bool
		// Index creates an index of the field.
		Index Index

		// OneOf holds schemas of which exactly one must match.
		OneOf Combinator[OneOf]
		// AnyOf holds schemas of which at least one must match.
		AnyOf Combinator[AnyOf]
		// AllOf holds schemas that must all match.
		AllOf Combinator[AllOf]
		// Not holds a condition that must not hold.
		Not Combinator[Not]

		// ObjectName is the field that holds the object, if it is a spec of a
		// combinator. Without it, the fields of the object are those of the
		// combinator.
		ObjectName string
	}

	// Combinator combines the schemas in Specs. T selects the kind of
	// combination: OneOf, AnyOf, AllOf or Not.
	Combinator[T OneOf | AnyOf | AllOf | Not] struct {
		// Title is a short name for the schema.
		Title string
		// Description explains the schema.
		Description string
		// Specs holds the schemas to combine.
		Specs T
		// Index creates an index of the field.
		Index Index

		// ObjectName names the combinator's generated type.
		ObjectName string
	}

	// Array describes a field holding a list of values matching Items.
	Array[T Type] struct {
		// Required makes the field mandatory.
		Required bool
		// Items describes the elements.
		Items T
		// MinItems is the minimum number of elements.
		MinItems int
		// MaxItems is the maximum number of elements.
		MaxItems int
		// UniqueItems requires all elements to be different.
		UniqueItems bool
		// AdditionalItems allows elements that Items does not describe.
		AdditionalItems bool
		// Index creates an index of the field.
		Index Index

		// AllowNull permits null elements.
		AllowNull bool

		// ObjectName is the field that holds the array, if it is a spec of a
		// combinator.
		ObjectName string
	}

	// NotCondition is a condition negated by a Not combinator.
	NotCondition struct {
		// Required lists properties that must not all be present.
		Required []string
	}

	// OneOf lists schemas of which exactly one must match.
	OneOf Items
	// AnyOf lists schemas of which at least one must match.
	AnyOf Items
	// AllOf lists schemas that must all match.
	AllOf Items

	// Not holds the single condition negated by a Combinator.
	Not [1]NotCondition

	// Schema is the root of a schema definition.
	Schema struct {
		// Title is a short name for the schema.
		Title string
		// Description explains the schema.
		Description string
		// Properties maps the fields of a document to their schemas.
		Properties Properties
		// Dependencies maps a field to the fields that must be present with it.
		Dependencies Dependencies

		// Conditions are MongoDB query conditions that documents must also
		// satisfy.
		Conditions Conditions

		// Indexes lists indexes of several fields, or more than one index of
		// the same field.
		Indexes Indexes

		// OneOf holds schemas of which exactly one must match.
		OneOf Combinator[OneOf]
		// AnyOf holds schemas of which at least one must match.
		AnyOf Combinator[AnyOf]
		// AllOf holds schemas that must all match.
		AllOf Combinator[AllOf]
		// Not holds a condition that must not hold.
		Not Combinator[Not]
	}

	// BasicType is a MongoDB BSON type alias, as used by $jsonSchema's
	// bsonType keyword.
	BasicType string

	// BasicTypes is a list of BSON types.
	BasicTypes []BasicType

	// Items is a list of schemas.
	Items []Type

	// Properties maps property names to their schemas.
	Properties map[string]Type

	// Dependencies maps a property to the properties that must be present
	// whenever it is.
	Dependencies map[string][]string

	// Condition is a MongoDB query expression.
	Condition map[string]any

	// Conditions is a list of query expressions, all of which must hold.
	Conditions []Condition

	// Int is an integer value allowed in an Enum.
	Int int64
	// Float is a floating-point value allowed in an Enum.
	Float float64
	// String is a string value allowed in an Enum.
	String string
)

// BSON types supported in schemas.
const (
	// TypeDouble is a 64-bit floating-point number.
	TypeDouble BasicType = "double"
	// TypeString is a UTF-8 string.
	TypeString BasicType = "string"
	// TypeBinary is binary data.
	TypeBinary BasicType = "binData"
	// TypeObjectId is an object ID.
	TypeObjectId BasicType = "objectId"
	// TypeBool is a boolean.
	TypeBool BasicType = "bool"
	// TypeNil is null.
	TypeNil BasicType = "null"
	// TypeRegex is a regular expression.
	TypeRegex BasicType = "regex"
	// TypeJavaScript is JavaScript code.
	TypeJavaScript BasicType = "javascript"
	// TypeInt is a 32-bit integer.
	TypeInt BasicType = "int"
	// TypeDate is a point in time.
	TypeDate BasicType = "date"
	// TypeTimeStamp is MongoDB's internal timestamp.
	TypeTimeStamp BasicType = "timestamp"
	// TypeLong is a 64-bit integer.
	TypeLong BasicType = "long"
	// TypeDecimal is a 128-bit decimal number.
	TypeDecimal BasicType = "decimal"
	// TypeObject is a document.
	TypeObject BasicType = "object"
)

// Index types supported in schemas.
const (
	// IndexText searches for words in text. A collection can have one text
	// index, which can have several fields.
	IndexText IndexType = "text"
	// Index2DSphere finds places on the earth, stored as GeoJSON.
	Index2DSphere IndexType = "2dsphere"
	// Index2D finds points on a flat plane, stored as pairs of coordinates.
	Index2D IndexType = "2d"
	// IndexHashed indexes the hash of a value, for hashed sharding.
	IndexHashed IndexType = "hashed"
)

// justPanic panics. The typ methods only mark their types as implementing
// Type and are never meant to be called.
func justPanic() {
	panic("this method should never be called")
}

// typ marks Scalar as a Type.
func (Scalar) typ() {
	justPanic()
}

// typ marks Enum as a Type.
func (Enum[T]) typ() {
	justPanic()
}

// typ marks Composite as a Type.
func (Composite) typ() {
	justPanic()
}

// typ marks Combinator as a Type.
func (Combinator[T]) typ() {
	justPanic()
}

// typ marks Array as a Type.
func (Array[T]) typ() {
	justPanic()
}
