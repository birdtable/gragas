package store

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// crlfRefusal says why a table's file whose lines end in CR LF is refused,
// and how its committed bytes are had again. It quotes nothing of the file.
// The file has to go first: git does not write anew a file it takes to be
// unchanged. The name may be a path a rulebook's author chose, so it stands in
// a command and in a .gitattributes line only where it is plain.
func crlfRefusal(name string) error {
	checkout, kept := "and check that file out again", ""
	if plainName(name) {
		checkout = "and git checkout -- " + name
		kept = fmt.Sprintf("; so that git keeps it so, the .gitattributes there holds the line /%s text eol=lf", name)
	}
	return fmt.Errorf("store: the file %q ends its lines in CR LF, as git writes them where core.autocrlf is true: "+
		"delete it, which drops any change to it not yet committed, then, in the rulebook's folder, run git config core.autocrlf false "+
		"%s%s; other tables may need the same: %w", name, checkout, kept, port.ErrRulebookRefused)
}

// plainName is whether name reads as one word in every shell.
func plainName(name string) bool {
	return strings.IndexFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("._-/", r)
	}) < 0
}
