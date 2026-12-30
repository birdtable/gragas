package coreapi

// The lock's record of the agent files held to the one at the merge base. A
// file edited together with its digest agrees with the lock, and renders
// otherwise: that the record changed since the merge base is what tells it
// from a file left behind.

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// lockSince is what the lock's record of the agent files is since the merge
// base.
type lockSince struct {
	// compared says there is a lock at the merge base to hold this one to.
	compared bool
	// changed holds each path whose record was changed or added, in lower case,
	// since a record can name a file in another case; gone each entry that was
	// removed.
	changed map[string]bool
	gone    []model.WrittenFile
}

// removed says the record of the file at path was removed.
func (s lockSince) removed(path string) bool {
	return slices.ContainsFunc(s.gone, func(w model.WrittenFile) bool { return w.Path == path })
}

// sinceLock holds now to was, the lock at the merge base.
func sinceLock(was, now model.LockRecord) lockSince {
	out := lockSince{compared: true, changed: map[string]bool{}}
	before := map[string]model.Digest{}
	for _, w := range was.Written {
		before[w.Path] = w.Digest
	}
	for _, w := range now.Written {
		if d, there := before[w.Path]; !there || d != w.Digest {
			out.changed[strings.ToLower(w.Path)] = true
		}
	}
	for _, w := range was.Written {
		// A path apart from a listed one in case only is a refresh's own renaming.
		// In lower case, as changed is keyed: strings.EqualFold folds more, and
		// a name it alone matches would be in neither.
		lower := strings.ToLower(w.Path)
		if !slices.ContainsFunc(now.Written, func(n model.WrittenFile) bool { return strings.ToLower(n.Path) == lower }) {
			out.gone = append(out.gone, w)
		}
	}
	return out
}

// lockAtBase is the lock's record held to the one at the merge base. Where
// none can be read, nothing is compared: lockBaseChecks says why.
func lockAtBase(ctx context.Context, l project.Loaded, ask ProjectAsk) lockSince {
	now := l.Records.Lock
	if now.ReleaseVersion() == "" {
		return lockSince{}
	}
	file := path.Join(l.Folder, project.LockPath)
	data, why, _, linked := fileAtBase(ctx, l, file, ask)
	if why != "" || linked != "" || data == nil {
		return lockSince{}
	}
	was, err := project.ReadLockRecord(file, data)
	if err != nil {
		return lockSince{}
	}
	return sinceLock(was, *now)
}

// placedAt is what stands at a path of the project: whether anything is there,
// why it is no plain file, and the error of a read that failed.
type placedAt func(path string) (there bool, why string, err error)

// removedRecords adds to out each file that is still there though its record
// was removed, whatever it holds: let by, its next edit would have no record at
// the merge base to differ from. A file that is gone is an opt-out or a
// refresh. Each path said is added to named.
func (a agentSay) removedRecords(now []model.WrittenFile, aside agentAside, at placedAt, out model.ProjectCheck) model.ProjectCheck {
	for _, w := range aside.since.gone {
		there, why, err := at(w.Path)
		file := path.Join(aside.folder, w.Path)
		switch {
		case err != nil:
			out = a.unchecked(out, model.CauseFile, err)
			continue
		case !there:
			continue
		}
		aside.named[w.Path] = true
		msg := file + " is still there, though its record was removed from the lock since the merge base"
		if why != "" {
			msg += ", and it " + why
		}
		out = a.finding(out, model.GateRenderingEdited, file, msg, w.Plugin, true)
		if !slices.ContainsFunc(now, func(n model.WrittenFile) bool { return n.Plugin == w.Plugin }) {
			last := &out.Findings[len(out.Findings)-1]
			last.Fix = a.shown("delete the file, or " + last.Fix)
		}
	}
	return out
}
