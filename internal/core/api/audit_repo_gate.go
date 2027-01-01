package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// The three repository checks as the project check lists them:
// each finding a model.GateFinding of its kind, and each check not made a
// model.NotChecked row, which halts the run only when a whole check whose
// rules bind could not be made for a cause the project can cure.

// repoRow is a check not made: whether it halts the run (a whole check whose
// rules bind could not be made, for a cause the project can cure), the cause,
// and how many of its rules bind.
type repoRow struct {
	audit.NotChecked
	halts    bool
	cause    model.GateCause
	bindings int
	counted  bool
	// must are the must rules a row that halts names as not judged
	must []model.RuleID
}

// row says a check, or a part of one, was not made, and leaves the ending as
// it is: no rule binds it, or the project chose so (no list, an empty list).
func (r *repoRun) row(key, why string) {
	r.leftOpen(key)
	r.Rows = append(r.Rows, repoRow{NotChecked: audit.Unjudged(key, why)})
}

// part says a part of a check was not made: the rest was judged, and the
// ending is as it is.
func (r *repoRun) part(key, why string) {
	n := audit.Unjudged(key, why)
	n.Partial = true
	r.Rows = append(r.Rows, repoRow{NotChecked: n})
}

// unread says a file of a check was not judged: a gap where a must rule binds
// the check, and a part of it otherwise, which ends nothing.
func (r *repoRun) unread(key string, cause model.GateCause, why string) {
	if slices.Contains(r.must, key) {
		r.gap(key, cause, why)
		return
	}
	r.part(key, why)
}

// namesUnread is unread for the names check, which judges nothing where the
// project has no list or an empty one: there the file is a part of it.
func (r *repoRun) namesUnread(a RepoAudit, cause model.GateCause, why string) {
	if a.Names == nil || a.Names.Len() == 0 {
		r.part(audit.KeyNames, why)
		return
	}
	r.unread(audit.KeyNames, cause, why)
}

// unreadTracked says how many tracked files were not read. A file deleted and
// not yet staged holds no name, so those alone end nothing.
func (r *repoRun) unreadTracked(a RepoAudit, unread, deleted int) {
	if unread == 0 {
		return
	}
	why := fmt.Sprint(unread) + " tracked files could not be read from the work tree and were not read for names"
	if unread == deleted {
		r.part(audit.KeyNames, why)
		return
	}
	r.namesUnread(a, model.CauseFile, why)
}

// unfolded takes the rows of the tracked-files check for a path that was not
// compared for a twin that differs only by case (a name of it no system can
// hold). Each is a part of the check, as a file too large to read
// is a part of the names check: the links and every other path were judged, so
// it has no cause of model.GateCauses and leaves the ending as it is. It goes
// with the run's other rows, so masked reads it: the row holds a tracked path
// and the port's reason, and either may hold a name of the list.
func (r *repoRun) unfolded(rows []audit.NotChecked) {
	for _, n := range rows {
		if audit.NotMadeAtAll(n) {
			key := strings.TrimPrefix(n.Tool, audit.Program+" ")
			must := slices.Contains(r.must, key)
			if must && !audit.NobodyEnds(n) {
				r.cannot(key, notMadeCause(n), n.Why)
				continue
			}
			r.leftOpen(key)
			n.Partial = true
			r.Rows = append(r.Rows, repoRow{NotChecked: n, counted: must})
			continue
		}
		n.Partial = true
		r.Rows = append(r.Rows, repoRow{NotChecked: n})
	}
}

// notMadeCause is why a whole check of unfolded was not made.
func notMadeCause(n audit.NotChecked) model.GateCause {
	if audit.NoCheckFolders(n) {
		return model.CauseFolders
	}
	return model.CauseFile
}

// gap says a file of a check was not judged and may hold what the check looks
// for: the rest was judged, and the run ends not ready where a rule binds the
// check.
func (r *repoRun) gap(key string, cause model.GateCause, why string) {
	r.cannot(key, cause, why)
	r.Rows[len(r.Rows)-1].Partial = true
}

// cannot says a whole check could not be made for a cause the project can
// cure. When a rule binds the check the row halts the run: it ends not ready,
// since a check not made is no pass, and the row carries cause for the caller
// that says what cures it. With none bound it is a row, but while the
// counts read the ignore comments: a new one there may end the check.
func (r *repoRun) cannot(key string, cause model.GateCause, why string) {
	r.leftOpen(key)
	n := bound(r.rules, key)
	if key == audit.KeyLayout {
		n = r.sets
	}
	// a row halts by its bindings, so the comments count as one
	if key == audit.KeyCounts && r.lines {
		n = max(n, 1)
	}
	r.Rows = append(r.Rows, repoRow{NotChecked: audit.Unjudged(key, why), halts: n > 0, cause: cause, bindings: n, must: r.mustOf(key)})
}

// bound is how many rules bind a check: one key for names, two each for the
// tracked files (link, fold) and the counts (debt, directive).
func bound(rules audit.RepoRules, check string) int {
	n := 0
	for _, k := range checkKeys(check) {
		if rules.Has(k) {
			n++
		}
	}
	return n
}

// checkKeys are the keys a check judges under.
func checkKeys(check string) []string {
	switch check {
	case audit.KeyTracked:
		return []string{audit.KeyLink, audit.KeyFold}
	case audit.KeyCounts:
		return []string{audit.KeyDebt, audit.KeyDirective}
	}
	return []string{check}
}

// mustOf are the must rules that bind a check, each once.
func (r *repoRun) mustOf(check string) []model.RuleID {
	var out []model.RuleID
	for _, k := range checkKeys(check) {
		out = addNew(out, r.mustRules[k])
	}
	return out
}

// masked is what the run found in both shapes, each path, message and reason
// with the names of the list hidden.
func (r repoRun) masked(l NameList) RepoFindings {
	out := RepoFindings{Open: openKeys(r.open)}
	for _, s := range r.judged {
		s.Rule, s.In = setShown(l, s.Rule), setShown(l, s.In)
		out.FileSets = append(out.FileSets, s)
	}
	for _, f := range r.Findings {
		f.File, f.Missing = maskName(l, f.File), maskName(l, f.Missing)
		c := ConfigFinding(f)
		out.Findings = append(out.Findings, c)
		g := model.GateFinding{Kind: repoKind(f.Key), Entity: c.where(),
			Msg: c.Rule + " (" + c.Tool + " " + c.Key + "): " + c.Missing, Fix: repoFix(f.Key)}
		if strings.HasPrefix(f.Missing, audit.NoBaseSays) {
			g.Fix = "fetch the history, or set base-ref to a ref this clone has"
		}
		if r.tracked[f.File] {
			g.File, g.Line = f.File, f.Line
		}
		out.Gate = append(out.Gate, g)
	}
	slices.SortStableFunc(out.Gate, func(x, y model.GateFinding) int {
		return slices.Index(model.ProjectKinds(), x.Kind) - slices.Index(model.ProjectKinds(), y.Kind)
	})
	for _, n := range r.Rows {
		said := maskName(l, n.Why+notJudgedIDs("", n.must))
		n.Why = maskName(l, n.Why)
		out.NotChecked = append(out.NotChecked, ConfigNotChecked(n.NotChecked))
		if n.halts {
			out.Unjudged = append(out.Unjudged, model.NotChecked{Tool: n.Tool, Bindings: n.bindings, Cause: n.cause, Msg: said})
		} else {
			out.Unjudged = append(out.Unjudged, model.NotChecked{Msg: n.String(), Counted: n.counted})
		}
	}
	return out
}

// repoKind is the kind of the project check a finding of key is listed under.
func repoKind(key string) model.GateKind {
	switch key {
	case audit.KeyNames:
		return model.GateNames
	case audit.KeyLink, audit.KeyFold, audit.KeyLayout:
		return model.GateTrackedFiles
	case audit.KeyNodeMajor, audit.KeyRace, audit.KeyScripts,
		audit.KeyCached, audit.KeySelected, audit.KeyGolden, audit.KeyOwnScripts:
		return model.GateToolConfig
	}
	return model.GateCounts
}

// repoFix is the line that mends a finding of key.
func repoFix(key string) string {
	switch key {
	case audit.KeyNames:
		return "take the name out, and out of the commit that holds it before the branch is pushed"
	case audit.KeyLink:
		return "track the file the link points at in its place"
	case audit.KeyFold:
		return "rename the paths so that no two differ only by case"
	case audit.KeyCached:
		return "run the tests with -count=1, or the runner's own flag that takes no cached answer"
	case audit.KeySelected:
		return "run all the tests from the same gate, or drop the filter"
	case audit.KeyGolden:
		return "take the update flag or variable out of the gate, and write golden files by hand"
	case audit.KeyOwnScripts:
		return "lint and test the project's scripts from the push hook"
	case audit.KeyScripts:
		return "call the script from a hook, a tier or a workflow, delete it, or give it a row in uncalled of .gragas/checks.json"
	case audit.KeyRace:
		return "run the tests with -race in the task full or release"
	case audit.KeyNodeMajor:
		return "name one Node major in each, or record an exemption for the folder meant to differ"
	case audit.KeyLayout:
		return "add what the set asks for, or take out what it does not allow"
	}
	return "take the new line out, or take out an old one of its kind"
}

// AddTo is p with the findings and rows of the three checks after its own:
// they are the last kinds of model.ProjectKinds, so p's order holds. A row of
// p's own that ends the run and has no cause is a tool that could not be asked,
// the one cause the tool configs and the tier contract have, and is given it
// here, so that no row that ends the run is without its cause.
func (r RepoFindings) AddTo(p model.ProjectCheck) model.ProjectCheck {
	p.Findings = append(slices.Clone(p.Findings), r.Gate...)
	p.NotChecked = slices.Clone(p.NotChecked)
	for i, n := range p.NotChecked {
		if n.Tool != "" && n.Cause == "" {
			p.NotChecked[i].Cause = model.CauseTool
		}
	}
	p.NotChecked = append(p.NotChecked, r.Unjudged...)
	p.FileSets = r.FileSets
	return p
}

// cannotAll says none of the three checks could be made, and why.
func (r *repoRun) cannotAll(cause model.GateCause, why string) {
	keys := r.wholeChecks()
	if r.sets > 0 {
		keys = append(keys, audit.KeyLayout)
	}
	for _, k := range keys {
		r.cannot(k, cause, why)
	}
}

// leftOpen notes that the check of key was not made in this run.
func (r *repoRun) leftOpen(key string) { r.open = append(r.open, key) }

// openKeys are the preset's keys of the checks named, sorted: one check of the
// tracked files and one of the counts judge two keys each.
func openKeys(checks []string) []string {
	var out []string
	for _, c := range checks {
		out = append(out, checkKeys(c)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
