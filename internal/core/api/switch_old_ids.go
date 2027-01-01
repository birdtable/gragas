package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namedInProject is a rule's id as a line or a record of the project writes it,
// and where.
type namedInProject struct{ where, name string }

// oldIDStop refuses a switch after which a line or a record of the project that
// stays as it is written would name another rule than it did: by a number the
// rulebook that arrives gives to another rule, or by an id that rule had
// before, which every later check would follow. A line that a pair says where
// it belongs is written under that rule's id, or the pair holds it.
func (w switchWrite) oldIDStop(arrived []model.Rule, move project.SwitchInput) error {
	old, now := map[string]model.RuleID{}, map[string]model.RuleID{}
	for _, r := range arrived {
		if len(r.Books) > 0 && !slices.Contains(r.Books, w.r.moved().Rulebook) {
			continue
		}
		now[string(r.ID)] = r.ID
		for _, name := range w.oldNames(r) {
			old[name] = r.ID
		}
	}
	named, err := w.namedRules()
	if err != nil {
		return err
	}
	left := project.LeftRule(move)
	// a number the rulebook left retired is still a number it used
	holds := project.LeftHolds(move)
	var reached []string
	for _, n := range named {
		arrives, was := left(n.name)
		to, had := old[n.name]
		var line string
		switch {
		case had && (!was || arrives != to):
			line = fmt.Sprintf("%s names %s, an id %s had before", n.where, w.r.said.say(n.name), to)
		case holds(n.name) && now[n.name] != "" && arrives != now[n.name]:
			line = fmt.Sprintf("%s names %s, which is another rule in %s", n.where, w.r.said.say(n.name), w.r.moved().Rulebook)
		default:
			continue
		}
		if !slices.Contains(reached, line) {
			reached = append(reached, line)
		}
	}
	if len(reached) == 0 {
		return nil
	}
	return refusedUpgrade(advise("take out the line named, record the findings anew, or pair the rule with --same, then run "+w.r.command()+" again"),
		"after the switch these would be read as rules of %s, and no rule map says they are: %s", w.r.moved().Rulebook, strings.Join(reached, "; "))
}

// switchOwnRules are the project's own rules as their folder holds them, held to
// no rulebook here.
func switchOwnRules(ctx context.Context, r upgradeRead, l project.Loaded) ([]model.Rule, error) {
	l, err := project.OpenOwn(r.p.Tree, l)
	if err != nil {
		return nil, projectNotReady(maskedRefusal(r.p.Owned, r.ask.NamesFile, err))
	}
	if l.Own == "" {
		return nil, nil
	}
	own, err := loadOwnBook(ctx, r.p, l, r.ask.NamesFile)
	if err != nil {
		return nil, MaskRefusal(r.p.Owned, r.ask.NamesFile, err)
	}
	return own.Rules, nil
}

// apartFromID says whether r ends a word that could be a rule's id.
func apartFromID(r rune) bool {
	return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("._-:", r)
}

// namedFrom is where a move looks for the ids the project writes.
type namedFrom struct {
	l project.Loaded
	// later is what the take of l's own pin is named under: laterEntry.
	later    string
	packages []project.PackagePin
	own      []model.Rule
	record   project.WeakerRecord
	ledger   string
	findings []model.BaselineRow
	// rewritten are the skips of the project's pin that the move writes anew.
	rewritten map[string]bool
}

// oldNames are the old ids of r as a line of the project may write them: as the
// release has them and, where a later entry moves, as its take is named below,
// also where r stands under an earlier rulebook.
func (w switchWrite) oldNames(r model.Rule) []string {
	before := w.laterEntry()
	var out []string
	for _, a := range r.Aliases {
		out = append(out, string(a))
		if before == "" {
			continue
		}
		bare := a
		if _, local, later := a.Booked(); later {
			bare = local
		}
		out = append(out, before+string(bare))
	}
	return out
}

// laterEntry is what the take of the entry that moves is named under, where the
// pin follows several rulebooks and it is not the first: the target's name, as
// the join writes its ids. The view that moves holds that take without it.
func (w switchWrite) laterEntry() string {
	if w.r.several == nil || w.r.several.at == 0 {
		return ""
	}
	return w.r.moved().Rulebook + ":"
}

// namedRules are the ids the project writes and the switch leaves as they are.
func (w switchWrite) namedRules() ([]namedInProject, error) {
	rewritten := map[string]bool{}
	for _, m := range w.moves.Skips {
		rewritten["skip "+m.Skip.Rule] = true
	}
	for _, m := range w.moves.Changes {
		rewritten["change "+m.Line.Rule] = true
	}
	// a finding the switch re-keys is written under the rule arrived at
	return w.namedIn(namedFrom{l: w.left, later: w.laterEntry(), packages: w.packages, own: w.own, record: w.record,
		ledger: w.ledger.file, findings: w.moves.Stayed, rewritten: rewritten})
}

// everyName are the ids the project writes before the switch, each where.
func (w switchWrite) everyName() ([]project.Named, error) {
	named, err := w.namedIn(namedFrom{l: w.left, later: w.laterEntry(), packages: w.packages, own: w.own, record: w.record,
		ledger: w.ledger.file, findings: w.record.Findings})
	out := make([]project.Named, len(named))
	for i, n := range named {
		out[i] = project.Named{Where: n.where, Name: n.name}
	}
	return out, err
}

// namedIn are the ids the project writes: in its pins, its own rules, its
// records, its exemptions and the comments of its code.
func (w upgradeWrite) namedIn(from namedFrom) ([]namedInProject, error) {
	out := slices.Concat(namedInPins(from), namedInRules(from.own), namedInRecords(from))
	comments, err := w.namedInComments()
	if err != nil {
		return nil, err
	}
	exempt, err := namedInExemptions(w.r.p.Tree, from.l)
	if err != nil {
		return nil, err
	}
	return slices.Concat(out, comments, exempt), nil
}

// namedInPins are the rules that the lines of the pins name.
func namedInPins(from namedFrom) []namedInProject {
	var out []namedInProject
	for _, line := range project.NamingLines(from.l.PinPath, from.l.Pin, from.packages) {
		if line.File == from.l.PinPath && from.rewritten[line.What+" "+line.Name] {
			continue
		}
		out = append(out, namedInProject{fmt.Sprintf("the %s on line %d of %s", line.What, line.Line, line.File), line.Name})
	}
	// a later entry of rulebooks writes its take without the rulebook's name
	takes := func(file string, pin model.Pin, before string) {
		for i, e := range pin.Entries() {
			if i > 0 {
				before = e.Rulebook + ":"
			}
			for _, t := range e.Take {
				out = append(out, namedInProject{fmt.Sprintf("the take on line %d of %s", t.Line, file), before + t.Rule})
			}
		}
	}
	takes(from.l.PinPath, from.l.Pin, from.later)
	for _, p := range from.packages {
		takes(p.Path, p.Pin, "")
	}
	return out
}

// namedInRules are the rules that the project's own rules name.
func namedInRules(own []model.Rule) []namedInProject {
	var out []namedInProject
	for _, r := range own {
		if r.Replaces != nil {
			out = append(out, namedInProject{fmt.Sprintf("the replaces of %s in %s", r.ID, ownFolder), string(r.Replaces.Rule)})
		}
		for _, b := range r.Bindings {
			if b.Tightens != "" {
				out = append(out, namedInProject{fmt.Sprintf("a tightens of %s in %s", r.ID, ownFolder), string(b.Tightens)})
			}
		}
	}
	return out
}

// namedInRecords are the rules that the checks file and the ledger of weaker
// lines and old findings name.
func namedInRecords(from namedFrom) []namedInProject {
	var out []namedInProject
	if checks := from.l.Records.Checks; checks != nil {
		for _, c := range checks.Checks {
			out = append(out, namedInProject{"a row of the checks file", c.Rule})
		}
	}
	for _, l := range slices.Concat(from.record.Lines, from.record.Comments) {
		// a weaker line of no rule names none
		if l.Rule == "" {
			continue
		}
		out = append(out, namedInProject{"a weaker line recorded in " + from.ledger, l.Rule})
	}
	for _, f := range from.findings {
		out = append(out, namedInProject{"an old finding recorded in " + from.ledger, f.Rule})
	}
	return out
}

// namedInComments are the words of the skip comments in the tracked files, none
// before they are read or where git never tracked a file.
func (w upgradeWrite) namedInComments() ([]namedInProject, error) {
	if w.seen == nil {
		return nil, nil
	}
	comments := w.seen.comments
	if comments.why != "" && comments.why != noneTracked {
		return nil, refusedUpgrade(advise("mend what is named, then run "+w.r.command()+" again"),
			"whether a skip comment in the code names another rule after the move cannot be told: %s", w.r.said.say(comments.why))
	}
	return commentWords(comments.found, w.r.said.say), nil
}

// commentWords are the words of the comments found that could be a rule's id.
func commentWords(found []audit.Counted, say func(string) string) []namedInProject {
	var out []namedInProject
	for _, c := range found {
		for _, word := range strings.FieldsFunc(c.Text, apartFromID) {
			out = append(out, namedInProject{fmt.Sprintf("the comment on line %d of %s", c.Line, say(c.File)), strings.Trim(word, ".-:")})
		}
	}
	return out
}

// namedInExemptions are the rules that the rows of the exemptions file name.
func namedInExemptions(tree port.Tree, l project.Loaded) ([]namedInProject, error) {
	repo, err := tree.FS(l.Root)
	if err != nil {
		return nil, fmt.Errorf("read the project: %w", err)
	}
	data, err := fs.ReadFile(repo, project.ExemptionsFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the project: %w", err)
	}
	var out []namedInProject
	// the rows alone are read here; what else is wrong with the file is check's
	for _, row := range project.CheckExemptions(data, nil, "2000-01-01", statFS{repo}).Listed {
		out = append(out, namedInProject{"a row of " + project.ExemptionsFile, row.Rule})
	}
	return out, nil
}
