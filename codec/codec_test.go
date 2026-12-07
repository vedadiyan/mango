package codec_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/vedadiyan/mango/codec"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Base struct {
	ID string `bson:"id"`
}

type Doc struct {
	Base
	Name  string `bson:"name"`
	Shout Upper  `bson:"shout"`
}

type Outer struct {
	D Doc  `bson:"d"`
	P *Doc `bson:"p"`
}

// Upper has its own encoder, registered below, to check nested codecs are used.
type Upper string

func registry(t *testing.T) *bson.Registry {
	t.Helper()
	reg := bson.NewRegistry()
	reg.RegisterTypeEncoder(reflect.TypeFor[Upper](), bson.ValueEncoderFunc(
		func(ec bson.EncodeContext, vw bson.ValueWriter, v reflect.Value) error {
			return vw.WriteString(strings.ToUpper(v.String()))
		}))
	if err := codec.RegisterCodec[Doc](reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

func marshal(t *testing.T, reg *bson.Registry, v any) bson.Raw {
	t.Helper()
	buf := new(bytes.Buffer)
	enc := bson.NewEncoder(bson.NewDocumentWriter(buf))
	enc.SetRegistry(reg)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func unmarshal(reg *bson.Registry, data []byte, v any) error {
	dec := bson.NewDecoder(bson.NewDocumentReader(bytes.NewReader(data)))
	dec.SetRegistry(reg)
	return dec.Decode(v)
}

// TestRegisterCodec_NestedCodecsUseRegistry checks that nested values are
// encoded with the caller's registry and that embedded fields are inlined.
func TestRegisterCodec_NestedCodecsUseRegistry(t *testing.T) {
	reg := registry(t)
	raw := marshal(t, reg, Outer{D: Doc{Base: Base{ID: "1"}, Shout: "hi"}})
	if got := raw.Lookup("d", "shout").StringValue(); got != "HI" {
		t.Fatalf("d.shout = %q, want %q (custom encoder not used)", got, "HI")
	}
	if _, err := raw.LookupErr("d", "id"); err != nil {
		t.Fatalf("d.id not inlined: %v", err)
	}
}

// TestRegisterCodec_NullValue checks that a BSON null decodes without error.
func TestRegisterCodec_NullValue(t *testing.T) {
	reg := registry(t)
	data, _ := bson.Marshal(bson.D{{Key: "d", Value: nil}, {Key: "p", Value: nil}})
	var out Outer
	if err := unmarshal(reg, data, &out); err != nil {
		t.Fatalf("decoding null failed: %v", err)
	}
}

// TestRegisterCodec_DecodeMerges checks that decoding fills the existing
// value instead of replacing it.
func TestRegisterCodec_DecodeMerges(t *testing.T) {
	reg := registry(t)
	data, _ := bson.Marshal(bson.D{{Key: "d", Value: bson.D{{Key: "name", Value: "x"}}}})
	out := Outer{D: Doc{Base: Base{ID: "keep"}}}
	if err := unmarshal(reg, data, &out); err != nil {
		t.Fatal(err)
	}
	if out.D.ID != "keep" {
		t.Fatalf("existing field ID overwritten: %q", out.D.ID)
	}
}

// TestRegisterCodec_StructPtrDecoderUntouched checks that registering a
// codec does not change how *struct{} decodes.
func TestRegisterCodec_StructPtrDecoderUntouched(t *testing.T) {
	plain := bson.NewRegistry()
	before, _ := plain.LookupDecoder(reflect.TypeFor[*struct{}]())
	reg := registry(t)
	after, _ := reg.LookupDecoder(reflect.TypeFor[*struct{}]())
	if reflect.TypeOf(before) != reflect.TypeOf(after) {
		t.Fatalf("RegisterCodec replaced the *struct{} decoder (%T -> %T)", before, after)
	}
}

type pRec struct{ Next *qRec }
type qRec struct {
	Back *pRec
	A    int
}
type uRec struct {
	Next *tRec
	Z    string
}
type tRec struct {
	Back *uRec
	A    int
}
type record struct {
	P    pRec
	Name string
	U    uRec
}

// TestEncode_CircularFieldDoesNotLeak checks that encoding a value whose
// circular field points into another value does not copy that value's
// fields.
func TestEncode_CircularFieldDoesNotLeak(t *testing.T) {
	c, err := codec.NewAutoInlinerCodec[record](codec.WithCircRefHandle())
	if err != nil {
		t.Fatal(err)
	}

	other := record{Name: "Alice"}
	val := record{Name: "Bob"}
	val.P.Next = &qRec{Back: &other.P, A: 1}

	plain, err := bson.Marshal(&val)
	if err != nil {
		t.Fatal(err)
	}

	if v, err := bson.Raw(plain).LookupErr("p", "next", "back", "z"); err == nil {
		t.Errorf("Bob's document contains p.next.back.z = %s", v)
	}

	raw, err := c.Encode(&val)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", bson.Raw(raw))

	if v, err := bson.Raw(raw).LookupErr("p", "next", "back", "z"); err == nil {
		t.Errorf("Bob's document contains p.next.back.z = %s", v)
	}
}
