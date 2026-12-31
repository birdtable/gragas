package tool_test

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/host/tool"
)

// TestAPathTheSystemMayNotLookAtIsNotApart: confine.Below's refusal of a path
// outside the folder leaves it apart, and one with any other error beside that
// does not, a permission error or not; nor does an error that is no refusal of a
// path outside. Risk: a program's folder is granted to a held run beside an
// account home that could not be looked at.
func TestAPathTheSystemMayNotLookAtIsNotApart(t *testing.T) {
	t.Parallel()
	outside := tool.BelowOutside()
	// go-files' own refusal of a folder beside another carries nothing beside
	// ErrOutside, so three folders apart are not too wide
	if err := tool.TooWide(testenv.TempDir(t), testenv.TempDir(t), testenv.TempDir(t)); err != nil {
		t.Errorf("three folders apart: TooWide = %v, want nil", err)
	}
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"outside":                     {fmt.Errorf("it is not in it: %w", outside), true},
		"outside and not to be read":  {fmt.Errorf("it is not in it: %w, and the look failed: %w", outside, fs.ErrPermission), false},
		"outside and another failure": {fmt.Errorf("it is not in it: %w, and the look failed: %w", outside, errors.New("the link kind is switched off")), false},
		"not to be read":              {fs.ErrPermission, false},
		"a failure that says neither": {errors.New("the disk failed"), false},
	} {
		if got := tool.LiesApart(c.err); got != c.want {
			t.Errorf("%s: LiesApart(%v) = %t, want %t", name, c.err, got, c.want)
		}
	}
}
