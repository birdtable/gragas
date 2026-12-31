package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// inForceApart refuses a move in which rules that become one have an entry in
// force two ways, naming both: a rule with no row there has what its release
// set, in was, and one that waits what its row holds, nothing for off and none.
// No build that passed leaves such a pair, and the move picks neither.
func inForceApart(waits []model.LockWait, renamed map[model.RuleID][]model.RuleID, old []model.Rule, came map[model.RuleID]bool, was map[project.WaitEntry]model.LockSetting) error {
	type side struct {
		rule model.Rule
		set  model.LockSetting
	}
	waiting := rowsByEntry(waits)
	seen := map[project.WaitEntry]side{}
	for _, r := range old {
		for _, b := range r.Bindings {
			at := project.WaitEntry{Rule: r.ID, Tool: b.Tool, Target: b.Target, Key: b.Key}
			w, waits := waiting[at]
			if waits && holdsNothing(w) {
				continue
			}
			for _, id := range idsOf(renamed, r.ID) {
				at.Rule = id
				set, known := hadInForce(w, waits, at, was)
				if !known || came[id] {
					continue
				}
				if first, met := seen[at]; met && !project.SameSetting(first.set, set) {
					return fmt.Errorf("%w: %s and %s become one rule, and have %s %s in force two ways: take what waits of them with gragas raise, then move",
						ErrNotReady, ruleOfBook(first.rule), ruleOfBook(r), b.Tool, b.Key)
				}
				seen[at] = side{r, set}
			}
		}
	}
	return nil
}

// holdsNothing is whether nothing is in force at the entry of the row w.
func holdsNothing(w model.LockWait) bool {
	return w.Held == nil || w.Held.Severity == model.SeverityOff
}

// hadInForce is what a rule had in force at an entry, at: what its row w holds
// where it waits, and what the release set, in was, where it does not.
func hadInForce(w model.LockWait, waits bool, at project.WaitEntry, was map[project.WaitEntry]model.LockSetting) (model.LockSetting, bool) {
	if waits {
		return *w.Held, true
	}
	set, known := was[at]
	return set, known
}

// ruleOfBook names r by its id and its rulebook.
func ruleOfBook(r model.Rule) string {
	id := r.ID
	if _, bare, later := id.Booked(); later {
		id = bare
	}
	return "rule " + string(id) + " of " + strings.Join(r.Books, " and ")
}

// arrivedRules are the ids of now that a rulebook old does not have gives.
func arrivedRules(old, now []model.Rule) map[model.RuleID]bool {
	had := map[string]bool{}
	for _, r := range old {
		for _, name := range r.Books {
			had[name] = true
		}
	}
	out := map[model.RuleID]bool{}
	for _, r := range now {
		if slices.ContainsFunc(r.Books, func(name string) bool { return !had[name] }) {
			out[r.ID] = true
		}
	}
	return out
}

// settingsRead is how the entries of a release are read for the rows that
// wait: by the tools the project's files are built for, without the rules the
// pin leaves out of the whole project, each under the id it has after the move.
type settingsRead struct {
	plugins port.Plugins
	root    model.Root
	tools   []string
	targets map[string][]plugin.Target
	leftOut []plugin.RuleLeftOut
	renamed map[model.RuleID][]model.RuleID
}

func (s settingsRead) of(ctx context.Context, booked projectBooked) (map[project.WaitEntry]model.LockSetting, error) {
	out := map[project.WaitEntry]model.LockSetting{}
	// a caller that says what is left out of its own book keeps it
	if booked.leftOut == nil {
		booked.leftOut = s.leftOut
	}
	for _, tool := range s.tools {
		entries, _, err := completedWith(ctx, s.plugins, s.root, booked, plugin.Tool{Tool: tool, Targets: s.targets[tool]})
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			b, fills := e.Binding, filledOf(booked.book, e)
			for _, id := range e.Rules {
				if slices.ContainsFunc(s.leftOut, func(l plugin.RuleLeftOut) bool { return l.Rule == string(id) && len(l.Folders) == 0 }) {
					continue
				}
				for _, as := range idsOf(s.renamed, id) {
					out[project.WaitEntry{Rule: as, Tool: tool, Target: b.Target, Key: b.Key}] = model.LockSetting{Severity: b.Severity, Value: b.Value, Options: b.Options, Filled: fills}
				}
			}
		}
	}
	return out, nil
}

// releaseReading is a release as one pin reads it, whole: the book it settles,
// what it leaves out and the units it follows.
type releaseReading struct {
	book    model.Book
	leftOut []plugin.RuleLeftOut
	units   []unit
}

// readSettings are the settings of one reading, and the rules it does not
// follow.
type readSettings struct {
	set map[project.WaitEntry]model.LockSetting
	out map[model.RuleID]bool
}

// ofEach are the settings of each reading of one release, and the rules of old
// each does not follow.
func (s settingsRead) ofEach(ctx context.Context, readings []releaseReading, old []model.Rule, pinned map[string]any) ([]readSettings, error) {
	out := make([]readSettings, len(readings))
	for i, r := range readings {
		s.leftOut = r.leftOut
		set, err := s.of(ctx, projectBooked{book: r.book, pinned: pinned, units: r.units})
		if err != nil {
			return nil, err
		}
		out[i] = readSettings{set: set, out: unfollowedIDs(old, followedOld(old, r.leftOut, r.units))}
	}
	return out, nil
}

// waitsTitle heads the rules the plan leaves waiting.
const waitsTitle = "Rules that wait"

// waitSections are the rows of the next lock as the plan says them, none where
// nothing waits.
func waitSections(waits []model.LockWait, say func(string) string) []model.Section {
	if len(waits) == 0 {
		return nil
	}
	out := model.Section{Title: waitsTitle}
	for _, w := range waits {
		out.Lines = append(out.Lines, say(project.WaitLine(w)))
	}
	out.Lines = append(out.Lines, "none of these changes a build result until gragas raise takes it")
	return []model.Section{out}
}
