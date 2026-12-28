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

// Package tools provides helpers used by generated code.
package tools

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type (
	// Converter copies the value src into target. It is called for each
	// value that is not a pointer, slice, array or interface.
	Converter func(src reflect.Value, target reflect.Value) error

	// options holds the settings made by Option.
	options struct {
		// converter copies individual values. If nil, they are assigned.
		converter Converter
	}

	// Option configures Copy.
	Option func(*options)
)

var (
	// dateTimeType is the type that the driver uses for dates in a bson.D.
	dateTimeType = reflect.TypeFor[bson.DateTime]()
	// timeType is the type of dates in generated code.
	timeType = reflect.TypeFor[time.Time]()
	// binaryType is the type that the driver uses for binary data in a bson.D.
	binaryType = reflect.TypeFor[bson.Binary]()
	// mapType is the type that the driver uses for documents if it is set to
	// decode them to bson.M.
	mapType = reflect.TypeFor[bson.M]()
	// documentType is the underlying type of documents in generated code.
	documentType = reflect.TypeFor[bson.D]()
	// bytesType is the type of binary data in generated code.
	bytesType = reflect.TypeFor[[]byte]()
)

// Date returns v as a time in UTC, as the driver decodes dates.
func Date(v bson.DateTime) time.Time {
	return v.Time().UTC()
}

// Document returns v as an ordered document, sorted by key.
func Document(v bson.M) bson.D {
	out := make(bson.D, 0, len(v))
	for _, key := range slices.Sorted(maps.Keys(v)) {
		out = append(out, bson.E{Key: key, Value: v[key]})
	}
	return out
}

// WithConverter sets the function Copy uses to copy individual values. By
// default, dates and binary data are converted to time.Time and []byte, and
// other values are assigned directly.
func WithConverter(fn Converter) Option {
	return func(o *options) {
		o.converter = fn
	}
}

// Copy copies src into the value target points to. Pointers are followed
// and allocated as needed, and slices and arrays are copied element by
// element. All other values are copied by the converter, if one is set. If
// not, dates and binary data of the driver are converted to time.Time and
// []byte, and values of the type of the target are assigned directly.
//
// target must be a non-nil pointer.
func Copy(src any, target any, opts ...Option) error {
	if src == nil || target == nil {
		return nil
	}

	var fn Converter
	if opts != nil {
		options := &options{}
		for _, opt := range opts {
			opt(options)
		}
		fn = options.converter
	}
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer {
		return fmt.Errorf("expected pointer, got %s", value.Type())
	}
	return cp(reflect.ValueOf(src), value.Elem(), fn)
}

// cp copies sv into tv. See Copy.
func cp(sv reflect.Value, tv reflect.Value, fn Converter) error {
	// Follow source pointers and interfaces.
	for sv.Kind() == reflect.Pointer || sv.Kind() == reflect.Interface {
		sv = sv.Elem()
	}
	// The value is nil, or a pointer or interface led to nil.
	if !sv.IsValid() {
		tv.SetZero()
		return nil
	}

	// Allocate target pointers.
	for tv.Kind() == reflect.Pointer {
		tv.Set(reflect.New(tv.Type().Elem()))
		tv = tv.Elem()
	}

	switch sv.Kind() {
	case reflect.Slice, reflect.Array:
		{
			switch tv.Kind() {
			// Copy into an interface as a slice of the interface type.
			case reflect.Interface:
				{
					c := reflect.MakeSlice(reflect.SliceOf(tv.Type()), sv.Len(), sv.Cap())
					for i := range sv.Len() {
						if err := cp(sv.Index(i), c.Index(i), fn); err != nil {
							return err
						}
					}
					tv.Set(c)
					return nil
				}
			// Copy element by element, preserving length and capacity.
			case reflect.Slice:
				{
					tv.SetZero()
					tv.Grow(sv.Len())
					tv.SetLen(sv.Len())
					tv.SetCap(sv.Len())

					for i := range sv.Len() {
						if err := cp(sv.Index(i), tv.Index(i), fn); err != nil {
							return err
						}
					}
					return nil
				}
			case reflect.Array:
				{
					tv.SetZero()
					for i := range sv.Len() {
						if err := cp(sv.Index(i), tv.Index(i), fn); err != nil {
							return err
						}
					}
					return nil
				}
			default:
				{
					return fmt.Errorf("expected either slice or array, got %s", tv.Type())
				}
			}
		}
	default:
		{
			if fn != nil {
				return fn(sv, tv)
			}

			return assign(sv, tv)
		}
	}
}

// assign sets tv to sv, converting dates and binary data of the driver. It
// returns an error if tv has another type.
func assign(sv reflect.Value, tv reflect.Value) error {
	src, target := sv.Type(), tv.Type()
	if src == target {
		tv.Set(sv)
		return nil
	}
	switch {
	case src == dateTimeType && target == timeType:
		{
			tv.Set(reflect.ValueOf(Date(bson.DateTime(sv.Int()))))
			return nil
		}
	case src == binaryType && target == bytesType:
		{
			tv.SetBytes(sv.Interface().(bson.Binary).Data)
			return nil
		}
	case src == mapType && documentType.ConvertibleTo(target):
		{
			tv.Set(reflect.ValueOf(Document(sv.Interface().(bson.M))).Convert(target))
			return nil
		}
	case !src.AssignableTo(target):
		{
			return fmt.Errorf("cannot copy %s to %s", src, target)
		}
	}
	tv.Set(sv)
	return nil
}

// FieldName returns the BSON key of the single field of struct type T: the
// name in its bson tag, or the Go field name if the tag sets none. It
// returns "-" if T is not a struct with exactly one field.
func FieldName[T any]() string {
	v := reflect.TypeFor[T]()

	if v.Kind() != reflect.Struct || v.NumField() != 1 {
		return "-"
	}

	field := v.Field(0)

	if value, ok := field.Tag.Lookup("bson"); ok {
		if name, _, _ := strings.Cut(value, ","); name != "" {
			return name
		}
	}

	return field.Name
}
