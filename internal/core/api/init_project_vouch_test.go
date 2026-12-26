package coreapi_test

import (
	"strings"
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitTakesNoTreeItsTagDoesNotVouch: init plans a release its tag states
// another fingerprint for under no hash, and one whose tag states none only
// with the hash typed. The plan says the fingerprint and what stands behind it.
//
// Risk: a project starts on a tree nobody vouched for, and the lock then holds
// every later run to it.
func TestInitTakesNoTreeItsTagDoesNotVouch(t *testing.T) {
	t.Parallel()
	other := "t2:" + strings.Repeat("a", 64)
	for name, c := range map[string]struct {
		states string // the tag's message, "" for the release's own
		typed  bool
		says   string // what the plan says behind the fingerprint, "" for no plan
	}{
		"the tag states it":            {says: "which its tag states"},
		"and it is typed":              {typed: true, says: "which its tag states"},
		"the tag states another":       {states: porttest.TagMessage("fixture-parent", "0.9.0", other)},
		"another, with the tree typed": {states: porttest.TagMessage("fixture-parent", "0.9.0", other), typed: true},
		"the tag states none":          {states: "a tag\n"},
		"none, with the tree typed":    {states: "a tag\n", typed: true, says: "which its tag does not state: it rests on your word"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, _ := parentRelease(followed(t))
			w, root, f := projectInitWorldOf(t, files, "")
			hash := f.ContentHash
			if c.states != "" {
				w.SeedTag(bookFrom, "v0.9.0", strings.Repeat("c", 40), c.states)
			}
			if !c.typed {
				f.ContentHash = ""
			}
			shown, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if ok != (c.says != "") {
				t.Fatalf("a plan was made: %v, %+v", ok, shown)
			}
			if want := "held to " + hash + ", " + c.says; ok && !strings.Contains(sectionOf(shown.Plan, "what changes"), want) {
				t.Errorf("the plan says\n%s\nwant %q", sectionOf(shown.Plan, "what changes"), want)
			}
			asBefore(t, nil, heldFiles(t, w, root))
		})
	}
}
