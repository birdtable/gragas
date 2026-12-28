package git

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// TestATempFolderWithNoFileLocksIsNotReady: a temp folder where no file can be
// locked is not ready, in words that name the folder and the system's answer,
// with the volume to put it on as the one step; an error that is no refusal of
// the temp folder is none here. Planted failure: the *NoLocks branch of
// tempRefused left out.
func TestATempFolderWithNoFileLocksIsNotReady(t *testing.T) {
	t.Parallel()
	err := tempRefused(fmt.Errorf("make the work folder: %w", &hosttrust.NoLocks{Folder: "/t", Err: errors.ErrUnsupported}))
	not, ok := errors.AsType[*NotReady](err)
	if !ok {
		t.Fatalf("tempRefused = %v; want not ready", err)
	}
	seen := "no file could be locked in the temp folder /t: " + errors.ErrUnsupported.Error()
	fix := []string{"put the temp folder on a volume that supports file locks"}
	if not.Observed() != seen || !slices.Equal(not.Steps(), fix) {
		t.Errorf("it says %q, with the steps %q; want %q and %q", not.Observed(), not.Steps(), seen, fix)
	}
	if err := tempRefused(errors.ErrUnsupported); err != nil {
		t.Errorf("tempRefused of another error = %v, want nil", err)
	}
}
