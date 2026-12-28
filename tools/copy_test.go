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

package tools

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// TestCopy_Values checks that slices are copied into slices, arrays and
// interfaces, and that pointers are followed and allocated.
func TestCopy_Values(t *testing.T) {
	five := 5
	cases := map[string]struct {
		src, target, want any
	}{
		"value":              {5, new(int), 5},
		"pointer source":     {&five, new(int), 5},
		"pointer target":     {5, new(*int), &five},
		"interfaces":         {[]any{1, 2}, new([]int), []int{1, 2}},
		"nested":             {[]any{[]any{1}, nil}, new([][]int), [][]int{{1}, nil}},
		"slice to interface": {[]int{1, 2}, new(any), []any{1, 2}},
		"nil in interface":   {[]any{(*int)(nil)}, new([]*int), []*int{nil}},
		"nil source":         {nil, new(int), 0},
		"date":               {bson.DateTime(1000), new(time.Time), time.Unix(1, 0).UTC()},
		"dates":              {bson.A{bson.DateTime(1000)}, new([]time.Time), []time.Time{time.Unix(1, 0).UTC()}},
		"map":                {bson.M{"b": 1, "a": 2}, new(bson.D), bson.D{{Key: "a", Value: 2}, {Key: "b", Value: 1}}},
		"maps":               {bson.A{bson.M{"a": 1}}, new([]bson.D), []bson.D{{{Key: "a", Value: 1}}}},
		"binary":             {bson.Binary{Data: []byte("a")}, new([]byte), []byte("a")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if err := Copy(c.src, c.target); err != nil {
				t.Fatal(err)
			}
			if got := reflect.ValueOf(c.target).Elem().Interface(); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

// TestCopy_Errors checks that targets that cannot take the source are an
// error.
func TestCopy_Errors(t *testing.T) {
	failing := WithConverter(func(src, target reflect.Value) error { return errors.New("failed") })
	cases := map[string]struct {
		src, target any
		opts        []Option
	}{
		"target is no pointer":   {1, 1, nil},
		"another type":           {"1", new(int), nil},
		"another type in slice":  {[]any{"1"}, new([]int), nil},
		"list to a single value": {[]int{1}, new(int), nil},
		"converter":              {1, new(int), []Option{failing}},
		"converter in slice":     {[]int{1}, new([]int), []Option{failing}},
		"converter in array":     {[]int{1}, new([1]int), []Option{failing}},
		"converter in interface": {[]int{1}, new(any), []Option{failing}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if err := Copy(c.src, c.target, c.opts...); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

// TestCopy_Converter checks that the converter copies each value.
func TestCopy_Converter(t *testing.T) {
	var out []int64
	err := Copy([]int32{1, 2}, &out, WithConverter(func(src, target reflect.Value) error {
		target.SetInt(src.Int() * 10)
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{10, 20}; !reflect.DeepEqual(out, want) {
		t.Fatalf("got %v, want %v", out, want)
	}
}

// TestFieldName_Tags checks that the name comes from the tag, or else from
// the field.
func TestFieldName_Tags(t *testing.T) {
	cases := map[string]struct{ got, want string }{
		"tag": {FieldName[struct {
			A int `bson:"a,omitempty"`
		}](), "a"},
		"tag without name": {FieldName[struct {
			A int `bson:",omitempty"`
		}](), "A"},
		"no tag":     {FieldName[struct{ A int }](), "A"},
		"two fields": {FieldName[struct{ A, B int }](), "-"},
		"no struct":  {FieldName[int](), "-"},
	}
	for name, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", name, c.got, c.want)
		}
	}
}
