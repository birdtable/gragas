package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// failsWriting is the ports a folder is written through, whose answer to one
// step is a system's error, which names the folder as it was typed.
type failsWriting struct {
	port.Tree
	port.Writer
	port.Lock
	port.Remote
	port.FileJournal
	typed, step string
	at          model.Root
}

// writesTo is the ports of w, which open typed as the folder at.
func writesTo(w *porttest.World, typed string, at model.Root) (port.Ports, *failsWriting) {
	p := w.Ports()
	f := &failsWriting{Tree: p.Tree, Writer: p.Writer, Lock: p.Lock, Remote: p.Remote, FileJournal: p.FileJournal, typed: typed, at: at}
	p.Tree, p.Writer, p.Lock, p.Remote, p.FileJournal = f, f, f, f, f
	return p, f
}

func (f *failsWriting) fail(step string, err error) error {
	if step != f.step {
		return err
	}
	return &fs.PathError{Op: step, Path: f.typed, Err: fs.ErrPermission}
}

func (f *failsWriting) Open(dir string) (model.Root, error) {
	if dir == f.typed {
		return f.at, nil
	}
	return f.Tree.Open(dir)
}

func (f *failsWriting) OpenIn(root model.Root, dir string) (model.Root, error) {
	in, err := f.Tree.OpenIn(root, dir)
	return in, f.fail("open in", err)
}

func (f *failsWriting) Stat(root model.Root, p string) (model.Entry, error) {
	e, err := f.Tree.Stat(root, p)
	return e, f.fail("stat", err)
}

func (f *failsWriting) Read(root model.Root, p string) ([]byte, error) {
	data, err := f.Tree.Read(root, p)
	return data, f.fail("read", err)
}

func (f *failsWriting) Replace(root model.Root, p string, data []byte) error {
	if err := f.fail("replace", nil); err != nil {
		return err
	}
	return f.Writer.Replace(root, p, data)
}

func (f *failsWriting) Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if err := f.refuses(which); err != nil {
		return model.Hold{}, err
	}
	if err := f.fail("take", nil); err != nil {
		return model.Hold{}, err
	}
	return f.Lock.Take(ctx, root, which)
}

func (f *failsWriting) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if err := f.refuses(which); err != nil {
		return model.Hold{}, err
	}
	return f.Lock.Wait(ctx, root, which)
}

// refuses is a lock's own refusal, for a step that asks for one.
func (f *failsWriting) refuses(which model.Lock) error {
	switch f.step {
	case "held":
		return fmt.Errorf("lock %s: %w", f.typed, &porttest.HeldError{Root: model.Root(f.typed), Which: which, Since: now})
	case "one step", "two steps", "names it":
		return fmt.Errorf("lock %s: %w", f.typed, stepsOf(f.step))
	}
	return nil
}

func (f *failsWriting) Release(h model.Hold) error { return f.fail("release", f.Lock.Release(h)) }

func (f *failsWriting) Sum(ctx context.Context, root model.Root) (string, error) {
	sum, err := f.Remote.Sum(ctx, root)
	return sum, f.fail("sum", err)
}

func (f *failsWriting) Runs(root model.Root) ([]model.FileRun, error) {
	runs, err := f.FileJournal.Runs(root)
	return runs, f.fail("runs", err)
}

func (f *failsWriting) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	if err := f.fail("begin", nil); err != nil {
		return nil, err
	}
	ch, err := f.FileJournal.Begin(root, run, extra)
	return failsChanging{FileChange: ch, f: f}, err
}

// stepsOf is the error of a folder that is not trusted, by the step it is for,
// with the lines that fix it.
type stepsOf string

func (stepsOf) Error() string { return "the state folder of made-up is not trusted" }

func (s stepsOf) Steps() []string {
	switch s {
	case "one step":
		return []string{"chmod go-w '/state'"}
	case "names it":
		return []string{"chmod go-w '/state'", "chmod go-w '/x/someone:MADE-up@host.example'"}
	}
	return []string{"chown me '/state'", "chmod go-w '/state'"}
}

type failsChanging struct {
	port.FileChange
	f *failsWriting
}

func (c failsChanging) Replace(p string, data []byte, holds string) error {
	if err := c.f.fail("change", nil); err != nil {
		return err
	}
	return c.FileChange.Replace(p, data, holds)
}

func (c failsChanging) Done() error {
	if err := c.f.fail("done", nil); err != nil {
		return err
	}
	return c.FileChange.Done()
}

// TestAFolderWrittenIntoIsNamedAsItMayBeShown: a folder that a release, the
// contract's fixture or a recording is written into is named by its path in the
// answer and in the error of each step, and where it was typed as an address
// that holds a login, by neither: they say why, and the cause. Planted
// failures: each step's error printed as it came, and the folder's name as
// typed in the answers.
func TestAFolderWrittenIntoIsNamedAsItMayBeShown(t *testing.T) {
	t.Parallel()
	type command struct {
		steps []string
		run   func(t *testing.T, typed, step string) string
	}
	for name, c := range map[string]command{
		"release":          {[]string{"take", "release", "stat", "replace", "open in", "sum", "written", "differs"}, writesRelease},
		"contract fixture": {[]string{"take", "release", "change", "none"}, writesFixture},
		"plugin record":    {[]string{"take", "release", "runs", "begin", "read", "change", "done"}, writesRecording},
	} {
		for typed, shown := range map[string]bool{"https://someone:made-up@host.example/p/1.0.0": false, "someone:made-up@host.example/p/1.0.0": false, "/none/made-up/p/1.0.0": true} {
			for _, step := range c.steps {
				if said := c.run(t, typed, step); said == "" || strings.Contains(said, "made-up") != shown {
					t.Errorf("%s, %s of %s says %q, want the folder named: %t", name, step, typed, said, shown)
				}
			}
		}
	}
}

func writesRelease(t *testing.T, typed, step string) string {
	t.Helper()
	w, ask := ownerWorld(t, "package wrap\n")
	plan := plannedOf(t, w, ask)
	p, f := writesTo(w, typed, w.Seed(path.Join("/out", typed), map[string]string{"keep": "k"}))
	switch f.step = step; step {
	case "written":
		if err := coreapi.WriteRelease(t.Context(), p, typed, plan); err != nil {
			t.Fatal(err)
		}
	case "differs":
		plan.Fingerprint = "h1:other"
	}
	return refusedWith(nil, coreapi.WriteRelease(t.Context(), p, typed, plan))
}

func writesFixture(t *testing.T, typed, step string) string {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Instant(time.Unix(now, 0))
	w.SeedAssets(map[string]string{contract.FixtureDir + "/a.json": "{}", "fixture/a": "", "format/schema/a": "", "project/schema/a": ""})
	p, f := writesTo(w, typed, w.Seed(path.Join("/out", typed), map[string]string{"keep": "k"}))
	f.step = step
	got, err := coreapi.ContractFixture(t.Context(), p, model.FixtureRequest{Out: typed, Apply: true, Here: w.Seed("/here", nil), Run: "run-1"})
	if got.Wrote != (step == "none") {
		t.Errorf("%s: wrote is %t, %v", step, got.Wrote, err)
	}
	if step != "none" && step != "release" && step != "change" && !errors.Is(err, coreapi.ErrFolderBusy) {
		t.Errorf("%s: %v, want the folder said to be busy", step, err)
	}
	if err == nil {
		return got.Out
	}
	return told(t, got, err)
}

func writesRecording(t *testing.T, typed, step string) string {
	t.Helper()
	w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil })
	p, f := writesTo(w, typed, w.Seed(path.Join("/out", typed), map[string]string{"plugin.wasm": "MODULE"}))
	ch, r, err := coreapi.PluginRecord(t.Context(), p, coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record"), Dir: typed, Op: "entries", Apply: true, Line: wordsLine})
	if r != nil || err != nil {
		t.Fatalf("PluginRecord: %+v, %v", r, err)
	}
	f.step = step
	out := ch.Apply(t.Context(), "")
	return refusedWith(out.Refusal, out.Cause)
}

// TestAHeldLockOfAFolderNotShownSaysSinceWhen: a run that finds the lock of a
// folder it may not show held says since when, and one that finds the state
// folder not trusted says the steps that fix it, with the folder in neither.
// Planted failure: the cause alone.
func TestAHeldLockOfAFolderNotShownSaysSinceWhen(t *testing.T) {
	t.Parallel()
	since := strconv.Itoa(now)
	for name, run := range map[string]func(t *testing.T, typed, step string) string{"release": writesRelease, "contract fixture": writesFixture, "plugin record": writesRecording} {
		for step, want := range map[string]string{
			"held": "lock is held by another run since " + since, "one step": "; to fix it: chmod go-w '/state'", "two steps": "not repeated", "names it": "not repeated",
		} {
			said := run(t, "someone:made-up@host.example/p/1.0.0", step)
			if !strings.Contains(said, want) || strings.Contains(strings.ToLower(said), "made-up") {
				t.Errorf("%s, %s says %q, want %q and no folder", name, step, said, want)
			}
		}
	}
	for step, want := range map[string]int{"two steps": 2, "names it": 0} {
		w, ask := ownerWorld(t, "package wrap\n")
		plan := plannedOf(t, w, ask)
		typed := "someone:made-up@host.example/p/1.0.0"
		p, f := writesTo(w, typed, w.Seed(path.Join("/out", typed), map[string]string{"keep": "k"}))
		f.step = step
		if got := model.StepsOf(coreapi.WriteRelease(t.Context(), p, typed, plan)); len(got) != want {
			t.Errorf("%s: the refusal has the steps %q, want %d", step, got, want)
		}
	}
}
