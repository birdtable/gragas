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
	out      project.Leave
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
			_, err := project.ParseState(projectStatePath, data)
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
	for tool, name := range places.owns {
		r.ask.Own[path.Join(".gragas", presetsDir, tool, name)] = "holds the project's own settings for " + tool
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

// notInGit are the records that go and that no commit holds as they are, so that
// nothing brings them back. A repository that cannot be asked holds none.
func (r *leaveRun) notInGit(ctx context.Context) []string {
	var paths []string
	for _, f := range r.out.Goes {
		if slices.Contains([]string{projectPinPath, weakerRecordPath, format.ProjectHistoryFile}, f.Path) {
			paths = append(paths, f.Path)
		}
	}
	held, err := r.inHead(ctx, paths)
	if err != nil {
		return paths
	}
	return slices.DeleteFunc(paths, func(at string) bool { return held[at] })
}

// inHead says of each of paths whether the commit the project stands on holds it
// with the bytes it has now.
func (r *leaveRun) inHead(ctx context.Context, paths []string) (map[string]bool, error) {
	history, err := historyOf(r.la.Project.OpenHistory)
	if err != nil {
		return nil, err
	}
	top, err := r.p.Tree.Locate(string(r.root), ".git")
	if err != nil {
		return nil, err
	}
	folder, err := project.FolderBelow(r.p.Tree, string(r.root))
	if err != nil {
		return nil, fmt.Errorf("find the project in its repository: %w", err)
	}
	tracked, err := history.Files(ctx, top, "HEAD")
	if err != nil {
		return nil, err
	}
	at := make([]string, len(paths))
	for i, p := range paths {
		at[i] = path.Join(folder, p)
	}
	now, err := history.WorkObjects(ctx, top, at)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for i, p := range paths {
		out[p] = now[i] != "" && slices.ContainsFunc(tracked, func(e model.Entry) bool { return e.Path == at[i] && !e.Link && e.Object == now[i] })
	}
	return out, nil
}

// below are the folders of the projects below this one, one whose pin does not
// read among them: by git's list of the files, and by a walk of the folders where
// git has none.
func (r *leaveRun) below(ctx context.Context) ([]string, error) {
	paths, listed := workPaths(ctx, r.p.Tree, r.root, r.la.Project.OpenHistory)
	if !listed {
		repo, err := r.p.Tree.FS(r.root)
		if err != nil {
			return nil, fmt.Errorf("look for projects below this folder: %w", err)
		}
		if paths, _, err = repoPaths(ctx, repo, r.root, "", nil); err != nil {
			return nil, fmt.Errorf("look for projects below this folder: %w", err)
		}
	}
	found := project.NestedOf(r.p.Tree, r.p.FileNames, project.Loaded{Root: r.root, PinPath: projectPinPath}, paths)
	out := slices.Clone(found.Projects)
	for _, f := range found.Refused {
		out = append(out, f.Path)
	}
	slices.Sort(out)
	return out, nil
}

// around is the folder of the nearest project around this one, from the
// repository's root and "" for the root itself, and whether there is one.
func (r *leaveRun) around() (string, bool) {
	top, err := r.p.Tree.Locate(string(r.root), ".git")
	if err != nil {
		return "", false
	}
	here, err := project.FolderBelow(r.p.Tree, string(r.root))
	if err != nil {
		return "", false
	}
	for here != "" && here != "." {
		here = path.Dir(here)
		if _, err := r.p.Tree.Stat(top, path.Join(here, projectLockPath)); err == nil {
			return strings.TrimPrefix(here, "."), true
		}
	}
	return "", false
}
