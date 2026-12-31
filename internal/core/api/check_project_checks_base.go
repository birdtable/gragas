package coreapi

import (
	"context"
	"path"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// The project's own checks against the ones the merge base declared.

// checksBaseChecks adds to out each rule the project's own check holds here
// that the project's checks file gave more checks at the merge base than it
// gives now. A check written
// otherwise is no finding: the entry's own verdict judges what it names. An
// entry of a rule that a tool or a set of the rulebook's holds had no effect,
// and is none either. One of a rule the project's own file set now holds, or
// of a rule not in play here, is a not-checked line. A base file that is there
// and cannot be compared is always a not-checked line.
func checksBaseChecks(ctx context.Context, l project.Loaded, rules baseRules, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	if ask.Files.Checks == "" {
		return out
	}
	file := path.Join(l.Folder, ask.Files.Checks)
	show := func(s string) string { return setShown(rules.list, s) }
	unjudged := func(why string, there bool) {
		if there || l.Records.Checks != nil {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a check of the project's was taken out since the merge base was not checked: " + maskName(rules.list, why)})
		}
	}
	data, why, there, linked := fileAtBase(ctx, l, file, ask)
	switch {
	case linked != "":
		out.Findings = append(out.Findings, gateFinding(model.GateProjectCheckMissing, "project checks", file, 0,
			show(linked)+" is a symbolic link at the merge base, so no check was compared",
			"put the file itself there on the base branch, with no link on its path"))
		return out
	case why != "":
		unjudged(why, there)
		return out
	case data == nil:
		return out
	}
	base, err := project.ParseHeldChecks(file+" at the merge base", data)
	if err != nil {
		unjudged(refusedAtBase(rules.list, err), true)
		return out
	}
	base.Checks = project.RenamedChecks(base.Checks, idsAtBase(pairsAtBase(ctx, l, ask, rules.files), project.CurrentIDs(rules.book.Rules), nil))
	var now []model.HeldCheck
	if l.Records.Checks != nil {
		now = l.Records.Checks.Checks
	}
	out = recordedBaseChecks(l, base.Checks, now, rules, ask, out)
	seen := map[string]bool{}
	for _, was := range base.Checks {
		of := func(c model.HeldCheck) bool { return c.Rule == was.Rule }
		had, has := countIf(base.Checks, of), countIf(now, of)
		if seen[was.Rule] || has >= had {
			continue
		}
		seen[was.Rule] = true
		switch s := rules.seat(was.Rule); {
		case s.Gone != "" || s.Outside:
			out.NotChecked = append(out.NotChecked, wentOut("a check of the project's", show(was.Rule), "taken out"))
			continue
		case s.ByTool:
			// held by the project's own file set alone, which may hold nothing
			if !rules.bare(was.Rule).ByTool {
				out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "a check of the project's for " + show(was.Rule) + " was taken out since the merge base; its file set is to hold it now"})
			}
			continue
		}
		out.Findings = append(out.Findings, ruleFinding(was.Rule, gateFinding(model.GateProjectCheckMissing, show(was.Rule), file, 0,
			show(was.Rule)+" had "+strconv.Itoa(had)+" of the project's own checks at the merge base and has "+strconv.Itoa(has),
			"write the check back in "+file+withoutTheRun(base.Checks, was.Rule, ask.Files.Checks))))
	}
	return out
}

func countIf(all []model.HeldCheck, of func(model.HeldCheck) bool) int {
	n := 0
	for _, c := range all {
		if of(c) {
			n++
		}
	}
	return n
}
