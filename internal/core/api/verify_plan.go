package coreapi

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// verifyAsk is what a verify of a project is asked with: what a run on the
// project is asked with, the engine's version and where a finding's words are
// said.
type verifyAsk struct {
	ProjectAsk
	Say proof.Say
}

// verifyPlanned is a verify ready to run: the rules it asks, the jobs, and
// why each bound tool with no job is not ready, by its name.
type verifyPlanned struct {
	root     model.Root
	rules    []model.Rule
	plan     verifyPlan
	notReady map[string]string
	// apart names, for each tool, the packages that read a config of their
	// own, which no run is given
	apart map[string]string
	// cells is what the run of the jobs came to
	cells []model.Cell
	// faults is why cases of it were not run
	faults verifyFaults
	// shown is each config file's path in the repository, by its tool and the
	// path it is placed at
	shown map[string]string
	// noPair is why a binding has no whole pair, by the binding's text
	noPair map[string]string
}

// verifyOwnJudging is why a binding of gragas's own has no job: verify runs the
// project's tools on the rulebook's examples.
const verifyOwnJudging = "gragas judges it itself, and verify runs the project's own tools"

// planVerify plans a verify of the project at start with the pin at pinFile and
// runs it. It reads the release the lock holds, fetching nothing, and writes
// nothing below the project. The plugins it opens are closed before it returns.
func planVerify(ctx context.Context, p port.Ports, start, pinFile string, ask verifyAsk) (_ verifyPlanned, err error) {
	l, err := loadAtLock(ctx, p, start, pinFile, ask.ProjectAsk)
	if err != nil {
		return verifyPlanned{}, err
	}
	book, err := bookAtLock(ctx, p, l, ask.ProjectAsk)
	if err != nil {
		return verifyPlanned{}, err
	}
	book.Rules, err = verifyAsked(ctx, p, l, ask.ProjectAsk, book)
	if err != nil {
		return verifyPlanned{}, err
	}
	pairs, err := verifyPairs(p, l, ask.Say, book.Rules)
	if err != nil {
		return verifyPlanned{}, fmt.Errorf("load the proof pairs: %w", err)
	}
	served, err := chosenPlugins(ctx, ask.Plugins.Plugins, ask.Plugins.Root, book.Identity.Tested)
	if err != nil {
		return verifyPlanned{}, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			err = cerr
		}
	}()
	out := verifyPlanned{root: l.Root, rules: book.Rules, notReady: map[string]string{}, shown: map[string]string{}, noPair: verifyNoPair(book.Rules, pairs)}
	read := &projectRead{p: p, l: l, ask: ask.ProjectAsk, book: func() (model.Book, error) { return book, nil }}
	tools, configs, links, err := verifyTools(ctx, read, served, book, ask, out)
	if err != nil {
		return verifyPlanned{}, err
	}
	out.apart, err = verifyApart(ctx, read, canon.SortedKeys(tools))
	if err != nil {
		return verifyPlanned{}, err
	}
	out.plan, err = verifyJobs(book.Rules, pairs.Pairs, configs, tools)
	if err != nil {
		return verifyPlanned{}, err
	}
	for i, j := range out.plan.Jobs {
		out.plan.Jobs[i].Resolve = links[j.Tool]
		out.plan.Jobs[i].Trees = takesTrees(served[j.Tool].Manifest())
	}
	jobs := proveWriting{p: p, served: served}.byName(out.plan.Jobs)
	out.plan.Jobs = verifyLevels(p.FileNames, jobs, func(tool string) plugin.Tool { return served[tool].Manifest() })
	out.cells, out.faults, err = verifyRun(ctx, p, l.Root, served, out.plan.Jobs, ask)
	if err != nil {
		return verifyPlanned{}, err
	}
	return out, nil
}

// verifyPairs are the pairs of rules, each read where its rule stands: the
// project's own below l.Own, through the tree those rules were read by, all
// others below l.Rulebook.
func verifyPairs(p port.Ports, l project.Loaded, say proof.Say, rules []model.Rule) (proof.Loaded, error) {
	var own, rest []model.Rule
	for _, r := range rules {
		if r.Own {
			own = append(own, r)
			continue
		}
		rest = append(rest, r)
	}
	out, err := proof.LoadPairs(say, p.Tree, p.FileNames, l.Rulebook, rest)
	if err != nil {
		return proof.Loaded{}, fmt.Errorf("of the rulebook: %w", err)
	}
	if l.Own == "" {
		return out, nil
	}
	read, err := ownPorts(p, l.Own, l.Pin.Name)
	if err != nil {
		return proof.Loaded{}, fmt.Errorf("of %s: %w", ownFolder, err)
	}
	mine, err := proof.LoadPairs(say, read.Tree, p.FileNames, l.Own, own)
	if err != nil {
		return proof.Loaded{}, fmt.Errorf("of %s: %w", ownFolder, err)
	}
	out.Pairs = append(out.Pairs, mine.Pairs...)
	out.Findings = append(out.Findings, mine.Findings...)
	return out, nil
}

// verifyNoPair is, by the text of its binding, why a tool's binding has no
// whole pair: that it names none, or the first finding of the pair it names.
func verifyNoPair(rules []model.Rule, loaded proof.Loaded) map[string]string {
	whole := map[string]bool{}
	for _, p := range loaded.Pairs {
		whole[fmt.Sprint(p.Rule, p.Number)] = true
	}
	out := map[string]string{}
	for _, r := range rules {
		for _, b := range r.Bindings {
			key := proof.BindingText(b.Ref(r.ID))
			i := slices.IndexFunc(loaded.Findings, func(f proof.Finding) bool { return f.Rule == r.ID && f.Pair == b.Pair })
			switch {
			case b.Rung == model.MaxRung || proof.Computed(b):
			case b.Pair == 0:
				out[key] = fmt.Sprintf("a binding of %s names no pair", b.Key)
			case !whole[fmt.Sprint(r.ID, b.Pair)] && i >= 0:
				out[key] = loaded.Findings[i].Msg
			case b.PairPath == "":
				out[key] = fmt.Sprintf("a binding of %s names no pair_path", b.Key)
			}
		}
	}
	return out
}

// verifyAsked are the rules of book a verify asks: those, active or on trial,
// that apply in at least one unit of the project under the pin's take and
// skips. A skip at some paths only leaves the rule asked.
func verifyAsked(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) ([]model.Rule, error) {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return nil, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, _, err := projectUnits(ctx, p, repo, l, ask, project.ImplicationsOf(book.Vocabulary))
	if err != nil {
		return nil, projectNotReady(err)
	}
	skips, day := project.SkipsByRuleID(l.Pin.Skips, book.Rules), dateOf(ask.Today)
	for i := range units {
		units[i].scope = units[i].scope.Under(l.Folder, l.Pin.Take, skips, day)
	}
	return slices.DeleteFunc(slices.Clone(book.Rules), func(r model.Rule) bool {
		return r.Status != model.Active && r.Status != model.Trial ||
			!slices.ContainsFunc(units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.InScope })
	}), nil
}
