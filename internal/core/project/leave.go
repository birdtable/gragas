package project

import (
	"bytes"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// LeaveAsk is what a project that leaves gragas has, read before anything is
// judged. Every path is relative to the folder that holds .gragas/.
type LeaveAsk struct {
	Lock model.LockRecord
	// Read is what stands at each path the lock lists, and at each of Records,
	// GitFiles and Last.
	Read map[string]LeaveRead
	// Roots are the names a file of the release's tools may have in the folder
	// itself, nil where the release could not be read: the lock is then all
	// that says a file there was placed.
	Roots map[string]string
	// At is what each harness whose plugin is at hand says of its files.
	At map[string]plugin.HarnessSpec
	// KeepSettings leaves the placed linter files, without their first line.
	KeepSettings bool
	// Records go after the listed files, in this order, then GitFiles, then
	// Last: the pin, and the lock as the very last, so that a run that was
	// ended still finds the list of what is left to take.
	Records  []LeaveRecord
	GitFiles []LeaveGitFile
	Last     []LeaveRecord
	// Entries are the names in each folder that holds a path of Read, and in
	// each folder around one.
	Entries map[string][]string
	// Own says of a path in .gragas/ that is the project's own why it stays.
	Own map[string]string
}

// LeaveRead is what stands at one path. Why is why it is no plain file of the
// project, "" for one that is or that is not there.
type LeaveRead struct {
	Data  []byte
	There bool
	Why   string
}

// LeaveRecord is a file gragas alone writes and no list holds a digest of. Fault
// is why it does not read as one, "" where it does.
type LeaveRecord struct{ Path, Fault string }

// LeaveGitFile is a file gragas writes for git in .gragas/: the bytes it writes,
// and the names in .gragas/ that it speaks of.
type LeaveGitFile struct {
	Path   string
	Want   []byte
	Speaks []string
}

// LeaveFile is one file of a leaving, and what is said of it.
type LeaveFile struct{ Path, Why string }

// Leave is what leaving does to a project. No file is in it for its name or its
// first line alone.
type Leave struct {
	// Targets are the files taken out and, with KeepSettings, those written
	// without their first line, in the order they are done.
	Targets []model.Target
	// Goes are the files taken out, Kept the placed files KeepSettings leaves,
	// Stays every other file that is left, and Gone the listed ones that were
	// not there.
	Goes, Kept, Stays []LeaveFile
	Gone              []string
	// Emptied are the folders that hold nothing after it, the inner ones first.
	Emptied []string
}

// What a leaving says of a file.
const (
	leaveEdited    = "was edited since gragas wrote it"
	leaveUnplaced  = "is in the lock's list and is no file the release places"
	leaveUnlisted  = "is in no list of what gragas wrote"
	leaveNoRelease = "which the release is not here to confirm"
	leaveNoHeader  = "stays as it is: its first line is not gragas's own line alone"
	leaveHeader    = "stays, without gragas's line at its top"
	leaveGitEdited = "does not hold what gragas writes there"
)

// LeaveTwice is why a leaving refuses a path the lock has twice, which no moving
// of the file mends.
const LeaveTwice = "is in the lock twice, by names a disk may read as one"

// PlanLeave judges each file gragas could have written in a project: one that
// still has the bytes a list holds goes, and so does a record that reads as
// gragas's own. A changed one stays and is named. A listed path or a record that
// is no plain file of the project refuses the whole with a *PlaceRefused, which
// names each: what it leads to may be anyone's.
func PlanLeave(ask LeaveAsk) (Leave, error) {
	if refused := leaveRefused(ask); refused != nil {
		return Leave{}, refused
	}
	var out Leave
	out.placed(ask)
	out.harnesses(ask)
	slices.SortFunc(out.Targets, func(a, b model.Target) int { return strings.Compare(a.Path, b.Path) })
	for _, r := range ask.Records {
		out.record(ask, r)
	}
	for _, f := range ask.GitFiles {
		out.gitFile(ask, f)
	}
	for _, r := range ask.Last {
		out.record(ask, r)
	}
	out.folders(ask)
	return out, nil
}

// leaveRefused names each path that is no plain file, and each the lock has twice
// where a disk reads names without regard to case; nil where there is none.
func leaveRefused(ask LeaveAsk) error {
	var paths []string
	for _, f := range ask.Lock.Tools {
		paths = append(paths, f.Path)
	}
	for _, w := range ask.Lock.Written {
		paths = append(paths, w.Path)
	}
	refused := &PlaceRefused{}
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[strings.ToLower(p)] {
			refused.Files = append(refused.Files, PlaceRefusal{Path: p, Why: LeaveTwice})
		}
		seen[strings.ToLower(p)] = true
	}
	for p, r := range ask.Read {
		if r.Why != "" {
			refused.Files = append(refused.Files, PlaceRefusal{Path: p, Why: r.Why})
		}
	}
	if len(refused.Files) == 0 {
		return nil
	}
	slices.SortFunc(refused.Files, func(a, b PlaceRefusal) int { return strings.Compare(a.Path+"\x00"+a.Why, b.Path+"\x00"+b.Why) })
	return refused
}

// placed judges the tool files of the lock.
func (l *Leave) placed(ask LeaveAsk) {
	for _, f := range ask.Lock.Tools {
		now := ask.Read[f.Path]
		root := !Placed(f.Path)
		_, known := ask.Roots[f.Path]
		switch {
		case !now.There:
			l.Gone = append(l.Gone, f.Path)
		case ask.judgesElse(f.Path):
		case !PlacedEntry(f.Path), root && ask.Roots != nil && !known, gitName(f.Path):
			l.stays(f.Path, leaveUnplaced)
		case !AsPlaced(now.Data, f.Digest):
			l.stays(f.Path, leaveEdited)
		case ask.KeepSettings:
			l.keep(f.Path, now.Data)
		case root && ask.Roots == nil:
			l.goes(f.Path, now.Data, leaveNoRelease)
		default:
			l.goes(f.Path, now.Data, "")
		}
	}
}

// judgesElse is whether p is a record or a file for git, which is judged as that
// even where the lock lists it as a placed file.
func (ask LeaveAsk) judgesElse(p string) bool {
	return slices.ContainsFunc(slices.Concat(ask.Records, ask.Last), func(r LeaveRecord) bool { return r.Path == p }) ||
		slices.ContainsFunc(ask.GitFiles, func(f LeaveGitFile) bool { return f.Path == p })
}

// gitName is whether git reads the file at p as its own.
func gitName(p string) bool {
	return OfGragasOrGit(p) && !Placed(p) || strings.HasPrefix(strings.ToLower(path.Base(p)), ".git")
}

// keep leaves the placed file at p, and takes gragas's line off its top.
func (l *Leave) keep(p string, data []byte) {
	rest, ok := withoutMark(data)
	if !ok {
		l.Kept = append(l.Kept, LeaveFile{Path: p, Why: leaveNoHeader})
		return
	}
	l.Kept = append(l.Kept, LeaveFile{Path: p, Why: leaveHeader})
	l.Targets = append(l.Targets, model.Target{Path: p, Before: model.Digest(digest.Prefixed(data)), Data: rest})
}

// withoutMark is data without its first line, where that is a comment sign and
// the mark of a built file and nothing else.
func withoutMark(data []byte) ([]byte, bool) {
	first, rest, more := bytes.Cut(data, []byte("\n"))
	line := strings.TrimSuffix(string(first), "\r")
	if !more || line != "// "+model.PresetMark && line != "# "+model.PresetMark {
		return nil, false
	}
	return rest, true
}

// harnesses judges the files of every harness of the lock, as an opt-out of all
// of them does.
func (l *Leave) harnesses(ask LeaveAsk) {
	held, of := map[string]model.Digest{}, map[string]string{}
	var names []string
	for _, w := range ask.Lock.Written {
		of[w.Path] = w.Plugin
		names = append(names, w.Plugin)
		now := ask.Read[w.Path]
		if !now.There {
			l.Gone = append(l.Gone, w.Path)
			continue
		}
		held[w.Path] = model.Digest(digest.Prefixed(now.Data))
	}
	out := PlanAgentRemoval(ask.Lock.Written, names, held, ask.At)
	for _, t := range out.Targets {
		why := ""
		if _, here := ask.At[of[t.Path]]; !here {
			why = "which the plugin " + of[t.Path] + " is not here to confirm"
		}
		l.goes(t.Path, ask.Read[t.Path].Data, why)
	}
	for _, p := range out.Edited {
		l.stays(p, leaveEdited)
	}
	for _, p := range out.Left {
		why := "is in the lock's list and is no file the plugin " + of[p] + " writes"
		if _, here := ask.At[of[p]]; !here {
			why = "is in the lock's list, and the plugin " + of[p] + " is not here to confirm it as its own"
		}
		l.stays(p, why)
	}
}

// record judges a file that no list holds a digest of.
func (l *Leave) record(ask LeaveAsk, r LeaveRecord) {
	now := ask.Read[r.Path]
	switch {
	case !now.There:
	case r.Fault != "":
		l.stays(r.Path, r.Fault)
	default:
		l.goes(r.Path, now.Data, "")
	}
}

// gitFile judges a file gragas writes for git, once every file it could speak of
// is judged.
func (l *Leave) gitFile(ask LeaveAsk, f LeaveGitFile) {
	now := ask.Read[f.Path]
	if !now.There {
		return
	}
	if !bytes.Equal(OneLineEnd(now.Data), f.Want) {
		l.stays(f.Path, leaveGitEdited)
		return
	}
	dir := path.Dir(f.Path)
	last := map[string]bool{}
	for _, r := range ask.Last {
		last[r.Path] = r.Fault == ""
	}
	for _, name := range f.Speaks {
		p := path.Join(dir, name)
		if slices.Contains(ask.Entries[dir], name) && !l.takes(p) && !last[p] {
			l.stays(f.Path, "speaks of "+p+", which stays")
			return
		}
	}
	l.goes(f.Path, now.Data, "")
}

// folders names each folder that is empty once the targets are done, and each
// file in .gragas/ that stays and was not named yet.
func (l *Leave) folders(ask LeaveAsk) {
	dirs := make([]string, 0, len(ask.Entries))
	for dir := range ask.Entries {
		if dir != "." {
			dirs = append(dirs, dir)
		}
	}
	// A folder is after every folder in it.
	slices.SortFunc(dirs, func(a, b string) int { return strings.Compare(b, a) })
	named := map[string]bool{}
	for _, f := range slices.Concat(l.Kept, l.Stays) {
		named[f.Path] = true
	}
	for _, dir := range dirs {
		left, took := 0, false
		for _, name := range ask.Entries[dir] {
			p := path.Join(dir, name)
			_, looked := ask.Entries[p]
			switch {
			case l.takes(p) || slices.Contains(l.Emptied, p):
				took = true
				continue
			case !looked && !named[p] && (dir == ownFolder || strings.HasPrefix(dir, ownFolder+"/")):
				why, own := ask.Own[p]
				if !own {
					why = leaveUnlisted
				}
				l.stays(p, why)
			}
			left++
		}
		if left == 0 && took {
			l.Emptied = append(l.Emptied, dir)
		}
	}
	slices.SortFunc(l.Stays, func(a, b LeaveFile) int { return strings.Compare(a.Path, b.Path) })
	slices.Sort(l.Gone)
}

// ownFolder is the folder of gragas's own files in a project.
const ownFolder = ".gragas"

func (l *Leave) takes(p string) bool {
	return slices.ContainsFunc(l.Targets, func(t model.Target) bool { return t.Path == p && t.Delete })
}

func (l *Leave) goes(p string, data []byte, why string) {
	l.Goes = append(l.Goes, LeaveFile{Path: p, Why: why})
	l.Targets = append(l.Targets, model.Target{Path: p, Before: model.Digest(digest.Prefixed(data)), Delete: true})
}

func (l *Leave) stays(p, why string) { l.Stays = append(l.Stays, LeaveFile{Path: p, Why: why}) }

// GivenJob says whether the workflow data has the job init gives whole, by its
// name and a step of it that runs gragas, and whether it has no other job. One
// that does not parse has none.
func GivenJob(data []byte) (given, alone bool) {
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return false, false
	}
	jobs := sub(top, "jobs")
	for _, step := range ordered.Maps(sub(jobs, "gragas").List("steps")) {
		for line := range strings.Lines(step.Str("run")) {
			if strings.HasPrefix(strings.TrimSpace(line), "gragas ") {
				return true, len(jobs.Keys()) == 1
			}
		}
	}
	return false, false
}
