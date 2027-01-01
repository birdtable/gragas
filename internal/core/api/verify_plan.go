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
	units, packaged, err := verifyUnits(ctx, p, l, ask.ProjectAsk, book)
	if err != nil {
		return verifyPlanned{}, err
	}
	worded, err := wordedBy(packaged.PinPath, packaged.Pin, book, dateOf(ask.Today))
	if err != nil {
		return verifyPlanned{}, projectNotReady(err)
	}
	book.Rules = verifyAsked(packaged, units, book, dateOf(ask.Today))
	pairs, err := verifyPairs(p, l, ask.Say, book.Rules)
	if err != nil {
		return verifyPlanned{}, fmt.Errorf("load the proof pairs: %w", err)
	}
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return verifyPlanned{}, err
	}
	say := func(s string) string { return textSaid(names, s) }
	if pairs.Pairs, err = verifyOwn(ctx, ownOf{p, l, ask.OpenHistory}, say, book.Rules, pairs.Pairs, worded); err != nil {
		return verifyPlanned{}, err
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
	out.plan.Jobs = verifyLevels(p.FileNames, p.Sandbox.Floor(), jobs, func(tool string) plugin.Tool { return served[tool].Manifest() })
	out.cells, out.faults, err = verifyRun(ctx, p, l.Root, served, out.plan.Jobs, ask)
	if err != nil {
		return verifyPlanned{}, err
	}
	out.faults = faultsHeld(out.faults, book.Rules, out.plan.Jobs)
	return out, nil
}

// verifyPairs are the pairs of rules, each read where its rule stands: the
// project's own below l.Own, through the tree those rules were read by, all
// others in the release of the rulebook their id names.
func verifyPairs(p port.Ports, l project.Loaded, say proof.Say, rules []model.Rule) (proof.Loaded, error) {
	var own, rest []model.Rule
	for _, r := range rules {
		if r.Own {
			own = append(own, r)
			continue
		}
		rest = append(rest, r)
	}
	out, err := loadPairs(p, say, projectExamples(l), rest)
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

// verifyUnits are the units of the project, and l with the take and skip lines
// of its packages' pins, as check and the build judge it.
func verifyUnits(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) ([]unit, project.Loaded, error) {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return nil, l, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, nested, err := projectUnits(ctx, p, repo, l, ask, project.ImplicationsOf(book.Vocabulary))
	if err != nil {
		return nil, l, projectNotReady(err)
	}
	return units, l.WithPackages(nested.Pins), nil
}

// verifyAsked are the rules of book a verify asks: those, active or on trial,
// that apply in at least one unit of the project under the pin's take and
// skips. A skip at some paths only leaves the rule asked, and so does one that
// a package lifts.
func verifyAsked(l project.Loaded, units []unit, book model.Book, day string) []model.Rule {
	take := project.TakeOf(l.Pin, book.Rules)
	skips := project.LineSkips(take, l.Pin.Skips, book.Rules)
	for i := range units {
		units[i].scope = units[i].scope.Under(l.Folder, take, skips, day)
	}
	return slices.DeleteFunc(slices.Clone(book.Rules), func(r model.Rule) bool {
		return r.Status != model.Active && r.Status != model.Trial ||
			!slices.ContainsFunc(units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.InScope })
	})
}

// verifyOwn are pairs with the project's examples in their place, for the
// rules asked. Examples that cannot stand refuse the verify, since it would
// prove the release's and say nothing of the project's.
func verifyOwn(ctx context.Context, of ownOf, say func(string) string, rules []model.Rule, pairs []proof.Pair, worded map[model.RuleID]model.PinChange) ([]proof.Pair, error) {
	examples := ownExamples(worded)
	for id := range examples {
		if !slices.ContainsFunc(rules, func(r model.Rule) bool { return r.ID == id }) {
			delete(examples, id)
		}
	}
	out, findings, err := of.reader(ctx, say).Replace(pairs, examples)
	if err != nil {
		return nil, fmt.Errorf("read the project's examples: %w", err)
	}
	if len(findings) > 0 {
		f := findings[0]
		return nil, &loadNotReady{fmt.Errorf("%s: the examples of the change of %s cannot be proven: %s", of.l.PinPath, f.Rule, f.Msg)}
	}
	return out, nil
}
