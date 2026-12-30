package coreapi

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The reasons a required rule can't fail a project that the four counts do not
// give of their own.
const (
	whyNoPlugin  = "no plugin reads its tool"
	whyNotProven = "nothing proves its check"
)

// provenBy is what the pinned rulebook's proofs say of each binding, read as
// status reads them; nil where its grid cannot be read, which leaves the
// record without its required rules.
func provenBy(p port.Ports, l project.Loaded, got *pinnedRelease, rep BookReport, contracts port.Schema) model.Grid {
	grid, _, err := projectGrid(p, l, got, rep.Dir, contracts)
	if err != nil {
		return nil
	}
	return proof.Truths(rep.Book, grid.Cells)
}

// requiredHolds counts each active must rule of the book that applies, by
// HoldOf's word for it: a rule HoldOf holds can fail the project only where a
// binding that holds it is proven, which standing takes of an effective one.
// It is nil where the proofs could not be read.
func requiredHolds(from holdsFrom, applies func(model.Rule) bool) *model.RequiredHolds {
	if from.proven == nil {
		return nil
	}
	out := &model.RequiredHolds{ReaderBy: &model.ReaderSplit{}}
	notHeld := notHeldIn(from)
	for _, r := range from.book.Rules {
		if r.Strength != model.Must || r.Status != model.Active || !applies(r) {
			continue
		}
		config := func(b model.Binding) string {
			why := notHeld(r.ID, b)
			if why == whyUncompared && from.noPlugin != nil && from.noPlugin(b.Tool) {
				return whyNoPlugin
			}
			return why
		}
		word, why := project.HoldOf(r, config)
		if !byTool(provenWord(from, r, config)) {
			// check is red for each binding not held, whatever the others are
			switch first := firstNotHeld(r, config); {
			case first != "":
				word, why = project.HoldOpen, first
			case byTool(word):
				word, why = project.HoldOpen, whyNotProven
			}
		}
		countRequired(out, word, why)
		switch {
		case word != project.HoldReader:
		case project.NoTool(r) != "":
			out.ReaderBy.NoTool++
		default:
			out.ReaderBy.NoCheckYet++
		}
	}
	return out
}

// firstNotHeld is why the first of r's tool bindings that is not held now is
// not, "" where each is held, waived or not compared.
func firstNotHeld(r model.Rule, config func(model.Binding) string) string {
	for _, b := range r.Bindings {
		if b.Rung >= model.MaxRung || b.Severity == model.SeverityOff {
			continue
		}
		if why := config(b); notHeldNow(why) {
			return why
		}
	}
	return ""
}

// notHeldNow says whether why is of a binding check is red for: an entry that
// was judged and does not hold, or a recorded run or own check that is
// missing. A waived one is not.
func notHeldNow(why string) bool {
	if strings.HasPrefix(why, audit.WhyWaived) {
		return false
	}
	return knownNotHeld(why) || why == audit.WhyNotHeld || why == whyNoRunShows || why == whyNoCheckHere
}

// byTool says whether word is of a rule a tool holds.
func byTool(word project.Hold) bool { return word == project.HoldHeld || word == project.HoldHalf }

// provenWord is HoldOf's word for r over its proven bindings alone: what a rule
// held without it lacks is the proof of the binding that holds it. A check gragas
// computes itself has no pair to run and is proven by gragas's own tests.
func provenWord(from holdsFrom, r model.Rule, config func(model.Binding) string) project.Hold {
	word, _ := project.HoldOf(r, func(b model.Binding) string {
		if held := config(b); held != "" || proof.Computed(b) || from.proven[b.Ref(r.ID)] == model.TruthPass {
			return held
		}
		return whyNotProven
	})
	return word
}

// countRequired adds one rule of word and why to out.
func countRequired(out *model.RequiredHolds, word project.Hold, why string) {
	switch {
	case byTool(word):
		out.CanFail++
	case word == project.HoldReader:
		out.Reader++
	case why == project.OpenUnbound || why == whyNoTool:
		out.NoCheck++
	case why == project.OpenWarns:
		out.OnlyWarns++
	case why == whyNoPlugin:
		out.NoPlugin++
	case why == whyNotProven:
		out.NotProven++
	case notHeldNow(why):
		out.NotHeld++
	case strings.HasPrefix(why, audit.WhyWaived):
		out.Waived++
	default:
		out.NotCompared++
	}
}
