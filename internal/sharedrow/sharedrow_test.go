package sharedrow_test

import (
	"regexp"
	"testing"

	"github.com/birdtable/gragas/internal/sharedrow"
)

// TestTheOwnerPatternMatchesTheTextOfItsRowAlone: the pattern of a row
// matches that row's ban message and no other row's, and the path matches a
// package's own files and no folder below them.
func TestTheOwnerPatternMatchesTheTextOfItsRowAlone(t *testing.T) {
	t.Parallel()
	p := regexp.MustCompile(sharedrow.OwnerPattern("lock"))
	if !p.MatchString(sharedrow.OwnerText("lock") + "internal/host/fs; use its Lock.Take") {
		t.Error("the pattern of a row misses its own ban")
	}
	if p.MatchString(sharedrow.OwnerText("lock-file") + "internal/host/fs") {
		t.Error("the pattern of a row spares the ban of a row that starts the same")
	}
	f := regexp.MustCompile(sharedrow.PackageFiles("internal/host/fs"))
	for path, want := range map[string]bool{
		"internal/host/fs/lock.go":     true,
		"/w/internal/host/fs/lock.go":  true,
		"internal/host/fs/sub/lock.go": false,
		"internal/host/fsx/lock.go":    false,
	} {
		if got := f.MatchString(path); got != want {
			t.Errorf("PackageFiles matches %s = %v, want %v", path, got, want)
		}
	}
}
