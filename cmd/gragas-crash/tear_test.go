package main

import "testing"

// TestOnlyATearSetCutsTheRecord holds the cut of the record's append to the
// -tear flag: a bounds built without it, as the run and recover modes build
// theirs, never cuts, so every workload's record is appended whole. Risk: a
// zero value that reads as a cut at 0, so every crash workload's record is
// cut and the workloads end in a panic instead of a kill at a boundary.
func TestOnlyATearSetCutsTheRecord(t *testing.T) {
	t.Parallel()
	zero, at := 0, 5
	for _, c := range []struct {
		name string
		b    bounds
		path string
		want bool
	}{
		{"a bounds with no tear", bounds{record: recordPath}, recordPath, false},
		{"a tear at 0", bounds{record: recordPath, tear: &zero}, recordPath, true},
		{"a tear at 5", bounds{record: recordPath, tear: &at}, recordPath, true},
		{"a tear and a file that is not the record", bounds{record: recordPath, tear: &zero}, "rules/a.yaml", false},
	} {
		if got := c.b.tears(c.path); got != c.want {
			t.Errorf("%s: tears(%q) is %v, want %v", c.name, c.path, got, c.want)
		}
	}
}
