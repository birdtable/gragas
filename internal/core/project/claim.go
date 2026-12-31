package project

// What a claim means under one release and in one project.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Claimed is one claim with the rule it names.
type Claimed struct {
	Line model.PinChange
	Rule model.RuleID
}

// Claims is each claim of changes under rules, or the *PinError of the first
// that cannot stand: a rule the pin leaves out in a place of the line, or two
// claims of one rule in one folder. A claim of a rule rules lack counts for
// nothing, as a value of one does (S71). The arguments are Changes'.
func Claims(file string, changes []model.PinChange, rules []model.Rule, take []model.Take, skips []model.Skip, day string) ([]Claimed, error) {
	var out []Claimed
	left := LineSkips(take, skips, rules)
	claimed := map[model.RuleID]*givenTo{}
	for _, k := range changes {
		if k.By == nil {
			continue
		}
		refuse := func(format string, args ...any) ([]Claimed, error) {
			return nil, &PinError{finding(file, k.Line, format, args...)}
		}
		name := model.Shown(k.Rule)
		r, ok := ruleNamed(rules, k.Rule)
		if !ok {
			continue // the line stays: it is never run, and check says so
		}
		if where, out := leftOutOf(r, k.In, take, left, day); out {
			return refuse("%s is left out of %s by the pin, so there is nothing to claim there: take the folder or the line out", name, where)
		}
		to := claimed[r.ID]
		if to == nil {
			to = &givenTo{at: map[string]int{}, above: map[string]int{}}
			claimed[r.ID] = to
		}
		if was := to.meets(k.In); was > 0 {
			return refuse("this line and line %d claim %s in the same folder: keep one", was, name)
		}
		to.take(k.In, k.Line)
		out = append(out, Claimed{Line: k, Rule: r.ID})
	}
	return out, nil
}

// ClaimsHeld holds each claim of l's pin to the project: the tool is one lock
// has no plugin for, and each of its files is a file, in the project, that is no
// link and passes none. It starts nothing and reads no file.
func ClaimsHeld(tree port.Tree, l Loaded, lock *model.LockRecord) error {
	for _, k := range l.Pin.Changes {
		if k.By == nil {
			continue
		}
		refuse := func(format string, args ...any) error {
			return &PinError{finding(l.PinPath, k.Line, format, args...)}
		}
		if lock != nil && slices.ContainsFunc(lock.Rulebooks, func(r model.LockRulebook) bool {
			return slices.ContainsFunc(r.Plugins, func(p model.LockPlugin) bool { return p.Name == k.By.Tool })
		}) {
			return refuse("gragas has a plugin for %s, so its rules are held and not claimed: take the line out", model.Shown(k.By.Tool))
		}
		for _, file := range k.Files {
			if why := claimFile(tree, l.Root, path.Join(l.Folder, file)); why != "" {
				return refuse("%s", fmt.Sprintf("the file %s of a line of change %s", model.Shown(file), why))
			}
		}
	}
	return nil
}

// claimFile says why the file at p is not one a claim may name, "" where it is.
func claimFile(tree port.Tree, root model.Root, p string) string {
	// read by its own name, so a link at any step is an error and not followed
	_, err := tree.ReadWithin(root, p, maxClaimFile, port.AnyName)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, fs.ErrNotExist):
		return "is not there"
	}
	return "is no plain file of the project of at most 1 MiB: a link, or a file behind one, is not followed"
}

// maxClaimFile is the most bytes a claim's file may hold.
const maxClaimFile = 1 << 20
