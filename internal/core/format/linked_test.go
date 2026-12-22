package format

import (
	"strings"
	"testing"
)

// TestALinkToNothingIsNotAMissingFile: an optional file or the rule map folder
// that is a link to nothing is refused, as a revision refuses it.
// Planted failure: the link passed over as a file the rulebook does not have.
func TestALinkToNothingIsNotAMissingFile(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		TermsFile: "it is a link", SourcesFile: "it is a link", DecisionsFile: "it is a link",
		HistoryFile: "it is a link", RuleMapDir: "is not a folder",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := world(t, map[string]string{IdentityFile: identityYAML, StructureFile: structureYAML})
			if name != RuleMapDir {
				// the fixture holds some of these files, and a link to nothing has
				// none beside it; removing one that is not there is no matter
				_ = w.Ports().Writer.Remove(root, name)
			}
			w.Link(root, name, "nothing")
			if _, err := load(t, w, root); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Load = %v; want an error saying %q", err, want)
			}
		})
	}
}
