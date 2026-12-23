package root

// The operations of the history, the cache and the journal as the command
// packages reach them: the folder and the settings are the session's, the
// answer is the core's, and what to say of it is the command's.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

var _ kit.Records = kitSession{}

// folder is the working folder's root, the one the journal is of.
func (k kitSession) folder() (model.Root, error) {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return "", kit.Said{What: "the working folder could not be opened: " + err.Error(), Steps: model.StepsOf(err)}
	}
	return root, nil
}

// keepSeconds is the keep setting in seconds.
func (k kitSession) keepSeconds() (int64, error) {
	secs, err := k.s.p.Config.Settings.KeepSeconds()
	if err != nil {
		return 0, kit.Said{What: err.Error() + ". Set keep in the settings file to a number of days (30d) or hours (72h)"}
	}
	return secs, nil
}

// CacheList lists what the kinds of the cache hold.
func (k kitSession) CacheList(ctx context.Context) (model.CacheListing, error) {
	st := k.s.p.Config.Settings
	secs, err := k.keepSeconds()
	if err != nil {
		return model.CacheListing{}, err
	}
	ask := coreapi.CacheAsk{Keep: st.Keep, KeepSeconds: secs}
	// The runs of the file journal are the working folder's: with no folder
	// there are none to count.
	if root, ferr := k.folder(); ferr == nil {
		ask.Root = root
	}
	ask.Kinds = k.cacheKinds()
	got, err := coreapi.CacheList(ctx, k.s.p.World, ask)
	if errors.Is(err, port.ErrCarried) {
		// A state folder a clone carries ends the listing refused, as the
		// recorder's lock ends a run that writes there.
		return model.CacheListing{}, kit.Refusing{What: err.Error(), Next: carriedFix + k.s.rec.again(k.s.rec.argv)}
	}
	if err != nil {
		return got, fmt.Errorf("list cache: %w", err)
	}
	return got, nil
}

// cacheKinds are the registry's kinds, each with its folder on this machine.
func (k kitSession) cacheKinds() []coreapi.CacheKind {
	var kinds []coreapi.CacheKind
	for _, kind := range config.CacheKinds() {
		dir := k.s.p.Config.StateDir
		if kind.Place == config.InCache {
			dir = k.s.p.Config.CacheDir
		}
		kinds = append(kinds, coreapi.CacheKind{Name: kind.Name, Holds: kind.Holds, Dir: dir, Names: kind.Names, Journal: kind.Journal, Built: kind.Built, Nested: kind.Nested, AnyAge: kind.Clears == config.ClearsAtAnyAge})
	}
	return kinds
}

// copies is the speed copies' kind.
func (k kitSession) copies() coreapi.CacheKind {
	kinds := k.cacheKinds()
	return kinds[slices.IndexFunc(kinds, func(c coreapi.CacheKind) bool { return c.Name == config.CopyFolder })]
}

// CacheClearPlan counts what a clear would remove.
func (k kitSession) CacheClearPlan(ctx context.Context) (model.ClearPlan, error) {
	secs, err := k.keepSeconds()
	if err != nil {
		return model.ClearPlan{}, err
	}
	root, err := k.folder()
	if err != nil {
		return model.ClearPlan{}, err
	}
	plan, err := coreapi.CacheClearPlan(ctx, k.s.p.World, root, secs)
	if err != nil {
		return plan, fmt.Errorf("plan cache clear: %w", err)
	}
	if plan.Index, err = coreapi.KeptStale(k.s.p.World, k.kept(), secs); err != nil {
		return model.ClearPlan{}, fmt.Errorf("the explain index and the config cache could not be read: %w", err)
	}
	if plan.Copies, err = coreapi.CopiesLeft(k.s.p.World, k.copies(), config.CopyFolder); err != nil {
		return model.ClearPlan{}, fmt.Errorf("the speed copies could not be read: %w", err)
	}
	return plan, nil
}

// kept is where the explain index and the config cache are on this machine.
func (k kitSession) kept() coreapi.Kept {
	parent, name := k.s.p.Config.CacheParent()
	return coreapi.Kept{Parent: parent, Name: name, Version: coreapi.CacheVersion(k.s.build.String()), Rel: config.CachePath, Abs: k.s.p.Config.CacheFile}
}

// CacheClear removes the closed runs past the keep age.
func (k kitSession) CacheClear(ctx context.Context) (model.Cleared, error) {
	root, err := k.folder()
	if err != nil {
		return model.Cleared{}, err
	}
	secs, err := k.keepSeconds()
	if err != nil {
		return model.Cleared{}, err
	}
	got, err := coreapi.CacheClear(ctx, k.s.p.World, root, secs, k.s.reads())
	if err != nil {
		return got, fmt.Errorf("clear cache: %w", err)
	}
	if got.Word != model.Done {
		return got, nil
	}
	if got.Index, err = coreapi.KeptSweep(k.s.p.World, k.kept(), secs); err != nil {
		got.Word = model.Failed
		return got, fmt.Errorf("%s removed, and then the explain index and the config cache could not be swept: %w",
			model.Plural(got.Index, "cache file"), err)
	}
	if got.Copies, err = coreapi.CopiesSweep(k.s.p.World, k.copies(), config.CopyFolder); err != nil {
		got.Word = model.Failed
		return got, fmt.Errorf("%s removed, and then the speed copies could not all be removed: %w",
			model.Plural(got.Copies, "speed copy file"), err)
	}
	return got, nil
}

// JournalList lists the runs that wrote on the working folder.
func (k kitSession) JournalList(ctx context.Context) (model.JournalListing, error) {
	root, err := k.folder()
	if err != nil {
		return model.JournalListing{}, err
	}
	got, err := coreapi.JournalList(ctx, k.s.p.World, root)
	if err != nil {
		return got, fmt.Errorf("list journal: %w", err)
	}
	coreapi.ShownPlans(k.s.p.World.Owned, k.s.p.Config.NamesFile, got)
	return got, nil
}

// JournalRestore says how to put one run's files back.
func (k kitSession) JournalRestore(ctx context.Context, run string) (model.Restoration, error) {
	root, err := k.folder()
	if err != nil {
		return model.Restoration{}, err
	}
	got, err := coreapi.JournalRestore(ctx, k.s.p.World, root, model.RestoreAsk{Run: run, StateDir: k.s.p.Config.StateDir}, k.s.line)
	if err != nil {
		return got, fmt.Errorf("restore journal run: %w", err)
	}
	if len(got.Moved) == 0 && len(got.Damaged) == 0 {
		if err := coreapi.ShownRestore(k.s.p.World.Owned, k.s.p.Config.NamesFile, got); err != nil {
			return model.Restoration{}, fmt.Errorf("%w", err)
		}
	}
	return got, nil
}

// JournalRecover rolls back the runs that were left open.
func (k kitSession) JournalRecover(ctx context.Context) (model.Recovery, error) {
	root, err := k.folder()
	if err != nil {
		return model.Recovery{}, err
	}
	got, err := coreapi.JournalRecover(ctx, k.s.p.World, root, model.RecoverAsk{Run: k.s.rec.id(), Engine: k.s.build.String()})
	if err != nil {
		return got, fmt.Errorf("recover journal: %w", err)
	}
	return got, nil
}

// ApplyFlag is the variable --apply sets.
func (k kitSession) ApplyFlag() *bool { return &k.s.applied }

// Applying is whether the run was given --apply.
func (k kitSession) Applying() bool { return k.s.applied }

// Data sets the document the run answers with.
func (k kitSession) Data(v any) { k.s.data = v }

// Change is the line of one change, kept for the record.
func (k kitSession) Change(verb, path string) string { return k.s.change(verb, path) }

// WithRun names the run a sentence is about.
func (k kitSession) WithRun(what string) string { return k.s.withRun(what) }

// folder is the working folder's root, the one the journal is of; a folder
// that will not open ends the run failed.
func (s *session) folder() (model.Root, bool) {
	root, err := s.p.World.Tree.Open("")
	if err != nil {
		s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
		return "", false
	}
	return root, true
}
