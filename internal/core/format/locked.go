package format

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// LockFile is the list of every rule id ever issued, beside the book's other
// files. Where a book has one, rule new adds the id it issues, and the load
// holds the ids listed frozen.
const LockFile = "ids.lock"

// lockedIDs reads the book's ids.lock, when there is one, and adds a finding
// for each id it lists that no rule holds: an id is frozen at birth, so a rule
// is retired with replaced_by and keeps its id. A renumbered rule that has the
// id as an alias holds it too. A book with no ids.lock has issued
// nothing gen has written, and holds no finding here.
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
			r.add(file, i+1, fmt.Sprintf("%s was issued and is gone: no rule holds it; an id is never removed or changed, so put its rule back, and retire it with replaced_by where another rule takes its place", id))
		}
	}
	return nil
}

// unlistedIDs adds a finding for each of rules whose id the book's ids.lock
// lacks, and for each old id of theirs it lacks, when the book has the file: a
// rule that is not listed could be taken out and no check would say so.
func (r reader) unlistedIDs(rules []model.Rule) error {
	file := join(r.dir, LockFile)
	if !r.exists(file) {
		return nil
	}
	data, err := r.tree.Read(r.root, file)
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	listed := map[model.RuleID]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		listed[model.RuleID(strings.TrimSpace(line))] = true
	}
	for _, rule := range rules {
		if !listed[rule.ID] {
			r.add(file, 0, fmt.Sprintf("%s is not in ids.lock: add it on a line of its own, so that its id is never used again", rule.ID))
		}
		for _, old := range rule.Aliases {
			if !listed[old] {
				r.add(file, 0, fmt.Sprintf("%s, an old id of %s, is not in ids.lock: an old id is one that was issued, so it stands there on a line of its own", old, rule.ID))
			}
		}
	}
	return nil
}
