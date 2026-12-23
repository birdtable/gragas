package coreapi

import (
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestADocumentThatIsAListSaysNamesHiddenInEachEntry: a list has no member of
// its own, so each entry says it, and an empty list stays as it is.
//
// Risk: a reader who finds no member takes the list for unmasked. Planted: a
// document that does not open with a brace given back untouched.
func TestADocumentThatIsAListSaysNamesHiddenInEachEntry(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", "zorbquux\n")
	mask, err := DocumentMask(w.Ports().Owned, "/names")
	if err != nil {
		t.Fatal(err)
	}
	for claim, tc := range map[string]struct{ doc, want string }{
		"each entry of a list says it": {
			doc:  "[\n  {\n    \"a\": \"zorbquux\"\n  },\n  {\n    \"a\": \"{\"\n  }\n]\n",
			want: "[\n  {\n    \"names_hidden\": true,\n    \"a\": \"\\u003cname\\u003e\"\n  },\n  {\n    \"names_hidden\": true,\n    \"a\": \"{\"\n  }\n]\n",
		},
		"an empty list stays empty": {doc: "[]\n", want: "[]\n"},
	} {
		got, _, err := mask("PluginApproval", "plugin approve", []byte(tc.doc), true)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %v\n%s", claim, err, got)
		}
	}
}
