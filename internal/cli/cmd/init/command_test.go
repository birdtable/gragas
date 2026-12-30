package initcmd_test

import (
	"os"
	"testing"

	"github.com/spf13/cobra"

	initcmd "github.com/birdtable/gragas/internal/cli/cmd/init"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// rootSession is a session that is the root's: it has the init command.
type rootSession struct {
	kit.Session // never reached
	command     *cobra.Command
}

func (s rootSession) InitCommand() *cobra.Command { return s.command }

// TestInitIsTheRootsCommand: the package hands the tree the command of a
// session that is the root's, and none for another session.
// Risk: init gone from the tree, or a second init beside the root's.
func TestInitIsTheRootsCommand(t *testing.T) {
	t.Parallel()
	own := &cobra.Command{Use: "init"}
	if got := initcmd.New(rootSession{command: own}); got != own {
		t.Errorf("New gave %v, want the root's command", got)
	}
	if got := initcmd.New(struct{ kit.Session }{}); got != nil {
		t.Errorf("New gave %v for a session that is not the root's, want none", got)
	}
}
