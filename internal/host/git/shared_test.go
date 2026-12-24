package git

import (
	"errors"
	"os"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestASharedFolderAnotherRunFilledFirstIsAskedForOnceMore: where another run
// put its folder in the shared folder before the run that made it looked, the
// folder is asked for once more. No other refusal is asked again.
//
// Risk: two first runs of one release, and one of them ends with no copy.
// Planted: no second call, a second call on any refusal, and a loop.
func TestASharedFolderAnotherRunFilledFirstIsAskedForOnceMore(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answers []error
		calls   int
		want    error
	}{
		"filled by another run": {answers: []error{confine.ErrNotEmpty, nil}, calls: 2},
		"a path that leads out": {answers: []error{confine.ErrOutside, nil}, calls: 1, want: confine.ErrOutside},
		"not empty twice":       {answers: []error{confine.ErrNotEmpty, confine.ErrNotEmpty, nil}, calls: 2, want: confine.ErrNotEmpty},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			there, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := there.Close(); err != nil {
					t.Error(err)
				}
			})
			calls := 0
			got, err := mkdirShared(there, "filled", func(*os.Root, string) (*os.Root, error) {
				answer := c.answers[calls]
				calls++
				if answer != nil {
					return nil, answer
				}
				return there, nil
			})
			if calls != c.calls || !errors.Is(err, c.want) || (got == there) != (c.want == nil) {
				t.Errorf("mkdirShared = %v, %v after %d calls; want %v after %d", got, err, calls, c.want, c.calls)
			}
		})
	}
}
