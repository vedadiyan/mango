package codegen

import "testing"

// R1: schemas named after their function (DefineExport -> "Export") must
// keep that name. strconv.Unquote is applied to every name, fails on the
// unquoted default, and the ignored error leaves the name empty.
func TestR1_DefaultNameKept(t *testing.T) {
	out, err := schemas(t, header+`func DefineExport() static.Schema { return static.Schema{} }`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Export" {
		t.Fatalf("name = %q, want %q", out[0].Name, "Export")
	}
}
