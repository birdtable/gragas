package coreapi

// The agent files of a project as check reads them (spec S15, S17): each file
// gragas wrote through a harness plugin is held to the lock's list and to what
// the lock's release renders now. A file that is only out of date is listed and
// fails nothing. Files that could not be
// held end it not ready.

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// agentChecks adds to out each file of the lock's list that is gone or was
// edited since it was written, and each one the release renders otherwise now.
// What could not be held is a row that names no tool and ends the run.
func agentChecks(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, rep BookReport, out model.ProjectCheck) model.ProjectCheck {
	names := rep.names
	held := l.Records.Lock
	since := lockAtBase(ctx, l, ask) // with no lock, nothing is gone from it
	if agentsHeld(l, rep.Book) {
		return heldAgentRows(l, held.WrittenFiles(), maskedShown(names), out)
	}
	if len(held.WrittenFiles()) == 0 && len(since.gone) == 0 {
		return out
	}
	out = byNumberRows(l, rep.Book, maskedShown(names), out)
	say := agentSay{line: ask.Line, names: names}
	unchecked := func(cause model.GateCause, err error) { out = say.unchecked(out, cause, err) }
	start := path.Join(string(l.Root), l.Folder)
	root, err := p.Tree.Open(start)
	if err != nil {
		unchecked(model.CauseFile, err)
		return out
	}
	// blocked holds, by harness, a file of it that is not there as a file: no
	// refresh of that harness can be planned over it
	named, blocked := map[string]bool{}, map[string]string{}
	for _, w := range held.Written {
		have, there, why, err := readPlaced(p.Tree, root, w.Path)
		at := path.Join(l.Folder, w.Path)
		now := ""
		if there {
			now = digest.Prefixed(have)
		}
		// no source is recorded for an agent file: a refresh says what is stale
		state := digest.Compare("", string(w.Digest), "", now)
		switch {
		case err != nil:
			unchecked(model.CauseFile, err)
			blocked[w.Plugin] = w.Path
		case why != "":
			blocked[w.Plugin] = w.Path
			out = say.finding(out, model.GateRenderingEdited, at, at+" "+why, w.Plugin, true)
		case state == digest.Missing:
			out = say.finding(out, model.GateRenderingMissing, at, at+" is not there, and gragas wrote it", w.Plugin, false)
		case state == digest.Edited:
			out = say.finding(out, model.GateRenderingEdited, at, at+" was edited since gragas wrote it", w.Plugin, true)
		default:
			continue
		}
		named[w.Path] = true
	}
	src := agentSource{root: root, start: start, lock: *held, ask: ask}
	if src.said, err = agentChanged(ctx, p.Owned, ask.NamesFile, l, rep.Book, dateOf(ask.Today)); err != nil {
		unchecked(model.CauseFile, err)
		return out
	}
	if src.pairs, err = src.said.withOwnPairs(ctx, ownOf{p, l, ask.OpenHistory}, projectExamples(l), rep.Book, dateOf(ask.Today), lockPairs(p, l, rep.Book)); err != nil {
		unchecked(model.CauseFile, err)
		return out
	}
	from := harnessesFrom{bundles: p.Bundles, line: ask.Line}
	aside := agentAside{folder: l.Folder, since: since, named: named}
	out = say.removedRecords(held.Written, aside, func(at string) (bool, string, error) {
		_, there, why, err := readPlaced(p.Tree, root, at)
		return there, why, err
	}, out)
	// a harness with no record left is not opened: its plugin may be gone too
	for _, name := range lockedIn(*held) {
		h, err := harnessAt(ctx, p.Trust, from, root, name)
		if err != nil {
			unchecked(model.CausePlugin, err)
			continue
		}
		// the file is said already, and does not end the run a second time
		if at, ok := blocked[name]; ok {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: say.shown("the other agent files of the harness plugin " + name +
				" were not held to what the release renders, until " + path.Join(l.Folder, at) + " is a file that can be read")})
			continue
		}
		src.open = append(src.open, h)
	}
	if len(src.open) == 0 {
		return out
	}
	if _, src.tables, src.joined, _, err = agentTables(ctx, p, l, ask); err != nil {
		unchecked(model.CausePlugin, err)
		return out
	}
	// what the release renders for the project is read over its tracked files
	if p.History, err = historyOf(ask.OpenHistory); err != nil {
		unchecked(model.CauseHistory, err)
		return out
	}
	return say.stale(ctx, p, src, aside, out)
}

// historyOf is the history open makes; an error where the run can open none.
func historyOf(open func() (port.History, error)) (port.History, error) {
	if open == nil {
		return nil, port.ErrUnavailable
	}
	return open()
}

// notGragasWrite says only what is known of a file whose record changed: an
// honest export before a later change of the project meets it too.
const notGragasWrite = "is not what gragas writes from this tree, though the lock's record of it changed since the merge base"

// agentSay says what check found of the agent files. The plugin's name and the
// file's path are the lock's, which a pull request can write: a line to type
// quotes them, and every sentence goes through the names mask.
type agentSay struct {
	line  LineMaker
	names *format.Names
}

func (a agentSay) shown(text string) string { return model.Shown(textSaid(a.names, text)) }

// unchecked adds the row of agent files that were not held. It ends the run,
// and where err has a line to type that cures it, the row says it.
func (a agentSay) unchecked(out model.ProjectCheck, cause model.GateCause, err error) model.ProjectCheck {
	row := model.NotChecked{Contract: true, Cause: cause}
	msg := "the agent files were not held to what the release renders: " + err.Error()
	r, ready := errors.AsType[*apply.NotReadyError](err)
	if ready && r.Hint != "" {
		hint, said := r.Hint, textSaid(a.names, r.Hint) == r.Hint
		// an approval line that holds a listed name is said as the one that
		// names nothing, and approves what the lock holds
		if !said && strings.HasPrefix(hint, "gragas plugin approve ") {
			hint, said = a.typed("gragas", "plugin", "approve", "--from-lock")
		}
		switch {
		case !said:
		case r.Advice:
			msg, row.Next = msg+"; "+hint, hint
		default:
			msg, row.Next = msg+"; type "+hint, hint
		}
	}
	if nr, ok := errors.AsType[*project.NotReady](err); ok && row.Next == "" && textSaid(a.names, nr.Next) == nr.Next {
		row.Next = nr.Next
	}
	// a harness that is not installed or not approved is cured by its own step,
	// and one whose step is not known or not said by the list of plugins
	if cause == model.CausePlugin && row.Next == "" {
		row.Next = "gragas plugin list"
	}
	row.Msg = a.shown(msg)
	out.NotChecked = append(out.NotChecked, row)
	return out
}

// typed is argv as a line to type; false where a word holds a login or a listed
// name, since the line would name nothing real, and where there is
// no line maker or it makes none.
func (a agentSay) typed(argv ...string) (string, bool) {
	if a.line == nil || slices.ContainsFunc(argv, func(w string) bool { return textSaid(a.names, w) != w }) {
		return "", false
	}
	line, err := a.line(argv)
	return line, err == nil
}

// agentAside is what the refresh is read against: the folder of the project,
// what the lock's record is since the merge base, and the files that are
// findings.
type agentAside struct {
	folder string
	since  lockSince
	named  map[string]bool
}

// stale adds to out each file a refresh of src would write or remove,
// those of named aside, which are findings already.
func (a agentSay) stale(ctx context.Context, p port.Ports, src agentSource, aside agentAside, out model.ProjectCheck) model.ProjectCheck {
	files, err := agentsFrom(ctx, p, src)
	if err != nil {
		cause := model.CausePlugin
		if _, file := errors.AsType[agentFileFault](err); file {
			cause = model.CauseFile
		}
		return a.unchecked(out, cause, err)
	}

	return a.renderings(files, src.lock, aside, out)
}

// renderings adds to out each file that files writes otherwise than it is,
// those of named aside. One whose record changed since the merge base is an
// edited rendering, which fails.
func (a agentSay) renderings(files agentFiles, lock model.LockRecord, aside agentAside, out model.ProjectCheck) model.ProjectCheck {
	folder, since, named := aside.folder, aside.since, aside.named
	listed := map[string]string{}
	for _, w := range files.written {
		listed[w.Path] = w.Plugin
	}
	for _, w := range lock.Written {
		listed[w.Path] = w.Plugin
	}
	for _, t := range files.targets {
		if named[t.Path] {
			continue
		}
		at := path.Join(folder, t.Path)
		if since.changed[strings.ToLower(t.Path)] {
			out = a.finding(out, model.GateRenderingEdited, at, at+" "+notGragasWrite, listed[t.Path], false)
			continue
		}
		// a removed record's file that is there is said already
		if since.removed(t.Path) {
			if t.Before == "" && !t.Delete {
				out = a.finding(out, model.GateRenderingMissing, at, at+" is not there, and its record was removed from the lock since the merge base", listed[t.Path], false)
			}
			continue
		}
		says := at + " is out of date: the release or the project's own files changed, and it renders otherwise now"
		switch {
		case t.Delete:
			says = at + " is out of date: the release or the project's own files changed, and it renders no more"
		case t.Before == "":
			says = at + " is not there yet, and the release renders it"
		}
		// with no lock to compare, an edit of both cannot be told apart
		if !since.compared && t.Before != "" {
			says += ", or the file and the lock's record of it were edited together"
		}
		out = a.finding(out, model.GateRenderingStale, at, says, listed[t.Path], false)
	}
	return out
}

// finding adds the finding of an agent file at the path at from the root,
// mended by a refresh of its harness. A refresh writes no file that was edited
// or is no plain file, so moved says to move it away first.
func (a agentSay) finding(out model.ProjectCheck, kind model.GateKind, at, msg, harness string, moved bool) model.ProjectCheck {
	fix := "opt the harness in again to write it again"
	if line, ok := a.typed("gragas", "init", "--agents", harness, "--apply"); ok {
		fix = "type " + line + " to write it again"
	}
	if moved {
		first := "move the edited file away, then "
		if path, ok := a.typed(at); ok {
			first = "move " + path + " away, then "
		}
		fix = first + fix
	}
	out.Findings = append(out.Findings, gateFinding(kind, "file "+a.shown(at), a.shown(at), 0, a.shown(msg), a.shown(fix)))
	return out
}
