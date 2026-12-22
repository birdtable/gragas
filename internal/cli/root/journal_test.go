package root

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const clock = 1_800_000_000

func dig(s string) string {
	return digest.Prefixed([]byte(s))
}

// journalProcess is a run of args over a working folder holding files and a
// file journal written by hand, through its own port.
type journalProcess struct {
	t      *testing.T
	p      Process
	sc     screens
	root   model.Root
	before map[string]map[string]string // run, then path, then the bytes before it
	copies map[string]map[string]string // the kept copies planted, by folder
}

func newJournal(t *testing.T, files map[string]string, args ...string) *journalProcess {
	t.Helper()
	p, _ := process(t, world(t), args...)
	p.Config.Settings = config.Defaults()
	p.Config.StateDir = fakeState()
	p, sc := attach(t, p)
	sc.out.Instant(time.Unix(clock, 0))
	return &journalProcess{t: t, p: p, sc: sc, root: sc.out.Seed(".", files)}
}

// A step is one write of a run: the bytes a file is given, or none to take it
// away.
type step struct {
	path, data string
	remove     bool
}

func put(p, data string) step { return step{path: p, data: data} }

// begin makes the run id at the instant at, with the steps, and ends it as
// outcome says: "done", "rolled back", or "" to leave it open, as a process
// that died leaves it. An open run is the last one a test begins.
func (j *journalProcess) begin(id, outcome string, at int64, steps ...step) {
	j.t.Helper()
	extra, err := coreapi.ExtraBytes(model.RunExtra{Command: "gragas gen --apply", Plan: dig("plan " + id), Engine: "t"})
	if err != nil {
		j.t.Fatal(err)
	}
	j.sc.out.Instant(time.Unix(at, 0))
	defer j.sc.out.Instant(time.Unix(clock, 0))
	ch, err := j.p.World.FileJournal.Begin(j.root, id, extra)
	if err != nil {
		j.t.Fatal(err)
	}
	if j.before == nil {
		j.before, j.copies = map[string]map[string]string{}, map[string]map[string]string{}
	}
	j.before[id] = map[string]string{}
	for _, s := range steps {
		if old, there := j.sc.out.File(j.root, s.path); there {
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
		j.sc.out.Kill(j.root)
	}
	if err != nil {
		j.t.Fatal(err)
	}
}

// keptAt is where the journal says the copy of p under run lies.
func (j *journalProcess) keptAt(run, p string) string {
	j.t.Helper()
	runs, err := j.p.World.FileJournal.Runs(j.root)
	if err != nil {
		j.t.Fatal(err)
	}
	for _, r := range runs {
		if r.ID != run {
			continue
		}
		for _, k := range r.Kept {
			if k.Path == p {
				return k.At
			}
		}
	}
	j.t.Fatalf("run %s kept no copy of %s", run, p)
	return ""
}

// plant puts the copies a run kept where the journal says they lie, each
// holding the bytes its file had before the run, as the adapter's do.
func (j *journalProcess) plant(run string) {
	j.t.Helper()
	runs, err := j.p.World.FileJournal.Runs(j.root)
	if err != nil {
		j.t.Fatal(err)
	}
	i := slices.IndexFunc(runs, func(r model.FileRun) bool { return r.ID == run })
	if i < 0 {
		j.t.Fatalf("the journal holds no run %s", run)
	}
	dirs := map[string]map[string]string{}
	for _, k := range runs[i].Kept {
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
		j.sc.out.Seed(dir, files)
	}
}

// replant puts other bytes where the copy of p under run lies, as a copy
// somebody changed after the run kept it.
func (j *journalProcess) replant(run, p, data string) {
	j.t.Helper()
	at := j.keptAt(run, p)
	if j.copies[path.Dir(at)] == nil {
		j.copies[path.Dir(at)] = map[string]string{}
	}
	j.copies[path.Dir(at)][path.Base(at)] = data
	j.sc.out.Seed(path.Dir(at), j.copies[path.Dir(at)])
}

// oneRun is r1, done, that replaced a.txt "old" with "new"; the copy it kept
// is planted.
func (j *journalProcess) oneRun() {
	j.t.Helper()
	j.begin("r1", "done", clock-300, put("a.txt", "new"))
	j.plant("r1")
}

func (j *journalProcess) run() int { return Execute(j.t.Context(), j.p) }

// told is everything the run said, for a failure message: the closing word,
// standard output, then standard error, each named, so a run on another
// system that says nothing on one still shows what it said on the other.
func (j *journalProcess) told() string {
	return fmt.Sprintf("closing %q\nstdout:\n%s\nstderr:\n%s", j.sc.closing(), j.sc.output(), strings.Join(j.sc.diag.Said, "\n"))
}

func (j *journalProcess) file(p string) string {
	s, _ := j.sc.out.File(j.root, p)
	return s
}

// runs is what the file journal holds of the root, newest first.
func (j *journalProcess) runs() []model.FileRun {
	j.t.Helper()
	runs, err := j.p.World.FileJournal.Runs(j.root)
	if err != nil {
		j.t.Fatal(err)
	}
	return runs
}

// onlyReads is a Writer that fails the test on any call.
type onlyReads struct {
	t *testing.T
	port.Writer
}

func (o onlyReads) Replace(model.Root, string, []byte) error {
	o.t.Error("Writer.Replace was called")
	return errors.New("no")
}
func (o onlyReads) ReplaceFrom(model.Root, string, io.Reader) error {
	o.t.Error("Writer.ReplaceFrom was called")
	return errors.New("no")
}
func (o onlyReads) Remove(model.Root, string) error {
	o.t.Error("Writer.Remove was called")
	return errors.New("no")
}

// TestJournalListEndsDoneOnEmptyAndOnRuns: list over a folder with no journal
// and over one with a closed and an open run each end done on exit 0, and the
// rows carry the run, its state and its command.
func TestJournalListEndsDoneOnEmptyAndOnRuns(t *testing.T) {
	t.Parallel()
	e := newJournal(t, nil, "journal", "list")
	if code := e.run(); code != exit.Done || e.sc.closing() != model.Done || !strings.Contains(e.sc.output(), "no run has written") {
		t.Fatalf("empty: exit %d, said:\n%s", code, e.sc.output())
	}
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "list")
	j.oneRun()
	j.begin("r2", "", clock-100, put("a.txt", "half"))
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, said:\n%s", code, j.sc.output())
	}
	out := j.sc.output()
	if !strings.Contains(out, "r1 done gragas gen --apply 1") || !strings.Contains(out, "r2 open") || !strings.Contains(out, "2 runs listed") {
		t.Errorf("the listing is:\n%s", out)
	}
}

// TestRestoreHasNoApplyAndCallsNoWriterMethod: restore takes no --apply (the
// flag is a usage error), and a run of it over a Writer that fails on any call
// ends done. Risk: a restore that writes (cli.commands.25).
func TestRestoreHasNoApplyAndCallsNoWriterMethod(t *testing.T) {
	t.Parallel()
	if c, _, err := tree(t).Find([]string{"journal", "restore"}); err != nil || c.Flags().Lookup("apply") != nil {
		t.Fatalf("restore: %v, apply flag %v, want a command with no --apply", err, c.Flags().Lookup("apply"))
	}
	bad := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "restore", "r1", "--apply")
	bad.oneRun()
	if code := bad.run(); code != exit.Usage {
		t.Errorf("restore --apply: exit %d, want usage %d", code, exit.Usage)
	}
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "restore", "r1")
	j.oneRun()
	j.p.World.Writer = onlyReads{t, j.p.World.Writer}
	kept := j.keptAt("r1", "a.txt")
	if code := j.run(); code != exit.Done || !strings.Contains(j.sc.output(), "cp -- ") || !strings.Contains(j.sc.output(), kept) || !strings.Contains(j.sc.output(), " a.txt") {
		t.Errorf("exit %d, said:\n%s\nwant a cp line for a.txt, then %s (state %s)", code, j.told(), kept, fakeState())
	}
}

// TestRestoreOfAMovedFileEndsRefusedOnExit5: a.txt changed again after r1, by
// r2, so r1's restore is refused (exit 5, the word refused), names r2 and
// gives the line to type; the clean control above ends done.
func TestRestoreOfAMovedFileEndsRefusedOnExit5(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "restore", "r1")
	j.oneRun()
	j.begin("r2", "done", clock-200, put("a.txt", "newer"))
	j.plant("r2")
	code := j.run()
	out := j.sc.output()
	if code != exit.Refused || j.sc.closing() != model.Refused || !strings.Contains(out, "run r2 changed it since") || !strings.Contains(out, "gragas journal restore r2") {
		t.Errorf("exit %d, closing %q, said:\n%s", code, j.sc.closing(), out)
	}
	if strings.Contains(out, "cp ") {
		t.Errorf("a refused restore printed a line:\n%s", out)
	}
}

// TestRestoreOfAnOpenOrUnknownRunIsRefusedWithTheLineToType.
func TestRestoreOfAnOpenOrUnknownRunIsRefusedWithTheLineToType(t *testing.T) {
	t.Parallel()
	for run, want := range map[string]string{"r9": "gragas journal list", "r2": "gragas journal recover --apply"} {
		j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "restore", run)
		j.begin("r2", "", clock-100, put("a.txt", "half"))
		if code := j.run(); code != exit.Refused || !strings.Contains(j.sc.output(), want) {
			t.Errorf("restore %s: exit %d, said:\n%s\nwant refused with %q", run, code, j.sc.output(), want)
		}
	}
}

// TestRestoreOfAnAddressDoesNotRepeatIt: an address with a login typed as a
// run's id is refused as an unknown run is, and not repeated. Risk: the typed
// password ends in a log.
func TestRestoreOfAnAddressDoesNotRepeatIt(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "restore", "https://someone:made-up@host.example/r")
	if code, out := j.run(), j.sc.output(); code != exit.Refused || !strings.Contains(out, "holds no run (not shown)") || strings.Contains(out, "made-up") {
		t.Errorf("exit %d, said:\n%s\nwant refused without the address", code, out)
	}
}

// openRun leaves r1 open: it replaced a.txt and made b.txt, and the process
// died.
func (j *journalProcess) openRun() {
	j.begin("r1", "", clock-100, put("a.txt", "half"), put("b.txt", "made"))
}

// TestRecoverDryRunWritesNothingAndEndsOnTheApplyLine: without --apply the
// open run is listed, the file is untouched, no Writer method is called and
// the screen ends on the apply line.
func TestRecoverDryRunWritesNothingAndEndsOnTheApplyLine(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "recover")
	j.openRun()
	j.p.World.Writer = onlyReads{t, j.p.World.Writer}
	code := j.run()
	out := j.sc.output()
	if code != exit.Done || !strings.Contains(out, "roll back  run r1") || !strings.Contains(out, "Add --apply") || !strings.Contains(out, "gragas journal recover --apply") {
		t.Errorf("exit %d, said:\n%s", code, out)
	}
	if j.file("a.txt") != "half" {
		t.Error("the dry run changed a.txt")
	}
	if runs := j.runs(); len(runs) != 1 || runs[0].Outcome != "" {
		t.Errorf("the dry run left the runs %+v, want r1 still open", runs)
	}
}

// TestRecoverApplyRollsBackNeverResumesAndRecordsTheRun: --apply puts a.txt
// back, takes away the b.txt the run made, ends done and opens a run record.
func TestRecoverApplyRollsBackNeverResumesAndRecordsTheRun(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "recover", "--apply")
	j.openRun()
	code := j.run()
	if code != exit.Done || j.sc.closing() != model.Done || !strings.Contains(j.sc.output(), "1 run rolled back") {
		t.Fatalf("exit %d, said:\n%s", code, j.sc.output())
	}
	if _, made := j.sc.out.File(j.root, "b.txt"); j.file("a.txt") != "old" || made {
		t.Errorf("a.txt %q, b.txt made %v, want the copy and no b.txt", j.file("a.txt"), made)
	}
	for _, r := range j.runs() {
		if r.Outcome == "" {
			t.Errorf("run %s is still open after the recovery", r.ID)
		}
	}
}

// TestJournalAnswersCarryNoFolderAndTheContractField: --json documents hold
// the schema number and the root digest and none of the state folder's or
// the working folder's path.
func TestJournalAnswersCarryNoFolderAndTheContractField(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"journal", "list", "--json"}, {"journal", "restore", "r1", "--json"}} {
		j := newJournal(t, map[string]string{"a.txt": "old"}, args...)
		j.oneRun()
		var out strings.Builder
		j.p.Stdout = &out
		if code := j.run(); code != exit.Done {
			t.Fatalf("%v: exit %d", args, code)
		}
		doc := out.String()
		if !strings.Contains(doc, `"schema": 2`) || !strings.Contains(doc, dig(string(j.root))) || strings.Contains(doc, "/work") {
			t.Errorf("%v: document is\n%s", args, doc)
		}
	}
}

// TestTheClearAndRecoverDocumentsKeepSchemaOne: a document's schema moves only
// when its shape does. The file journal moved the list's and the restore's,
// and left cache clear's plan, its answer and recover's as they were, so
// those three stay at 1.
// Risk: a reader of cache clear or recover refusing a document whose fields
// never changed, because it was renumbered with the journal's.
func TestTheClearAndRecoverDocumentsKeepSchemaOne(t *testing.T) {
	t.Parallel()
	schemaOne := func(t *testing.T, doc string) {
		t.Helper()
		if !strings.Contains(doc, `"schema": 1,`) {
			t.Errorf("not at schema 1:\n%s", doc)
		}
	}
	t.Run("cache clear plan", func(t *testing.T) {
		t.Parallel()
		j := newJournal(t, map[string]string{"a.txt": "x"}, "cache", "clear", "--json")
		j.clearOld(t.Context())
		var out strings.Builder
		j.p.Stdout = &out
		if code := j.run(); code != exit.Done {
			t.Fatalf("exit %d", code)
		}
		schemaOne(t, out.String())
	})
	t.Run("cache clear apply", func(t *testing.T) {
		t.Parallel()
		p, _ := process(t, world(t), "cache", "clear", "--apply", "--json")
		p.Config.Settings, p.Config.StateDir = config.Defaults(), fakeState()
		p, sc := attach(t, p)
		sc.out.Instant(time.Unix(clock, 0))
		j := &journalProcess{t: t, p: p, sc: sc, root: sc.out.Seed(".", map[string]string{"a.txt": "x"})}
		j.clearOld(t.Context())
		var out strings.Builder
		j.p.Stdout = &out
		if code := j.run(); code != exit.Done {
			t.Fatalf("exit %d", code)
		}
		schemaOne(t, out.String())
	})
	t.Run("journal recover", func(t *testing.T) {
		t.Parallel()
		j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "recover", "--apply", "--json")
		j.oneRun()
		var out strings.Builder
		j.p.Stdout = &out
		if code := j.run(); code != exit.Done {
			t.Fatalf("exit %d", code)
		}
		schemaOne(t, out.String())
	})
}

// clearOld is a journal with a closed run past the keep age and an open one.
func (j *journalProcess) clearOld(_ context.Context) {
	old := int64(clock - 90*86400)
	j.begin("old1", "done", old, put("a.txt", "y"))
	j.begin("open1", "", old+1, put("a.txt", "z"))
}

// TestCacheClearDryRunWritesNothingAndEndsOnTheApplyLine.
func TestCacheClearDryRunWritesNothingAndEndsOnTheApplyLine(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "x"}, "cache", "clear")
	j.clearOld(t.Context())
	j.p.World.Writer = onlyReads{t, j.p.World.Writer}
	code := j.run()
	out := j.sc.output()
	if code != exit.Done || !strings.Contains(out, "remove     run old1") || !strings.Contains(out, "gragas cache clear --apply") || !strings.Contains(out, "Add --apply") {
		t.Errorf("exit %d, said:\n%s", code, out)
	}
	if runs := j.runs(); len(runs) != 2 {
		t.Errorf("the dry run left %d runs, want the 2 it found", len(runs))
	}
}

// TestCacheClearApplyKeepsOpenRunsAndASecondRunChangesNothing, and every file
// it keeps or locks is a row of the persisted table.
func TestCacheClearApplyKeepsOpenRunsAndASecondRunChangesNothing(t *testing.T) {
	t.Parallel()
	f := world(t)
	p, _ := process(t, f, "cache", "clear", "--apply")
	p.Config.Settings, p.Config.StateDir = config.Defaults(), fakeState()
	p, sc := attach(t, p)
	sc.out.Instant(time.Unix(clock, 0))
	j := &journalProcess{t: t, p: p, sc: sc, root: sc.out.Seed(".", map[string]string{"a.txt": "x"})}
	j.clearOld(t.Context())
	if code := j.run(); code != exit.Done || !strings.Contains(sc.output(), "1 run removed") {
		t.Fatalf("exit %d, said:\n%s", code, sc.output())
	}
	for _, r := range j.runs() {
		if r.ID == "old1" {
			t.Errorf("old1 is still in the journal: %+v", r)
		}
	}
	if runs := j.runs(); len(runs) != 1 || runs[0].ID != "open1" {
		t.Errorf("runs left %+v, want the open run alone", runs)
	}
	// The run log's line; the lock files are held to the table in cmd/gragas.
	if missing, checked := unheld(config.Persisted(), p.Config, f); len(missing) != 0 || checked < 1 {
		t.Errorf("not in the table: %v (checked %d)", missing, checked)
	}
	for _, name := range []string{"0123abcd.files/journal", "0123abcd.files/copies/r1/1"} {
		if _, ok := config.Holds(config.Persisted(), config.InState, name); !ok {
			t.Errorf("the table does not hold %s, which a sweep removes or rewrites", name)
		}
	}
	sc.out.Shown = nil
	if code := j.run(); code != exit.Done || !strings.Contains(sc.output(), "0 runs removed") {
		t.Errorf("second clear: exit %d, said:\n%s", code, sc.output())
	}
	if after := j.runs(); len(after) != 1 {
		t.Errorf("the second clear left %d runs, want 1", len(after))
	}
}

// TestRestoreOfADamagedCopyEndsRefusedOnExit5: the copy r1 kept of a.txt holds
// other bytes than the run kept, so the restore is refused (exit 5, the word
// refused), names the file and the copy, and prints no cp line; the clean
// control above ends done. Risk: a damaged restore that falls through to done.
func TestRestoreOfADamagedCopyEndsRefusedOnExit5(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "old"}, "journal", "restore", "r1")
	j.oneRun()
	j.replant("r1", "a.txt", "other bytes")
	code := j.run()
	out := j.sc.output()
	if code != exit.Refused || j.sc.closing() != model.Refused || !strings.Contains(out, "a.txt") || !strings.Contains(out, ".files/copies/r1/") {
		t.Errorf("exit %d, closing %q, said:\n%s", code, j.sc.closing(), out)
	}
	if strings.Contains(out, "cp ") || strings.Contains(out, "rm ") {
		t.Errorf("a refused restore printed a line:\n%s", out)
	}
}
