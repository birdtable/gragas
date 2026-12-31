package proof

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// Classify is the one classifier of the proof grid (S13, S32): what is wrong
// with the proof of each binding of the book below rung 6, in the four kinds
// of model.ProofKinds, ordered by kind and then by rule and binding. check in
// a rulebook lists them, and prove judges its own grid with the same call.
//
//   - Failing: a cell of the binding that failed, one finding a version.
//   - Not run: a failed cell, of a tool whose plugin writes a preset, of a rule
//     no tool config holds (proposed or retired, with no active or trial rule
//     binding the same tool and key), a cell not run with its reason (no pair aside), a cell whose
//     rung is not the binding's, a version of the tested set with no cell, and
//     a tested set that names no version of the binding's tool, and a binding
//     that gragas computes. These are the not runs Truths reads, each with what
//     made it.
//   - No pair: a binding that names no pair or no pair path, or a cell not run
//     for no pair; one finding a binding, never counted again as not run. A
//     binding that gragas computes is asked for none.
//   - Below governance: a cell that ran (pass or fail) of a binding that names
//     checker code, whose reached level is below the governance's
//     checker_proof. An empty reached level is below any requirement, never
//     taken as isolated (fail closed).
//
// A book whose tested set names no tool, and with no cell, has no proof findings, no pair
// included: nothing was run and nothing was asked of it, and its standing
// says unproven. No pair counts only for a tool that has a cell in the grid or
// that the tested set names: a tool nobody has proven yet is asked for none.
// In a book with either, a binding with
// a pair, no cell and no tool named is not a finding either. A rung-6
// binding runs no tool and has nothing to prove. Each finding's entity is the
// rule (rule:<id>); its file and line are the caller's to fill.
func Classify(say Say, book model.Book, cells []model.Cell) []model.GateFinding {
	return ClassifyAged(say, book, cells, nil, nil, nil)
}

// ClassifyAged is Classify where the cells of stale were proven on inputs that
// are not today's: each is one not run, whatever its result says, so neither
// an old pass nor an old fail is read as the book's. noPreset are the tools
// whose plugin writes no preset: a binding of one that NeedsConfig is not run,
// whatever cell it has, for NoConfigSays. noFile are the bindings, by
// BindingText, that name a checker with no file: what leaves one not run is
// said as that, in place of naming a prove, which refuses it.
func ClassifyAged(say Say, book model.Book, cells []model.Cell, stale map[model.CellKey]bool, noFile, noPreset map[string]bool) []model.GateFinding {
	if len(cells) == 0 && !book.Identity.Tested.NamesTools() {
		return nil
	}
	byText := index(cells)
	asked := askedTools(book, byText)
	var out []model.GateFinding
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			switch {
			case b.Rung >= model.MaxRung, b.Taken:
			case noPreset[b.Tool] && NeedsConfig(b):
				held := finder{rule: r.ID, b: b, say: say}
				held.add(model.GateProofNotRun, NoConfigSays(say, b.Tool), "bind the entry with no value, options or severity off, or use a plugin of "+clip(say, b.Tool)+" that writes a preset")
				out = append(out, held.out...)
			default:
				out = append(out, ofBinding(book, byText, stale, toolIs{asked: asked[b.Tool], bare: noPreset[b.Tool]}, r, finder{rule: r.ID, b: b, say: say, noFile: noFile[BindingText(b.Ref(r.ID))]})...)
			}
		}
	}
	kinds := model.ProofKinds()
	slices.SortStableFunc(out, func(a, b model.GateFinding) int {
		return slices.Index(kinds, a.Kind) - slices.Index(kinds, b.Kind)
	})
	return out
}

// askedTools is the tools whose bindings are asked for a pair: those the
// tested set names, and those with a cell of one of their bindings.
func askedTools(book model.Book, byText map[string][]model.Cell) map[string]bool {
	out := map[string]bool{}
	if set := book.Identity.Tested; set != nil {
		for _, v := range set.Tools {
			out[v.Name] = true
		}
	}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if !b.Taken && len(byText[BindingText(b.Ref(r.ID))]) > 0 {
				out[b.Tool] = true
			}
		}
	}
	return out
}

// configHolds is whether a tool config holds the entry of b: an active or a trial rule
// binds the same tool and key.
func configHolds(book model.Book, b model.Binding) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return (r.Status == model.Active || r.Status == model.Trial) &&
			slices.ContainsFunc(r.Bindings, func(o model.Binding) bool { return o.Tool == b.Tool && o.Key == b.Key })
	})
}

// toolIs is what a binding's findings turn on in its tool: whether its
// bindings are asked for a pair, and whether its plugin writes no preset, so
// that a proof of it runs no tool config and fails of any rule alike.
type toolIs struct{ asked, bare bool }

// ofBinding is the findings of the binding b of the rule r.
func ofBinding(book model.Book, byText map[string][]model.Cell, stale map[model.CellKey]bool, tool toolIs, r model.Rule, f finder) []model.GateFinding {
	b := f.b
	got, _ := behind(book, byText, r, b)
	noPair := b.Pair == 0 || b.PairPath == ""
	need := book.Identity.Governance.CheckerProof
	for _, c := range got.Cells {
		at := clip(f.say, b.Tool) + " " + clip(f.say, c.ToolVersion)
		switch {
		case c.Rung != int(b.Rung):
			f.add(model.GateProofNotRun, fmt.Sprintf("its cell under %s states rung %d, and the binding is rung %d", at, c.Rung, b.Rung),
				"prove the binding again, so its cell is of its own rung")
		case stale[c.Key()]:
			f.add(model.GateProofNotRun, "its proof under "+at+" is older than what it was proven on", "gragas prove --apply")
		case c.Result == model.TruthFail && !tool.bare && !configHolds(book, b) && r.Status == model.Proposed:
			f.add(model.GateProofNotRun, "not proven: the rule is proposed, so no tool config holds it",
				"make the rule trial or active, then gragas prove --apply")
		case c.Result == model.TruthFail && !tool.bare && !configHolds(book, b) && r.Status == model.Retired:
			f.add(model.GateProofNotRun, "not proven: the rule is retired, so no tool config holds it",
				"take the binding out of the rule")
		case c.Result == model.TruthFail:
			f.add(model.GateProofFailing, "it failed under "+at+": the tool did not catch the bad example, or caught the good one",
				"mend the binding or the rule's pair until the bad example is caught and the good one passes, then prove it again")
		case c.Result == model.TruthNotRun && c.Reason == model.ReasonNoPair:
			noPair = true
		case c.Result == model.TruthNotRun:
			f.add(model.GateProofNotRun, fmt.Sprintf("it was not run under %s: %s", at, c.Reason), notRunFix(c.Reason))
		}
		ran := !stale[c.Key()] && c.Rung == int(b.Rung) && (c.Result == model.TruthPass || c.Result == model.TruthFail)
		if ran && b.Checker != "" && need != "" && !Meets(c.Reached, need) {
			f.add(model.GateProofBelow, fmt.Sprintf("its checker code %s was proven under %s at %s, and the governance requires %s", clip(f.say, b.Checker), at, levelSaid(f.say, c.Reached), need),
				"prove it again where the "+string(need)+" level can be reached")
		}
	}
	for _, v := range got.Missing {
		f.add(model.GateProofNotRun, "it has no cell under "+clip(f.say, b.Tool)+" "+clip(f.say, v)+", a version of the tested set",
			"prove the binding under "+clip(f.say, b.Tool)+" "+clip(f.say, v))
	}
	if got.OutsideTested {
		f.add(model.GateProofNotRun, "the tested set names no version of "+clip(f.say, b.Tool)+", so nothing it was proven on is tested",
			"add the versions of "+clip(f.say, b.Tool)+" the rulebook is tested on to the tested set, then prove the binding")
	}
	if got.Computed {
		f.add(model.GateProofNotRun, "computed by gragas, no pair is run", "leave it: no example pair proves what gragas computes")
	}
	if noPair && tool.asked && !Computed(b) {
		f.add(model.GateProofNoPair, "it has no example pair to be proven on",
			"add a pair under "+PairsDir+"/"+clip(f.say, string(r.ID))+"/<n>/ and name it, with its pair_path, in the binding")
	}
	return f.out
}

// finder gathers the findings of one binding, each naming the rule and the
// binding.
type finder struct {
	rule model.RuleID
	b    model.Binding
	say  Say
	out  []model.GateFinding
	// noFile is that the binding names a checker with no file, and saidNoFile
	// that a finding has said so.
	noFile, saidNoFile bool
}

// add is one finding of kind k: what, said of the binding, and its fix. A
// prove refuses a checker with no file, so whatever leaves a binding of one
// not run is said as that, once, and no prove is named.
func (f *finder) add(k model.GateKind, what, fix string) {
	if f.noFile && k == model.GateProofNotRun {
		if f.saidNoFile {
			return
		}
		f.saidNoFile = true
		name := clip(f.say, model.ShownApart(f.b.Checker))
		what = fmt.Sprintf("its checker %s has no file in %s/%s/ at the repository's root, so no proof of it stands", name, model.CheckersDir, name)
		fix = "put its files there, or take the checker out of the rulebook"
	}
	msg := fmt.Sprintf("%s: the binding of %s to %s: %s", clip(f.say, string(f.rule)), clip(f.say, f.b.Tool), clip(f.say, f.b.Key), what)
	f.out = append(f.out, model.GateFinding{Kind: k, Entity: "rule:" + string(f.rule), Msg: msg, Fix: fix})
}

// notRunFix is the fix of a cell not run for why.
func notRunFix(why model.Reason) string {
	switch why {
	case model.ReasonToolMissing:
		return "install the tool at that version where the proof runs, then prove the binding again"
	case model.ReasonSandboxMissing:
		return "prove it again on a machine that gives the sandbox"
	case model.ReasonLimitHit:
		return "make the binding's run fit its limits, or raise them, then prove it again"
	case model.ReasonToolFailed:
		return "mend what prove says of it, then prove the binding again"
	case model.ReasonNoPair:
		return "add an example pair to the binding, then prove it again"
	}
	return "prove the binding again"
}

// Meets is whether a cell that reached the level got meets the level need:
// sandboxed meets both, isolated meets isolated, and an empty or unknown
// level meets none. No requirement (need "") is met by any cell, and a
// requirement that is none of the levels by none.
func Meets(got, need model.ProofLevel) bool {
	if need == "" {
		return true
	}
	levels := model.ProofLevels()
	have, want := slices.Index(levels, got), slices.Index(levels, need)
	return have >= 0 && want >= 0 && have >= want
}

// levelSaid is the level a cell reached, as a person reads it.
func levelSaid(say Say, l model.ProofLevel) string {
	if l == "" {
		return "no recorded level"
	}
	return "the " + clip(say, string(l)) + " level"
}
