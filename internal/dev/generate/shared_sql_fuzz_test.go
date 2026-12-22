package generate_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/dev/generate"
)

// FuzzSharedSQLModule (tests.generated.1): whatever the saved queries' file
// holds, the module is written or refused, never both.
func FuzzSharedSQLModule(f *testing.F) {
	for _, s := range []string{"", "{}", `{"name":"a","description":"b","sql":"SELECT 1"}`, `{"nope":1}`, "null", "{"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, queries []byte) {
		out, err := generate.SharedSQLModule(generate.SharedSQL{SavedQueries: queries})
		if (err == nil) == (len(out) == 0) {
			t.Errorf("module of %d bytes, error %v", len(out), err)
		}
	})
}
