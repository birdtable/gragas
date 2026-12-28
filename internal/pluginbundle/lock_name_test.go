package pluginbundle_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestALockEntryNameWithAShellCharacterIsRefused. Risk: a name that a printed
// line carries into a shell as a command of its own.
func TestALockEntryNameWithAShellCharacterIsRefused(t *testing.T) {
	t.Parallel()
	b := strings.Replace(string(lockWith("1.0.0")), `"name": "lint-a"`, `"name": "a;id"`, 1)
	got, err := pluginbundle.DecodePluginLock([]byte(b))
	if !errors.Is(err, fs.ErrInvalid) || got != nil || !strings.Contains(err.Error(), "/plugins/0/name does not match") {
		t.Errorf("DecodePluginLock of the name a;id = %+v, %v, want the name refused", got, err)
	}
}
