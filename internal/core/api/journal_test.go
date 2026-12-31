package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-shell/shell"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// The project's folder name is something the journal's answers must never
// carry: the journal speaks of a root by its digest.
const workDir = "/work/the-workDir-project"

func journalDigestOf(s string) string { return string(apply.DigestBytes([]byte(s))) }

// journalWorld is a root holding files and a file journal of the runs a test
// makes by hand, through the journal's own port, as the write path makes them.
type journalWorld struct {
	t      *testing.T
	w      *porttest.World
	root   model.Root
	ports  port.Ports
	before map[string]map[string]string // run, then path, then the bytes before it
	copies map[string]map[string]string // the kept copies planted, by folder
}

func newJournalWorld(t *testing.T, files map[string]string) *journalWorld {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Instant(time.Unix(now, 0))
	w.SeedTerminal(porttest.Term{})
	root := w.Seed(workDir, files)
	return &journalWorld{t: t, w: w, root: root, ports: w.Ports(), before: map[string]map[string]string{}, copies: map[string]map[string]string{}}
}

// A step is one write of a run: the bytes a file is given, or none to take it
// away.
type step struct {
	path, data string
	remove     bool
}

func put(p, data string) step { return step{path: p, data: data} }

// run makes the run id at the instant at, with the steps, and ends it as
// outcome says: "done", "rolled back", or "" to leave it open, as a process
// that died leaves it.
func (j *journalWorld) run(id, outcome string, at int64, steps ...step) {
	j.t.Helper()
	extra, err := apply.ExtraBytes(model.RunExtra{Command: "gragas test", Plan: "sha256:plan-" + id, Engine: "t"})
	if err != nil {
		j.t.Fatal(err)
	}
	j.w.Instant(time.Unix(at, 0))
	defer j.w.Instant(time.Unix(now, 0))
	ch, err := j.ports.FileJournal.Begin(j.root, id, extra)
	if err != nil {
		j.t.Fatal(err)
	}
	j.before[id] = map[string]string{}
	for _, s := range steps {
		if old, there := j.w.File(j.root, s.path); there {
			if _, seen := j.before[id][s.path]; !seen {
				j.before[id][s.path] = old
			}
		}
		if s.remove {
			err = ch.Remove(s.path)
		} else {
			err = ch.Replace(s.path, []byte(s.data), "")
		}
		if err != nil {
			j.t.Fatal(err)
		}
	}
	switch outcome {
	case "done":
		err = ch.Done()
	case "rolled back":
		err = ch.RollBack()
	default:
		j.w.Kill(j.root)
	}
	if err != nil {
		j.t.Fatal(err)
	}
}

// openRun leaves a run open that has written rulebook.yaml, as a process that
// died does.
func (j *journalWorld) openRun() { j.run("run-open", "", now, put("rulebook.yaml", "x")) }

// recover rolls the open runs back, as journal recover does.
func (j *journalWorld) recover() {
	j.t.Helper()
	got, err := coreapi.JournalRecover(j.t.Context(), j.ports, j.root, coreapi.RecoverAsk{Run: "recover-1", Engine: "t"})
	if err != nil || got.Word != model.Done {
		j.t.Fatalf("recover: %+v, %v", got, err)
	}
}

// kept is the run id as the file journal answers it.
func (j *journalWorld) kept(id string) model.FileRun {
	j.t.Helper()
	runs, err := j.ports.FileJournal.Runs(j.root)
	if err != nil {
		j.t.Fatal(err)
	}
	i := slices.IndexFunc(runs, func(r model.FileRun) bool { return r.ID == id })
	if i < 0 {
		j.t.Fatalf("the journal holds no run %s: %+v", id, runs)
	}
	return runs[i]
}

// keptAt is where the journal says the copy of p under run lies.
func (j *journalWorld) keptAt(run, p string) string {
	j.t.Helper()
	for _, k := range j.kept(run).Kept {
		if k.Path == p {
			return k.At
		}
	}
	j.t.Fatalf("run %s kept no copy of %s", run, p)
	return ""
}

// plant puts the copies a run kept where the journal says they lie, each
// holding the bytes its file had before the run, as the adapter's do.
func (j *journalWorld) plant(run string) {
	j.t.Helper()
	dirs := map[string]map[string]string{}
	for _, k := range j.kept(run).Kept {
		if !k.Existed {
			continue
		}
		if dirs[path.Dir(k.At)] == nil {
			dirs[path.Dir(k.At)] = map[string]string{}
		}
		dirs[path.Dir(k.At)][path.Base(k.At)] = j.before[run][k.Path]
	}
	for dir, files := range dirs {
		j.copies[dir] = files
		j.w.Seed(dir, files)
	}
}

// replant puts other bytes where the copy of p under run lies, as a copy
// somebody changed after the run kept it.
func (j *journalWorld) replant(run, p, data string) {
	j.t.Helper()
	at := j.keptAt(run, p)
	if j.copies[path.Dir(at)] == nil {
		j.copies[path.Dir(at)] = map[string]string{}
	}
	j.copies[path.Dir(at)][path.Base(at)] = data
	j.w.Seed(path.Dir(at), j.copies[path.Dir(at)])
}

func (j *journalWorld) file(p string) string {
	j.t.Helper()
	s, _ := j.w.File(j.root, p)
	return s
}

// A run r1 replaced a.txt "old" with "new" and ended; the file holds "new".
func oneClosedRun(t *testing.T) *journalWorld {
	t.Helper()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "done", now-300, put("a.txt", "new"))
	j.plant("r1")
	return j
}

func restoreAsk(run string) coreapi.RestoreAsk {
	return coreapi.RestoreAsk{Run: run, StateDir: "/state"}
}

// refuseWriting is a Writer that fails the test on any call.
type refuseWriting struct {
	t *testing.T
	port.Writer
}

func (r refuseWriting) Replace(model.Root, string, []byte) error {
	r.t.Error("Writer.Replace was called")
	return errors.New("no writes")
}
func (r refuseWriting) ReplaceFrom(model.Root, string, io.Reader) error {
	r.t.Error("Writer.ReplaceFrom was called")
	return errors.New("no writes")
}
func (r refuseWriting) Remove(model.Root, string) error {
	r.t.Error("Writer.Remove was called")
	return errors.New("no writes")
}

// readOnlyJournal is a FileJournal that fails the test on a begin, a recover
// or a forget.
type readOnlyJournal struct {
	t *testing.T
	port.FileJournal
}

func (r readOnlyJournal) Begin(model.Root, string, []byte) (port.FileChange, error) {
	r.t.Error("FileJournal.Begin was called")
	return nil, errors.New("no writes")
}
func (r readOnlyJournal) Recover(model.Root) error {
	r.t.Error("FileJournal.Recover was called")
	return errors.New("no writes")
}
func (r readOnlyJournal) Forget(model.Root, string) error {
	r.t.Error("FileJournal.Forget was called")
	return errors.New("no writes")
}

// noSteps is a Steps that fails the test on any call: a journal answer is
// built from the run, never from a tool a step runs.
type noSteps struct {
	t *testing.T
	port.Steps
}

func (n noSteps) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	n.t.Error("Steps.Bind was called")
	return nil, errors.New("no tool")
}

func readOnly(t *testing.T, p port.Ports) port.Ports {
	t.Helper()
	p.Writer = refuseWriting{t, p.Writer}
	p.FileJournal = readOnlyJournal{t, p.FileJournal}
	p.Steps = noSteps{t, p.Steps}
	return p
}

// canned is a FileJournal that answers the runs it is given, however the
// adapter would never have made them: a path under .git, an extra that is no
// JSON.
type canned struct {
	port.FileJournal
	runs []model.FileRun
}

func (c canned) Runs(model.Root) ([]model.FileRun, error) { return c.runs, nil }

// TestListBuildsEachRunFromItsRecord: a closed run, a rolled-back one and an
// open one are listed with their command, plan digest, state and files, and
// the answer holds the root's digest and not its folder. Risk: a state read
// from anything but the run, or a project's name in the answer.
func TestListBuildsEachRunFromItsRecord(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "done", now-300, put("a.txt", "new"))
	j.run("r2", "rolled back", now-200, put("b.txt", "made"))
	j.run("r3", "", now-100, put("a.txt", "half"))
	got, err := coreapi.JournalList(t.Context(), readOnly(t, j.ports), j.root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != coreapi.JournalSchema || got.Root != digest.Prefixed([]byte(j.root)) || len(got.Runs) != 3 {
		t.Fatalf("schema %d root %q runs %d, want the schema, the root digest and 3 runs", got.Schema, got.Root, len(got.Runs))
	}
	want := []struct {
		run, state string
		began      int64
	}{{"r1", "done", now - 300}, {"r2", "rolled back", now - 200}, {"r3", "open", now - 100}}
	for i, w := range want {
		r := got.Runs[i]
		if r.Run != w.run || r.State != w.state || r.Began != w.began || r.Command != "gragas test" || r.Plan != "sha256:plan-"+w.run {
			t.Errorf("run %d is %+v, want %s %s began %d with its command and plan digest", i, r, w.run, w.state, w.began)
		}
	}
	if !slices.Equal(got.Runs[0].Files, []string{"a.txt"}) || !slices.Equal(got.Runs[1].Files, []string{"b.txt"}) {
		t.Errorf("files are %v and %v, want the paths each run kept", got.Runs[0].Files, got.Runs[1].Files)
	}
	if strings.Contains(textOf(got), "the-workDir-project") {
		t.Errorf("the listing names the project: %v", got)
	}
}

func textOf(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// TestListOfARootWithNoJournalIsEmptyNotAnError.
func TestListOfARootWithNoJournalIsEmptyNotAnError(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, nil)
	got, err := coreapi.JournalList(t.Context(), j.ports, j.root)
	if err != nil || len(got.Runs) != 0 || got.Runs == nil {
		t.Fatalf("got %+v, %v, want an empty list that is not null", got, err)
	}
}

// TestRestoreCleanControlPrintsTheLinesAndWritesNothing: a file the run
// changed and nobody touched since gets a line that puts its copy back, and a
// file the run made gets a line that removes it. No Writer, journal write or
// Tool call is made. This is the control of the moved-file refusal.
func TestRestoreCleanControlPrintsTheLinesAndWritesNothing(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "done", now-300, put("a.txt", "new"), put("b.txt", "made"))
	j.plant("r1")
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if err != nil || len(got.Moved) != 0 || len(got.Damaged) != 0 {
		t.Fatalf("restore: %v, moved %v, damaged %v, want none", err, got.Moved, got.Damaged)
	}
	want := []string{quoted(t, "cp", "--", j.keptAt("r1", "a.txt"), "a.txt"), quoted(t, "rm", "--", "b.txt")}
	slices.Sort(got.Lines)
	slices.Sort(want)
	if !slices.Equal(got.Lines, want) {
		t.Errorf("lines are %q, want %q", got.Lines, want)
	}
	if j.file("a.txt") != "new" || j.file("b.txt") != "made" {
		t.Error("restore changed the tree")
	}
}

// TestRestoreFilesSayAsDataWhatTheirLinesSay: each file of a restore carries
// its op, the kept copy it is written from and the path it is written back to,
// the words of its line, so a reader of --json never parses a shell line.
// Risk: a reader that splits the line to find the copy reads a quoted path
// wrong.
func TestRestoreFilesSayAsDataWhatTheirLinesSay(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a b.txt": "old"})
	j.run("r1", "done", now-300, put("a b.txt", "new"), put("c.txt", "made"))
	j.plant("r1")
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	want := []coreapi.RestoreFile{
		{Path: "c.txt", Op: "remove", From: "", Digest: ""},
		{Path: "a b.txt", Op: "restore", From: j.keptAt("r1", "a b.txt"), Digest: journalDigestOf("old")},
	}
	if !slices.Equal(got.Files, want) {
		t.Fatalf("files are %+v, want %+v", got.Files, want)
	}
	for i, f := range got.Files {
		argv := []string{"rm", "--", f.Path}
		if f.Op == "restore" {
			argv = []string{"cp", "--", f.From, f.Path}
		}
		if line := quoted(t, argv...); got.Lines[i] != line {
			t.Errorf("file %d is %+v, but its line is %q, not %q", i, f, got.Lines[i], line)
		}
	}
}

// TestRestoreInAShellGivenNoRmLineSaysEachStepAsDataOnly:
// where the line maker gives no line for rm or cp (model.ErrOtherProgram, as
// in PowerShell and cmd), the restore is not refused: Files says each step as
// it does in POSIX, and Lines is empty, since Lines are lines to type and a
// reader of --json must never run words. Risk: an rm line pasted where rm is
// an alias or no command, or prose in Lines that a program runs.
func TestRestoreInAShellGivenNoRmLineSaysEachStepAsDataOnly(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a b.txt": "old"})
	j.run("r1", "done", now-300, put("a b.txt", "new"), put("c.txt", "made"))
	j.plant("r1")
	noOther := func([]string) (string, error) { return "", model.ErrOtherProgram }
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), noOther)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	want := []coreapi.RestoreFile{
		{Path: "c.txt", Op: "remove", From: "", Digest: ""},
		{Path: "a b.txt", Op: "restore", From: j.keptAt("r1", "a b.txt"), Digest: journalDigestOf("old")},
	}
	if !slices.Equal(got.Files, want) || got.Lines == nil || len(got.Lines) != 0 {
		t.Errorf("files are %+v and lines %q, want %+v and no line", got.Files, got.Lines, want)
	}
}

// TestRestoreSaysNoLineWhenOnePathHoldsANewline: r1 changed a.txt and made
// a file whose name holds a newline. No pasted line carries that name, so the
// restore is refused whole, names the file, and says no line, not even
// a.txt's. Risk: a restore that prints a.txt's line alone reads as the whole
// way back, or a line a newline splits in two.
func TestRestoreSaysNoLineWhenOnePathHoldsANewline(t *testing.T) {
	t.Parallel()
	odd := "b\nc.txt"
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "done", now-300, put("a.txt", "new"), put(odd, "made"))
	j.plant("r1")
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if !errors.Is(err, coreapi.ErrNoLine) || !errors.Is(err, shell.ErrNewline) || !strings.Contains(err.Error(), strconv.Quote(odd)) || strings.Contains(err.Error(), odd) {
		t.Fatalf("restore: %v, want ErrNoLine naming %q", err, odd)
	}
	if len(got.Lines) != 0 || len(got.Files) != 0 {
		t.Errorf("a refused restore said lines %q and files %v", got.Lines, got.Files)
	}
}

// TestRestoreRefusesAFileWhoseDigestMovedAndNamesTheLaterRun: r1 changed a.txt,
// then r2 changed it again. r1's restore would undo r2's work, so it is
// refused and names r2, and prints no line. Risk: a restore that overwrites
// a later run's change.
func TestRestoreRefusesAFileWhoseDigestMovedAndNamesTheLaterRun(t *testing.T) {
	t.Parallel()
	j := oneClosedRun(t)
	j.run("r2", "done", now-200, put("a.txt", "newer"))
	j.plant("r2")
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Moved) != 1 || got.Moved[0].Path != "a.txt" || !slices.Equal(got.Moved[0].By, []string{"r2"}) {
		t.Fatalf("moved is %+v, want a.txt changed by r2", got.Moved)
	}
	if len(got.Lines) != 0 {
		t.Errorf("a refused restore printed %q", got.Lines)
	}
}

// TestRestoreRefusesAFileAPersonChangedAndSaysNoRunDid: the digest moved and
// no later run kept the file, so the change was made outside gragas.
func TestRestoreRefusesAFileAPersonChangedAndSaysNoRunDid(t *testing.T) {
	t.Parallel()
	j := oneClosedRun(t)
	j.w.Seed(workDir, map[string]string{"a.txt": "by hand"})
	got, err := coreapi.JournalRestore(t.Context(), j.ports, j.root, restoreAsk("r1"), posix)
	if err != nil || len(got.Moved) != 1 || len(got.Moved[0].By) != 0 {
		t.Fatalf("got %+v, %v, want one moved file with no run named", got.Moved, err)
	}
}

// TestRestoreOfAnOpenRunPointsAtRecover: an open run has no digest after, so
// a restore cannot tell whether the file moved; it says to recover.
func TestRestoreOfAnOpenRunPointsAtRecover(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "", now-100, put("a.txt", "half"))
	if _, err := coreapi.JournalRestore(t.Context(), j.ports, j.root, restoreAsk("r1"), posix); !errors.Is(err, coreapi.ErrRunOpen) {
		t.Errorf("restore of an open run: %v, want ErrRunOpen", err)
	}
	if _, err := coreapi.JournalRestore(t.Context(), j.ports, j.root, restoreAsk("nope"), posix); !errors.Is(err, coreapi.ErrNoRun) {
		t.Errorf("restore of a run that is not there: %v, want ErrNoRun", err)
	}
}

// TestRecoverRollsAnOpenRunBackAndNeverResumesIt: the run wrote a.txt and died
// before it made b.txt. Recover puts a.txt back, b.txt is never made, and the
// run ends "rolled back". Risk: a recover that finishes the run.
func TestRecoverRollsAnOpenRunBackAndNeverResumesIt(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "", now-100, put("a.txt", "half"))
	got, err := coreapi.JournalRecover(t.Context(), readOnlySteps(t, j.ports), j.root, coreapi.RecoverAsk{Run: "rec1", Engine: "t"})
	if err != nil || got.Word != model.Done {
		t.Fatalf("recover: %v, word %q, want done", err, got.Word)
	}
	if j.file("a.txt") != "old" {
		t.Errorf("a.txt holds %q, want the copy", j.file("a.txt"))
	}
	if _, made := j.w.File(j.root, "b.txt"); made {
		t.Error("recover made b.txt: it resumed the run")
	}
	if len(got.Recovered) != 1 || got.Recovered[0].Run != "r1" || got.Recovered[0].Completed {
		t.Errorf("recovered %+v, want r1 rolled back", got.Recovered)
	}
	if state := j.kept("r1").Outcome; state != "rolled back" {
		t.Errorf("r1 is %q after, want rolled back", state)
	}
}

func readOnlySteps(t *testing.T, p port.Ports) port.Ports {
	t.Helper()
	p.Steps = noSteps{t, p.Steps}
	return p
}

// TestRecoverWithNothingOpenIsDoneAndWritesNothing.
func TestRecoverWithNothingOpenIsDoneAndWritesNothing(t *testing.T) {
	t.Parallel()
	j := oneClosedRun(t)
	p := j.ports
	p.Writer = refuseWriting{t, p.Writer}
	got, err := coreapi.JournalRecover(t.Context(), p, j.root, coreapi.RecoverAsk{Run: "rec1", Engine: "t"})
	if err != nil || got.Word != model.Done || len(got.Recovered) != 0 {
		t.Fatalf("got %+v, %v, want done with nothing recovered", got, err)
	}
}

// TestRecoverOfARootAnotherRunHoldsIsBusy: the root lock is held, so recover
// ends busy and changes nothing.
func TestRecoverOfARootAnotherRunHoldsIsBusy(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "", now-100, put("a.txt", "half"))
	j.w.HoldLock(j.root, model.RootLock, now-5)
	got, err := coreapi.JournalRecover(t.Context(), j.ports, j.root, coreapi.RecoverAsk{Run: "rec1", Engine: "t"})
	if err != nil || got.Word != model.Busy || j.file("a.txt") != "half" {
		t.Fatalf("got %+v, %v, file %q, want busy and the file as it was", got, err, j.file("a.txt"))
	}
}

// clearWorld holds the runs a clear must tell apart: an old closed run, a
// fresh one, and one old open run, the last since the journal takes no run
// after an open one.
func clearWorld(t *testing.T) *journalWorld {
	t.Helper()
	j := newJournalWorld(t, map[string]string{"a.txt": "x"})
	old := int64(now - 100*86400)
	j.run("shut1", "done", old, put("a.txt", "older"))
	j.run("fresh", "done", now-60)
	j.run("open1", "", old, put("a.txt", "half"))
	return j
}

func runsOf(t *testing.T, j *journalWorld) []string {
	t.Helper()
	l, err := coreapi.JournalList(t.Context(), j.ports, j.root)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range l.Runs {
		out = append(out, r.Run)
	}
	return out
}

// keepAge is the age past which a clear forgets a closed run, in seconds.
const keepAge = 30 * 86400

// TestClearRemovesOldClosedRunsAndKeepsEveryOpenOne: the closed run past the
// keep age goes with its copies; the open run, older still, and the fresh
// closed run stay (ruling 4: a run's age is its Began). Risk: clear removing
// evidence a roll-back needs.
func TestClearRemovesOldClosedRunsAndKeepsEveryOpenOne(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Done || got.Removed != 1 {
		t.Fatalf("got %+v, %v, want done with 1 run removed", got, err)
	}
	if r := runsOf(t, j); !slices.Equal(r, []string{"fresh", "open1"}) {
		t.Errorf("runs left are %v, want fresh and open1", r)
	}
	if open := j.kept("open1"); open.Outcome != "" || len(open.Kept) != 1 {
		t.Errorf("the open run is %+v, want it open with its copy", open)
	}
}

// TestClearTwiceChangesNothingTheSecondTime.
func TestClearTwiceChangesNothingTheSecondTime(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	if _, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil); err != nil {
		t.Fatal(err)
	}
	before := runsOf(t, j)
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Done || got.Removed != 0 || !slices.Equal(runsOf(t, j), before) {
		t.Fatalf("second clear: %+v, %v, runs %v, want none removed and the runs as they were", got, err, runsOf(t, j))
	}
}

// leftHeld is a FileJournal whose Forget of no run ends in err.
type leftHeld struct {
	port.FileJournal
	err error
}

func (l leftHeld) Forget(root model.Root, run string) error {
	if run == "" {
		return l.err
	}
	return l.FileJournal.Forget(root, run)
}

// TestClearWithNoOldRunBesideAReadIsDone: with no run to forget, a journal
// that a read holds leaves what a stopped clear left to the next clear, and
// this one ends done with its folders swept; any other error of the journal
// ends it failed. Risk: a clear that fails now and then beside a read, or one
// that hides bytes it could not remove.
func TestClearWithNoOldRunBesideAReadIsDone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		word model.Word
	}{
		"a read holds the journal": {errors.Join(errors.New("the copies stay"), port.ErrHeld), model.Done},
		"a folder is not removed":  {errors.New("permission denied"), model.Failed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := clearWorld(t)
			if _, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil); err != nil {
				t.Fatal(err)
			}
			j.ports.FileJournal = leftHeld{j.ports.FileJournal, c.err}
			got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
			if got.Word != c.word || (err != nil) != (c.word == model.Failed) {
				t.Errorf("the clear = %+v, %v; want %s", got, err, c.word)
			}
		})
	}
}

// TestClearPlanWritesNothingAndCountsWhatClearWouldRemove: the dry run's
// numbers come from reading alone.
func TestClearPlanWritesNothingAndCountsWhatClearWouldRemove(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	p := readOnly(t, j.ports)
	got, err := coreapi.CacheClearPlan(t.Context(), p, j.root, keepAge)
	if err != nil || got.Remove != 1 || got.Open != 1 || got.Keep != 1 {
		t.Fatalf("plan %+v, %v, want remove 1, keep 1, open 1", got, err)
	}
	if !slices.Equal(got.Runs, []string{"shut1"}) {
		t.Errorf("plan names %v, want shut1", got.Runs)
	}
}

// TestClearOfARootAnotherRunHoldsIsBusyAndRemovesNothing.
func TestClearOfARootAnotherRunHoldsIsBusyAndRemovesNothing(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	j.w.HoldLock(j.root, model.RootLock, now-5)
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Busy || got.Removed != 0 || len(runsOf(t, j)) != 3 {
		t.Fatalf("got %+v, %v, runs %v, want busy and nothing removed", got, err, runsOf(t, j))
	}
}

// TestRestoreQuotesAPathWithASpace: a line is pasted into a shell, so a path
// with a space or a quote is one word.
func TestRestoreQuotesAPathWithASpace(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"my file.txt": "old"})
	j.run("r1", "done", now-300, put("my file.txt", "new"), put("it's.txt", "made"))
	j.plant("r1")
	got, err := coreapi.JournalRestore(t.Context(), j.ports, j.root, restoreAsk("r1"), posix)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got.Lines, "\n")
	if !strings.Contains(joined, "'my file.txt'") || !strings.Contains(joined, `rm -- 'it'\''s.txt'`) {
		t.Errorf("lines are\n%s\nwant each odd path as one quoted word", joined)
	}
}

// TestRestoreRefusesACopyThatIsMissingOrNoLongerHoldsWhatTheRunKept (ruling
// 10): the file still holds what the run left, but the copy kept for it is
// gone, or its bytes are not the digest the run recorded for the file before.
// The printed cp would put the wrong bytes back, so the restore is refused,
// names the file, the copy and both digests, and prints no line. Risk: a
// restore that copies from a damaged copy and ends done.
func TestRestoreRefusesACopyThatIsMissingOrNoLongerHoldsWhatTheRunKept(t *testing.T) {
	t.Parallel()
	for name, keep := range map[string]bool{"missing": false, "replaced": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := newJournalWorld(t, map[string]string{"a.txt": "old"})
			j.run("r1", "done", now-300, put("a.txt", "new"))
			if keep {
				j.replant("r1", "a.txt", "other bytes")
			} else {
				j.w.Seed(path.Dir(j.keptAt("r1", "a.txt")), nil) // the folder is there, the copy is not
			}
			got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Damaged) != 1 || got.Damaged[0].Path != "a.txt" || got.Damaged[0].Expected != journalDigestOf("old") ||
				got.Damaged[0].Copy != j.keptAt("r1", "a.txt") {
				t.Fatalf("damaged is %+v, want a.txt with its copy and the expected digest", got.Damaged)
			}
			wantGot := ""
			if keep {
				wantGot = journalDigestOf("other bytes")
			}
			if got.Damaged[0].Got != wantGot {
				t.Errorf("got digest %q, want %q: the digest of what the copy holds", got.Damaged[0].Got, wantGot)
			}
			if len(got.Lines) != 0 || len(got.Files) != 0 {
				t.Errorf("a refused restore printed %q", got.Lines)
			}
		})
	}
}

// TestRestoreChecksTheBytesOfAKeptCopyBeforeItSaysToCopyIt (ruling 10): the
// copy as the run kept it is said to be copied back; the same copy with one
// byte changed, of the same length, is Damaged with the digest of what it
// holds, and no line is said. The kept copy is read through the Tree, which
// only reads. Risk: a restore that trusts the place the journal names, so a
// copy changed after the run puts changed bytes over the file.
func TestRestoreChecksTheBytesOfAKeptCopyBeforeItSaysToCopyIt(t *testing.T) {
	t.Parallel()
	j := oneClosedRun(t)
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if err != nil || len(got.Damaged) != 0 || len(got.Lines) != 1 {
		t.Fatalf("the copy as kept: %+v, %v, want one line and nothing damaged", got, err)
	}
	j.replant("r1", "a.txt", "olx")
	got, err = coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Damaged) != 1 || got.Damaged[0].Got != journalDigestOf("olx") || got.Damaged[0].Expected != journalDigestOf("old") {
		t.Fatalf("the tampered copy: damaged %+v, want a.txt holding the digest of olx where old was kept", got.Damaged)
	}
	if len(got.Lines) != 0 || len(got.Files) != 0 {
		t.Errorf("a tampered copy still gave lines %q and files %+v", got.Lines, got.Files)
	}
}

// TestRestoreWithOneDamagedCopyPrintsNoLineForTheSoundOne: a run of two copied
// files, a.txt whose kept copy is damaged and b.txt whose copy is sound, gives
// no file and no line, since a half restore would put b.txt back and leave
// a.txt. Risk: the sound file's line printed beside a refusal.
func TestRestoreWithOneDamagedCopyPrintsNoLineForTheSoundOne(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old", "b.txt": "oldb"})
	j.run("r1", "done", now-300, put("a.txt", "new"), put("b.txt", "newb"))
	j.plant("r1")
	j.replant("r1", "a.txt", "other bytes")
	got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Damaged) != 1 || got.Damaged[0].Path != "a.txt" {
		t.Fatalf("damaged is %+v, want a.txt alone", got.Damaged)
	}
	if len(got.Lines) != 0 || len(got.Files) != 0 {
		t.Errorf("a refused restore carries files %+v and lines %q, want none", got.Files, got.Lines)
	}
}

// TestClearPlanCountsTheScratchFoldersTheClearRemoves: the plan counts the
// folders a stopped run left through the Sandbox, the count its Sweep removes
// by, and the clear then removes as many. Risk: a dry run that says "nothing
// to clear" over folders a clear removes, or counts what it will not.
func TestClearPlanCountsTheScratchFoldersTheClearRemoves(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	none, err := coreapi.CacheClearPlan(t.Context(), j.ports, j.root, keepAge)
	if err != nil || none.Scratch != 0 {
		t.Errorf("plan over a machine with no scratch folder %+v, %v, want 0", none, err)
	}
	for range 2 {
		sc, err := j.ports.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated, Fixtures: []model.File{{Path: "src/a.go", Data: []byte("x")}}})
		if err != nil {
			t.Fatal(err)
		}
		j.w.StopScratch(sc)
	}
	plan, err := coreapi.CacheClearPlan(t.Context(), j.ports, j.root, keepAge)
	if err != nil || plan.Scratch != 2 {
		t.Fatalf("plan %+v, %v, want 2 scratch folders", plan, err)
	}
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Scratch != plan.Scratch || got.Removed != plan.Remove {
		t.Errorf("clear %+v, %v, want what the plan %+v said", got, err, plan)
	}
}

// TestClearAgainstARunningChecksFolderKeepsItAndIsDone: the scratch folders
// of every root are made in one folder, and a run of another root that holds
// every lock of its own and a folder it prepared keeps that folder from this
// root's clear, which removes the rest, names the folder in use and ends
// done, never busy. Risk: a clear in one folder that removes the folder a
// check in another is reading, or that waits on, or ends busy behind, a run
// of another root.
func TestClearAgainstARunningChecksFolderKeepsItAndIsDone(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	other := j.w.Seed("/work/other", map[string]string{"x.txt": "x"})
	for _, which := range []model.Lock{model.RunLock, model.RootLock} {
		j.w.HoldLock(other, which, now-5)
	}
	running, err := j.ports.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated, Fixtures: []model.File{{Path: "src/a.go", Data: []byte("x")}}})
	if err != nil {
		t.Fatal(err)
	}
	stopped, err := j.ports.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
	if err != nil {
		t.Fatal(err)
	}
	j.w.StopScratch(stopped)
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Done || got.Removed != 1 || got.Scratch != 1 || !slices.Equal(got.InUse, []string{running.Dir}) {
		t.Fatalf("got %+v, %v, want done with 1 run and 1 scratch folder removed and %s in use", got, err, running.Dir)
	}
	if files, there := j.w.Scratch(running); !there || !slices.Equal(files, []string{"src/a.go"}) {
		t.Errorf("the folder a running check holds is %v, %v after a clear, want it whole", files, there)
	}
	if _, there := j.w.Scratch(stopped); there {
		t.Error("the folder a stopped run left is still there")
	}
}

// TestClearRemovesTheScratchFoldersNoRunHolds: a folder Prepare made and no run
// released goes with the old closed runs, and the answer counts it. Risk:
// the cache growing by a folder a stopped run left, for good.
func TestClearRemovesTheScratchFoldersNoRunHolds(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	sc, err := j.ports.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated, Fixtures: []model.File{{Path: "src/a.go", Data: []byte("x")}}})
	if err != nil {
		t.Fatal(err)
	}
	j.w.StopScratch(sc)
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Done || got.Removed != 1 || got.Scratch != 1 {
		t.Fatalf("got %+v, %v, want done with 1 run and 1 scratch folder removed", got, err)
	}
	if _, there := j.w.Scratch(sc); there {
		t.Error("the scratch folder a stopped run left is still there")
	}
	if again, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil); err != nil || again.Scratch != 0 {
		t.Errorf("a second clear = %+v, %v, want no scratch folder removed", again, err)
	}
}

// TestClearRemovesTheToolsCacheFoldersThePlanCounts: the plan counts the
// folders a grant's caches are kept in through the Steps, and the clear
// removes as many under its locks and says so; a busy clear removes none.
// Risk: a dry run that says "nothing to clear" over cache folders a clear
// removes, or a busy clear that removes them all the same.
func TestClearRemovesTheToolsCacheFoldersThePlanCounts(t *testing.T) {
	t.Parallel()
	held := clearWorld(t)
	held.w.KeepCaches(3)
	held.w.HoldLock(held.root, model.RootLock, now-5)
	if busy, err := coreapi.CacheClear(t.Context(), held.ports, held.root, keepAge, nil); err != nil || busy.Word != model.Busy || busy.Tools != 0 {
		t.Fatalf("a busy clear = %+v, %v, want busy and no cache folder removed", busy, err)
	}
	if left, err := held.ports.Steps.CachesLeft(); err != nil || left != 3 {
		t.Errorf("after a busy clear %d cache folders are left, %v, want all 3", left, err)
	}
	j := clearWorld(t)
	j.w.KeepCaches(3)
	plan, err := coreapi.CacheClearPlan(t.Context(), j.ports, j.root, keepAge)
	if err != nil || plan.Tools != 3 {
		t.Fatalf("plan %+v, %v, want 3 cache folders", plan, err)
	}
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Done || got.Tools != plan.Tools {
		t.Errorf("clear %+v, %v, want done with what the plan %+v said", got, err, plan)
	}
	if again, err := coreapi.CacheClearPlan(t.Context(), j.ports, j.root, keepAge); err != nil || again.Tools != 0 {
		t.Errorf("a plan after the clear = %+v, %v, want no cache folder left", again, err)
	}
}

// TestClearWhileARunOfThisRootHoldsTheRootLockIsBusyAndRemovesNothing: a
// proof run of this root holds its root lock, so a clear that cannot take it
// ends busy and removes no run and no folder, not even one a stopped run
// left. Risk: a clear that removes the journal's runs under a run of its own
// root.
func TestClearWhileARunOfThisRootHoldsTheRootLockIsBusyAndRemovesNothing(t *testing.T) {
	t.Parallel()
	j := clearWorld(t)
	sc, err := j.ports.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
	if err != nil {
		t.Fatal(err)
	}
	j.w.StopScratch(sc)
	j.w.HoldLock(j.root, model.RootLock, now-5)
	got, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, nil)
	if err != nil || got.Word != model.Busy || got.Removed != 0 || got.Scratch != 0 || len(runsOf(t, j)) != 3 {
		t.Fatalf("got %+v, %v, runs %v, want busy and nothing removed", got, err, runsOf(t, j))
	}
	if _, there := j.w.Scratch(sc); !there {
		t.Error("a busy clear removed a scratch folder")
	}
}

// posix is the Liner the command tree hands a restore: argv as one POSIX
// line, through go-console's shell.Quote.
func posix(argv []string) (string, error) { return shell.Quote(shell.POSIX, argv) }

// quoted is argv as the one POSIX line a restore prints for it.
func quoted(t *testing.T, argv ...string) string {
	t.Helper()
	line, err := shell.Quote(shell.POSIX, argv)
	if err != nil {
		t.Fatal(err)
	}
	return line
}
