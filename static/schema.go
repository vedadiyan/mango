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

	// Index describes the index options for a field.
	Index struct {
		// Order is 1 for an ascending and -1 for a descending index.
		Order int
		// Unique rejects documents with a value that already exists.
		Unique bool
		// Sparse leaves out documents without the field.
		Sparse bool
		// Background builds the index without blocking other operations.
		Background bool
	}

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
		// Index sets the index of the field. It is not generated yet.
		Index Index

		// ObjectName names the field when the scalar is a combinator spec.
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
		// Index sets the index of the field. It is not generated yet.
		Index Index

		// OneOf holds schemas of which exactly one must match.
		OneOf Combinator[OneOf]
		// AnyOf holds schemas of which at least one must match.
		AnyOf Combinator[AnyOf]
		// AllOf holds schemas that must all match.
		AllOf Combinator[AllOf]
		// Not holds a condition that must not hold.
		Not Combinator[Not]

		// ObjectName names the object when it is a combinator spec.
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
		// Index sets the index of the field. It is not generated yet.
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
		// Index sets the index of the field. It is not generated yet.
		Index Index

		// AllowNull permits null elements.
		AllowNull bool

		// ObjectName names the array when it is a combinator spec.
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
