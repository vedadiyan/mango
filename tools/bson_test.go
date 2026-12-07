package tools

import "testing"

func catch(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

// TestCopy_NilInSource checks that nil pointers and nil interfaces in the
// source become zero values.
func TestCopy_NilInSource(t *testing.T) {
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

// TestCopy_ArrayTarget checks that a slice can be copied into an array of
// the same length.
func TestCopy_ArrayTarget(t *testing.T) {
	var out [2]int
	var err error
	if p := catch(func() { err = Copy([]int{1, 2}, &out) }); p != nil {
		t.Fatalf("Copy panicked on an array target: %v", p)
	}
	if err != nil || out != [2]int{1, 2} {
		t.Fatalf("got %v, %v; want [1 2], nil", out, err)
	}
}

// TestCopy_SliceCapacity checks that the copy is sized to the source's
// length, not its capacity.
func TestCopy_SliceCapacity(t *testing.T) {
	src := make([]int, 1, 1<<20)
	var out []int
	if err := Copy(src, &out); err != nil {
		t.Fatal(err)
	}
	if cap(out) > len(src) {
		t.Fatalf("copy of 1 element allocated capacity %d", cap(out))
	}
}

type docZero struct {
	Name  string
	Count int
}

// TestCopy_ZeroStructOverwrites checks that copying a zero-value struct
// overwrites the target.
func TestCopy_ZeroStructOverwrites(t *testing.T) {
	dst := docZero{Name: "old", Count: 5}
	if err := Copy(docZero{}, &dst); err != nil {
		t.Fatal(err)
	}
	if dst != (docZero{}) {
		t.Errorf("Copy(docZero{}, &dst) left dst = %+v, want zero value", dst)
	}
}
