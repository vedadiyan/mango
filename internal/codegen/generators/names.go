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
	"fmt"
	"maps"
	"slices"

	"github.com/vedadiyan/mango/internal/codegen"
)

// nameChecker finds fields of a schema that would have the same Go name.
type nameChecker struct {
	// types maps the names of generated types to the paths of their fields.
	types map[string]string
}

// ValidateNames returns an error if two fields of the schema in would have
// the same Go name, or a field no name at all. name is the name of the schema.
func ValidateNames(name string, in codegen.TypedParam) error {
	n := &nameChecker{types: make(map[string]string)}
	return n.object(in, []string{name}, name, make(map[string]string))
}

// object checks the fields of in, which has a Go type with the name
// parents and the given path. fields maps the Go names of the type to the fields that have
// them.
func (n *nameChecker) object(in codegen.TypedParam, parents []string, path string, fields map[string]string) error {
	schema, err := in.GetSchema()
	if err != nil || schema == nil {
		return err
	}
	typeName := flaten(parents)
	if other, ok := n.types[typeName]; ok && other != path {
		return fmt.Errorf("the fields %q and %q would have the same Go type %s", other, path, typeName)
	}
	n.types[typeName] = path

	properties, err := schema.GetProperties()
	if err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(properties)) {
		if err := n.field(properties[key], parents, path, key, fields); err != nil {
			return err
		}
	}
	combinators, err := in.GetRootCombinators()
	if err != nil {
		return err
	}
	for _, combinator := range combinators {
		if err := n.specs(combinator, parents, path, fields); err != nil {
			return err
		}
	}
	return nil
}

// field checks the field key of the Go type with the name parents.
func (n *nameChecker) field(in codegen.TypedParam, parents []string, path string, key string, fields map[string]string) error {
	name := MakePascalCase(key)
	if name == EmptyString {
		return fmt.Errorf("the field %q of %s has no characters that a Go name can contain", key, path)
	}
	for _, name := range []string{name, name + "IfPresent"} {
		if other, ok := fields[name]; ok && other != key {
			return fmt.Errorf("the fields %q and %q of %s would have the same Go name %s", other, key, path, name)
		}
		fields[name] = key
	}

	for in.IsArray() {
		schema, err := in.GetSchema()
		if err != nil {
			return err
		}
		items, err := schema.GetItemsAsArray()
		if err != nil {
			return err
		}
		if len(items) != 1 {
			return nil
		}
		in = items[0]
	}
	parents, path = objectPath(parents, name), path+"."+key
	if in.IsCombinator() {
		return n.specs(in, parents, path, make(map[string]string))
	}
	if in.IsObject() {
		return n.object(in, parents, path, make(map[string]string))
	}
	return nil
}

// specs checks the specs of the combinator in. Those without an ObjectName
// share the fields of the Go type with the name parents.
func (n *nameChecker) specs(in codegen.TypedParam, parents []string, path string, fields map[string]string) error {
	schema, err := in.GetSchema()
	if err != nil || schema == nil {
		return err
	}
	specs, err := schema.GetSpecs()
	if err != nil {
		return err
	}
	for _, spec := range specs {
		name, err := spec.GetObjectName()
		if err != nil {
			return err
		}
		if name != nil {
			err = n.field(spec, parents, path, *name, fields)
		} else {
			err = n.object(spec, parents, path, fields)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
