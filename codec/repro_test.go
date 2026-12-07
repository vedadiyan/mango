package codec_test

import (
	"bytes"
	"fmt"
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

func catch(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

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

// No fix needed
// C1: nested values must use the caller's registry (custom Upper encoder).
func TestC1_NestedCodecsUseRegistry(t *testing.T) {
	reg := registry(t)
	raw := marshal(t, reg, Outer{D: Doc{Base: Base{ID: "1"}, Shout: "hi"}})
	if got := raw.Lookup("d", "shout").StringValue(); got != "HI" {
		t.Fatalf("d.shout = %q, want %q (custom encoder not used)", got, "HI")
	}
	if _, err := raw.LookupErr("d", "id"); err != nil {
		t.Fatalf("d.id not inlined: %v", err)
	}
}

// No fix needed
// C2: a BSON null for a Doc value must decode without error.
func TestC2_NullValue(t *testing.T) {
	reg := registry(t)
	data, _ := bson.Marshal(bson.D{{Key: "d", Value: nil}, {Key: "p", Value: nil}})
	var out Outer
	if err := unmarshal(reg, data, &out); err != nil {
		t.Fatalf("decoding null failed: %v", err)
	}
}

// No fix needed
// C3: decoding must fill the existing value, not replace it.
func TestC3_DecodeMerges(t *testing.T) {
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

// No fix needed: already correct
// C6: T must be a struct type.
func TestC6_NonStructT(t *testing.T) {
	if _, err := codec.NewAutoInlinerCodec[*Doc](); err == nil {
		t.Fatal("NewAutoInlinerCodec[*Doc] returned no error")
	}
	if _, err := codec.NewAutoInlinerCodec[int](); err == nil {
		t.Fatal("NewAutoInlinerCodec[int] returned no error")
	}
}

// No fix needed
// C8: Encode(nil) must return an error, not panic.
func TestC8_EncodeNil(t *testing.T) {
	c, err := codec.NewAutoInlinerCodec[Doc]()
	if err != nil {
		t.Fatal(err)
	}
	if p := catch(func() { _, err = c.Encode(nil) }); p != nil {
		t.Fatalf("Encode(nil) panicked: %v", p)
	}
	if err == nil {
		t.Fatal("Encode(nil) returned no error")
	}
}

// No fix needed
// C5: RegisterCodec must not change how *struct{} decodes.
func TestC5_StructPtrDecoderUntouched(t *testing.T) {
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

func TestH8_CodecEncode(t *testing.T) {
	c, err := codec.NewAutoInlinerCodec[record](codec.WithCircRefHandle())
	if err != nil {
		t.Fatal(err)
	}

	other := record{Name: "Alice"}
	val := record{Name: "Bob"}
	val.P.Next = &qRec{Back: &other.P, A: 1}

	fmt.Println(val.P.Next.Back)

	xxx, err := bson.Marshal(&val)
	if err != nil {
		t.FailNow()
	}

	if v, err := bson.Raw(xxx).LookupErr("p", "next", "back", "z"); err == nil {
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
