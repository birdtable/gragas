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
// system's answer, with the folder to set it to as the one step; an error that
// is no refusal of the temp folder is none here. Planted failure: the *NoLocks
// branch of tempRefused left out.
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
	if err := tempRefused(errors.ErrUnsupported); err != nil {
		t.Errorf("tempRefused of another error = %v, want nil", err)
	}
}
