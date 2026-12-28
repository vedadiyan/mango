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

// Package hack rewrites Go types at runtime so that anonymous (embedded)
// struct fields are inlined for BSON encoding.
package hack

import (
	"encoding"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type (
	// Metadata is a marker interface used to attach struct tags to a type.
	// Fields whose type implements Metadata are excluded from encoding.
	Metadata interface {
		dummyMethod(Metadata)
	}

	// Rewriter holds the state of a single Rewrite call: circular-reference
	// tracking, the active policy, and deferred patch handlers.
	Rewriter struct {
		// loopDetector records the types in progress.
		loopDetector LoopDetector
		// loopHandlerPolicy is the policy for circular references.
		loopHandlerPolicy LoopHandlerPolicy
		// loopHandler holds the patches to apply at the end.
		loopHandler LoopHandler
		// embedded holds the rebuilt types of embedded structs.
		embedded map[reflect.Type]reflect.Type
		// cleanUp records the types cached by this call.
		cleanUp map[reflect.Type]LoopHandlerPolicy
	}

	// StructField describes a single field of a struct being rewritten.
	StructField struct {
		// field is the field to rewrite.
		field *reflect.StructField
		// fieldIndex is the position of the field in the struct.
		fieldIndex int
		// structType is where the rewritten struct will be stored.
		structType *reflect.Type
		// rewriter is the call that the field belongs to.
		rewriter *Rewriter
	}

	// LoopHandlerPolicy controls how Rewrite handles circular type references.
	LoopHandlerPolicy int
)

const (
	// LoopHandlerPolicyBlock causes Rewrite to return an error when a
	// circular reference is found.
	LoopHandlerPolicyBlock LoopHandlerPolicy = 0

	// LoopHandlerPolicyIgnore replaces circular fields with an unexported
	// placeholder.
	LoopHandlerPolicyIgnore LoopHandlerPolicy = 1

	// LoopHandlerPolicyHandle replaces circular fields with a placeholder
	// that is patched to the rewritten type once rewriting completes.
	LoopHandlerPolicyHandle LoopHandlerPolicy = 3
)

var (
	// metadataType is the type of Metadata.
	metadataType = reflect.TypeFor[Metadata]()
	// typeCache holds the rewritten types by source type and policy. It is
	// guarded by sharedMut.
	typeCache = make(map[reflect.Type]map[LoopHandlerPolicy]reflect.Type)
	// valueMarshalerType is the type of bson.ValueMarshaler.
	valueMarshalerType = reflect.TypeFor[bson.ValueMarshaler]()
	// textMarshalerType is the type of encoding.TextMarshaler.
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
	// marshalerType is the type of bson.Marshaler.
	marshalerType = reflect.TypeFor[bson.Marshaler]()
	// nilType is the placeholder for circular fields.
	nilType = reflect.TypeFor[unsafe.Pointer]()
	// sharedMut guards typeCache and the ABI state.
	sharedMut sync.Mutex
)

// Rewrite returns a dynamically constructed equivalent of src in which
// anonymous struct fields are inlined. crhp determines how circular
// references are handled. Results are cached, and Rewrite is safe for
// concurrent use.
func Rewrite(src reflect.Type, crhp LoopHandlerPolicy) (o reflect.Type, err error) {
	defer Recover(&err)

	sharedMut.Lock()
	defer sharedMut.Unlock()
	value, ok := typeCache[src]
	if !ok {
		value = make(map[LoopHandlerPolicy]reflect.Type)
		typeCache[src] = value
	} else {
		if out, ok := value[crhp]; ok {
			return out, nil
		}
	}

	w := &Rewriter{}
	w.cleanUp = make(map[reflect.Type]LoopHandlerPolicy)
	w.loopDetector = make(LoopDetector)
	w.embedded = make(map[reflect.Type]reflect.Type)
	w.loopHandlerPolicy = crhp

	typ, err := w.typeRewrite(src, crhp)
	if err != nil {
		w.cleanTypeCache()
		return nil, err
	}
	if err := w.loopHandler.inject(); err != nil {
		w.cleanTypeCache()
		return nil, err
	}
	typeCache[src][crhp] = typ
	return typ, nil
}

// cleanTypeCache removes the types cached by w, so that a failed rewrite leaves
// nothing behind.
func (w *Rewriter) cleanTypeCache() {
	for key, value := range w.cleanUp {
		delete(typeCache[key], value)
		if len(typeCache[key]) == 0 {
			delete(typeCache, key)
		}
	}
}

// typeRewrite recursively rewrites src, descending into slices, arrays and
// structs while preserving pointer indirection. Types without anything to
// rewrite are returned as they are, so that they keep their methods and their
// codecs. The result is cached.
func (w *Rewriter) typeRewrite(src reflect.Type, crhp LoopHandlerPolicy) (reflect.Type, error) {
	value, ok := typeCache[src]
	if !ok {
		value = make(map[LoopHandlerPolicy]reflect.Type)
		typeCache[src] = value
	} else {
		if out, ok := value[crhp]; ok {
			return out, nil
		}
	}

	indirectType, n := indirect(src)
	var out reflect.Type

	switch indirectType.Kind() {
	case reflect.Slice:
		{
			if src == indirectType.Elem() {
				return nil, fmt.Errorf("infinite loop detected")
			}
			res, err := w.typeRewrite(indirectType.Elem(), crhp)
			if err != nil {
				return nil, err
			}
			out = indirectType
			if res != indirectType.Elem() {
				out = reflect.SliceOf(res)
			}
		}
	case reflect.Array:
		{
			if src == indirectType.Elem() {
				return nil, fmt.Errorf("infinite loop detected")
			}
			res, err := w.typeRewrite(indirectType.Elem(), crhp)
			if err != nil {
				return nil, err
			}
			out = indirectType
			if res != indirectType.Elem() {
				out = reflect.ArrayOf(indirectType.Len(), res)
			}
		}
	case reflect.Map:
		{
			key, err := w.typeRewrite(indirectType.Key(), crhp)
			if err != nil {
				return nil, err
			}
			value, err := w.typeRewrite(indirectType.Elem(), crhp)
			if err != nil {
				return nil, err
			}
			out = indirectType
			if key != indirectType.Key() || value != indirectType.Elem() {
				out = reflect.MapOf(key, value)
			}
		}
	case reflect.Struct:
		{
			if hasOwnEncoding(indirectType) {
				out = indirectType
				break
			}
			res, err := w.structRewrite(indirectType, false)
			if err != nil {
				return nil, err
			}
			out = res
		}
	default:
		{
			out = indirectType
		}
	}

	w.cleanUp[src] = crhp
	if n == 0 {
		typeCache[src][crhp] = out
		return out, nil
	}
	ptr := pointerTo(out, n)
	typeCache[src][crhp] = ptr
	return ptr, nil
}

// structRewrite rebuilds the struct type src, rewriting each field with
// StructField.Build. src is tracked for circular-reference detection while
// its fields are processed. If no field changes, it returns src, unless
// changed is true.
func (w *Rewriter) structRewrite(src reflect.Type, changed bool) (reflect.Type, error) {
	var finalResult reflect.Type
	out := make([]reflect.StructField, 0, src.NumField())
	w.loopDetector.track(src, &finalResult)
	defer w.loopDetector.release(src)

	for i := range src.NumField() {
		field := src.Field(i)
		original := field
		structField := StructField{&field, i, &finalResult, w}
		f, err := structField.Build()
		if err != nil {
			return nil, err
		}
		changed = changed || f.Type != original.Type || f.Tag != original.Tag || f.Name != original.Name || f.Anonymous != original.Anonymous
		out = append(out, *f)
	}
	finalResult = src
	if changed {
		finalResult = reflect.StructOf(out)
	}
	return finalResult, nil
}

// fieldRewrite rewrites the type of field. The type of an embedded struct is
// always rebuilt, because reflect.StructOf cannot embed all types with a name.
func (w *Rewriter) fieldRewrite(field *reflect.StructField) (reflect.Type, error) {
	indirectType, n := indirect(field.Type)
	if !field.Anonymous {
		return w.typeRewrite(field.Type, w.loopHandlerPolicy)
	}
	// The tag inlines the field, so it does not have to be embedded.
	// reflect.StructOf cannot embed private types and types with methods.
	if !field.IsExported() {
		field.Name, field.PkgPath, field.Anonymous = "Embedded_"+field.Name, "", false
	}
	if indirectType.Kind() != reflect.Struct {
		field.Anonymous = false
		return w.typeRewrite(field.Type, w.loopHandlerPolicy)
	}
	if isHidden(indirectType) {
		return nil, fmt.Errorf("%s cannot be embedded, because its content is private: use a field with a name", indirectType)
	}
	out, ok := w.embedded[indirectType]
	if !ok {
		res, err := w.structRewrite(indirectType, true)
		if err != nil {
			return nil, err
		}
		out = res
		w.embedded[indirectType] = out
	}
	return pointerTo(out, n), nil
}

// isHidden reports whether the struct type src holds a value that inlining would
// lose, such as time.Time: it has a text form, but no exported fields.
func isHidden(src reflect.Type) bool {
	if !reflect.PointerTo(src).Implements(textMarshalerType) {
		return false
	}
	for field := range src.Fields() {
		if field.IsExported() || field.Anonymous {
			return false
		}
	}
	return true
}

// hasOwnEncoding reports whether the struct type src encodes itself. A method
// that comes from an embedded field does not count, because it only encodes
// that field.
func hasOwnEncoding(src reflect.Type) bool {
	if !implementsMarshaler(src) {
		return false
	}
	for field := range src.Fields() {
		if field.Anonymous && implementsMarshaler(field.Type) {
			return false
		}
	}
	return true
}

// implementsMarshaler reports whether src, or a pointer to it, implements an
// interface of the driver for encoding.
func implementsMarshaler(src reflect.Type) bool {
	// A pointer to src also has the methods of src.
	ptr := reflect.PointerTo(src)
	return ptr.Implements(valueMarshalerType) || ptr.Implements(marshalerType)
}

// Build returns the rewritten field. Fields whose bson tag includes the
// "opaque" option, and fields that are not exported, are returned unchanged.
// Fields that refer to a struct currently being rewritten are handled
// according to the Rewriter's LoopHandlerPolicy.
func (sf *StructField) Build() (o *reflect.StructField, err error) {
	defer Recover(&err)

	// Opaque fields are left unchanged.
	if tag, ok := sf.field.Tag.Lookup("bson"); ok && isOpaque(tag) {
		return sf.field, nil
	}

	// The driver does not encode fields that are not exported.
	if !sf.field.IsExported() && !sf.field.Anonymous {
		return sf.field, nil
	}

	// Not a circular reference: rewrite the field type normally.
	val, ok := sf.rewriter.loopDetector.has(concreteType(sf.field.Type))
	if !ok {
		sf.field.Anonymous, sf.field.Tag = getAnonymityAndTag(sf.field)
		res, err := sf.rewriter.fieldRewrite(sf.field)
		if err != nil {
			return nil, err
		}
		sf.field.Type = res
		return sf.field, nil
	}

	// Circular reference: apply the configured policy.
	if sf.rewriter.loopHandlerPolicy == LoopHandlerPolicyBlock {
		return nil, fmt.Errorf("circular references are not allowed: %s", sf.field.Type)
	}

	// Defer patching the field type until all types have been built.
	if sf.rewriter.loopHandlerPolicy == LoopHandlerPolicyHandle {
		ref := sf.field.Type
		sf.rewriter.loopHandler = append(sf.rewriter.loopHandler, func() error {
			return abiPatch(sf.structType, sf.fieldIndex, ref, val)
		})
		target := concreteType(ref)
		marker := fmt.Sprintf(`mangoref:"%s.%s"`, target.PkgPath(), target.Name())
		sf.field.Tag = reflect.StructTag(strings.TrimSpace(string(sf.field.Tag) + " " + marker))
	}

	// Hide the field by making it blank and unexported.
	if sf.rewriter.loopHandlerPolicy == LoopHandlerPolicyIgnore {
		sf.field.Name = "_"
		sf.field.Anonymous = false
		sf.field.PkgPath = "_"
	}

	sf.field.Type = typeCascade(sf.field.Type, nilType)

	return sf.field, nil
}

// getAnonymityAndTag returns the struct tag for a rewritten field. In order of
// precedence:
//   - the tag supplied through Metadata, for non-anonymous fields;
//   - `bson:"-"` for Metadata fields and blank (_) fields;
//   - `bson:",inline"` for anonymous fields;
//   - otherwise, the field's original tag.
func getAnonymityAndTag(field *reflect.StructField) (bool, reflect.StructTag) {
	// A Metadata tag overrides the field's own tag, allowing tags in places
	// the Go language does not permit them.
	if tagValue, ok := isMetadata(field.Type); ok && !field.Anonymous {
		return false, tagValue
	}

	// Metadata fields are used for tagging only and are never encoded.
	if field.Type.Implements(metadataType) || field.Name == "_" {
		return false, reflect.StructTag(`bson:"-"`)
	}

	if field.Anonymous {
		tag := strings.ReplaceAll(string(field.Tag), field.Tag.Get("bson"), "")
		return true, reflect.StructTag(fmt.Sprintf(`bson:",inline" %s`, tag))
	}

	return field.Anonymous, field.Tag
}

// isMetadata reports whether src, or the element type of a pointer, slice or
// array, embeds a Metadata type. If so, it returns the tag declared on that
// type's Metadata field.
func isMetadata(src reflect.Type) (reflect.StructTag, bool) {
	switch src.Kind() {
	case reflect.Pointer:
		{
			return isMetadata(src.Elem())
		}
	case reflect.Slice, reflect.Array:
		{
			return isMetadata(src.Elem())
		}
	case reflect.Struct:
		{
			for f := range src.Fields() {
				if f.Anonymous && f.Type == metadataType {
					return f.Tag, true
				}
				if f.Type.Implements(metadataType) {
					tag, ok := isMetadata(f.Type)
					if ok {
						return tag, ok
					}
				}
			}
			return "", false
		}
	default:
		{
			return "", false
		}
	}
}

// isOpaque reports whether the bson tag value str includes the "opaque" option.
func isOpaque(str string) bool {
	return slices.Contains(strings.Split(str, ",")[1:], "opaque")
}

// Recover converts a panic into an error stored in *err. Use it as
// defer Recover(&err) in functions with a named error result.
func Recover(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%v", r)
	}
}
