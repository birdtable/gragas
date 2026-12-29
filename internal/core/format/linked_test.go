package format

import (
	"strings"
	"testing"
)

// TestALinkToNothingIsNotAMissingFile: the history or the rule map folder
// that is a link to nothing is refused, as a revision refuses it.
// Planted failure: the link passed over as a file the rulebook does not have.
func TestALinkToNothingIsNotAMissingFile(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{HistoryFile: "it is a link", RuleMapDir: "is not a folder"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := world(t, map[string]string{"README.md": "x"})
			w.Link(root, name, "nothing")
			p := w.Ports()
			var err error
			if name == HistoryFile {
				_, _, err = ReadHistory(p.Tree, p.Schema, root, "")
			} else {
				err = tableRuleMaps(p.Tree, p.Schema, root, "", &Loaded{})
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v; want one saying %q", err, want)
			}
		})
	}
}
