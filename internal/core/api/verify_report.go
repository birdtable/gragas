package coreapi

// What a verify says of each rule, from the cells its run came to.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// verifyByReader is why a binding a reader judges is not checked.
const verifyByReader = "a reader judges it, not a tool"

// verifyAnswers is the answer for each rule that has a binding, in the order of
// rules. A rule holds only when every binding of it has a cell that passed: one
// failed cell makes it not hold, and else any binding with no passing cell
// leaves it not checked, so what was not run never counts as holding. not is
// why something was not checked, without unplaced, which jobs say.
func verifyAnswers(rules []model.Rule, jobs []proof.Job, not verifyReasons, cells []model.Cell) []model.VerifyRule {
	files := map[string][]string{}
	for _, j := range jobs {
		var paths []string
		for _, f := range j.Config {
			paths = append(paths, f.Path)
		}
		files[j.Tool] = paths
	}
	not.unplaced = verifyNoTrees(jobs)
	byBinding := map[string][]model.Cell{}
	for _, c := range cells {
		byBinding[c.Binding] = append(byBinding[c.Binding], c)
	}
	out := []model.VerifyRule{}
	for _, r := range rules {
		if len(r.Bindings) > 0 {
			out = append(out, verifyOne(r, files, not, byBinding))
		}
	}
	return out
}

// verifyNoTrees is, by the text of its binding, why a pair of folders is not
// run: the plugin of its tool takes none.
func verifyNoTrees(jobs []proof.Job) map[string]string {
	out := map[string]string{}
	for _, j := range jobs {
		for _, c := range j.Cases {
			if !j.Trees && proof.Places(c) && c.Pair.Tree() {
				out[proof.BindingText(c.Binding.Ref(c.Rule))] = fmt.Sprintf("the plugin of %s %s, so the pair is not run", j.Tool, proof.ErrNoTrees)
			}
		}
	}
	return out
}

// verifyReasons is why something was not checked: by a tool's name, that it is
// not ready or that packages have their own config of it; by a binding's text,
// that the plugin does not take its pair or that it has no whole pair; and why a
// run of it was not counted.
type verifyReasons struct {
	notReady, apart, unplaced, noPair map[string]string
	faults                            verifyFaults
}

// verifyOne is verifyAnswers for one rule: files is the config files each tool
// was given, and byBinding the cells by the text of their binding.
func verifyOne(r model.Rule, files map[string][]string, not verifyReasons, byBinding map[string][]model.Cell) model.VerifyRule {
	a := model.VerifyRule{Rule: r.ID, Answer: model.VerifyHolds}
	why := ""
	for _, b := range r.Bindings {
		got := byBinding[proof.BindingText(b.Ref(r.ID))]
		if slices.ContainsFunc(got, func(c model.Cell) bool { return c.Result == model.TruthFail }) {
			a.Breaks = append(a.Breaks, model.VerifyBreak{Tool: b.Tool, Files: files[b.Tool], Setting: b.Key})
		}
		unchecked, unrun := verifyUnchecked(b.Tool, not.notReady[b.Tool], not.faults.of(b.Tool, b.Target, proof.BindingText(b.Ref(r.ID))), got)
		if why := not.unplaced[proof.BindingText(b.Ref(r.ID))]; why != "" && unrun {
			unchecked = why
		}
		// its tool is fine, so this is no run that was missed
		ran := func(c model.Cell) bool { return c.Reason != model.ReasonNoPair }
		if why := not.noPair[proof.BindingText(b.Ref(r.ID))]; why != "" && !slices.ContainsFunc(got, ran) && not.notReady[b.Tool] == "" {
			unchecked, unrun = why, false
		}
		if unchecked == "" && not.apart[b.Tool] != "" {
			unchecked, unrun = "not run with the own "+b.Tool+" config of "+not.apart[b.Tool], true
		}
		if b.Rung == model.MaxRung {
			unchecked, unrun = verifyByReader, false
		}
		if why == "" {
			why = unchecked
		}
		a.Unrun = a.Unrun || unrun
	}
	switch {
	case len(a.Breaks) > 0:
		a.Answer = model.VerifyNotHolding
	case why != "":
		a.Answer, a.Why = model.VerifyNotChecked, why
	}
	return a
}

// verifyUnchecked is why the cells of a binding of tool do not show it was
// checked, empty where each of them passed or failed, and whether a tool was to
// judge it and did not. notReady is why the tool has no job, and fault why a
// run of it was not counted.
func verifyUnchecked(tool, notReady, fault string, cells []model.Cell) (string, bool) {
	switch {
	case len(cells) == 0 && tool == proof.Program:
		return verifyOwnJudging, false
	case len(cells) == 0 && notReady != "":
		return tool + " is not ready: " + notReady, true
	case len(cells) == 0:
		return "no example of it was run with " + tool, true
	}
	for _, c := range cells {
		switch c.Result {
		case model.TruthPass, model.TruthFail:
		case model.TruthReviewed:
			return verifyByReader, false
		default:
			why := tool + " was not run: " + string(c.Reason)
			if c.Reason == model.ReasonToolFailed && fault != "" {
				why += ": " + fault
			}
			return why, true
		}
	}
	return "", false
}
