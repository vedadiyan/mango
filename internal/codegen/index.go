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
	"fmt"
	"math"
	"slices"

	"github.com/vedadiyan/mango/static"
)

type (
	// IndexKey is a field of an index.
	IndexKey struct {
		// Field is the path of the field, such as "address.city".
		Field string
		// Order is 1 for ascending and -1 for descending. It is 0 if the key has
		// a Type.
		Order int64
		// Type is the type of the index for this field, or empty.
		Type string
	}

	// Index is an index of a collection. Options that are not set are nil.
	Index struct {
		// Keys lists the indexed fields. It is empty for the index of a single
		// field, which does not know its path.
		Keys []IndexKey
		// Key is the key of a single field, without its path.
		Key IndexKey
		// Name is the name of the index, or empty for the default.
		Name string
		// Unique rejects documents with values that already exist.
		Unique *bool
		// Sparse leaves out documents without the fields.
		Sparse *bool
		// ExpireAfterSeconds is how long after the time in the field MongoDB
		// deletes a document.
		ExpireAfterSeconds *int64
		// Filter is a query that documents must match to be in the index.
		Filter map[string]any
		// Weights maps fields of a text index to their weights.
		Weights map[string]any
		// DefaultLanguage is the language of a text index.
		DefaultLanguage string
		// LanguageOverride is the field with the language of a document.
		LanguageOverride string
		// Min is the lowest coordinate of a 2d index.
		Min *float64
		// Max is the highest coordinate of a 2d index.
		Max *float64
		// Bits is the precision of a 2d index.
		Bits *int64
	}
)

// HasType reports whether a key of the index has the type typ.
func (i Index) HasType(typ static.IndexType) bool {
	return slices.ContainsFunc(i.Keys, func(key IndexKey) bool { return key.Type == string(typ) })
}

// GetIndex returns the Index of a field, or nil if it is not set.
func (t TypedParam) GetIndex() (*Index, error) {
	schema, err := t.GetSchema()
	if err != nil || schema == nil {
		return nil, err
	}
	typedParam, err := schema.LookupCast[TypedParam]("Index")
	if err != nil || typedParam == nil {
		return nil, err
	}
	index, err := parseIndex(*typedParam)
	if err != nil {
		return nil, err
	}
	if len(index.Keys) != 0 {
		return nil, fmt.Errorf("the index of a field cannot have Keys; use the Indexes of the schema")
	}
	return index, nil
}

// GetIndexes returns the schema's Indexes, or nil if it is not set.
func (r RawSchema) GetIndexes() ([]Index, error) {
	typedParam, err := r.LookupCast[TypedParam]("Indexes")
	if err != nil || typedParam == nil {
		return nil, err
	}
	items, err := CopyCast[[]any](typedParam.Value)
	if err != nil {
		return nil, err
	}
	out := make([]Index, len(items))
	for i, item := range items {
		typedParam, err := CopyCast[TypedParam](item)
		if err != nil {
			return nil, err
		}
		index, err := parseIndex(typedParam)
		if err != nil {
			return nil, err
		}
		if len(index.Keys) == 0 {
			return nil, fmt.Errorf("index %d has no Keys", i)
		}
		out[i] = *index
	}
	return out, nil
}

// parseIndex converts an index literal.
func parseIndex(in TypedParam) (*Index, error) {
	schema, err := CopyCast[RawSchema](in.Value)
	if err != nil {
		return nil, err
	}
	out := &Index{}
	if out.Name, err = schema.lookupString("Name"); err != nil {
		return nil, err
	}
	if out.DefaultLanguage, err = schema.lookupString("DefaultLanguage"); err != nil {
		return nil, err
	}
	if out.LanguageOverride, err = schema.lookupString("LanguageOverride"); err != nil {
		return nil, err
	}
	if out.Min, err = schema.lookupFloat("Min"); err != nil {
		return nil, err
	}
	if out.Max, err = schema.lookupFloat("Max"); err != nil {
		return nil, err
	}
	if out.Bits, err = schema.LookupCast[int64]("Bits"); err != nil {
		return nil, err
	}
	if out.Weights, err = schema.lookupDocument("Weights"); err != nil {
		return nil, err
	}
	if out.Unique, err = schema.LookupCast[bool]("Unique"); err != nil {
		return nil, err
	}
	if out.Sparse, err = schema.LookupCast[bool]("Sparse"); err != nil {
		return nil, err
	}
	if out.ExpireAfterSeconds, err = schema.LookupCast[int64]("ExpireAfterSeconds"); err != nil {
		return nil, err
	}
	if v := out.ExpireAfterSeconds; v != nil && (*v < 0 || *v > math.MaxInt32) {
		return nil, fmt.Errorf("ExpireAfterSeconds must be between 0 and %d, got %d", math.MaxInt32, *v)
	}
	if out.Filter, err = schema.lookupDocument("Filter"); err != nil {
		return nil, err
	}
	if out.Key, err = parseIndexKey(schema); err != nil {
		return nil, err
	}
	if out.Keys, err = parseIndexKeys(schema); err != nil {
		return nil, err
	}
	if len(out.Keys) != 0 && (schema.Lookup("Order") != nil || schema.Lookup("Type") != nil) {
		return nil, fmt.Errorf("an index with Keys cannot have an Order or a Type; set those of its keys")
	}
	return out, nil
}

// parseIndexKeys returns the Keys of an index literal, or nil if it is not
// set.
func parseIndexKeys(in RawSchema) ([]IndexKey, error) {
	typedParam, err := in.LookupCast[TypedParam]("Keys")
	if err != nil || typedParam == nil {
		return nil, err
	}
	items, err := CopyCast[[]any](typedParam.Value)
	if err != nil {
		return nil, err
	}
	out := make([]IndexKey, len(items))
	for i, item := range items {
		typedParam, err := CopyCast[TypedParam](item)
		if err != nil {
			return nil, err
		}
		key, err := CopyCast[RawSchema](typedParam.Value)
		if err != nil {
			return nil, err
		}
		if out[i], err = parseIndexKey(key); err != nil {
			return nil, err
		}
		if out[i].Field == "" {
			return nil, fmt.Errorf("key %d of an index has no Field", i)
		}
	}
	return out, nil
}

// parseIndexKey returns the Field, and the Order or Type, of an index or key
// literal. The default is ascending.
func parseIndexKey(in RawSchema) (IndexKey, error) {
	out := IndexKey{}
	field, err := in.lookupString("Field")
	if err != nil {
		return out, err
	}
	typ, err := in.lookupString("Type")
	if err != nil {
		return out, err
	}
	order, err := in.LookupCast[int64]("Order")
	if err != nil {
		return out, err
	}
	out.Field = field
	switch static.IndexType(typ) {
	case "":
		{
			out.Order = 1
			if order != nil && *order != 0 {
				out.Order = *order
			}
			if out.Order != 1 && out.Order != -1 {
				return out, fmt.Errorf("the Order of an index must be 1 or -1, got %d", *order)
			}
		}
	case static.IndexText, static.Index2DSphere, static.Index2D, static.IndexHashed:
		{
			if order != nil {
				return out, fmt.Errorf("an index cannot have both an Order and the Type %q", typ)
			}
			out.Type = typ
		}
	default:
		{
			return out, fmt.Errorf("unknown index type %q", typ)
		}
	}
	return out, nil
}

// lookupString returns the string stored under key, or an empty string if it
// is not present.
func (r RawSchema) lookupString(key string) (string, error) {
	value, err := r.LookupCast[string](key)
	if err != nil || value == nil {
		return "", err
	}
	return *value, nil
}

// lookupDocument returns the document stored under key as a plain map, or nil
// if it is not present.
func (r RawSchema) lookupDocument(key string) (map[string]any, error) {
	value, err := plainValue(r.Lookup(key))
	if err != nil || value == nil {
		return nil, err
	}
	return CopyCast[map[string]any](value)
}
