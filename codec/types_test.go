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
	"errors"
	"math/big"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/vedadiyan/mango/codec"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type (
	// tags is a list with a name.
	tags []string

	// price encodes itself as text.
	price struct{ Cents int64 }

	// Audit is embedded and encodes itself. An embedded struct is inlined, so
	// this has no effect.
	Audit struct {
		By string `bson:"by"`
	}

	// Place is embedded by pointer.
	Place struct {
		City string `bson:"city"`
	}

	// private is embedded although other packages cannot use it.
	private struct {
		Code int64 `bson:"code"`
	}

	// Extra is an embedded map.
	Extra map[string]string

	// Stamp encodes itself and has an embedded struct.
	Stamp struct {
		Place
		Text string
	}

	// values has fields of many types, without any tag opaque.
	values struct {
		At       time.Time
		AtPtr    *time.Time
		ID       bson.ObjectID
		IDs      []bson.ObjectID
		Times    map[string]time.Time
		Array    [2]time.Time
		Doc      bson.D
		Map      bson.M
		List     bson.A
		Decimal  bson.Decimal128
		Decimals []*bson.Decimal128
		Time     bson.Timestamp
		Raw      bson.RawValue
		Binary   bson.Binary
		Regex    bson.Regex
		Bytes    []byte
		Tags     tags
		Price    price
		Prices   []price
		Stamp    Stamp
		Any      any
		URL      url.URL
		Duration time.Duration
		Nested   struct{ At time.Time }
	}

	// embedded has the fields of values and embedded structs, which the codec
	// inlines.
	embedded struct {
		Audit
		*Place
		private
		Extra
		Values values
	}

	// inlined is embedded with the tags that the driver needs.
	inlined struct {
		By     string `bson:"by"`
		City   string `bson:"city"`
		Code   int64  `bson:"code"`
		Extra  string `bson:"extra"`
		Values values
	}
)

// MarshalBSONValue encodes p as text.
func (p price) MarshalBSONValue() (byte, []byte, error) {
	typ, data, err := bson.MarshalValue(big.NewInt(p.Cents).String())
	return byte(typ), data, err
}

// UnmarshalBSONValue decodes p from text.
func (p *price) UnmarshalBSONValue(typ byte, data []byte) error {
	n, _ := new(big.Int).SetString(bson.RawValue{Type: bson.Type(typ), Value: data}.StringValue(), 10)
	p.Cents = n.Int64()
	return nil
}

// MarshalBSON encodes a as an empty document.
func (a Audit) MarshalBSON() ([]byte, error) {
	return bson.Marshal(bson.D{})
}

// MarshalBSON encodes s as a document with one field.
func (s Stamp) MarshalBSON() ([]byte, error) {
	return bson.Marshal(bson.D{{Key: "stamp", Value: s.Text}})
}

// UnmarshalBSON decodes s from a document with one field.
func (s *Stamp) UnmarshalBSON(data []byte) error {
	s.Text = bson.Raw(data).Lookup("stamp").StringValue()
	return nil
}

// newValues returns values with every field set.
func newValues() values {
	at := time.Date(2026, 12, 28, 1, 2, 3, 0, time.UTC)
	decimal, id := bson.NewDecimal128(1, 2), bson.NewObjectID()
	typ, raw, err := bson.MarshalValue("raw")
	if err != nil {
		panic(err)
	}
	out := values{
		At: at, AtPtr: &at, ID: id, IDs: []bson.ObjectID{id}, Times: map[string]time.Time{"a": at}, Array: [2]time.Time{at, at},
		Doc: bson.D{{Key: "b", Value: "1"}, {Key: "a", Value: "2"}}, Map: bson.M{"a": "1"}, List: bson.A{"1"},
		Decimal: decimal, Decimals: []*bson.Decimal128{&decimal, nil}, Time: bson.Timestamp{T: 1, I: 2},
		Raw: bson.RawValue{Type: typ, Value: raw}, Binary: bson.Binary{Subtype: 5, Data: []byte("a")},
		Regex: bson.Regex{Pattern: "a", Options: "i"}, Bytes: []byte("a"), Tags: tags{"a"},
		Price: price{5}, Prices: []price{{6}}, Stamp: Stamp{Text: "a"}, Any: "a",
		URL: url.URL{Scheme: "https", Host: "a"}, Duration: time.Second,
	}
	out.Nested.At = at
	return out
}

// TestCodec_EncodesLikeDriver checks that types without embedded structs, and
// types that encode themselves, are encoded and decoded as the driver does,
// and that embedded structs are inlined.
func TestCodec_EncodesLikeDriver(t *testing.T) {
	c, err := codec.NewAutoInlinerCodec[embedded]()
	if err != nil {
		t.Fatal(err)
	}
	in := embedded{Audit{"u"}, &Place{"Rome"}, private{7}, Extra{"extra": "e"}, newValues()}
	got, err := c.Encode(&in)
	if err != nil {
		t.Fatal(err)
	}
	want, err := bson.Marshal(inlined{"u", "Rome", 7, "e", in.Values})
	if err != nil {
		t.Fatal(err)
	}
	// The driver writes the fields of inlined maps at the end.
	var gotMap, wantMap bson.M
	if err := errors.Join(bson.Unmarshal(got, &gotMap), bson.Unmarshal(want, &wantMap)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotMap, wantMap) {
		t.Fatalf("got  %s\nwant %s", bson.Raw(got), bson.Raw(want))
	}

	back, err := c.Decode(got)
	if err != nil {
		t.Fatal(err)
	}
	var plain inlined
	if err := bson.Unmarshal(want, &plain); err != nil {
		t.Fatal(err)
	}
	if back.By != "u" || back.City != "Rome" || back.Code != 7 || back.Extra["extra"] != "e" || !reflect.DeepEqual(back.Values, plain.Values) {
		t.Fatalf("got  %+v\nwant %+v", back, plain)
	}
	if !back.Values.At.Equal(in.Values.At) || back.Values.Price != in.Values.Price || back.Values.Stamp != in.Values.Stamp {
		t.Fatalf("got %+v, want %+v", back.Values, in.Values)
	}
}

// TestCodec_EmbeddedTime checks that embedding time.Time is an error, because
// the time would be lost.
func TestCodec_EmbeddedTime(t *testing.T) {
	type event struct {
		time.Time
		Name string
	}
	if _, err := codec.NewAutoInlinerCodec[event](); err == nil {
		t.Fatal("no error")
	}
}
