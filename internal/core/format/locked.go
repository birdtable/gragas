package format

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// LockFile is the list of every rule id ever issued, beside the book's other
// files. No command writes it since format 3 ended gen; where a book has one,
// the load holds its ids frozen.
const LockFile = "ids.lock"

// lockedIDs reads the book's ids.lock, when there is one, and adds a finding
// for each id it lists that no rule holds as its id or as an alias: an id is
// frozen at birth, so a rule is retired with replaced_by and keeps its id, and
// a renumbered rule keeps its old id as an alias. A book with no ids.lock has
// issued nothing gen has written, and holds no finding here.
func (r reader) lockedIDs() error {
	file := join(r.dir, LockFile)
	if !r.exists(file) {
		return nil
	}
	data, err := r.tree.Read(r.root, file)
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		id := strings.TrimSpace(line)
		if id == "" || strings.HasPrefix(id, "#") {
			continue
		}
		if _, ok := r.ids[model.RuleID(id)]; !ok {
			r.add(file, i+1, fmt.Sprintf("%s was issued and is gone: no rule has it as its id or an alias; an id is retired with replaced_by, never removed, and a renumber keeps the old id as an alias", id))
		}
	}
	return nil
}
