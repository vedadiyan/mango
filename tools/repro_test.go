package tools

import "testing"

func catch(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

// Resolved
// T1: nil pointers and nil interfaces in the source panic.
func TestT1_NilInSource(t *testing.T) {
	var out []*int
	var err error
	if p := catch(func() { err = Copy([]*int{nil}, &out) }); p != nil {
		t.Fatalf("Copy panicked on a nil pointer: %v", p)
	}
	if err != nil || len(out) != 1 || out[0] != nil {
		t.Fatalf("got %v, %v; want [nil], nil", out, err)
	}
	var out2 []int
	if p := catch(func() { err = Copy([]any{nil}, &out2) }); p != nil {
		t.Fatalf("Copy panicked on a nil interface: %v", p)
	}
}

// Resolved
// T2: array targets panic.
func TestT2_ArrayTarget(t *testing.T) {
	var out [2]int
	var err error
	if p := catch(func() { err = Copy([]int{1, 2}, &out) }); p != nil {
		t.Fatalf("Copy panicked on an array target: %v", p)
	}
	if err != nil || out != [2]int{1, 2} {
		t.Fatalf("got %v, %v; want [1 2], nil", out, err)
	}
}

// Invalid test case: Copy cannot map to different types
// T3: mismatched types panic instead of returning an error.
type srcT3 struct{ X int }
type dstT3 struct{ X int }

func TestT3_TypeMismatch(t *testing.T) {
	var out dstT3
	var err error
	if p := catch(func() { err = Copy(srcT3{1}, &out) }); p != nil {
		t.Fatalf("Copy panicked instead of returning an error: %v", p)
	}
	if err == nil && out.X != 1 {
		t.Fatal("no error and no copy")
	}
}

// Invalid test case: Maps are not supported
// T4: maps are shared, not copied.
func TestT4_MapAliasing(t *testing.T) {
	src := map[string]int{"a": 1}
	var out map[string]int
	if err := Copy(src, &out); err != nil {
		t.Fatal(err)
	}
	out["a"] = 99
	if src["a"] != 1 {
		t.Fatal("changing the copy changed the source map")
	}
}

// Resolved diffrently
// T5: a nil target panics.
func TestT5_NilTarget(t *testing.T) {
	var err error
	if p := catch(func() { err = Copy(1, nil) }); p != nil {
		t.Fatalf("Copy(x, nil) panicked: %v", p)
	}
	if err == nil {
		t.Fatal("expected an error for a nil target")
	}
}

// // Invalid test case: It's a design concept
// T6: FieldName returns the Go name instead of the driver's default key.
type nameT6 struct {
	Name string `bson:",omitempty"`
}
type plainT6 struct{ Email string }

func TestT6_FieldNameDefaultKey(t *testing.T) {
	if got := FieldName[nameT6](); got != "name" {
		t.Errorf(`FieldName with bson:",omitempty" = %q, want "name"`, got)
	}
	if got := FieldName[plainT6](); got != "email" {
		t.Errorf("FieldName with no tag = %q, want \"email\"", got)
	}
}

// Resolved
// T7: slices are allocated to the source's capacity, not its length.
func TestT7_CapacityOverAllocation(t *testing.T) {
	src := make([]int, 1, 1<<20)
	var out []int
	if err := Copy(src, &out); err != nil {
		t.Fatal(err)
	}
	if cap(out) > len(src) {
		t.Fatalf("copy of 1 element allocated capacity %d", cap(out))
	}
}

// R4: copying a zero value must overwrite the target, not leave stale data.
func TestR4_ZeroSourceOverwrites(t *testing.T) {
	x := 5
	if err := Copy(0, &x); err != nil {
		t.Fatal(err)
	}
	if x != 0 {
		t.Errorf("Copy(0, &x) left x = %d, want 0", x)
	}
	s := "old"
	if err := Copy("", &s); err != nil {
		t.Fatal(err)
	}
	if s != "" {
		t.Errorf("Copy(\"\", &s) left s = %q, want \"\"", s)
	}
}

// R5: a source longer than the target array must return an error, not panic.
func TestR5_ArrayLongerSource(t *testing.T) {
	var out [2]int
	var err error
	if p := catch(func() { err = Copy([]int{1, 2, 3}, &out) }); p != nil {
		t.Fatalf("Copy([]int{1,2,3}, &[2]int) panicked: %v", p)
	}
	if err == nil {
		t.Fatal("expected an error: source has 3 elements, target array holds 2")
	}
}
