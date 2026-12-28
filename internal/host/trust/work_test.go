package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/scratch"
)

// testPrefix is the prefix of the folders the tests of this package make, one
// of freshPrefixes.
const testPrefix = "store-"

// rootOf is dir opened as a root until the test ends.
func rootOf(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

// TestFreshFolderTakesAwayWhatAKilledRunLeft: the call a caller makes is the
// one that sweeps, in the folder it makes its own in. A folder with its lock
// file, the lock free, as the system leaves a killed run's, is gone after it,
// under each prefix gragas makes a folder by. A folder this process holds stays.
//
// Risk: each killed run leaves a whole database file in the temp folder for
// good, so the disk fills, or a run's folder is removed under it.
func TestFreshFolderTakesAwayWhatAKilledRunLeft(t *testing.T) {
	t.Parallel()
	one, removeOne, err := FreshFolder(nil, nil, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := removeOne(); err != nil {
			t.Error(err)
		}
	})
	work := rootOf(t, filepath.Dir(one))
	tail := strings.TrimPrefix(filepath.Base(one), testPrefix) // random, so no other run's name
	var left []string
	for _, prefix := range freshPrefixes() {
		name := prefix + tail
		if prefix == testPrefix { // one holds that name
			name = prefix + reversed(tail)
		}
		if err := work.Mkdir(name, 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, filepath.Join(filepath.Dir(one), name+".lock"), nil)
		left = append(left, name, name+".lock")
	}
	_, removeTwo, err := FreshFolder(nil, nil, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeTwo(); err != nil {
		t.Error(err)
	}
	for _, name := range left {
		if _, err := work.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("FreshFolder left %s of a killed run: Lstat = %v", name, err)
		}
	}
	if _, err := os.Stat(one); err != nil {
		t.Errorf("FreshFolder took %s, which this process holds: %v", one, err)
	}
}

// TestFreshFolderRefusesAPrefixNotOnItsList: a prefix no call sweeps is
// refused, matching fs.ErrInvalid and named in the refusal, a listed one with
// more or less to it among them; and no listed prefix starts as a Home's.
//
// Risk: a new caller whose killed runs leave folders that nothing takes away,
// and no word of it, or a folder in use that a sweep of the Homes takes.
func TestFreshFolderRefusesAPrefixNotOnItsList(t *testing.T) {
	t.Parallel()
	for _, prefix := range []string{"gragas-test-", "store", "store-x-", ""} {
		dir, remove, err := FreshFolder(nil, nil, prefix)
		if err == nil {
			t.Errorf("FreshFolder(%q) = %s, want a refusal: no call sweeps that prefix", prefix, dir)
			if err := remove(); err != nil {
				t.Error(err)
			}
			continue
		}
		if !errors.Is(err, fs.ErrInvalid) || !strings.Contains(err.Error(), fmt.Sprintf("%q", prefix)) {
			t.Errorf("FreshFolder(%q) = %v, want a refusal that names it and matches fs.ErrInvalid", prefix, err)
		}
	}
	for _, prefix := range freshPrefixes() {
		if strings.HasPrefix(prefix, homePrefix) {
			t.Errorf("the listed prefix %q starts as a Home's, %q: a sweep of the Homes would take its folders", prefix, homePrefix)
		}
	}
}

// reversed is s from its last byte to its first.
func reversed(s string) string {
	b := []byte(s)
	slices.Reverse(b)
	return string(b)
}

// TestAVolumeWithNoFileLocksIsAPossibleReasonInTheRefusal: where no lock could
// be taken the refusal names the temp folder, gives a volume without file locks
// as a possible reason, carries the system's answer, and is a *NoLocks, which a
// caller knows it by. Any other refusal names the folder, says nothing of locks
// and is none. Planted failure: notMade answers the same words by fmt.Errorf.
//
// Risk: every load of the store refused, and no word of which folder to move,
// or a volume blamed for what is not its doing.
func TestAVolumeWithNoFileLocksIsAPossibleReasonInTheRefusal(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		err   error
		locks bool // whether the refusal speaks of locks
	}{
		{name: "no lock", err: fmt.Errorf("%w: %w", scratch.ErrNoLock, errors.ErrUnsupported), locks: true},
		{name: "no folder", err: fmt.Errorf("make it: %w", fs.ErrPermission)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			parent := t.TempDir()
			err := notMade(parent, tt.err)
			if !errors.Is(err, tt.err) || !strings.Contains(err.Error(), "in the temp folder "+parent) {
				t.Errorf("the refusal is %q, want one that names %s and carries %v", err, parent, tt.err)
			}
			if said := strings.Contains(err.Error(), "a possible reason is a volume without file locks"); said != tt.locks {
				t.Errorf("the refusal is %q: it gives the volume as a possible reason = %t, want %t", err, said, tt.locks)
			}
			if _, ok := errors.AsType[*NoLocks](err); ok != tt.locks {
				t.Errorf("the refusal %v is a *NoLocks = %t, want %t", err, ok, tt.locks)
			}
		})
	}
}
