package coreapi

// What a leaving reads: the lock, what stands at each path it lists, the records
// beside it, and the release where this machine has it.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// leaveRun is one reading of a project that leaves, and what is judged of it.
type leaveRun struct {
	p    port.Ports
	root model.Root
	la   LedgerAsk
	keep bool
	// owns is the tool of each file of the project's own settings, by its path
	owns map[string]string
	say  func(string) string

	lock   model.LockRecord
	ask    project.LeaveAsk
	inputs []model.Input
	// pin is the project's pin, and pinned whether it could be read.
	pin    model.Pin
	pinned bool
	// findings are those the record of old findings counts, and lines how many
	// lines that record and the history have.
	findings int
	lines    map[string]int
	from     leavesRelease
	// record is the record of weaker lines, empty where it does not read
	record project.WeakerRecord
	out    project.Leave
	// lost are the records git has no copy of as they are, and nested the
	// projects below this one; unlooked is why those could not be looked for.
	lost, nested []string
	unlooked     string
}

// leavesRelease is what the release the lock holds says of what leaves.
type leavesRelease struct {
	// unread is why the release could not be read, and unlined why its lines
	// could not, "" for what was read.
	unread, unlined string
	rules           []string
	lines           []model.WiringLine
	remove          []model.WiringRemoved
	// jobs are the workflows with the job init gives whole, and plain the calls
	// of check in the other CI files that are not the line init gives.
	jobs  []leftJob
	plain []model.WiringPlain
}

// unsaid is why the lines the release asked for are not all known, "" where they
// are.
func (l leavesRelease) unsaid() string {
	return strings.Join(slices.DeleteFunc([]string{l.unread, l.unlined}, func(why string) bool { return why == "" }), "; ")
}

// leftJob is a workflow with the job init gives, and whether it has no other.
type leftJob struct {
	file  string
	alone bool
}

// read reads the whole project and judges it.
func (r *leaveRun) read(ctx context.Context) error {
	lock, _, err := projectLockRecord(r.p.Tree, r.root)
	if _, said := errors.AsType[*apply.RefusedError](err); err != nil && !said {
		return &apply.RefusedError{Reason: r.say(err.Error()) + ": without the lock nothing tells what gragas wrote from your own files",
			Hint: "take " + projectLockPath + " back from the project's git history, then type " + leaveLine + " again", Advice: true}
	} else if err != nil {
		return err
	}
	r.lock, r.lines = lock, map[string]int{}
	r.ask = project.LeaveAsk{Lock: lock, KeepSettings: r.keep, Read: map[string]project.LeaveRead{}, Entries: map[string][]string{}}
	if err := r.files(); err != nil {
		return err
	}
	if err := r.records(); err != nil {
		return err
	}
	if r.ask.At, err = harnessesAtHand(ctx, r.p, r.root, lockedIn(lock)); err != nil {
		return err
	}
	r.ask.Own = r.own()
	if err := r.release(ctx); err != nil {
		return err
	}
	if r.out, err = project.PlanLeave(r.ask); err != nil {
		return refusedFiles(err, r.say)
	}
	r.lost = r.notInGit(ctx)
	if r.nested, err = r.below(ctx); err != nil {
		r.unlooked = err.Error()
	}
	return ctx.Err()
}

// files reads what stands at every path that may go, and the names beside each.
func (r *leaveRun) files() error {
	paths := append(leaveRecords(), stateIgnorePath, recordsAttributesPath)
	for _, f := range r.lock.Tools {
		paths = append(paths, f.Path)
	}
	for _, w := range r.lock.Written {
		paths = append(paths, w.Path)
	}
	inWay := false
	for _, at := range paths {
		if _, read := r.ask.Read[at]; read {
			continue
		}
		data, there, why, err := readPlaced(r.p.Tree, r.root, at)
		if err != nil {
			return leaveUnread(at, err, r.say)
		}
		r.ask.Read[at] = project.LeaveRead{Data: data, There: there, Why: why}
		in := model.Input{Path: at}
		if why != "" {
			inWay = true
			continue
		}
		if there {
			in.Digest = apply.DigestBytes(data)
		}
		r.inputs = append(r.inputs, in)
	}
	if inWay {
		// the whole is refused, and a folder may be behind a link
		return nil
	}
	return r.entries()
}

// entries reads the names in each folder that holds a path that may go, and in
// each folder around one. The project's own folder is never emptied, so it is not
// read.
func (r *leaveRun) entries() error {
	repo, err := r.p.Tree.FS(r.root)
	if err != nil {
		return fmt.Errorf("the project's folder could not be read: %w", err)
	}
	for at := range r.ask.Read {
		for dir := path.Dir(at); dir != "."; dir = path.Dir(dir) {
			if _, read := r.ask.Entries[dir]; read {
				break
			}
			found, err := fs.ReadDir(repo, dir)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return leaveUnread(dir, err, r.say)
			}
			names := make([]string, len(found))
			for i, e := range found {
				names[i] = e.Name()
			}
			r.ask.Entries[dir] = names
		}
	}
	return nil
}

// records says of each record whether it reads as one gragas wrote, and counts
// what goes with it.
func (r *leaveRun) records() error {
	fault := func(at string, read func(data []byte) error) project.LeaveRecord {
		now := r.ask.Read[at]
		if !now.There || now.Why != "" {
			return project.LeaveRecord{Path: at}
		}
		if err := read(now.Data); err != nil {
			return project.LeaveRecord{Path: at, Fault: err.Error()}
		}
		r.lines[at] = lineCount(now.Data)
		return project.LeaveRecord{Path: at}
	}
	var stop error
	r.ask.Records = []project.LeaveRecord{
		fault(weakerRecordPath, func(data []byte) error {
			record, err := parseRecord(r.p.Owned, r.la.Project.NamesFile, weakerRecordPath, data)
			if err == nil {
				r.record = record
			}
			for _, row := range record.Findings {
				r.findings += row.Count
			}
			return unlike(err)
		}),
		fault(format.ProjectHistoryFile, func([]byte) error {
			_, findings, err := format.ReadHistory(r.p.Tree, r.p.Schema, r.root, path.Dir(format.ProjectHistoryFile))
			if err != nil {
				stop = fmt.Errorf("%s could not be read: %w", format.ProjectHistoryFile, err)
				return stop
			}
			if len(findings) > 0 {
				return unlike(errors.New(findings[0].Msg))
			}
			return nil
		}),
		fault(projectStatePath, func(data []byte) error {
			_, err := parseState(r.p.Owned, r.la.Project.NamesFile, projectStatePath, data)
			return unlike(err)
		}),
		fault(holdsPath(), func(data []byte) error {
			if r.la.Project.Releases.Contracts == nil {
				return errors.New("could not be judged: this build has no schema to read it by")
			}
			_, err := contract.ReadHolds(data, contract.Schemas{Check: r.la.Project.Releases.Contracts, Files: r.p.Assets, Say: r.say})
			return unlike(err)
		}),
	}
	r.ask.GitFiles = []project.LeaveGitFile{
		{Path: stateIgnorePath, Want: []byte(stateIgnoreText()), Speaks: []string{stateIgnoreName, holdsIgnoreName, strings.TrimSuffix(runsIgnoreName(), "/")}},
		{Path: recordsAttributesPath, Want: []byte(recordsAttributesText()), Speaks: recordsHeld()},
	}
	r.ask.Last = []project.LeaveRecord{
		fault(projectPinPath, func(data []byte) error {
			var err error
			r.pin, err = project.ParsePin(r.p.FileNames, projectPinPath, data)
			r.pinned = err == nil
			return unlike(err)
		}),
		{Path: projectLockPath},
	}
	return stop
}

// unlike is why a record that did not read stays, nil for one that did.
func unlike(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("does not read as gragas writes it: %w", err)
}

// lineCount is how many lines data has, the last one with no line end too.
func lineCount(data []byte) int {
	n := strings.Count(string(data), "\n")
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// own says why each file of the project's own in .gragas/ stays.
func (r *leaveRun) own() map[string]string {
	files := r.la.Project.Files
	out := map[string]string{
		project.SettingsPath: "holds the project's own settings",
		proof.RunsDir:        "holds the runs the project recorded",
	}
	for at, why := range map[string]string{
		files.Checks:   "holds the checks the project made itself",
		files.Layout:   "is the layout the project wrote",
		files.Owners:   "is the project's own list of owners",
		files.Manifest: "is what the project says of itself",
	} {
		if at != "" {
			out[at] = why
		}
	}
	return out
}
