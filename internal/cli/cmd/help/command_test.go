package help_test

import (
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/help"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// TestHelpIsCobrasOwnCommand: the package declares help's row and makes no
// command, since cobra adds help to the tree itself.
// Risk: a second help command in the tree.
func TestHelpIsCobrasOwnCommand(t *testing.T) {
	t.Parallel()
	if row, c := help.Row(), help.New(nil); row.Name != "help" || row.Order != help.Order || c != nil {
		t.Errorf("the row %q at %d, the command %v; want help's row and no command", row.Name, row.Order, c)
	}
}
