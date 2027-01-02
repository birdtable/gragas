package coreapi

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// privateRulebooks are the followed rulebooks that say they are private: those
// of got's entries, or, where no release was read, the one book was read from.
// marked is the pin of that read.
func privateRulebooks(got *pinnedRelease, book model.Book, marked bool) []model.PrivateRulebook {
	var out []model.PrivateRulebook
	add := func(id model.RulebookIdentity, marked bool) {
		if id.Private {
			out = append(out, model.PrivateRulebook{Rulebook: id.Name, TextsLeftOut: !marked})
		}
	}
	switch {
	case got == nil:
		add(book.Identity, marked)
	case got.entries != nil:
		for _, e := range got.entries {
			add(e.book().Identity, e.pin.marked)
		}
	default:
		add(got.book().Identity, got.pin.marked)
	}
	return out
}

// textsHeld is whether l's project is not shown some of book's texts: those of
// a private rulebook it is, or is joined of. A join has its first rulebook's
// identity, and the others' beside it.
func textsHeld(l project.Loaded, book model.Book) bool {
	private := book.Identity.Private
	for _, other := range book.Others {
		private = private || other.Private
	}
	return private && !l.Pin.Private
}

// privateName is the name of the first private rulebook of book or its join,
// the join's later ones by name.
func privateName(book model.Book) string {
	if book.Identity.Private {
		return book.Identity.Name
	}
	for _, name := range slices.Sorted(maps.Keys(book.Others)) {
		if book.Others[name].Private {
			return name
		}
	}
	return book.Identity.Name
}

// agentsHeld is whether no agent file is made for l's project: texts are held
// back, and there is no join whose public rulebooks' files are to be written.
// In a join the private rulebooks' tables are cut instead (cutPrivate).
func agentsHeld(l project.Loaded, book model.Book) bool {
	return textsHeld(l, book) && len(book.Others) == 0
}

// byNumberRows says of a join's agent files that the private rules stand in
// them by number, where some do.
func byNumberRows(l project.Loaded, book model.Book, show func(string) string, out model.ProjectCheck) model.ProjectCheck {
	if textsHeld(l, book) && !agentsHeld(l, book) {
		msg := "agent files: a private rulebook is followed and " + l.PinPath + " does not say private, so its rules stand in them by number alone"
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: show(msg)})
	}
	return out
}

// tablesHeld refuses the tables of a rulebook whose texts are held back. A
// table is a file of the rulebook as it stands, so none is read in part.
func tablesHeld(l project.Loaded) error {
	return &apply.NotReadyError{
		Reason: heldSentence(l) + ", so no table of it is read",
		Hint:   `put "private": true in the pin where this project may hold them, or read the rules by number with gragas check --list`, Advice: true,
	}
}

func heldSentence(l project.Loaded) string {
	return "the rulebook " + l.BookName() + " is private and " + l.PinPath + " does not say private"
}

// heldAgentRows says of a project that is shown no texts that its agent files
// are not made, and which written before may hold them.
func heldAgentRows(l project.Loaded, written []model.WrittenFile, show func(string) string, out model.ProjectCheck) model.ProjectCheck {
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: show(heldAgents(l, written))})
	return out
}

// heldAgents says that no agent file of l's project is made, and which written
// before may hold the texts.
func heldAgents(l project.Loaded, written []model.WrittenFile) string {
	msg := "agent files: " + heldSentence(l) + ", so none is made or checked"
	if len(written) > 0 {
		paths := make([]string, len(written))
		for i, w := range written {
			paths[i] = w.Path
		}
		msg += "; these, written before, may hold the texts, so take them out: " + strings.Join(paths, ", ")
	}
	return msg
}

// privateRows is the row that ends the run for the must rules not checked
// because a setting, checker code or a placed file of a private rulebook was left out: none of them was checked.
func privateRows(book model.Book, unchecked map[model.RuleID]bool, waived func(rule string) (string, bool)) []model.NotChecked {
	var ids []string
	for _, r := range book.Rules {
		if _, ok := waived(string(r.ID)); !ok && unchecked[r.ID] && r.Strength == model.Must && r.Status == model.Active {
			ids = append(ids, string(r.ID))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return []model.NotChecked{{Contract: true, Counted: true, Cause: model.CausePrivate,
		Msg: "a private rulebook's setting, checker code or file would carry its text and this project's pin does not say private, so these rules were not checked: " + strings.Join(ids, ", ")}}
}

// notEnforced takes the word enforced from each held rule of unchecked, which
// gragas does not hold here, and answers the line that names them; no line
// where there is none.
func notEnforced(held []model.Held, unchecked map[model.RuleID]bool) []string {
	var ids []string
	for i, h := range held {
		if unchecked[h.Rule] && h.Standing == model.StandingEnforced {
			held[i].Standing, ids = model.StandingPlanned, append(ids, string(h.Rule))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return []string{"a private rulebook's setting, checker code or file was left out, so these rules are not counted as enforced: " + strings.Join(ids, ", ")}
}

// heldTool is whether a config of tool holds a setting of a rule whose texts are
// held back.
func heldTool(book model.Book, tool string) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return r.Held && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return b.Tool == tool })
	})
}

// toolSaid is what a row says of a failure of tool: lead, and then said, which may
// be the tool's output and quote its config. Where the config holds a setting of a
// rule whose texts are held back, said is left out.
func toolSaid(book model.Book, tool, lead, said string) string {
	if heldTool(book, tool) {
		return lead + "its output is not shown, since the config holds a private rulebook's setting"
	}
	return lead + said
}

// faultsHeld is why the cases of jobs were not run, as a project is told it: a
// fault may quote the example it ran, which is a text of a held rule.
func faultsHeld(faults verifyFaults, rules []model.Rule, jobs []proof.Job) verifyFaults {
	const said = "the tool failed; its output is not shown, since it may quote a private rulebook's example"
	held := map[model.RuleID]bool{}
	for _, r := range rules {
		held[r.ID] = r.Held
	}
	for _, j := range jobs {
		for _, c := range j.Cases {
			if !held[c.Rule] {
				continue
			}
			if at := proof.BindingText(c.Binding.Ref(c.Rule)); faults.byBinding[at] != "" {
				faults.byBinding[at] = said
			}
			if of := askKey(j.Tool, c.Binding.Target); faults.byTool[of] != "" {
				faults.byTool[of] = said
			}
		}
	}
	return faults
}
