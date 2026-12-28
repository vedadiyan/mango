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

package codec_test

import (
	"reflect"
	"testing"

	"github.com/vedadiyan/mango/codec"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// link refers to itself.
type link struct {
	Name string `bson:"name"`
	Next *link  `bson:"next"`
}

// TestAutoInlinerCodec_RoundTrip checks that a value is the same after
// encoding and decoding it, with embedded fields at the top level, with and
// without a registry.
func TestAutoInlinerCodec_RoundTrip(t *testing.T) {
	cases := map[string][]codec.AutoInlinerCodecOption{
		"default registry": nil,
		"own registry":     {codec.WithRegistry(bson.NewRegistry()), codec.WithCircRefBlock()},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			c, err := codec.NewAutoInlinerCodec[Doc](opts...)
			if err != nil {
				t.Fatal(err)
			}
			want := Doc{Base: Base{ID: "1"}, Name: "Ada"}

			data, err := c.Encode(&want)
			if err != nil {
				t.Fatal(err)
			}
			if id := bson.Raw(data).Lookup("id").StringValue(); id != "1" {
				t.Fatalf("id = %q, want 1 at the top level", id)
			}
			got, err := c.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if *got != want {
				t.Fatalf("Decode = %+v, want %+v", *got, want)
			}

			data, err = c.EncodeValue(reflect.ValueOf(&want))
			if err != nil {
				t.Fatal(err)
			}
			value, err := c.DecodeValue(data)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := value.Interface().(*Doc); !ok || *got != want {
				t.Fatalf("DecodeValue = %v, want %+v", value, want)
			}
		})
	}
}

// TestAutoInlinerCodec_InvalidData checks that data that is not BSON is an
// error.
func TestAutoInlinerCodec_InvalidData(t *testing.T) {
	c, err := codec.NewAutoInlinerCodec[Doc]()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode([]byte{1, 2, 3}); err == nil {
		t.Error("Decode: no error")
	}
	if _, err := c.DecodeValue([]byte{1, 2, 3}); err == nil {
		t.Error("DecodeValue: no error")
	}
}

// TestAutoInlinerCodec_EncodeError checks that errors of the driver are
// returned.
func TestAutoInlinerCodec_EncodeError(t *testing.T) {
	type unsupported struct {
		Base
		C chan int
	}
	c, err := codec.NewAutoInlinerCodec[unsupported](codec.WithRegistry(bson.NewRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Encode(&unsupported{C: make(chan int)}); err == nil {
		t.Fatal("no error for a channel")
	}
}

// TestRegisterCodec_CircularTypes checks that circular types are an error by
// default, and that their circular fields are left out with
// WithCircRefIgnore.
func TestRegisterCodec_CircularTypes(t *testing.T) {
	if err := codec.RegisterCodec[link](bson.NewRegistry()); err == nil {
		t.Fatal("no error for a circular type")
	}
	reg := bson.NewRegistry()
	if err := codec.RegisterCodec[link](reg, codec.WithCircRefIgnore()); err != nil {
		t.Fatal(err)
	}
	raw := marshal(t, reg, link{Name: "a", Next: &link{Name: "b"}})
	if name := raw.Lookup("name").StringValue(); name != "a" {
		t.Errorf("name = %q, want a", name)
	}
	if _, err := raw.LookupErr("next"); err == nil {
		t.Errorf("the circular field is encoded: %s", raw)
	}
}

// TestRegisterCodec_UnchangedType checks that a type that needs no rewriting
// keeps its codec.
func TestRegisterCodec_UnchangedType(t *testing.T) {
	reg := bson.NewRegistry()
	if err := codec.RegisterCodec[int](reg); err != nil {
		t.Fatal(err)
	}
	raw := marshal(t, reg, bson.D{{Key: "n", Value: 5}})
	if n := raw.Lookup("n").AsInt64(); n != 5 {
		t.Fatalf("n = %d, want 5", n)
	}
}

// TestRegisterCodec_WrongType checks that the codec rejects values of other
// types, and values that cannot be set.
func TestRegisterCodec_WrongType(t *testing.T) {
	reg := registry(t)
	typ := reflect.TypeFor[Doc]()
	enc, err := reg.LookupEncoder(typ)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.EncodeValue(bson.EncodeContext{Registry: reg}, nil, reflect.ValueOf(1)); err == nil {
		t.Error("EncodeValue: no error for another type")
	}
	dec, err := reg.LookupDecoder(typ)
	if err != nil {
		t.Fatal(err)
	}
	if err := dec.DecodeValue(bson.DecodeContext{Registry: reg}, nil, reflect.ValueOf(Doc{})); err == nil {
		t.Error("DecodeValue: no error for a value that cannot be set")
	}
}
