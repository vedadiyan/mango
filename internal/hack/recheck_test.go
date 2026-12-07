package hack

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
	"unsafe"
)

// H8b: two unrelated cycles rewritten in ONE Rewrite call share an
// intermediate runtime type (same field list), so the second patch wins
// and one type's pointer field claims a struct of a different size.
type pH8b struct{ Next *qH8b }
type qH8b struct {
	Back *pH8b
	A    int
}
type uH8b struct {
	Next *tH8b
	Z    string
}
type tH8b struct {
	Back *uH8b
	A    int
}
type rootH8b struct {
	P pH8b
	U uH8b
}

func TestH8b_CollisionWithinOneRewrite(t *testing.T) {
	reset()
	if err := EnableAbiPatch(true); err != nil {
		t.Skip("ABI patching unsupported:", err)
	}
	defer EnableAbiPatch(false)
	root, err := Rewrite(reflect.TypeFor[rootH8b](), LoopHandlerPolicyHandle)
	if err != nil {
		t.Fatal(err)
	}
	p, u := root.Field(0).Type, root.Field(1).Type
	if got := p.Field(0).Type.Elem().Field(0).Type.Elem(); got != p {
		t.Errorf("P'.Next.Back points to a %d-byte struct, want P' (%d bytes)", got.Size(), p.Size())
	}
	if got := u.Field(0).Type.Elem().Field(0).Type.Elem(); got != u {
		t.Errorf("U'.Next.Back points to a %d-byte struct, want U' (%d bytes)", got.Size(), u.Size())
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

func TestH8_RealCase(t *testing.T) {
	reset()
	if err := EnableAbiPatch(true); err != nil {
		t.Skip(err)
	}
	defer EnableAbiPatch(false)

	other := record{Name: "Alice"}
	val := record{Name: "Bob"}
	val.P.Next = &qRec{Back: &other.P, A: 1}

	j1, err := json.Marshal(val)
	if err != nil {
		t.Fatal(err)
	}

	typ, err := Rewrite(reflect.TypeFor[record](), LoopHandlerPolicyHandle)
	if err != nil {
		t.Fatal(err)
	}
	cp := reflect.NewAt(typ, unsafe.Pointer(&val)).UnsafePointer()

	backToRoot := (*record)(cp)

	j2, err := json.Marshal(backToRoot)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("original type:  %s", j1)
	t.Logf("rewritten type: %s", j2)
	if string(j1) != string(j2) {
		t.Errorf("same value, different output")
	}
}

// H17b: self-referential types must make Rewrite return an error, not panic,
// hang or overflow the stack. The stack-overflow cases kill the whole test
// binary, so they only run with MANGO_CRASH_TESTS=1.
type selfPtrH17 *selfPtrH17
type selfSliceH17 []selfSliceH17
type pairArrH17 [1]*pairArrH17
type holderH17 struct{ S selfSliceH17 }

func rewriteWithin(t *testing.T, typ reflect.Type) {
	t.Helper()
	done := make(chan any, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- p
			}
		}()
		_, err := Rewrite(typ, LoopHandlerPolicyBlock)
		done <- err
	}()
	select {
	case v := <-done:
		if _, isErr := v.(error); !isErr {
			t.Fatalf("Rewrite(%s) panicked or returned no error: %v", typ, v)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("Rewrite(%s) did not return within 2s (infinite loop)", typ)
	}
}

func TestH17b_FieldSelfSliceReturnsError(t *testing.T) {
	reset()
	rewriteWithin(t, reflect.TypeFor[holderH17]())
}

func TestH17b_SelfPointerReturnsError(t *testing.T) {
	reset()
	rewriteWithin(t, reflect.TypeFor[selfPtrH17]())
}

func TestH17b_CrashCases(t *testing.T) {
	// if os.Getenv("MANGO_CRASH_TESTS") != "1" {
	// 	t.Skip("set MANGO_CRASH_TESTS=1; these overflow the stack and kill the test binary")
	// }
	for _, typ := range []reflect.Type{reflect.TypeFor[selfSliceH17](), reflect.TypeFor[pairArrH17]()} {
		reset()
		rewriteWithin(t, typ)
	}
}

type pRp struct{ Next *qRp }
type qRp struct {
	Back *pRp
	A    int
}
type uRp struct {
	Next *tRp
	Z    string
}
type tRp struct {
	Back *uRp
	A    int
}
type recRp struct {
	P    pRp
	Name string
	U    uRp
}

func TestH8_BackKeepsItsValue(t *testing.T) {
	reset()
	if err := EnableAbiPatch(true); err != nil {
		t.Skip(err)
	}
	defer EnableAbiPatch(false)

	other := recRp{Name: "Alice"}
	other.P.Next = &qRp{A: 7}
	val := recRp{Name: "Bob"}
	val.P.Next = &qRp{Back: &other.P, A: 1}

	j1, err := json.Marshal(val)
	if err != nil {
		t.Fatal(err)
	}

	typ, err := Rewrite(reflect.TypeFor[recRp](), LoopHandlerPolicyHandle)
	if err != nil {
		t.Fatal(err)
	}
	cp := reflect.NewAt(typ, unsafe.Pointer(&val)).Interface()

	j2, err := json.Marshal(cp)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("original type:  %s", j1)
	t.Logf("rewritten type: %s", j2)
	if string(j1) != string(j2) {
		t.Errorf("same value, different output")
	}
}
