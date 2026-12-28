package root

import (
	"testing"

	"github.com/birdtable/go-shell/shell"
)

// TestNoLineAddsPlacedFilesWhereNoneCanBeQuoted: a shell that takes gragas's
// own lines alone, and a folder whose name holds a newline, get no git line.
//
// Risk: a pasted line that runs what a folder's name holds.
func TestNoLineAddsPlacedFilesWhereNoneCanBeQuoted(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		d      shell.Dialect
		folder string
	}{
		"PowerShell": {shell.PowerShell, ".gragas/presets"},
		"cmd":        {shell.Cmd, ".gragas/presets"},
		"a newline":  {shell.POSIX, "a\nb/.gragas/presets"},
	} {
		if line, err := pasteLine(c.d, []string{"git", "add", "--", c.folder}); err == nil {
			t.Errorf("%s: a line %q", name, line)
		}
	}
}
