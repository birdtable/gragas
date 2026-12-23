package store

import (
	"fmt"

	"github.com/birdtable/gragas/internal/port"
)

// crlfRefusal says why a table's file whose lines end in CR LF is refused,
// and how its committed bytes are had again. It quotes nothing of the file.
// The file has to go first: git does not write anew a file it takes to be
// unchanged.
func crlfRefusal(name string) error {
	return fmt.Errorf("store: the file %q ends its lines in CR LF, as git writes them where core.autocrlf is true: "+
		"delete it, which drops any change to it not yet committed, then, in the rulebook's folder, run git config core.autocrlf false "+
		"and git checkout -- %s; so that git keeps it so, the .gitattributes there holds the line /%s text eol=lf; "+
		"other tables may need the same: %w", name, name, name, port.ErrRulebookRefused)
}
