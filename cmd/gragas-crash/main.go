// Command gragas-crash is the child the crash-injection journey kills
// (store.recovery.2, architecture 5.2 and 13). It runs one scripted plan
// through internal/apply over the real host/fs (apply, recover), or one
// writing command of the tree as cmd/gragas wires it (run), with
// the file journal counted; it numbers every boundary between two
// effects, and at the one it is told stops there, says so and waits to be
// killed: the journey kills it with SIGKILL, starts it again to recover, and
// holds the root to "before, or after with a closed record". It is built by
// the journeys and shipped nowhere, and it is not in the landing check's
// closure.
//
// main is the only place that exits (go.errors.4).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const usage = `usage: gragas-crash apply -root dir -state dir -run id [-files n] [-stop n] [-plant record-first] [-tear n]
       gragas-crash recover -root dir -state dir -run id [-stop n]
       gragas-crash records -root dir -state dir
       gragas-crash plant -root dir -state dir < runs.json
       gragas-crash run [-stop n] [-at unix] [-plant intent-late] -- <gragas arguments>

  apply    run the scripted plan over n data files (3 when not given); with
           -stop n, say "stopped n <stage>" at boundary n and wait to be
           killed; with no -stop, say each boundary and its stage once the
           run ends; -plant record-first appends the record of the yes before
           the run, outside the write path, as a planted bug; -tear n cuts
           the record's append after n bytes of its line and newline, says
           "stopped torn n" and waits to be killed
  recover  run a write with nothing to change, which rolls back every open
           record of the root first, and say what it did: a "word", a
           "recovered" line for each run it settled, a "failure" line when
           it failed, with its cause on stderr, and a "point" line for each
           boundary of the roll-back; with -stop n, say "stopped n
           rolling-back" at boundary n of the roll-back and wait to be killed
  records  say each run of the root's journal as the Journal port answers
           it, the runs journal list lists: a "run <id> <state>" line each,
           oldest first, where the state is open or the outcome its close
           records
  plant    make the runs a JSON array on standard input names in the root's
           file journal, oldest first, through the host's adapter: each
           {"run", "extra", "writes": [{"path", "data"} or {"path",
           "remove": true}], "end"}, the end done, rolled back, or open for
           the last run alone, left as a crash leaves it
`

func main() {
	// Ctrl+C and SIGTERM are the kit's: its Main cancels the context the run is
	// given, on every system.
	os.Exit(term.Main(context.Background(), "gragas-crash", os.Stderr, func(ctx context.Context, args []string) int {
		if len(args) > 0 && args[0] == "plant" {
			// The process ends here, so what the plant holds is not released.
			_, code := plant(args[1:], os.Stdin, &say{w: os.Stderr})
			return code
		}
		if len(args) > 0 && args[0] == "run" {
			return runTree(ctx, args[1:], os.Getenv, os.Stdout, os.Stderr)
		}
		return run(ctx, args, os.Stdout, os.Stderr)
	}))
}

// say writes lines to one stream and keeps the first error, which ends the
// run failed.
type say struct {
	w   io.Writer
	err error
}

func (s *say) line(format string, args ...any) {
	if s.err == nil {
		_, s.err = fmt.Fprintf(s.w, format+"\n", args...)
	}
}

// run is the program with its streams.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	out, errs := &say{w: stdout}, &say{w: stderr}
	code := runWith(ctx, args, out, errs)
	if code == exit.Done && out.err != nil {
		return exit.Failed
	}
	return code
}

// A child is one run of the program: its ports over the root, the run id,
// the boundaries, and its streams.
type child struct {
	p         port.Ports
	root      model.Root
	id        string
	b         *bounds
	out, errs *say
}

func runWith(ctx context.Context, args []string, out, errs *say) int {
	if len(args) == 0 {
		errs.line("%s", strings.TrimSuffix(usage, "\n"))
		return exit.Usage
	}
	fl := flag.NewFlagSet("gragas-crash "+args[0], flag.ContinueOnError)
	fl.SetOutput(errs.w)
	dir := fl.String("root", "", "the root the plan writes")
	state := fl.String("state", "", "the state folder: the lock and the journal")
	id := fl.String("run", "", "the run id")
	at := fl.Int("stop", -1, "the boundary to stop at")
	plant := fl.String("plant", "", "a planted bug: record-first")
	files := fl.Int("files", 3, "how many data files the plan writes")
	tear := fl.Int("tear", -1, "cut the record's append after n bytes")
	if err := fl.Parse(args[1:]); err != nil || *dir == "" || *state == "" || (*id == "" && args[0] != "records") || (*plant != "" && *plant != "record-first") || *files < 1 || *files > 200 || (*tear >= 0 && args[0] != "apply") {
		errs.line("%s", strings.TrimSuffix(usage, "\n"))
		return exit.Usage
	}
	tree := &hostfs.Tree{}
	root, err := tree.Open(*dir)
	if err != nil {
		errs.line("gragas-crash: %v", err)
		return exit.Failed
	}
	b := &bounds{stop: *at, out: out, data: DataPaths(*files), record: recordPath,
		read: func(path string) ([]byte, error) { return tree.Read(root, path) }}
	if *tear >= 0 {
		b.tear = tear
	}
	clk, w := clock.Clock{}, hostfs.Writer{Tree: tree}
	lock := &hostfs.Lock{Dir: *state, Clock: clk}
	plugins, trust, bundles := pluginHost(tree, w, clk, *state, nil)
	c := child{
		p: port.Ports{
			Tree: tree, Owned: tree, FileNames: tree, Clock: clk,
			Writer:  countingWriter{Writer: w, b: b},
			Lock:    lock,
			Plugins: plugins, Trust: trust, Bundles: bundles,
			FileJournal: countingFileJournal{FileJournal: hostfs.FileJournal{Tree: tree, Dir: *state}, b: b, w: w},
		},
		root: root, id: *id, b: b, out: out, errs: errs,
	}
	switch args[0] {
	case "apply":
		if *plant == "record-first" {
			// The planted bug appends the record of the yes before the run
			// begins, outside the journal and the count, as a write path that
			// wrote the record first would.
			if err := plantRecord(tree, root, w); err != nil {
				errs.line("gragas-crash: %v", err)
				return exit.Failed
			}
		}
		return c.applyScript(ctx)
	case "recover":
		b.phase = stageRollingBack
		return c.recoverRoot(ctx)
	case "records":
		return c.records(ctx)
	}
	errs.line("%s", strings.TrimSuffix(usage, "\n"))
	return exit.Usage
}

// plantRecord appends the record of the yes outside the file journal, as a
// write path that wrote it first would.
func plantRecord(tree *hostfs.Tree, root model.Root, w hostfs.Writer) error {
	old, err := tree.Read(root, recordPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read the record to plant: %w", err)
	}
	if err := w.Replace(root, recordPath, append(append(old, []byte(`{"plan":"planted"}`)...), '\n')); err != nil {
		return fmt.Errorf("plant the record: %w", err)
	}
	return nil
}

// recordPath is the file the record of the yes is appended to.
const recordPath = "history.jsonl"

// DataPaths are the plan's n data files, in the order they are written:
// every third one, from the second, made under state/, the others rules
// replaced. The journey seeds each rule with Before.
func DataPaths(n int) []string {
	out := make([]string, 0, n)
	for i := range n {
		if i%3 == 1 {
			out = append(out, fmt.Sprintf("state/new%02d.yaml", i))
			continue
		}
		out = append(out, fmt.Sprintf("rules/r%02d.yaml", i))
	}
	return out
}

// Before is what a rule holds before the plan, and After what every data
// file holds once it is applied.
const (
	Before = "status: active\n"
	After  = "status: retired\n"
)

// applyScript runs the scripted plan.
func (c child) applyScript(ctx context.Context) int {
	digest := func(path string) (model.Digest, error) {
		data, err := c.p.Tree.Read(c.root, path)
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		return apply.DigestBytes(data), nil
	}
	o := apply.Run(ctx, c.p, c.root, apply.Spec{
		Command: "gragas-crash apply", Engine: "v0.0.0-crash", Run: c.id,
		Scope: []string{"rules/*.yaml", "state/*.yaml", recordPath},
		Plan: func(context.Context) (model.Plan, error) {
			return model.Plan{
				Delta: model.Delta{Changes: []model.Change{{Entity: "rule:a", Field: "status", Before: "active", After: "retired"}}},
				Yes:   &model.Yes{Who: "A Person <a@example.test>", At: 1794132000, Command: "gragas-crash apply"},
			}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			var out []model.Target
			for _, path := range c.b.data {
				before, err := digest(path)
				if err != nil {
					return nil, err
				}
				out = append(out, model.Target{Path: path, Before: before, Data: []byte(After)})
			}
			return out, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			before, err := digest(recordPath)
			return model.Target{Path: recordPath, Before: before, Data: []byte(`{"plan":"` + string(y.Plan) + `"}`), Append: true}, err
		},
	})
	if o.Word != model.Done {
		c.errs.line("gragas-crash: ended %s: %v %v", o.Word, o.Failure, o.Cause)
		return exit.Failed
	}
	for i, s := range c.b.stages {
		c.out.line("point %d %s", i, s)
	}
	return exit.Done
}

// records says each run of the root's journal as coreapi.JournalList reads
// it through the FileJournal port, as journal list does, so the journey judges a
// run by the engine's reader and never by the fields of a line, and the
// form of a line can move without blinding it. A journal the
// port refuses ends the run failed, with the refusal on stderr.
func (c child) records(ctx context.Context) int {
	l, err := coreapi.JournalList(ctx, c.p, c.root)
	if err != nil {
		c.errs.line("gragas-crash: %v", err)
		return exit.Failed
	}
	for _, r := range l.Runs {
		c.out.line("run %s %s", r.Run, r.State)
	}
	return exit.Done
}

// recoverRoot runs a write whose plan changes nothing: the write path rolls
// back every open record of the root before it plans, and ends done,
// nothing to do. It says the word, each run it settled, and the kind of a
// failure, one line each, and the cause of a failure on stderr.
func (c child) recoverRoot(ctx context.Context) int {
	o := apply.Run(ctx, c.p, c.root, apply.Spec{
		Command: "gragas-crash recover", Engine: "v0.0.0-crash", Run: c.id, Scope: []string{"rules/*.yaml"},
		Plan:   func(context.Context) (model.Plan, error) { return model.Plan{}, nil },
		Render: func(model.Delta) ([]model.Target, error) { return nil, nil },
	})
	c.out.line("word %s", o.Word)
	for _, rc := range o.Recovered {
		c.out.line("recovered %s", rc.Run)
	}
	if o.Failure != nil {
		c.out.line("failure %s", o.Failure.Kind())
	}
	for i, s := range c.b.stages {
		c.out.line("point %d %s", i, s)
	}
	if o.Cause != nil {
		c.errs.line("gragas-crash: recover ended %s: %v", o.Word, o.Cause)
	}
	if o.Word != model.Done {
		return exit.Failed
	}
	return exit.Done
}

// bounds numbers the boundaries between effects: one before and one after
// every run begun, ended or forgotten, every sweep and every file write, each
// with the stage of the run it falls in.
type bounds struct {
	stop   int
	out    *say
	data   []string
	record string
	stages []string
	// intent, written and recorded are how far the run has gone; intentRun
	// is the run whose Begin moved it past before-intent.
	intent, recorded bool
	written          int
	intentRun        string
	// phase, when it is set, is the stage of every boundary: a recovery's
	// are all of its roll-back.
	phase string
	// open is a run whose data files are not known ahead, the run mode's:
	// every write past the first that is not the record falls between files.
	open bool
	// intentLate is the planted bug of the run mode: a write path that
	// begins no run in the file journal before it writes;
	// heldIntent is that the run was held back, so the run stops for the
	// kill once its first file is written.
	intentLate, heldIntent bool
	// tear, when it is set, cuts the append of the record after that many
	// bytes of its line and newline, and stops there for the kill: a bounds
	// built without it, as every mode but apply -tear builds one, never
	// cuts. read is the file as the root holds it, for the cut to begin from.
	tear *int
	read func(path string) ([]byte, error)
}

// The five stages a boundary of the plan falls in, and the one of a
// recovery.
const (
	stageRollingBack  = "rolling-back"
	stageBeforeIntent = "before-intent"
	stageAfterIntent  = "after-intent"
	stageBetween      = "between-files"
	stageBeforeRecord = "before-record"
	stageAfterRecord  = "after-record"
)

func (b *bounds) stage() string {
	switch {
	case b.phase != "":
		return b.phase
	case !b.intent:
		return stageBeforeIntent
	case b.recorded:
		return stageAfterRecord
	case b.written == 0:
		return stageAfterIntent
	case b.open || b.written < len(b.data):
		return stageBetween
	}
	return stageBeforeRecord
}

// at is one boundary. At the one to stop at, it says so and waits for the
// kill: the process never goes past it, unless the line could not be
// written.
func (b *bounds) at() {
	n := len(b.stages)
	b.stages = append(b.stages, b.stage())
	if n != b.stop {
		return
	}
	b.out.line("stopped %d %s", n, b.stages[n])
	if b.out.err != nil {
		return // nobody heard it stop, so it runs on and ends
	}
	for {
		time.Sleep(time.Hour)
	}
}

// wrote moves the run on once a file is written.
func (b *bounds) wrote(path string) {
	if path == b.record || (b.open && isRecord(path)) {
		b.recorded = true
		return
	}
	b.written++
}

// countingWriter counts the writes that do not go through the file journal:
// the ones of a command that keeps no run.
type countingWriter struct {
	port.Writer
	b *bounds
}

func (c countingWriter) Replace(r model.Root, path string, data []byte) error {
	return c.write(path, func() error { return c.Writer.Replace(r, path, data) })
}

func (c countingWriter) ReplaceFrom(r model.Root, path string, src io.Reader) error {
	return c.write(path, func() error { return c.Writer.ReplaceFrom(r, path, src) })
}

func (c countingWriter) Remove(r model.Root, path string) error {
	return c.write(path, func() error { return c.Writer.Remove(r, path) })
}

// write is a step on each side of one write of path, which moves the run on
// once it is written.
func (c countingWriter) write(path string, w func() error) error {
	return c.b.write(path, w)
}

func (b *bounds) write(path string, w func() error) error {
	b.at()
	err := w()
	if err == nil {
		b.wrote(path)
	}
	if err == nil && b.heldIntent {
		b.plantedStop()
	}
	b.at()
	return err
}

// tears is whether the append to path is cut: only the record's, and only
// when -tear set a cut.
func (b *bounds) tears(path string) bool {
	return b.tear != nil && path == b.record
}

// cut is the append of line to path killed part way: the file is left
// holding its bytes before and the first tear bytes of line, as a write the
// process died inside leaves it, put there whole by put so no other cut can
// show. It says "stopped torn n" and waits to be killed.
func (b *bounds) cut(path string, line []byte, put func(data []byte) error) error {
	old, err := b.read(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	n := min(*b.tear, len(line))
	if err := put(append(slices.Clone(old), line[:n]...)); err != nil {
		return err
	}
	b.out.line("stopped torn %d", n)
	if b.out.err != nil {
		return nil // nobody heard it stop, so it runs on and ends
	}
	for {
		time.Sleep(time.Hour)
	}
}

// countingFileJournal counts the boundaries of the file journal: one on each
// side of Begin, Recover, Forget and every operation of the change Begin
// answers.
// Under the planted intent-late bug, Begin begins no run and answers a change
// that writes straight through w.
type countingFileJournal struct {
	port.FileJournal
	b *bounds
	w port.Writer
}

func (c countingFileJournal) Begin(r model.Root, run string, extra []byte) (port.FileChange, error) {
	c.b.at()
	if c.b.intentLate {
		// The planted bug journals nothing of the run, its intent and every
		// copy held back, so the first write lands with nothing to roll it
		// back from.
		c.b.intent, c.b.heldIntent = true, true
		c.b.at()
		return countingChange{FileChange: bypass{root: r, w: c.w, read: c.b.read}, b: c.b}, nil
	}
	ch, err := c.FileJournal.Begin(r, run, extra)
	if err == nil {
		c.b.intent, c.b.intentRun = true, run
	}
	c.b.at()
	if err != nil {
		return nil, err
	}
	return countingChange{FileChange: ch, b: c.b, run: run}, nil
}

func (c countingFileJournal) Recover(r model.Root) error {
	c.b.at()
	err := c.FileJournal.Recover(r)
	c.b.at()
	return err
}

func (c countingFileJournal) Forget(r model.Root, run string) error {
	c.b.at()
	err := c.FileJournal.Forget(r, run)
	c.b.at()
	return err
}

// countingSandbox and countingSteps count the two sweeps a cache clear makes
// after the journal's: a boundary on each side of each.
type countingSandbox struct {
	port.Sandbox
	b *bounds
}

func (c countingSandbox) Sweep() (int, []string, error) {
	c.b.at()
	n, inUse, err := c.Sandbox.Sweep()
	c.b.at()
	return n, inUse, err
}

type countingSteps struct {
	port.Steps
	b *bounds
}

func (c countingSteps) SweepCaches() (int, error) {
	c.b.at()
	n, err := c.Steps.SweepCaches()
	c.b.at()
	return n, err
}

// countingChange is the change of one run with a boundary on each side of
// each of its operations.
type countingChange struct {
	port.FileChange
	b   *bounds
	run string
}

func (c countingChange) Replace(path string, data []byte, holds string) error {
	return c.b.write(path, func() error { return c.FileChange.Replace(path, data, holds) })
}

func (c countingChange) Append(path string, data []byte) error {
	return c.b.write(path, func() error {
		if c.b.tears(path) {
			return c.b.cut(path, data, func(whole []byte) error { return c.FileChange.Replace(path, whole, "") })
		}
		return c.FileChange.Append(path, data)
	})
}

func (c countingChange) Remove(path string) error {
	return c.b.write(path, func() error { return c.FileChange.Remove(path) })
}

func (c countingChange) Done() error {
	c.b.at()
	err := c.FileChange.Done()
	if err == nil && c.run != "" && c.run == c.b.intentRun && c.b.written == 0 && !c.b.recorded {
		// a run that wrote nothing, a plugin read's, ended before the
		// write's run began: nothing is open, so the run is before its
		// intent again
		c.b.intent, c.b.intentRun = false, ""
	}
	c.b.at()
	return err
}

func (c countingChange) RollBack() error {
	c.b.at()
	err := c.FileChange.RollBack()
	c.b.at()
	return err
}

// bypass is the planted bug's change: it writes at once, keeps no copy and
// journals no step, and its end and roll-back do nothing.
type bypass struct {
	root model.Root
	w    port.Writer
	read func(path string) ([]byte, error)
}

func (p bypass) Replace(path string, data []byte, _ string) error {
	return p.w.Replace(p.root, path, data)
}

func (p bypass) Append(path string, data []byte) error {
	old, err := p.read(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return p.w.Replace(p.root, path, append(slices.Clone(old), data...))
}

func (p bypass) Remove(path string) error { return p.w.Remove(p.root, path) }
func (bypass) Done() error                { return nil }
func (bypass) RollBack() error            { return nil }

// plantedStop is the planted run's stop: its first file is written and its
// intent never journalled. It says "stopped n planted" and waits to be
// killed.
func (b *bounds) plantedStop() {
	b.out.line("stopped %d planted", len(b.stages))
	if b.out.err != nil {
		return
	}
	for {
		time.Sleep(time.Hour)
	}
}
