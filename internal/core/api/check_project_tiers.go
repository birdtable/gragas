package coreapi

import (
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// tierInput is what the tier contract is judged from.
type tierInput struct {
	// rules are the release's, whose former numbers a row may name
	rules   []model.Rule
	repo    fs.FS
	ask     ProjectAsk
	words   project.Words
	sources []audit.Source
	date    string
	names   *format.Names
	// atBase is the workflows of the merge base, nil where none is asked for.
	atBase func() flowsAt
	// tracked is what git's index holds, nil where no hook's mode is asked for
	tracked func() audit.TrackedFiles
}

// tierJudged is what became of the tier contract.
type tierJudged struct {
	result    audit.Result
	race      audit.RaceRead
	tasksRead bool
	// unjudged is why the contract was not judged, "" where it was
	unjudged string
	// rows say why, where no other row does
	rows []model.NotChecked
}

// judge judges the tier contract, where it can be judged.
func (in tierInput) judge() tierJudged {
	refused := in.ask.Tiers.Refused
	switch {
	case refused != "":
		return tierJudged{unjudged: refused, rows: []model.NotChecked{{Msg: "the tier contract was not checked: " + refused}}}
	case in.words.Missing() != "":
		return tierJudged{unjudged: in.words.Missing()}
	case in.ask.Tiers.Count() == 0:
		const why = "no tier table is held"
		return tierJudged{unjudged: why, rows: []model.NotChecked{{Msg: "the tier contract was not checked: " + why}}}
	}
	read := audit.TierInput{
		Repo: in.repo, Sources: in.sources, Tiers: in.ask.Tiers.table, SystemsFile: SystemsFile,
		Systems: declaredSystems(in.repo), Exempt: underFormer(liveRowsAt(in.repo, in.date), in.rules), CI: ciRuns(in.words, in.repo, in.names, in.atBase),
		PushHook: pushHook(in.repo, in.names), Say: sayBy(in.names),
	}
	if in.tracked != nil {
		read.IndexMode = func(file string) (string, string) { return in.tracked().Mode(file) }
	}
	result := audit.CheckTiers(read)
	return tierJudged{result: result, race: audit.ReadRace(read), tasksRead: true}
}

// addTo is out with the findings, exceptions and rows of the contract, and a
// row for each rule of bs that it leaves held by nothing. A tool left unjudged
// by the contract sets t.unjudged. holds is whether the contract was judged and
// holds a rule. A finding of a rule whose part is not in parts, the pin's, is
// none: one row names those parts instead.
func (t *tierJudged) addTo(out model.ProjectCheck, repo fs.FS, ask ProjectAsk, bs []audit.Binding, parts []string) (judged model.ProjectCheck, holds func(string) bool) {
	var unfollowed []string
	for _, f := range t.result.Findings {
		if part, _, _ := strings.Cut(f.Rule, "."); !slices.Contains(parts, part) {
			unfollowed = append(unfollowed, part)
			continue
		}
		cf := ConfigFinding(f)
		mend, paste := ask.Tiers.table.Paste(f.Key, declaredSystems(repo))
		switch {
		case f.Key == "tiers": // the one finding of a Taskfile that is not there
			mend, paste = "write "+cf.File+" as below", ask.Tiers.table.FirstTaskfile(declaredSystems(repo))
		case mend == "":
			mend = "mend what this names"
		}
		fix := strings.Join(slices.Concat([]string{mend + ", or write an exception for the rule with its end day in " + project.ExemptionsFile}, paste), "\n")
		out.Findings = append(out.Findings, ruleFinding(f.Rule, gateFinding(model.GateTierContract, cf.where(), cf.File, cf.Line, f.Rule+" ("+f.Tool+" "+f.Key+"): "+f.Missing, fix)))
	}
	if len(unfollowed) > 0 {
		slices.Sort(unfollowed)
		said := strings.Join(slices.Compact(unfollowed), " and ")
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the tier contract belongs to gates, and what it found of the rules of " + said + " ends no check: the pin does not follow " + said})
	}
	for _, e := range t.result.Exempt {
		out.Exempt = append(out.Exempt, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	rows, open := t.contractsRows(bs)
	out.NotChecked = append(out.NotChecked, rows...)
	holds = func(string) bool { return false }
	if t.unjudged == "" {
		in := ask.Tiers.holdsIn(repo)
		holds = func(rule string) bool { return in(rule) && !slices.Contains(open, rule) }
	}
	// with the readers refused every binding is already said
	switch {
	case ask.Readers.Refused != "":
	case t.unjudged != "":
		out.NotChecked = append(out.NotChecked, contractRows(bs, t.unjudged)...)
	default:
		out.NotChecked = append(out.NotChecked, uncitedRows(bs, ask.Tiers.table.Cites)...)
		if t.tasksRead && !ask.Tiers.table.PlaysIn(repo) {
			out.NotChecked = append(out.NotChecked, memberRows(bs, ask.Tiers.table)...)
		}
	}
	return out, holds
}

// contractsRows is the contract's own rows, and open the rules they leave unjudged. A tool left unjudged sets
// t.unjudged.
func (t *tierJudged) contractsRows(bs []audit.Binding) (rows []model.NotChecked, open []string) {
	for _, n := range t.result.NotChecked {
		// a tool left unjudged ends the run not ready; a row that says one part of a
		// tool judged otherwise was not read (Partial) names no tool, since the rest
		// of it was, and a tier row of no tool at all is held by its message
		row := model.NotChecked{Msg: ConfigNotChecked(n).String()}
		if n.Base {
			row.Contract, row.Cause = true, model.CauseBase
		}
		if !n.Partial {
			t.unjudged = ConfigNotChecked(n).String()
			row.Tool, row.Bindings, row.Contract = n.Tool, countOf(bs, n.Tool), true
			if n.Tool == audit.TaskTool {
				row.Cause = model.CauseTaskfile
			}
		}
		if n.Rule != "" && t.unjudged == "" {
			open = append(open, n.Rule)
			row = openRow(row, bs, n.Rule)
		}
		rows = append(rows, row)
	}
	return rows, open
}

// openRow is row, which leaves rule unjudged, as the row of the binding of bs that asks for it: the run is then not
// ready. With no such binding it stays a row that ends no run.
func openRow(row model.NotChecked, bs []audit.Binding, rule string) model.NotChecked {
	for _, b := range bs {
		if audit.ByContract(b) && b.Rule == rule {
			row.Tool, row.Bindings = b.Tool, 1
		}
	}
	return row
}

// memberRows names each rule of bs bound to the key tiers that the table cites
// and the row of a tree it is not in play in does not name: a member's. It names
// no tool, as that row does.
func memberRows(bs []audit.Binding, table audit.Tiers) []model.NotChecked {
	r := table.Rules
	said := []string{r.Tier, r.Timeout, r.Background, r.Order, r.Parallel, r.Hook, r.HookMode, r.HookCalls}
	var rules []string
	for _, b := range bs {
		if audit.ByContract(b) && table.Cites(b.Rule) && !slices.Contains(said, b.Rule) && !slices.Contains(rules, b.Rule) {
			rules = append(rules, b.Rule)
		}
	}
	if len(rules) == 0 {
		return nil
	}
	return []model.NotChecked{{Msg: "tiers: the tier table holds Go members; this tree has no " + strings.Join(table.InPlay, " and no ") +
		": the tier contract does not check " + strings.Join(rules, ", ") + " here"}}
}

// presetLines is out with each tier finding's pasted line of a tool written as
// its plugin runs it, where that run names the setting a release places: a row
// with no setting would hold the tool's own defaults. A plugin that places no
// setting leaves the row as it is.
func presetLines(out model.ProjectCheck, t TierTable, manifests map[string]plugin.Tool, words runWords, mask func(string) string) model.ProjectCheck {
	for _, tier := range t.table.Tiers {
		for _, m := range tier.Members {
			if len(m.All) == 0 {
				continue
			}
			tool, _, _ := strings.Cut(m.All[0], " ")
			if s := manifests[tool].Setting; s == nil || s.Argv == nil {
				continue
			}
			command, _ := commandInCI(tool, manifests[tool], words, mask)
			if !strings.HasPrefix(command, m.All[0]+" ") {
				continue
			}
			for i, f := range out.Findings {
				if f.Kind == model.GateTierContract {
					out.Findings[i].Fix = strings.ReplaceAll(f.Fix, " "+m.All[0]+" ", " "+command+" ")
				}
			}
		}
	}
	return out
}

// wordsRows is the row for the words that could not be had, which leaves the
// CI, hook and task files unjudged: the run is then not ready, as for a file
// the tier contract cannot read, since what is not judged is no pass.
func wordsRows(words project.Words) []model.NotChecked {
	why := words.Missing()
	if why == "" {
		return nil
	}
	return []model.NotChecked{{Tool: audit.Program, Contract: true, Msg: "the CI, hook and task files were not judged: " + why}}
}
