package main

import (
	"strings"
	"testing"
)

// TestShapesGatherReadsWhatADiffDoesNotCarry holds shapesGather to the texts the push check reads: each commit's
// whole message, with its place named by the short hash and never by a value of the text, each branch name, and
// the title only when it is set. A log line that is no commit is an error, so a malformed log reads nothing
// green. The three incident shapes (a commit subject, a merge subject made from a branch name, a branch name) and
// the gosec G204 line are the plants the reader is run over in the end-to-end plant, against testdata/shapes.
func TestShapesGatherReadsWhatADiffDoesNotCarry(t *testing.T) {
	t.Parallel()
	log := "1a2b3c4d5e\x00Land g12.3 the thing\n\nbody line\n\x01" + "9f8e7d6c5b\x00Merge branch 'g12.3-the-thing' into main\n\x01" + "0a0a0a0a0a\x00Silence gosec G204\n\x01"
	got, err := shapesGather(log, []string{"g12.3-the-thing", ""}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []shapesText{
		{"commit 1a2b3c4 message", "Land g12.3 the thing\n\nbody line\n"},
		{"commit 9f8e7d6 message", "Merge branch 'g12.3-the-thing' into main\n"},
		{"commit 0a0a0a0 message", "Silence gosec G204\n"},
		{"branch name", "g12.3-the-thing"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("text %d is %v, want %v", i, got[i], want[i])
		}
	}
	if got, _ := shapesGather("", nil, "A title"); len(got) != 1 || got[0].Place != "pull request title" {
		t.Errorf("a set title is not read alone: %v", got)
	}
	if got, _ := shapesGather("", nil, ""); len(got) != 0 {
		t.Errorf("nothing pushed reads something: %v", got)
	}
	if _, err := shapesGather("short\x00x\x01", nil, ""); err == nil || !strings.Contains(err.Error(), "not a commit") {
		t.Errorf("a malformed log line is not an error: %v", err)
	}
}
