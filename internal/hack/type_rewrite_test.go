package hack

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// reset clears the global type cache so each test starts clean.
func reset() { typeCache = map[reflect.Type]map[LoopHandlerPolicy]reflect.Type{} }

// catch runs f and returns any panic value.
func catch(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

type valuesMetaDirect struct {
	Metadata `bson:"values,omitempty"`
	SomeKey  string
}
type docMetaDirect struct {
	Values valuesMetaDirect
	This   string
}

// TestRewrite_MetadataTagDirectForm checks that a field whose type embeds
// Metadata takes the tag declared on the embedded Metadata.
func TestRewrite_MetadataTagDirectForm(t *testing.T) {
	reset()
	var typ reflect.Type
	var err error
	if p := catch(func() { typ, err = Rewrite(reflect.TypeFor[docMetaDirect](), LoopHandlerPolicyBlock) }); p != nil {
		t.Fatalf("Rewrite panicked: %v", p)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := typ.Field(0).Tag.Get("bson"); got != "values,omitempty" {
		t.Fatalf("Values tag = %q, want %q", got, "values,omitempty")
	}
}

type taggerMetaPtr struct {
	Metadata `bson:"x"`
}
type withPtrMetaPtr struct {
	*taggerMetaPtr
	Name string
}
type docMetaPtr struct{ F withPtrMetaPtr }

// TestRewrite_MetadataTagEmbeddedPointer checks that a field whose type
// embeds a pointer to a Metadata carrier takes that carrier's tag.
func TestRewrite_MetadataTagEmbeddedPointer(t *testing.T) {
	reset()
	var typ reflect.Type
	var err error
	if p := catch(func() { typ, err = Rewrite(reflect.TypeFor[docMetaPtr](), LoopHandlerPolicyBlock) }); p != nil {
		t.Fatalf("Rewrite panicked: %v", p)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := typ.Field(0).Tag.Get("bson"); got != "x" {
		t.Fatalf("F tag = %q, want %q", got, "x")
	}
}

type docOpaque struct {
	At time.Time `bson:",opaque"`
}

// TestRewrite_OpaqueFieldUnchanged checks that a field tagged opaque keeps
// its original type.
func TestRewrite_OpaqueFieldUnchanged(t *testing.T) {
	reset()
	typ, err := Rewrite(reflect.TypeFor[docOpaque](), LoopHandlerPolicyBlock)
	if err != nil {
		t.Fatal(err)
	}
	if got := typ.Field(0).Type; got != reflect.TypeFor[time.Time]() {
		t.Fatalf("At rewritten to %s; time.Time must be left unchanged", got)
	}
}

type nodePolicy struct{ Next *nodePolicy }

// TestRewrite_CacheKeyedByPolicy checks that a result cached under one
// policy is not reused for another.
func TestRewrite_CacheKeyedByPolicy(t *testing.T) {
	reset()
	if _, err := Rewrite(reflect.TypeFor[nodePolicy](), LoopHandlerPolicyIgnore); err != nil {
		t.Fatal(err)
	}
	if _, err := Rewrite(reflect.TypeFor[nodePolicy](), LoopHandlerPolicyBlock); err == nil {
		t.Fatal("Block policy returned no error for a circular type (cached Ignore result reused)")
	}
}

type nodeFailed struct {
	Next *nodeFailed
	V    int
}

// TestRewrite_FailedRewriteNotCached checks that a failed rewrite leaves
// nothing in the cache.
func TestRewrite_FailedRewriteNotCached(t *testing.T) {
	reset()
	EnableAbiPatch(false)
	if _, err := Rewrite(reflect.TypeFor[nodeFailed](), LoopHandlerPolicyHandle); err == nil {
		t.Fatal("expected an error with ABI patching disabled")
	}
	if cached, ok := typeCache[reflect.TypeFor[nodeFailed]()]; ok {
		t.Fatalf("failed rewrite left %v in the cache", cached)
	}
}

type aOrder struct {
	B *bOrder
	X int
}
type bOrder struct {
	A *aOrder
	Y int
}

// TestRewrite_ResultIndependentOfOrder checks that rewriting a type gives
// the same result whether or not a type that references it was rewritten
// first.
func TestRewrite_ResultIndependentOfOrder(t *testing.T) {
	reset()
	alone, err := Rewrite(reflect.TypeFor[bOrder](), LoopHandlerPolicyIgnore)
	if err != nil {
		t.Fatal(err)
	}
	reset()
	if _, err := Rewrite(reflect.TypeFor[aOrder](), LoopHandlerPolicyIgnore); err != nil {
		t.Fatal(err)
	}
	after, err := Rewrite(reflect.TypeFor[bOrder](), LoopHandlerPolicyIgnore)
	if err != nil {
		t.Fatal(err)
	}
	if alone.String() != after.String() {
		t.Fatalf("Rewrite(bOrder) depends on call order:\n alone: %s\n after: %s", alone, after)
	}
}

type treeLayout struct {
	Children []treeLayout
	V        int
}

// TestRewrite_HandlePatchKeepsLayout checks that patching a slice-typed
// circular field keeps the struct's size and field offsets.
func TestRewrite_HandlePatchKeepsLayout(t *testing.T) {
	reset()
	if err := EnableAbiPatch(true); err != nil {
		t.Skip("ABI patching unsupported:", err)
	}
	defer EnableAbiPatch(false)
	typ, err := Rewrite(reflect.TypeFor[treeLayout](), LoopHandlerPolicyHandle)
	if err != nil {
		return // rejecting the field is an acceptable fix
	}
	if src := reflect.TypeFor[treeLayout](); typ.Size() != src.Size() || typ.Field(1).Offset != src.Field(1).Offset {
		t.Fatalf("layout mismatch: rewritten size %d (V at %d), original size %d (V at %d)",
			typ.Size(), typ.Field(1).Offset, src.Size(), src.Field(1).Offset)
	}
}

type aIdentical struct{ Next *aIdentical }
type bIdentical struct{ Next *bIdentical }
type pairIdentical struct {
	A aIdentical
	B bIdentical
}

// TestRewrite_HandleIdenticalCyclesPatchedSeparately checks that two types
// with identical layouts each point back to their own rewritten type.
func TestRewrite_HandleIdenticalCyclesPatchedSeparately(t *testing.T) {
	reset()
	if err := EnableAbiPatch(true); err != nil {
		t.Skip("ABI patching unsupported:", err)
	}
	defer EnableAbiPatch(false)
	typ, err := Rewrite(reflect.TypeFor[pairIdentical](), LoopHandlerPolicyHandle)
	if err != nil {
		t.Fatal(err)
	}
	a, b := typ.Field(0).Type, typ.Field(1).Type
	if a.Field(0).Type.Elem() != a {
		t.Errorf("A.Next points to %s, want *A'", a.Field(0).Type)
	}
	if b.Field(0).Type.Elem() != b {
		t.Errorf("B.Next points to %s, want *B'", b.Field(0).Type)
	}
	if a == b {
		t.Errorf("rewritten A and B are the same runtime type")
	}
}

type BaseTags struct{ X int }
type docTags struct {
	BaseTags `json:"base" validate:"required"`
}

// TestRewrite_EmbeddedFieldKeepsOtherTags checks that inlining an embedded
// field keeps its non-bson tags.
func TestRewrite_EmbeddedFieldKeepsOtherTags(t *testing.T) {
	reset()
	typ, err := Rewrite(reflect.TypeFor[docTags](), LoopHandlerPolicyBlock)
	if err != nil {
		t.Fatal(err)
	}
	tag := typ.Field(0).Tag
	if tag.Get("json") != "base" || tag.Get("validate") != "required" {
		t.Fatalf("tag = %q; json and validate keys were dropped", tag)
	}
}

type SelfIgnore struct {
	*SelfIgnore
	V int
}

// TestRewrite_EmbeddedCircularFieldIgnored checks that an embedded self-
// reference is hidden under the Ignore policy.
func TestRewrite_EmbeddedCircularFieldIgnored(t *testing.T) {
	reset()
	var err error
	if p := catch(func() { _, err = Rewrite(reflect.TypeFor[SelfIgnore](), LoopHandlerPolicyIgnore) }); p != nil {
		t.Fatalf("Rewrite panicked: %v", p)
	}
	if err != nil {
		t.Fatal(err)
	}
}

type BaseMap struct{ X int }
type InnerMap struct{ BaseMap }
type docMap struct{ M map[string]InnerMap }

// TestRewrite_MapValuesRewritten checks that struct values inside maps are
// rewritten.
func TestRewrite_MapValuesRewritten(t *testing.T) {
	reset()
	typ, err := Rewrite(reflect.TypeFor[docMap](), LoopHandlerPolicyBlock)
	if err != nil {
		t.Fatal(err)
	}
	if typ.Field(0).Type.Elem() == reflect.TypeFor[InnerMap]() {
		t.Fatal("map element type was not rewritten, so its embedded fields won't be inlined")
	}
}

type nodeErr struct{ Next *nodeErr }

// TestRewrite_ErrorNamesTypeAndField checks that circular-reference errors
// name the type and field.
func TestRewrite_ErrorNamesTypeAndField(t *testing.T) {
	reset()
	_, err := Rewrite(reflect.TypeFor[nodeErr](), LoopHandlerPolicyBlock)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "nodeErr") && !strings.Contains(err.Error(), "Next") {
		t.Fatalf("error %q does not name the type and field", err)
	}
}

type pCycle struct{ Next *qCycle }
type qCycle struct {
	Back *pCycle
	A    int
}
type uCycle struct {
	Next *tCycle
	Z    string
}
type tCycle struct {
	Back *uCycle
	A    int
}
type rootCycles struct {
	P pCycle
	U uCycle
}

// TestRewrite_HandleCyclesInOneCallDoNotShareTypes checks that two cycles
// with identically shaped structs, rewritten in one call, each point back to
// their own rewritten type.
func TestRewrite_HandleCyclesInOneCallDoNotShareTypes(t *testing.T) {
	reset()
	if err := EnableAbiPatch(true); err != nil {
		t.Skip("ABI patching unsupported:", err)
	}
	defer EnableAbiPatch(false)
	root, err := Rewrite(reflect.TypeFor[rootCycles](), LoopHandlerPolicyHandle)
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

// TestRewrite_HandleEncodesLikeOriginal checks that encoding a value through
// its rewritten type gives the same output as encoding the original type.
func TestRewrite_HandleEncodesLikeOriginal(t *testing.T) {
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

type selfPtr *selfPtr
type selfSlice []selfSlice
type pairArr [1]*pairArr
type holderSelf struct{ S selfSlice }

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

// TestRewrite_SelfReferentialFieldReturnsError checks that a field whose
// type wraps itself makes Rewrite return an error.
func TestRewrite_SelfReferentialFieldReturnsError(t *testing.T) {
	reset()
	rewriteWithin(t, reflect.TypeFor[holderSelf]())
}

// TestRewrite_SelfReferentialPointerReturnsError checks that a pointer type
// that points to itself makes Rewrite return an error.
func TestRewrite_SelfReferentialPointerReturnsError(t *testing.T) {
	reset()
	rewriteWithin(t, reflect.TypeFor[selfPtr]())
}

// TestRewrite_SelfReferentialTopLevelReturnsError checks that top-level
// self-referential slice and array types make Rewrite return an error.
func TestRewrite_SelfReferentialTopLevelReturnsError(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[selfSlice](), reflect.TypeFor[pairArr]()} {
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

// TestRewrite_HandleKeepsCircularFieldValue checks that a non-empty circular
// field encodes the same through the rewritten type.
func TestRewrite_HandleKeepsCircularFieldValue(t *testing.T) {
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
