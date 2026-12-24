package ordered_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestAPointerMadeOfKeysReadsBackToThem: a key with / or ~ in it comes back the
// same through Pointer. Risk: it is read as two keys, or as another one.
func TestAPointerMadeOfKeysReadsBackToThem(t *testing.T) {
	t.Parallel()
	doc, err := ordered.ParseStrict([]byte(`{"a/b": {"c~d": {"~1/": "found"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	at := ordered.PointerOf("a/b", "c~d", "~1/")
	if got, ok := ordered.Pointer(doc, at); !ok || got != "found" {
		t.Errorf("%q: %v, %v", at, got, ok)
	}
	if got := ordered.PointerOf(); got != "" {
		t.Errorf("no key: %q, want the whole document", got)
	}
}
