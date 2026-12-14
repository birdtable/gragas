package fs_test

import (
	"regexp"
	"testing"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
)

// TestARunIdIsRandomAndHex: two ids differ and each is thirty-two hex digits,
// a name the file journal takes.
func TestARunIdIsRandomAndHex(t *testing.T) {
	t.Parallel()
	a, errA := hostfs.NewRunID()
	b, errB := hostfs.NewRunID()
	if errA != nil || errB != nil || a == b || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(a) {
		t.Errorf("run ids = %q, %q, %v, %v, want two different 32-digit hex ids", a, b, errA, errB)
	}
	j, tree, _ := fileJournalOf(t)
	c, err := j.Begin(openRoot(t, tree, "a"), a, nil)
	if err != nil {
		t.Fatalf("the file journal refused a run id it was made for: %v", err)
	}
	if err := c.Done(); err != nil {
		t.Error(err)
	}
}
