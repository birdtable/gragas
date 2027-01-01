package coreapi

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// release reads the release the lock holds from this machine, for what only it
// says: which names a file at the project's root may have, which rules held and
// which lines a person was asked to write. Whatever keeps it from being read is
// said in the plan and stops nothing; only a run that was ended is an error.
func (r *leaveRun) release(ctx context.Context) error {
	if err := r.saidByRelease(ctx); err != nil {
		return err
	}
	if r.from.lines == nil {
		if err := r.gragasLines(ctx); err != nil {
			r.from.unlined = firstSaid(r.from.unlined, err.Error())
		}
	}
	r.linesInCI()
	return ctx.Err()
}

func (r *leaveRun) saidByRelease(ctx context.Context) error {
	if !r.pinned {
		r.from.unread = "the project has no " + projectPinPath + " that reads"
		return nil
	}
	if r.ask.Read[projectPinPath].Why != "" {
		return nil
	}
	err := r.heldRelease(ctx)
	if ended := ctx.Err(); ended != nil {
		return ended
	}
	if err != nil {
		r.from.unread = err.Error()
	}
	return nil
}

func (r *leaveRun) heldRelease(ctx context.Context) error {
	pask := r.la.Project
	l, err := loadAtLock(ctx, r.p, r.la.Start, r.la.PinFile, pask)
	if err != nil {
		return err
	}
	if l.Pin.Version == "" {
		book, err := bookAtLock(ctx, r.p, l, pask)
		if err != nil {
			return err
		}
		r.from.unlined = "the pin names a folder and no release"
		r.from.rules = heldRules(book, l.Pin.Skips, packageScopes(ctx, r.p, l, pask, book))
		return nil
	}
	got, book, err := releaseAtLock(ctx, r.p, l, pask)
	if err != nil {
		return err
	}
	scopes := packageScopes(ctx, r.p, l, pask, book)
	r.from.rules = heldRules(book, l.Pin.Skips, scopes)
	places, err := placesOf(r.p.Tree, got, l.Pin.Parts(), placedProject{root: r.root})
	if err != nil {
		r.from.unlined = err.Error()
		return nil
	}
	r.ask.Roots = places.roots
	r.owns = map[string]string{}
	for tool, name := range places.owns {
		at := path.Join(".gragas", presetsDir, tool, name)
		r.owns[at], r.ask.Own[at] = tool, "holds the project's own settings for "+tool
	}
	if err := r.heldLines(ctx, l, got, scopes); err != nil {
		r.from.unlined = err.Error()
	}
	return nil
}

// heldRules are the ids of the rules that held in the project, without those it
// had left out whole and for good.
func heldRules(book model.Book, skips []model.Skip, scopes []project.Scope) []string {
	byID := project.SkipsByRuleID(skips, book.Rules)
	var out []string
	for _, rule := range book.Rules {
		if project.InForce(rule, scopes...) && !leftOutForGood(byID, rule.ID) {
			out = append(out, string(rule.ID))
		}
	}
	slices.Sort(out)
	return out
}

// heldLines are the lines init and upgrade asked a person to write over the
// release got, which gragas never took from a file itself. The setting line of a
// tool whose files are built is its build's to say, and no build is run here, so
// its folder is named instead.
func (r *leaveRun) heldLines(ctx context.Context, l project.Loaded, got pinnedRelease, scopes []project.Scope) error {
	pask := r.la.Project
	ask, err := releaseWiring(r.p, pask.Line, pask.Tiers, got, scopes)
	if err != nil {
		return err
	}
	placed := map[string]bool{}
	for _, f := range r.lock.Tools {
		placed[project.PlacedTool(f.Path)] = true
	}
	ask.used = ask.Tools
	ask.Tools = slices.DeleteFunc(slices.Clone(ask.Tools), func(tool string) bool { return ask.Released[tool].Build != nil && !placed[tool] })
	words := atRelease(r.p.Tree, "", &got).words()
	ask.Root, ask.Package, ask.Table = r.root, words.Package, words.Table
	ask.Source, ask.Version = l.Pin.Source, l.Pin.Version
	ask.Ignore, ask.OpenHistory = projectStatePath, pask.OpenHistory
	made, err := ProjectWiringOf(ctx, r.p, ask)
	if err != nil {
		return err
	}
	folders, built := goneFolders(ask, ProjectWiringAsk{}, wiredAt(r.p.Tree, r.root))
	r.from.lines = append(slices.DeleteFunc(made.Lines, func(line model.WiringLine) bool {
		return line.Kind == model.WiringSetting && built[line.Tool]
	}), folders...)
	r.from.remove = made.Remove
	return nil
}

// gragasLines are the lines of no tool, which init asks for whatever the release
// says: a project whose release cannot be read has them too.
func (r *leaveRun) gragasLines(ctx context.Context) error {
	pask := r.la.Project
	ask := ProjectWiringAsk{Root: r.root, Line: pask.Line, Tiers: pask.Tiers, Words: LoadCIWords(r.p.Assets), Ignore: projectStatePath}
	if ask.Line == nil {
		ask.Line = plainWords
	}
	made, err := ProjectWiringOf(ctx, r.p, ask)
	if err != nil {
		return err
	}
	r.from.lines, r.from.remove = made.Lines, made.Remove
	return nil
}

// linesInCI puts the CI's lines where the workflows have them. The job init gives
// is named whole, since its other steps read the lock and the pin, which go. A
// project below its repository's root is given no job, so none there is its own.
// Where no workflow has a line, it stays where init said it goes.
func (r *leaveRun) linesInCI() {
	files, words := wiredAt(r.p.Tree, r.root), LoadCIWords(r.p.Assets).read
	repo, folder, note := files.repo, ".", ""
	if files.above != nil {
		repo, folder, note = files.above, files.below, " at the repository's root"
	}
	if repo == nil {
		return
	}
	var held []string
	for _, file := range seeCI(words, repo, folder, r.la.Project.Tiers.table.Wired[string(model.WiringCI)], checkInCI).read {
		if text, err := readCapped(repo, file); err == nil && files.above == nil && isWorkflow(file) {
			if given, alone := project.GivenJob([]byte(text)); given {
				r.from.jobs = append(r.from.jobs, leftJob{file, alone})
				continue
			}
		}
		seen := seeCI(words, repo, folder, []string{file}, checkInCI)
		if seen.held != "" || seen.spoiled != "" {
			held = append(held, file)
		}
		r.from.plain = append(r.from.plain, seen.plain...)
	}
	var out []model.WiringLine
	for _, l := range r.from.lines {
		if l.Kind != model.WiringCI || l.Tool != "" {
			out = append(out, l)
			continue
		}
		for _, file := range held {
			out = append(out, atPlace(l, model.WiringPlace{How: model.WiringAsLine, File: file}, ""))
			out[len(out)-1].Where += note
		}
		if len(held)+len(r.from.jobs)+len(r.from.plain) == 0 {
			out = append(out, l)
		}
	}
	r.from.lines = out
}
