package coreapi

// gragas leave: a project stops following its rulebook. What gragas wrote goes
// where it still is as it was written, the lock last, and everything else stays
// and is named. No tool is started, nothing is fetched and no approval is asked
// for: a release that is not on this machine only makes the plan say less.

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// leaveLine is the command, as a plan names it for another folder.
const leaveLine = "gragas leave"

// Leave is the change that takes out what gragas wrote in the project whose
// folder is ask.Root. With keep, the placed files of the linters stay, without
// gragas's line at their top. A folder with no record of gragas has nothing to
// do. No folder is removed: the ones it empties are named.
func Leave(p port.Ports, ask model.ChangeAsk, la LedgerAsk, keep bool) (*Change, error) {
	mask, err := planWords(p.Owned, la.Project.NamesFile)
	if err != nil {
		return nil, err
	}
	var cur leaveRun
	var idle func(say func(string) string) string
	var sections []model.Section
	ch := NewChange(p, ask.Root, Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		ScopeFrom: func() []string { return leaveScope(p.Tree, ask.Root) },
		Plan: func(ctx context.Context) (model.Plan, error) {
			cur, idle, sections = leaveRun{p: p, root: ask.Root, la: la, keep: keep, say: mask}, nil, nil
			there, err := leaveRecordsThere(p.Tree, ask.Root)
			if err != nil {
				return model.Plan{}, leaveStopped(err, mask)
			}
			if len(there) == 0 {
				idle, err = cur.noRecord(ctx)
				return model.Plan{}, leaveStopped(err, mask)
			}
			if !slices.Contains(there, projectLockPath) {
				return model.Plan{}, lockGone(there, mask)
			}
			if err := cur.read(ctx); err != nil {
				return model.Plan{}, leaveStopped(err, mask)
			}
			sections = inBothForms(mask, cur.sections)
			return model.Plan{Delta: cur.delta(), Inputs: cur.inputs, Sections: sections}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur.out.Targets, nil },
	})
	ch.unchanged = func() string {
		if idle == nil {
			return ""
		}
		return idle(mask)
	}
	ch.notes = func() []string { return leaveNotes(cur.doubtsSaid(mask), sections) }
	ch.closing = func() (string, string) { return emptiedSaid(cur.out.Emptied, mask), "" }
	return ch, nil
}

// leaveStopped is err as the run ends on it. A refusal and leaveUnread say their
// names as they may be said; any other error may quote a path, and is said by say.
func leaveStopped(err error, say func(string) string) error {
	if err == nil {
		return nil
	}
	_, refused := errors.AsType[*apply.RefusedError](err)
	_, said := errors.AsType[*maskedError](err)
	if refused || said {
		return err
	}
	return &maskedError{err: err, text: say(err.Error())}
}

// leaveUnread is err, the failed read of what the lock lists at the path at: its
// folders are said one by one, so that a hidden name leaves the others to be read.
func leaveUnread(at string, err error, say func(string) string) error {
	why := err
	if cause := errors.Unwrap(err); cause != nil {
		why = cause
	}
	return &maskedError{err: err, text: shownParts("/", at, say) + " could not be read: " + say(why.Error())}
}

// leaveRecords are the files that say a project follows a rulebook, and that no
// list holds a digest of. The pin and the lock are the last of them.
func leaveRecords() []string {
	return []string{weakerRecordPath, format.ProjectHistoryFile, projectStatePath, holdsPath(), projectPinPath, projectLockPath}
}

func holdsPath() string { return ".gragas/" + holdsIgnoreName }

// leaveScope is every file leaving may take or write: the records, the two files
// for git, and what the lock lists as it is when the plan is made. A lock that
// cannot be read lists none, and the plan refuses it.
func leaveScope(tree port.Tree, root model.Root) []string {
	out := append(leaveRecords(), stateIgnorePath, recordsAttributesPath)
	lock, _, err := projectLockRecord(tree, root)
	if err != nil {
		return out
	}
	for _, f := range lock.Tools {
		out = append(out, f.Path)
	}
	for _, w := range lock.Written {
		out = append(out, w.Path)
	}
	return out
}

// leaveRecordsThere are the records that stand in root, whatever each is.
func leaveRecordsThere(tree port.Tree, root model.Root) ([]string, error) {
	var out []string
	for _, at := range leaveRecords() {
		_, there, _, err := readPlaced(tree, root, at)
		if err != nil {
			return nil, err
		}
		if there {
			out = append(out, at)
		}
	}
	return out, nil
}

// lockGone refuses a project whose lock is not there: nothing else says which
// files gragas wrote.
func lockGone(there []string, say func(string) string) error {
	names := make([]string, len(there))
	for i, at := range there {
		names[i] = shownParts("/", at, say)
	}
	files := strings.Join(names, ", ")
	return &apply.RefusedError{
		Reason: "the project has " + files + " and no " + projectLockPath + ", which lists what gragas wrote: without it nothing tells those files from your own",
		Hint:   "take " + projectLockPath + " back from the project's git history, or delete " + files + " by hand, then type " + leaveLine + " again", Advice: true}
}

// noRecord is what is said of a folder that holds no record of gragas: nil where
// there is nothing to say, and a refusal where projects lie below it, since one
// of them may be meant.
func (r *leaveRun) noRecord(ctx context.Context) (func(say func(string) string) string, error) {
	below, err := r.below(ctx)
	if ended := ctx.Err(); ended != nil {
		return nil, ended
	}
	if err != nil {
		return nil, err
	}
	if len(below) > 0 {
		names := make([]string, len(below))
		for i, dir := range below {
			names[i] = shownParts("/", dir, r.say)
		}
		return nil, &apply.RefusedError{Reason: "this folder has no " + projectLockPath + " of its own, and leaving takes one project at a time: there are projects in " + strings.Join(names, ", "),
			Hint: "go to the folder of the project that leaves, one of " + strings.Join(names, ", ") + ", and type " + leaveLine + " there", Advice: true}
	}
	at, found := r.around()
	if !found {
		return nil, nil
	}
	return func(say func(string) string) string {
		where := "the repository's root"
		if at != "" {
			where = shownParts("/", at, say)
		}
		return "the project around this folder is in " + where + ": type " + leaveLine + " there to take it out"
	}, nil
}

// delta is a change for each file that is taken or written.
func (r *leaveRun) delta() model.Delta {
	var out model.Delta
	for _, t := range r.out.Targets {
		c := model.Change{Entity: "file:" + t.Path, Field: "content", Before: "written by gragas"}
		if !t.Delete {
			c.After = "without gragas's line at its top"
		}
		out.Changes = append(out.Changes, c)
	}
	return out
}

// refusedFiles is err as the run ends on it, where it names files in the way.
func refusedFiles(err error, say func(string) string) error {
	refused, ok := errors.AsType[*project.PlaceRefused](err)
	if !ok {
		return err
	}
	var why, move []string
	twice := false
	for _, f := range refused.Files {
		at := shownParts("/", f.Path, say)
		why = append(why, at+" "+f.Why)
		if f.Why == project.LeaveTwice {
			twice = true
		} else {
			move = append(move, at)
		}
	}
	hint := "move " + strings.Join(move, " and ") + " away, then type " + leaveLine + " again"
	if twice {
		hint = "take " + projectLockPath + " back from the project's git history, from before it had a path twice, then type " + leaveLine + " again"
	}
	return &apply.RefusedError{Reason: "nothing is taken out: " + strings.Join(why, "; "), Hint: hint, Advice: true}
}
