package coreapi

// The opt-out of a harness (S43): planned from the project's lock, as what
// gragas wrote is listed there, and from the plugin's manifest where that is
// at hand.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// AgentsOut takes the harness plugins names, at least one, out of the project
// in root: the files the lock says gragas wrote through them, and their entries of
// the lock's list. The row of a plugin the release ships stays, off; any other
// goes. A plugin at hand says which of the files are its own; a harness is left
// without it too. The plan names each file, an edited one as
// edited and left, and each path that is no plain file, which is left. The yes
// is confirmed by the names (Spec.Name) and is one history line a harness.
func AgentsOut(p port.Ports, root model.Root, names []string, l Lines, run, engine string) *Change {
	names = slices.Compact(slices.Sorted(slices.Values(names)))
	var targets []model.Target
	var entries []format.Entry
	var kept []string
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		say, err := planWords(p.Owned, l.NamesFile)
		if err != nil {
			return model.Plan{}, err
		}
		lock, before, err := projectLockRecord(p.Tree, root)
		if err != nil {
			return model.Plan{}, err
		}
		copied, uncompared, err := shipsOut(ctx, p.Bundles, root, lock, say)
		if err != nil {
			return model.Plan{}, err
		}
		ships := copied.orLock(lock)
		gone, err := lockedHarnesses(lock, names, ships)
		if err != nil {
			return model.Plan{}, err
		}
		held, inputs, left, err := writtenNow(p.Tree, root, lock.Written, names)
		if err != nil {
			return model.Plan{}, err
		}
		at, err := harnessesAtHand(ctx, p, root, names)
		if err != nil {
			return model.Plan{}, err
		}
		listed := lock.Written
		removal := project.PlanAgentRemoval(listed, names, held, at)
		lock.Written = removal.Written
		var stay []string
		was := lock.Plugins
		lock.Plugins, stay = rowsLeft(lock, names, ships)
		onCI, err := harnessOnCI(was, lock, copied, say)
		if err != nil {
			return model.Plan{}, err
		}
		data, err := project.WriteLockRecord(lock)
		if err != nil {
			return model.Plan{}, fmt.Errorf("the lock without %s: %w", strings.Join(names, ", "), err)
		}
		targets = append(removal.Targets, model.Target{Path: projectLockPath, Before: before, Data: data})
		entries = entries[:0]
		for _, e := range gone {
			entries = append(entries, format.Entry{Kind: "init", Entity: "plugin:" + e.Name + "@" + e.Version})
		}
		var pl model.Plan
		pl, kept = removalPlan(names, stay, listed, removal, at, left)
		pl.Sections = slices.Concat(pl.Sections, uncompared, onCI)
		pl.Inputs = append(inputs, model.Input{Path: projectLockPath, Digest: before})
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}
		return pl, nil
	}
	record := func(y model.Yes) (model.Target, error) {
		return format.ProjectRecord(p.Tree, p.Schema, root, "", entries[0], entries[1:]...)(y)
	}
	ch := NewChange(p, root, Spec{
		Command: l.Command, Applies: l.Applies, Engine: engine, Run: run, Name: strings.Join(names, ","),
		Scope:  []string{projectLockPath, format.ProjectHistoryFile},
		Plan:   plan,
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
		Record: record,
	})
	ch.lateScope(func() []string { return writtenPaths(p.Tree, root) })
	ch.closing = func() (string, string) { return strings.TrimPrefix(alsoLeft(kept), "; "), "" }
	return pinFirst(ch)
}

// writtenPaths are the files the project's lock says gragas wrote, which are what
// an opt-out may write. There is none where the lock cannot be read, which the
// plan refuses.
func writtenPaths(tree port.Tree, root model.Root) []string {
	lock, _, err := projectLockRecord(tree, root)
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(lock.Written))
	for _, w := range lock.Written {
		paths = append(paths, w.Path)
	}
	return paths
}

// projectLockRecord is the project's lock and the digest of its bytes.
func projectLockRecord(tree port.Tree, root model.Root) (model.LockRecord, model.Digest, error) {
	data, err := tree.Read(root, projectLockPath)
	if errors.Is(err, fs.ErrNotExist) {
		return model.LockRecord{}, "", &apply.RefusedError{Reason: "the project has no " + projectLockPath + ": gragas init makes it beside the pin"}
	}
	if err != nil {
		return model.LockRecord{}, "", fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	lock, err := project.ReadLockRecord(projectLockPath, data)
	if err != nil {
		return model.LockRecord{}, "", planAnew(lockRefused(tree, root, fmt.Errorf("the lock: %w", err)))
	}
	return lock, apply.DigestBytes(data), nil
}

// shipsOut is what the copy of the release that lock holds ships, for an opt-out,
// which needs no copy: where it can't be had, the list is unread, and the section
// says that the rows were not compared, in place of the line for CI. Only a run
// that was ended is an error.
func shipsOut(ctx context.Context, b port.Bundles, root model.Root, lock model.LockRecord, say func(string) string) (heldList, []model.Section, error) {
	ships, unread := shipsAt(ctx, b, root, lock)
	if ended := ctx.Err(); ended != nil {
		return heldList{}, nil, ended
	}
	if unread == nil {
		return ships, nil, nil
	}
	return heldList{}, []model.Section{{Title: "the plugins of the release", Lines: []string{
		"the rows of the lock were not compared with the release's copy, so what the release ships is read from the lock alone: " + saidSentence(unread.Error(), say)}}}, nil
}

// orLock is h where it is the list of a copy, and else what lock itself lists: for
// which rows an opt-out takes out, and never for whether a row lacks.
func (h heldList) orLock(lock model.LockRecord) heldList {
	if h.state == listHad {
		return h
	}
	return lockList(lock)
}

// rowsLeft is the lock's plugin rows once names are out of the project, and those
// of names whose row stays, since the release, whose files ships lists, ships them.
func rowsLeft(lock model.LockRecord, names []string, ships heldList) (rows []model.LockPlugin, stay []string) {
	for _, e := range lock.Plugins {
		named := slices.Contains(names, e.Name)
		if named && !shipsRow(ships, e) {
			continue
		}
		if named {
			stay = append(stay, e.Name)
		}
		rows = append(rows, e)
	}
	return rows, stay
}

// lockedHarnesses are the lock's entries of names, each of which it must hold as
// one the project is opted in to: one that wrote files, or one whose row the
// release, whose files ships lists, does not ship, which is then taken out. The
// row of a plugin that is shipped and wrote nothing is a tool's, or a harness's
// that is off.
func lockedHarnesses(lock model.LockRecord, names []string, ships heldList) ([]model.LockPlugin, error) {
	var out []model.LockPlugin
	var held []string
	on := lockedIn(lock)
	for _, e := range lock.Plugins {
		if !slices.Contains(on, e.Name) && shipsRow(ships, e) {
			continue
		}
		held = append(held, e.Name)
		if slices.Contains(names, e.Name) {
			out = append(out, e)
		}
	}
	for _, name := range names {
		if slices.Contains(held, name) {
			continue
		}
		there := "it holds none"
		if len(held) > 0 {
			there = "the lock holds " + strings.Join(held, ", ")
		}
		return nil, &apply.RefusedError{Reason: "the lock holds no harness plugin " + name + ": " + there}
	}
	return out, nil
}

// writtenNow reads what is at each path written names for one of names: the
// digest of each plain file, and left, one line for each path that is there
// and is none.
func writtenNow(tree port.Tree, root model.Root, written []model.WrittenFile, names []string) (held map[string]model.Digest, inputs []model.Input, left []string, err error) {
	held = map[string]model.Digest{}
	for _, w := range written {
		if !slices.Contains(names, w.Plugin) {
			continue
		}
		data, there, why, err := readPlaced(tree, root, w.Path)
		switch {
		case err != nil:
			return nil, nil, nil, err
		case why != "":
			left = append(left, w.Path+" "+why+": it is left as it is")
		case !there:
			inputs = append(inputs, model.Input{Path: w.Path})
		default:
			held[w.Path] = apply.DigestBytes(data)
			inputs = append(inputs, model.Input{Path: w.Path, Digest: held[w.Path]})
		}
	}
	return held, inputs, left, nil
}

// harnessesAtHand is what each of names says of its files, for those whose
// plugin the project has, is a harness and is approved on this machine. One
// that is not says nothing, whatever keeps it from being read. A list of the
// plugins it has, or of the approvals, that cannot be read is an error:
// none of them can then be said not to be here.
func harnessesAtHand(ctx context.Context, p port.Ports, root model.Root, names []string) (map[string]plugin.HarnessSpec, error) {
	at := map[string]plugin.HarnessSpec{}
	for _, name := range names {
		here, err := harnessAt(ctx, p.Trust, harnessesFrom{bundles: p.Bundles}, root, name)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, is := errors.AsType[unasked](err); is {
			return nil, err
		}
		if err == nil {
			at[name] = here.spec
		}
	}
	return at, nil
}

// removalPlan is the plan of an opt-out as a person reads it, and the lines its
// closing words say again: each file left, and each removed that no plugin was
// here to confirm, since a run given --apply at once prints no plan. The rows of
// stay are left in the lock.
func removalPlan(names, stay []string, listed []model.WrittenFile, removal model.AgentPlan, at map[string]plugin.HarnessSpec, left []string) (model.Plan, []string) {
	var pl model.Plan
	var lines []string
	of := map[string]string{}
	for _, w := range listed {
		of[w.Path] = w.Plugin
	}
	var unconfirmed []string
	for _, t := range removal.Targets {
		line := "remove " + t.Path
		if _, here := at[of[t.Path]]; !here {
			line += ", which the plugin " + of[t.Path] + " is not here to confirm"
			unconfirmed = append(unconfirmed, "removed "+t.Path+", which the plugin "+of[t.Path]+" was not here to confirm")
		}
		lines = append(lines, line)
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + t.Path, Field: "content", Before: "written by gragas"})
	}
	for _, name := range names {
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "plugin:" + name, Field: "lock", Before: "opted in"})
		if slices.Contains(stay, name) {
			lines = append(lines, "turn "+name+" off: the release ships it, so its row stays in "+projectLockPath)
			continue
		}
		lines = append(lines, "take "+name+" out of "+projectLockPath)
	}
	kept := left
	for _, p := range removal.Left {
		why := " is in the lock's list and is no file the plugin " + of[p] + " writes"
		if _, here := at[of[p]]; !here {
			why = " is in the lock's list, and the plugin " + of[p] + " is not here to confirm it as its own"
		}
		kept = append(kept, p+why+": it is left as it is")
	}
	for _, p := range removal.Edited {
		kept = append(kept, p+", edited since gragas wrote it: it is left as it is")
	}
	if len(kept) > 0 {
		kept = append(kept, "a file left: it is no longer in gragas's list and is yours to keep or delete")
	}
	pl.Sections = []model.Section{{Title: "what changes", Lines: append(lines, kept...)}}
	return pl, append(unconfirmed, kept...)
}
