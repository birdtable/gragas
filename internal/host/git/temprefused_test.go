package git

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// TestATempFolderWithNoFileLocksIsNotReady: a temp folder where no file can be
// locked is not ready, in words that name the folder, a possible reason and the
// system's answer, with the folder to set it to as the one step; what earlier
// runs left there and could not be taken away is said after it, with the same
// step; an error that is no refusal of the temp folder is none here. Planted
// failures: the *NoLocks branch of tempRefused left out; the *NotCleared left
// out of its words.
func TestATempFolderWithNoFileLocksIsNotReady(t *testing.T) {
	t.Parallel()
	err := tempRefused(fmt.Errorf("make the work folder: %w", &hosttrust.NoLocks{Folder: "/t", Err: errors.ErrUnsupported}))
	not, ok := errors.AsType[*NotReady](err)
	if !ok {
		t.Fatalf("tempRefused = %v; want not ready", err)
	}
	seen := "no file could be locked in the temp folder /t, and a possible reason is a volume without file locks: " + errors.ErrUnsupported.Error()
	fix := []string{"set the temp folder (TMPDIR, or TMP on Windows) to a folder on a volume that has free space and supports file locks"}
	if not.Observed() != seen || !slices.Equal(not.Steps(), fix) {
		t.Errorf("it says %q, with the steps %q; want %q and %q", not.Observed(), not.Steps(), seen, fix)
	}
	left := &hosttrust.NotCleared{Errs: []error{errors.New("a"), errors.New("b")}}
	err = tempRefused(errors.Join(&hosttrust.NoLocks{Folder: "/t", Err: errors.ErrUnsupported}, left))
	seen += "; and what earlier runs left there could not be taken away: a (and 1 more)"
	if not, ok := errors.AsType[*NotReady](err); !ok || not.Observed() != seen || !slices.Equal(not.Steps(), fix) {
		t.Errorf("with folders that could not be taken away = %v; want it not ready, saying %q, with the steps %q", err, seen, fix)
	}
	if err := tempRefused(left); err != nil {
		t.Errorf("tempRefused of what could not be taken away alone = %v, want nil", err)
	}
	if err := tempRefused(errors.ErrUnsupported); err != nil {
		t.Errorf("tempRefused of another error = %v, want nil", err)
	}
}
