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

package hack

import (
	"reflect"
	"testing"
	"unsafe"
)

// abiState runs the test with its own ABI state and type cache, and restores
// them at the end.
func abiState(t *testing.T) {
	t.Helper()
	oldABI, oldErr, oldCache := abi, abiErr, typeCache
	reset()
	t.Cleanup(func() { abi, abiErr, typeCache = oldABI, oldErr, oldCache })
}

// TestValidateABI_ChangedLayouts checks that patching is refused if the
// layout of the runtime's types is not the expected one.
func TestValidateABI_ChangedLayouts(t *testing.T) {
	abiState(t)
	cases := map[string]reflect.Type{
		"unknown":            nil,
		"no Fields":          reflect.TypeFor[struct{}](),
		"Fields is no slice": reflect.TypeFor[struct{ Fields int }](),
		"no structs":         reflect.TypeFor[struct{ Fields []int }](),
		"no Typ":             reflect.TypeFor[struct{ Fields []struct{} }](),
		"Typ is no pointer":  reflect.TypeFor[struct{ Fields []struct{ Typ int } }](),
	}
	for name, typ := range cases {
		abi = typ
		if err := validateABI(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestAbiPatch_InvalidArguments checks that abiPatch changes nothing if it is
// disabled or its arguments are not valid.
func TestAbiPatch_InvalidArguments(t *testing.T) {
	type pair struct{ A, B *int }
	abiState(t)
	structType, number := reflect.TypeFor[pair](), reflect.TypeFor[int]()
	var none reflect.Type
	field := structType.Field(0).Type

	EnableAbiPatch(false)
	if err := abiPatch(&structType, 0, field, &number); err == nil {
		t.Error("no error while patching is disabled")
	}
	if err := EnableAbiPatch(true); err != nil {
		t.Fatalf("this version of Go is not supported: %v", err)
	}
	cases := map[string]error{
		"no struct type":   abiPatch(nil, 0, field, &number),
		"nil struct type":  abiPatch(&none, 0, field, &number),
		"no target type":   abiPatch(&structType, 0, field, nil),
		"nil target type":  abiPatch(&structType, 0, field, &none),
		"not a struct":     abiPatch(&number, 0, field, &number),
		"negative index":   abiPatch(&structType, -1, field, &number),
		"index out of end": abiPatch(&structType, 2, field, &number),
	}
	for name, err := range cases {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if structType != reflect.TypeFor[pair]() || structType.Field(0).Type != field {
		t.Error("the type has changed")
	}
}

// TestTypeCascade_Wrappers checks that all wrappers are kept.
func TestTypeCascade_Wrappers(t *testing.T) {
	got := typeCascade(reflect.TypeFor[[]*[3]int](), reflect.TypeFor[string]())
	if want := reflect.TypeFor[[]*[3]string](); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// TestLoopDetector_TrackKeepsFirst checks that a type that is already tracked
// keeps its location.
func TestLoopDetector_TrackKeepsFirst(t *testing.T) {
	var first, second reflect.Type
	ld := LoopDetector{}
	typ := reflect.TypeFor[int]()
	ld.track(typ, &first)
	ld.track(typ, &second)
	if got, ok := ld.has(typ); !ok || got != &first {
		t.Fatal("the location was replaced")
	}
}

// TestRewrite_CircularElements checks that a circular type is reported when
// it is the element of an array, a slice, or the key or value of a map.
func TestRewrite_CircularElements(t *testing.T) {
	type node struct{ Next *node }
	type key struct{ Next *node }
	abiState(t)
	for _, typ := range []reflect.Type{
		reflect.TypeFor[[2]node](),
		reflect.TypeFor[[]node](),
		reflect.TypeFor[map[string]node](),
		reflect.TypeFor[map[key]string](),
	} {
		if _, err := Rewrite(typ, LoopHandlerPolicyBlock); err == nil {
			t.Errorf("%s: no error", typ)
		}
	}
	for typ, results := range typeCache {
		if len(results) != 0 {
			t.Errorf("a result for %s is left in the cache", typ)
		}
	}
}

// TestRewrite_HandleWhileDisabled checks that circular types cannot be
// handled without ABI patching.
func TestRewrite_HandleWhileDisabled(t *testing.T) {
	type node struct{ Next *node }
	abiState(t)
	EnableAbiPatch(false)
	if _, err := Rewrite(reflect.TypeFor[node](), LoopHandlerPolicyHandle); err == nil {
		t.Fatal("no error while patching is disabled")
	}
}

// TestRewrite_ArrayKeepsLayout checks that arrays keep their length and size.
func TestRewrite_ArrayKeepsLayout(t *testing.T) {
	type Base struct{ ID string }
	type doc struct{ Base }
	abiState(t)
	got, err := Rewrite(reflect.TypeFor[[2]doc](), LoopHandlerPolicyBlock)
	if err != nil {
		t.Fatal(err)
	}
	if got.Len() != 2 || got.Size() != unsafe.Sizeof([2]doc{}) {
		t.Fatalf("got %s with %d bytes", got, got.Size())
	}
}
