package generate_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/dev/generate"
)

// FuzzPageQueries (tests.generated.1): whatever the page queries' file holds,
// its queries are read or refused, never both.
func FuzzPageQueries(f *testing.F) {
	for _, s := range []string{"", "{}", `{"name":"a","description":"b","sql":"SELECT 1"}`, `{"nope":1}`, "null", "{"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := generate.PageQueries(data)
		if err != nil && out != nil {
			t.Errorf("%d queries beside the error %v", len(out), err)
		}
	})
}
