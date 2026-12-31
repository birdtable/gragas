package coreapi

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// agentFiles is what an opt-in writes: the targets of the harnesses' folders,
// the lock's two lists after it, the files asked about and edited, and what
// the plan was made from.
type agentFiles struct {
	targets []model.Target
	plugins []model.LockPlugin
	written []model.WrittenFile
	// edited and left are listed files no target touches, and cased those a
	// fresh one's name differs from in case only
	asked, edited, left []string
	cased               []string
	inputs              []model.Input
}

// agentsPlan plans the files of each harness of open, from the rules of the
// release lock names, over the lock's own lists.
func agentsPlan(ctx context.Context, p port.Ports, root model.Root, open []harnessHere, lock model.LockRecord, ask ProjectAsk) (agentFiles, error) {
	l, err := loadAtLock(ctx, p, string(root), projectPinPath, ask)
	if err != nil {
		return agentFiles{}, err
	}
	_, tables, joined, _, err := agentTables(ctx, p, l, ask)
	if err != nil {
		return agentFiles{}, err
	}
	book, err := bookAtLock(ctx, p, l, ask)
	if err != nil {
		return agentFiles{}, err
	}
	// the lines of change are judged as check judges them
	_, l, err = verifyUnits(ctx, p, l, ask, book)
	if err != nil {
		return agentFiles{}, err
	}
	changed, err := agentChanged(ctx, p.Owned, ask.NamesFile, l, book, dateOf(ask.Today))
	if err != nil {
		return agentFiles{}, err
	}
	pairs, err := changed.withOwnPairs(ctx, ownOf{p, l, ask.OpenHistory}, projectExamples(l), book, dateOf(ask.Today), lockPairs(p, l, book))
	if err != nil {
		return agentFiles{}, err
	}
	return agentsFrom(ctx, p, agentSource{said: changed, root: root, start: string(root), open: open, lock: lock, tables: tables, joined: joined, ask: ask, pairs: pairs})
}

// agentSource is what the files of the harnesses are planned from: the harnesses
// opened, in root, the folder of the project found from start, the lock whose
// lists they join and the rules' tables.
type agentSource struct {
	root  model.Root
	start string
	// pin is the pin the run is about to write, nil for the one on disk
	pin    *model.Pin
	open   []harnessHere
	lock   model.LockRecord
	tables []model.StoreFile
	joined *model.Book  // of a pin of several rulebooks, else nil
	added  []model.Skip // answered for in this run, for the pin to take
	skips  []model.Skip // the pin's own as the run leaves them, nil for as they are
	pairs  pairsFunc    // of the release the tables are of
	ask    ProjectAsk   // the run's own, all of it
	// said is what the pin's lines of change say of rules
	said AgentSaid
}

// agentFileFault is a fault of the project's own files, not of a plugin or of what
// it renders.
type agentFileFault struct{ error }

func (f agentFileFault) Unwrap() error { return f.error }

// agentsFrom plans the files of each harness of src.
func agentsFrom(ctx context.Context, p port.Ports, src agentSource) (out agentFiles, err error) {
	root, lock := src.root, src.lock
	own, replaced, err := ownForAgents(ctx, p, src.start, src.ask.NamesFile)
	if err != nil {
		return out, projectNotReady(err)
	}
	said, _, err := readBookNames(p.Owned, src.ask.NamesFile)
	if err != nil {
		return out, maskErr(said, err)
	}
	facts, err := loadFacts(ctx, p, factsFrom{ask: ProjectAsk{NamesFile: src.ask.NamesFile, Today: src.ask.Today}, start: src.start, pin: src.pin, added: slices.Concat(src.added, replaced), skips: src.skips, joined: src.joined}, src.ask.Files, src.tables, namedFiles{})
	if err != nil {
		return out, storeNotReady(err)
	}
	defer func() { err = errors.Join(err, facts.rb.Close()) }()
	if err := wholeBook(ctx, facts.rb, src.joined, "the rulebook the pin names"); err != nil {
		return out, err
	}
	if err := checkOwnForAgents(ctx, p, src.start, src.ask, facts.rb, own); err != nil {
		return out, err
	}
	out.plugins, out.written = slices.Clone(lock.First().Plugins), lock.Written
	for _, h := range src.open {
		fresh, err := AgentFresh(ctx, p.Assets, facts.rb, src.pairs, h.spec, src.said)
		if err != nil {
			return out, err
		}
		fresh = withOwnAgentFile(fresh, h.spec.Folder, h.spec.Index, h.spec.FilePattern == nil && h.spec.Hook == nil, own, func(t string) string { return textSaid(said, t) })
		if err := plainPaths(p.Tree, root, fresh, out.written, h.entry.Name); err != nil {
			return out, agentFileFault{err}
		}
		if err := plainHook(p.Tree, root, h.spec.Hook); err != nil {
			return out, agentFileFault{err}
		}
		plan, err := PlanAgentRefresh(p.Tree, root, h.entry.Name, h.spec, out.written, fresh)
		if err != nil {
			return out, agentFileFault{err}
		}
		out.written = plan.Written
		out.targets = append(out.targets, plan.Targets...)
		out.asked = append(out.asked, plan.Asked...)
		out.edited = append(out.edited, plan.Edited...)
		out.left = append(out.left, plan.Left...)
		out.cased = append(out.cased, plan.Cased...)
		for _, t := range plan.Targets {
			out.inputs = append(out.inputs, model.Input{Path: t.Path, Digest: t.Before})
		}
		out.plugins = append(slices.DeleteFunc(out.plugins, func(e model.LockPlugin) bool { return e.Name == h.entry.Name }), h.entry)
	}
	return out, nil
}

// plainPaths refuses a link or a folder where a file of the harness name is
// written or was: gragas places no file through either.
func plainPaths(tree port.Tree, root model.Root, fresh []model.AgentFile, written []model.WrittenFile, name string) error {
	var paths []string
	for _, f := range fresh {
		paths = append(paths, f.Path)
	}
	for _, w := range written {
		if w.Plugin == name {
			paths = append(paths, w.Path)
		}
	}
	for _, at := range paths {
		_, _, why, err := readPlaced(tree, root, at)
		if err != nil {
			return err
		}
		if why != "" {
			return &apply.RefusedError{Reason: at + " " + why}
		}
	}
	return nil
}

// plainHook refuses a hook whose file is a link or lies below one: the lines a
// person is told to add would land where the link leads. gragas writes nothing
// there, so what else is at the path, or that nothing is, stops no plan, and no
// byte of it is kept.
func plainHook(tree port.Tree, root model.Root, hook *modelplugin.Hook) error {
	if hook == nil {
		return nil
	}
	if _, err := tree.ReadWithin(root, hook.File, 0, port.AnyName); errors.Is(err, port.ErrOutside) {
		return &apply.RefusedError{Reason: modelplugin.Shown(hook.File) + " is a link, or lies below one, and the before-edit hook is added to no file behind a link"}
	}
	return nil
}

// agentsInPlan is the plan of an opt-in as a person reads it, and its section's
// shown form beside it, with each word as say has it; nil gives none.
func agentsInPlan(open []harnessHere, targets []model.Target, files agentFiles, line LineMaker, say func(string) string) model.Plan {
	var pl model.Plan
	for _, t := range targets {
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + t.Path, Field: "content", After: "written by gragas"})
	}
	s := agentsSection(open, targets, files, line, asIs)
	if len(s.Lines) == 0 {
		return pl
	}
	if say != nil {
		shown := agentsSection(open, targets, files, line, say)
		s.Shown = &shown
	}
	pl.Sections = []model.Section{s}
	return pl
}

// agentsSection says what is done to each target and what is left, its words as
// say has them.
func agentsSection(open []harnessHere, targets []model.Target, files agentFiles, line LineMaker, say func(string) string) model.Section {
	var lines []string
	for _, t := range targets {
		verb := "replace "
		switch {
		case t.Delete:
			verb = "remove "
		case t.Before == "":
			verb = "write "
		}
		line := verb + saidBy("/", t.Path, say)
		if slices.Contains(files.asked, t.Path) {
			line += ", which gragas did not write"
		}
		lines = append(lines, line)
	}
	if len(files.asked) > 0 {
		lines = append(lines, "a file replaced this way is then gragas's own: --no-agents removes it and does not bring the old text back")
	}
	names, plugins := make([]string, len(open)), make([]string, len(open))
	for i, h := range open {
		names[i], plugins[i] = say(h.entry.Name)+" "+say(h.entry.Version), h.entry.Name
	}
	lines = append(lines, hookLines(open, line, say)...)
	return model.Section{Title: "what changes for " + strings.Join(names, ", "), Lines: append(lines, keptLines(files, line, say, plugins...)...)}
}

// keptLines names each listed file of files that no target touches.
func keptLines(files agentFiles, line LineMaker, say func(string) string, names ...string) []string {
	var out []string
	for _, p := range files.left {
		out = append(out, saidBy("/", p, say)+" is in the lock's list and is no name gragas writes a file by: it is left as it is")
	}
	for _, p := range files.cased {
		out = append(out, saidBy("/", p, say)+" differs in case only from a file written now: it is no longer in gragas's list and, if it is a file of its own, is yours to keep or delete")
	}
	return append(out, editedLines(files.edited, line, say, names...)...)
}

// editedLines names each file of edited as left, and says how to have gragas's
// own text of it again, through the harness plugins names. Nil where none was
// edited. A line that say would change is not given: a person would type the
// mask.
func editedLines(edited []string, line LineMaker, say func(string) string, names ...string) []string {
	var out []string
	for _, p := range edited {
		out = append(out, saidBy("/", p, say)+", edited since gragas wrote it: it is left as it is")
	}
	if len(out) > 0 {
		again := "opt the harness in again"
		hidden := slices.ContainsFunc(names, func(name string) bool { return say(name) != name })
		if line != nil && !hidden {
			if typed, err := line([]string{"gragas", "init", "--kind", "project", "--agents", strings.Join(names, ",")}); err == nil && say(typed) == typed {
				again = "run `" + typed + "` again"
			}
		}
		out = append(out, "for gragas's own text of a file edited, delete it and "+again)
	}
	return out
}

// lostFiles names each file under folder whose text a run does not keep: one
// gragas did not write.
func lostFiles(folder string, files agentFiles, say func(string) string) []string {
	var out []string
	for _, p := range files.asked {
		out = append(out, saidBy("/", path.Join(folder, p), say)+", which gragas did not write")
	}
	return out
}

// alsoLeft is what the applied run says of the files it left, after its other
// words: "" where none was. A run given --apply prints no plan.
func alsoLeft(kept []string) string {
	if len(kept) == 0 {
		return ""
	}
	return "; " + strings.Join(kept, "; ")
}

// putBack is what the applied run says of the files lost, after its other
// words: "" where none was.
func putBack(lost []string, run string) string {
	if len(lost) == 0 {
		return ""
	}
	return "; replaced or removed " + strings.Join(lost, " and ") + ": `gragas journal restore " + run + "` says how to put the old text back"
}
