package tool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/tool"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// leaveWord starts this test binary as a program that starts another in its own
// tree and ends without waiting for it.
const leaveWord = "leave-a-process"

// mayLeave is what a refusal says of a run that may have left a process.
const mayLeave = "may have left a process running, or gragas could not tell"

// inError is what a refusal says of a run that ended with an error.
const inError = "ended with an error, so a process of it may still be running"

// canLeave puts the program leave starts in dir, the folder the run is in.
func canLeave(t *testing.T, dir string) {
	t.Helper()
	fake.Program(t, filepath.FromSlash(dir), "left-running", fake.Out("up\n"), fake.Sleep(time.Minute)) // go-proc ends the tree long before
}

// leave starts the program canLeave put here, and goes on once it runs.
func leave() int {
	up, says := io.Pipe()
	cmd := exec.CommandContext(context.Background(), "./left-running")
	cmd.Stdout = says
	go func() { says.CloseWithError(cmd.Run()) }()
	if _, err := up.Read(make([]byte, 1)); err != nil {
		fmt.Fprintln(os.Stderr, "the process to leave:", err)
		return exit.Failed
	}
	return exit.Done
}

// exchange puts another folder of this account's at dir.
func exchange(t *testing.T, dir string) {
	t.Helper()
	if err := exchanged(t, dir); err != nil {
		t.Fatal(err)
	}
}

// exchanged is exchange, answering its error. It changes nothing when the
// folder at dir can't be moved.
func exchanged(t *testing.T, dir string) error {
	t.Helper()
	dir = filepath.FromSlash(dir)
	if err := os.Rename(dir, dir+"-was"); err != nil {
		return err
	}
	return os.Mkdir(dir, 0o700)
}

// folderAt is the identity of the folder at dir, read from the open folder.
func folderAt(t *testing.T, dir string) fs.FileInfo {
	t.Helper()
	f, err := os.Open(filepath.FromSlash(dir))
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat()
	if err = errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	return info
}

// barsOpenFolder is whether this system lets no folder be moved while it is
// open as a step opens its scratch folder. The same move has to go through once
// the folder is closed, so a move that fails for another reason ends the test.
func barsOpenFolder(t *testing.T) bool {
	t.Helper()
	dir := filepath.FromSlash(private(t))
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	moved := os.Rename(dir, dir+"-was")
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if moved == nil {
		return false
	}
	if err := os.Rename(dir, dir+"-was"); err != nil {
		t.Fatalf("the control: a folder that is closed can't be moved: %v; open, %v", err, moved)
	}
	return true
}

// scratchChanged runs a held step and tries change on its scratch folder once
// the step's files are placed. The control says which of two ends is right on
// this system. Where the change goes through, the step is refused. Where the
// step's own handle bars it, the step is made in the folder it was bound to,
// and the change goes through once the step has ended.
func scratchChanged(t *testing.T, change func(t *testing.T, dir string) error) {
	t.Helper()
	bars := barsOpenFolder(t)
	const ranHere = "ran-here"
	root, mark := private(t), private(t)+"/ran"
	prog := program(t, private(t)+"/lint-a", answering(fake.AppendArgs(mark), fake.WriteFile(ranHere, "tool ran\n"), fake.Out("tool ran\n")))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Home: private(t)})
	s := stepScope(t, root, false)
	s.Floor, s.Scratch.Level = plugin.LevelSandboxed, model.Sandboxed
	r, dir := bind(t, tl, s), s.Scratch.Dir

	was, tries := folderAt(t, dir), 0
	var barred error
	onceFilesArePlaced(t, tl, func([]string) { tries, barred = tries+1, change(t, dir) })
	before := len(tl.Ran())
	_, err := stepRunOf(t, r)
	if tries != 1 || (barred != nil) != bars {
		t.Fatalf("the change was tried %d times and ended with %v; want one try, barred: %v", tries, barred, bars)
	}
	if !bars {
		notMade(t, "the scratch folder", err, tl, before, "no longer the folder it was")
		if fileThere(mark) {
			t.Error("the scratch folder: the tool ran")
		}
		if !t.Failed() {
			t.Log("the scratch folder: exchanged and refused")
		}
		return
	}
	if !os.SameFile(was, folderAt(t, dir)) {
		t.Errorf("%s is another folder, and the change ended with %v", dir, barred)
	}
	if got := len(tl.Ran()) - before; err != nil || got != 1 || !fileThere(dir+"/"+ranHere) {
		t.Errorf("the step: %v, %d runs, the tool ran in its folder: %v; want it made there, once", err, got, fileThere(dir+"/"+ranHere))
	}
	if err := change(t, dir); err != nil {
		t.Errorf("the change once the step has ended: %v; want it to go through", err)
	}
	if !t.Failed() {
		t.Log("the scratch folder: exchange barred by the step's own handle")
	}
}

// onceFilesArePlaced has do run while a held run of tl is made ready, after
// its files are placed and its Home is made, with the folders it is granted.
func onceFilesArePlaced(t *testing.T, tl *tool.Tool, do func(granted []string)) {
	t.Helper()
	parent := private(t)
	tool.FreshIn(tl, func(apart []string, prefix string) (string, func() error, error) {
		do(apart)
		dir := filepath.Join(filepath.FromSlash(parent), prefix+"own")
		return dir, func() error { return os.RemoveAll(dir) }, os.Mkdir(dir, 0o700)
	})
}

// notMade holds that err refuses a run that was not made, with says in it.
func notMade(t *testing.T, claim string, err error, tl *tool.Tool, before int, says string) {
	t.Helper()
	if !errors.Is(err, port.ErrRefused) || !strings.Contains(fmt.Sprint(err), says) {
		t.Errorf("%s: %v; want refused, saying %q", claim, err, says)
	}
	if got := len(tl.Ran()); got != before {
		t.Errorf("%s: %d runs started, want none", claim, got-before)
	}
}

// TestAControlThatMayHaveLeftAProcessFailsTheStartCheck: the probe behind the
// block is not started after a control with no block that left a process.
// Planted: StartCheck that does not ask leaver, and start that does not ask
// noneLeft (the check passes).
func TestAControlThatMayHaveLeftAProcessFailsTheStartCheck(t *testing.T) {
	t.Parallel()
	tl, dir := tool.New(tool.Config{Path: pathFolder(), Lang: "C", Self: self(t)}), private(t)
	canLeave(t, dir)
	setMode(t, dir, "leaves")
	err := tl.StartCheck(t.Context(), filepath.FromSlash(dir))
	if !errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), "the control") || !strings.Contains(fmt.Sprint(err), mayLeave) {
		t.Errorf("the start check = %v; want unavailable, naming the control and what it may have left", err)
	}
	if got := len(tl.Ran()); got != 1 {
		t.Errorf("%d runs, want the control alone", got)
	}
}

// TestTheStartCheckIsNotPassedInAnotherFolderThanItsControls: a folder
// exchanged between the control and the probe behind the block fails the check
// with that probe not started.
// Planted: start that does not ask stillThere (the check passes).
func TestTheStartCheckIsNotPassedInAnotherFolderThanItsControls(t *testing.T) {
	t.Parallel()
	tl, dir := tool.New(tool.Config{Path: pathFolder(), Lang: "C", Self: self(t)}), private(t)
	onceFilesArePlaced(t, tl, func([]string) { exchange(t, dir) })
	err := tl.StartCheck(t.Context(), filepath.FromSlash(dir))
	if !errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), "no longer the folder it was") {
		t.Errorf("the start check = %v; want unavailable, naming the folder", err)
	}
	if got := len(tl.Ran()); got != 1 {
		t.Errorf("%d runs, want the control alone", got)
	}
}

// heldCached is heldStep with a tools cache, its grant giving cacheNames. It
// answers the folder that holds the grant's cache folders too.
func heldCached(t *testing.T) (port.StepRunner, *tool.Tool, plugin.Scope, string) {
	t.Helper()
	root, cache := private(t), private(t)+"/tools"
	prog := program(t, private(t)+"/lint-a", answering(fake.Out("tool ran\n")))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Cache: cache})
	s := cached(t, root, "1.0.0")
	s.Floor, s.Scratch.Level = plugin.LevelSandboxed, model.Sandboxed
	key, err := tool.CacheKey("lint-a-plugin", "1.0.0", "lint-a", root)
	if err != nil {
		t.Fatal(err)
	}
	return bind(t, tl, s), tl, s, filepath.Join(filepath.FromSlash(cache), key)
}

// TestAHeldStepIsNotMadeInAnotherScratchFolder: the scratch folder is compared
// last before the start, so no step is made in another folder than the one it
// was bound to.
func TestAHeldStepIsNotMadeInAnotherScratchFolder(t *testing.T) {
	t.Parallel()
	scratchChanged(t, exchanged)
}

// TestAHeldStepIsNotMadeWhenAFolderItIsGrantedIsAnother: each folder a held
// step may write beside its scratch folder is compared last before the start,
// so one exchanged after the step's files are placed refuses the step,
// whichever it is.
// Planted: start that does not ask stillThere (every row red); housed or start
// that does not keep the Home it grants (red: the step is refused for a folder
// with no real path).
func TestAHeldStepIsNotMadeWhenAFolderItIsGrantedIsAnother(t *testing.T) {
	t.Parallel()
	// The Home is granted beside the scratch folder and before the caches.
	for at, claim := range []string{1: "the step's own Home", 2: "a cache folder", 3: "another cache folder", 4: "the Home's cache"} {
		if claim == "" {
			continue // the scratch folder has a test of its own
		}
		t.Run(claim, func(t *testing.T) {
			t.Parallel()
			r, tl, _, _ := heldCached(t)
			onceFilesArePlaced(t, tl, func(granted []string) {
				if len(granted) < 5 {
					t.Fatalf("granted %q, want five folders to write", granted)
				}
				exchange(t, granted[at])
			})
			before := len(tl.Ran())
			_, err := stepRunOf(t, r)
			notMade(t, claim, err, tl, before, "no longer the folder it was")
		})
	}
	t.Run("the config's Home", func(t *testing.T) {
		t.Parallel()
		home := private(t)
		r, tl, _, _ := heldStep(t, home)
		onceFilesArePlaced(t, tl, func([]string) { exchange(t, home) })
		before := len(tl.Ran())
		_, err := stepRunOf(t, r)
		notMade(t, "the config's Home", err, tl, before, "no longer the folder it was")
	})
}

// behindLink moves the folder at dir beside itself and puts a link to it at dir,
// so dir still leads to the same folder. It changes nothing when the folder
// can't be moved, and answers why.
func behindLink(t *testing.T, dir string) error {
	t.Helper()
	dir = filepath.FromSlash(dir)
	was := folderAt(t, dir)
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		return err
	}
	testenv.Link(t, dir+"-moved", dir)
	if !os.SameFile(was, folderAt(t, dir)) {
		t.Fatalf("the link at %s leads to another folder", dir)
	}
	return nil
}

// TestAHeldStepIsNotMadeWhenAFolderItIsGrantedIsAtAnotherRealPath: the real
// path of a folder a held step may write is compared before the start, beside
// its identity, so the same folder at another real path refuses the step.
func TestAHeldStepIsNotMadeWhenAFolderItIsGrantedIsAtAnotherRealPath(t *testing.T) {
	t.Parallel()
	t.Run("the scratch folder", func(t *testing.T) {
		t.Parallel()
		scratchChanged(t, behindLink)
	})
	t.Run("the config's Home", func(t *testing.T) {
		t.Parallel()
		home := private(t)
		r, tl, _, mark := heldStep(t, home)
		onceFilesArePlaced(t, tl, func([]string) {
			if err := behindLink(t, home); err != nil {
				t.Fatal(err)
			}
		})
		before := len(tl.Ran())
		_, err := stepRunOf(t, r)
		notMade(t, "the config's Home", err, tl, before, "no longer the folder it was")
		if fileThere(mark) {
			t.Error("the config's Home: the tool ran")
		}
	})
}

// TestAHeldStepIsNotMadeWhenTheMadeFolderAboveItsOwnIsAnother: a step that runs
// in a folder of the made one reads the made folder, which is compared before
// the start beside those the step may write. The folder the step runs in stays
// the one it was bound to here, and the made folder alone is another.
func TestAHeldStepIsNotMadeWhenTheMadeFolderAboveItsOwnIsAnother(t *testing.T) {
	t.Parallel()
	_, tl, s, mark := heldStep(t, private(t))
	s.Scratch.Made = s.Scratch.Dir
	s.Scratch.Dir += "/pkg/sub"
	made, dir := filepath.FromSlash(s.Scratch.Made), filepath.FromSlash(s.Scratch.Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r := bind(t, tl, s)
	if _, err := stepRunOf(t, r); err != nil || !fileThere(mark) {
		t.Fatalf("the step in the folders it was bound to: %v, the tool ran %v; want it run", err, fileThere(mark))
	}
	if err := os.Remove(filepath.FromSlash(mark)); err != nil {
		t.Fatal(err)
	}

	was := folderAt(t, dir)
	exchange(t, made)
	if err := os.Rename(filepath.Join(made+"-was", "pkg"), filepath.Join(made, "pkg")); err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(was, folderAt(t, dir)) {
		t.Fatalf("%s is another folder; want the one the step was bound to", dir)
	}
	before := len(tl.Ran())
	_, err := stepRunOf(t, r)
	notMade(t, "the made folder", err, tl, before, "the made folder "+hosttrust.Quote(made)+" is no longer the folder it was")
	if fileThere(mark) {
		t.Error("the made folder: the tool ran")
	}
}

// TestAHeldRunIsNotMadeWithAFolderToWriteThatIsNotKept: a held run is made when
// each folder it may write is kept as it was found, and is refused when one of
// them is not, with the tool not started.
func TestAHeldRunIsNotMadeWithAFolderToWriteThatIsNotKept(t *testing.T) {
	t.Parallel()
	dir, home, other, mark := private(t), private(t), private(t), private(t)+"/ran"
	prog := program(t, private(t)+"/lint-a", answering(fake.AppendArgs(mark), fake.Out("tool ran\n")))
	tl := tool.New(tool.Config{Path: pathFolder(), Lang: "C", Self: self(t)})
	all := []string{dir, home, other}
	for _, kept := range [][]string{{home, other}, {dir, other}, {dir, home}} {
		before := len(tl.Ran())
		_, err := tool.HeldStartOf(tl, t.Context(), prog, all, kept)
		notMade(t, fmt.Sprintf("kept %q", kept), err, tl, before, "could not be resolved to its real path")
		if fileThere(mark) {
			t.Fatalf("kept %q: the tool ran", kept)
		}
	}
	if _, err := tool.HeldStartOf(tl, t.Context(), prog, all, all); err != nil || !fileThere(mark) {
		t.Errorf("each folder kept: %v, the tool ran %v; want it run", err, fileThere(mark))
	}
}

// TestAHeldStepIsNotMadeWithAKeptFolderExchangedSinceItsFirstUse: a cache
// folder and the config's Home are the ones their first run used, for each
// later step of the process, a cache folder until a sweep takes the caches away.
// Planted: cacheEnv that keeps the folder as this step opened it (both cache
// rows red); start that keeps the Home as this run found it (its row red);
// SweepCaches that does not forget (the swept row red).
func TestAHeldStepIsNotMadeWithAKeptFolderExchangedSinceItsFirstUse(t *testing.T) {
	t.Parallel()
	for _, name := range []string{cacheNames()[0], tool.HomeCacheFolder} {
		r, tl, _, key := heldCached(t)
		if _, err := stepRunOf(t, r); err != nil {
			t.Fatalf("the first step: %v", err)
		}
		exchange(t, filepath.Join(key, name))
		before := len(tl.Ran())
		_, err := stepRunOf(t, r)
		notMade(t, name, err, tl, before, "no longer the folder it was")
	}
	home := private(t)
	r, tl, _, _ := heldStep(t, home)
	if _, err := stepRunOf(t, r); err != nil {
		t.Fatal(err)
	}
	exchange(t, home)
	before := len(tl.Ran())
	_, err := stepRunOf(t, r)
	notMade(t, "the config's Home", err, tl, before, "no longer the folder it was")

	r, tl, _, _ = heldCached(t)
	if _, err := stepRunOf(t, r); err != nil {
		t.Fatal(err)
	}
	if _, err := tl.SweepCaches(); err != nil {
		t.Fatal(err)
	}
	if _, err := stepRunOf(t, r); err != nil {
		t.Errorf("a step after the caches were swept: %v; want it run", err)
	}
}

// TestAHeldStepIsGivenItsFolderByItsRealPath: a scratch folder named through a
// link is granted, and entered, by the path the link leads to.
// Planted: byRealPath that answers l as it is (red).
func TestAHeldStepIsGivenItsFolderByItsRealPath(t *testing.T) {
	t.Parallel()
	links, scratch, home := private(t), private(t), private(t)
	testenv.Link(t, scratch, links+"/scratch")
	_, tl, s, _ := heldStep(t, home)
	s.Scratch.Dir = links + "/scratch"
	if _, err := stepRunOf(t, bind(t, tl, s)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(scratch), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.FromSlash(scratch), filepath.FromSlash(home)}; !slices.Equal(h.ReadWrite, want) {
		t.Errorf("read-write = %q, want %q", h.ReadWrite, want)
	}
	if got := tl.Ran()[len(tl.Ran())-1].Dir; got != scratch {
		t.Errorf("run in %s, want %s", got, scratch)
	}
}

// TestNoHeldRunIsMadeAfterARunThatMayHaveLeftAProcess: a run of any tool, held
// or not, however it ended, that may have left a process running refuses each
// held run after it, naming that tool and no path. A tool that only did not
// wait for a program it started is such a run, and so is one go-proc ended
// with any error, whatever Left says.
// Planted: start that does not ask noneLeft (every row red); start that does
// not keep what Run answered (the rows of a real run red); keep that reads
// Left alone (every row that says inError, and the two over the cap, red);
// keep that asks for no Ended beside a refusal, or for no Contained (a row
// each red).
func TestNoHeldRunIsMadeAfterARunThatMayHaveLeftAProcess(t *testing.T) {
	t.Parallel()
	ended := func(name string, res proc.Result, why error) func(*testing.T, port.StepRunner, *tool.Tool, plugin.Scope) {
		return func(t *testing.T, _ port.StepRunner, tl *tool.Tool, _ plugin.Scope) {
			t.Helper()
			_, _ = tool.OutcomeOf(tl, t.Context(), name, 0, res, why)
		}
	}
	cancelled := func(t *testing.T, _ port.StepRunner, tl *tool.Tool, _ plugin.Scope) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, _ = tool.OutcomeOf(tl, ctx, "lint-b", 0, proc.Result{Code: -1}, errors.Join(context.Canceled, proc.Ended{Why: proc.WhyCancelled}))
	}
	contained := func(t *testing.T, _ port.StepRunner, tl *tool.Tool, _ plugin.Scope) {
		t.Helper()
		tool.Keep(tl, "lint-b", proc.Limits{Contained: true}, proc.Result{}, proc.ErrRefused)
	}
	held := func(mode string) func(*testing.T, port.StepRunner, *tool.Tool, plugin.Scope) {
		return func(t *testing.T, r port.StepRunner, _ *tool.Tool, s plugin.Scope) {
			t.Helper()
			setMode(t, s.Scratch.Dir, mode)
			_, _ = stepRunOf(t, r)
			setMode(t, s.Scratch.Dir, "armed")
		}
	}
	for claim, c := range map[string]struct {
		by, says string
		first    func(*testing.T, port.StepRunner, *tool.Tool, plugin.Scope)
	}{
		"an open run of another tool that did not wait for its child": {"lint-b", mayLeave, openLeaver},
		"a held run":                         {"lint-a", mayLeave, held("leaves")},
		"a held run that was not armed":      {"lint-a", mayLeave, held("not started, leaves")},
		"a run that ended by itself":         {"lint-b", mayLeave, ended("lint-b", proc.Result{Left: true}, nil)},
		"a run its deadline ended":           {"lint-b", mayLeave, ended("lint-b", proc.Result{Code: -1, Left: true}, proc.Ended{Why: proc.WhyDeadline})},
		"a run its cap ended":                {"lint-b", mayLeave, ended("lint-b", proc.Result{Code: -1, Left: true}, proc.Ended{Why: proc.WhyCap})},
		"a run that held its output outside": {"lint-b", mayLeave, ended("lint-b", proc.Result{Left: true}, proc.Ended{Why: proc.WhyEscaped})},
		"a run with an error of any kind":    {"lint-b", inError, ended("lint-b", proc.Result{}, errors.New("made up"))},
		"errors joined": {"lint-b", inError, ended("lint-b", proc.Result{Code: -1},
			errors.Join(proc.Ended{Why: proc.WhyCap}, errors.New("made up")))},
		"a refusal with an end beside it": {"lint-b", inError, ended("lint-b", proc.Result{},
			errors.Join(proc.ErrRefused, proc.Ended{Why: proc.WhyCancelled}))},
		"a contained run refused": {"lint-b", inError, contained},
		"a contained run whose start failed": {"lint-b", inError, func(t *testing.T, _ port.StepRunner, tl *tool.Tool, _ plugin.Scope) {
			t.Helper()
			tool.Keep(tl, "lint-b", proc.Limits{Contained: true}, proc.Result{}, failedStart())
		}},
		"a run the caller cancelled": {"lint-b", inError, cancelled},
		// A real run each. Whether its group was seen empty is the system's to
		// say, so the row holds no more than that it is named.
		"an open run over its cap":           {"lint-b", "", openOverCap},
		"a held run over its cap, not armed": {"lint-a", "", held("not started, over its cap")},
	} {
		r, tl, s, mark := heldLeaver(t)
		c.first(t, r, tl, s)
		if err := os.Remove(filepath.FromSlash(mark)); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		before := len(tl.Ran())
		_, err := stepRunOf(t, r)
		notMade(t, claim, err, tl, before, c.by+", run before it, "+c.says)
		if c.says == inError && strings.Contains(fmt.Sprint(err), "docker") {
			t.Errorf("%s: %v; want no word on a container's init", claim, err)
		}
		if fileThere(mark) || strings.Contains(fmt.Sprint(err), "/"+c.by) {
			t.Errorf("%s: the tool ran %v, or a path is said: %v", claim, fileThere(mark), err)
		}
	}
}

// TestAHeldRunIsMadeAfterARunThatLeftNothing: a tool that found something, a
// run go-proc refused before anything of it started, and a program that is gone
// when it is to start stop no held run after them.
// Planted: keep that takes an exit of 1 for an error, keep with no word on a
// refusal, and start that does not look for the program (a row each red).
func TestAHeldRunIsMadeAfterARunThatLeftNothing(t *testing.T) {
	t.Parallel()
	for claim, first := range map[string]func(*testing.T, *tool.Tool, plugin.Scope){
		"an exit of 1": func(t *testing.T, tl *tool.Tool, _ plugin.Scope) {
			t.Helper()
			if out, err := tool.OutcomeOf(tl, t.Context(), "lint-b", 0, proc.Result{Code: 1}, nil); err != nil || out.Code != 1 {
				t.Errorf("code %d, %v; want 1 and no error", out.Code, err)
			}
		},
		"a refusal": func(t *testing.T, tl *tool.Tool, _ plugin.Scope) {
			t.Helper()
			if _, err := tool.OutcomeOf(tl, t.Context(), "lint-b", 0, proc.Result{}, fmt.Errorf("made up: %w", proc.ErrRefused)); err == nil {
				t.Error("a refused run has no error")
			}
		},
		"a start that failed": func(t *testing.T, tl *tool.Tool, _ plugin.Scope) {
			t.Helper()
			if _, err := tool.OutcomeOf(tl, t.Context(), "lint-b", 0, proc.Result{Code: -1}, failedStart()); err == nil {
				t.Error("a start that failed has no error")
			}
		},
		"a program that is gone": func(t *testing.T, tl *tool.Tool, _ plugin.Scope) {
			t.Helper()
			if _, err := tool.StartOf(tl, t.Context(), "lint-b", private(t)+"/gone", private(t), private(t)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%v; want that it is not there", err)
			}
		},
	} {
		r, tl, s, mark := heldLeaver(t)
		first(t, tl, s)
		if _, err := stepRunOf(t, r); err != nil || !fileThere(mark) {
			t.Errorf("%s: the held run after it: %v, the tool ran %v; want it made", claim, err, fileThere(mark))
		}
	}
}

// openOverCap is a run of lint-b with no block that prints more than its cap.
func openOverCap(t *testing.T, _ port.StepRunner, tl *tool.Tool, _ plugin.Scope) {
	t.Helper()
	b := program(t, private(t)+"/lint-b", printing(strings.Repeat("x", 4096), 0))
	_, err := tool.StartOf(tl, t.Context(), "lint-b", b, private(t), private(t))
	if e, ok := errors.AsType[*tool.Ended](err); !ok || e.Why != tool.EndedCap {
		t.Errorf("%v; want it ended at its cap", err)
	}
}

// heldLeaver is heldStep with a second tool, lint-b, that starts a process and
// does not wait for it.
func heldLeaver(t *testing.T) (port.StepRunner, *tool.Tool, plugin.Scope, string) {
	t.Helper()
	root, mark := private(t), private(t)+"/ran"
	a := program(t, private(t)+"/lint-a", answering(fake.AppendArgs(mark), fake.Out("tool ran\n")))
	b := program(t, private(t)+"/lint-b", answering(fake.Run(self(t), leaveWord)))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": a, "lint-b@1.2.3": b}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t)})
	s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
		Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
	canLeave(t, s.Scratch.Dir)
	return bind(t, tl, s), tl, s, mark
}

// openLeaver is a step of lint-b with no block, in a read of its own.
func openLeaver(t *testing.T, _ port.StepRunner, tl *tool.Tool, s plugin.Scope) {
	t.Helper()
	s.Manifest = stepManifest()
	s.Manifest.Tool, s.Manifest.Programs[0].Found.ID = "lint-b", "lint-b"
	s.Floor = plugin.LevelIsolated
	s.Scratch = model.Scratch{Dir: private(t), Level: model.Isolated, Seconds: 60}
	canLeave(t, s.Scratch.Dir)
	if _, err := bind(t, tl, s).Run(t.Context(), 1, 1, plugin.Step{Run: &plugin.Run{Program: "lint-b"}}); err != nil {
		t.Fatalf("the open step: %v", err)
	}
}

// TestNoToolIsAskedItsVersionBehindTheBlockAfterARunThatMayHaveLeftAProcess: a
// version run held by the sandbox setting is refused as a held step is.
// Planted: start that does not ask noneLeft (red).
func TestNoToolIsAskedItsVersionBehindTheBlockAfterARunThatMayHaveLeftAProcess(t *testing.T) {
	t.Parallel()
	root := private(t)
	prog := program(t, private(t)+"/lint-a", answering())
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Block: true, BlockWorks: func(context.Context) error { return nil }})
	if _, err := tool.OutcomeOf(tl, t.Context(), "lint-b", 0, proc.Result{Left: true}, nil); err != nil {
		t.Fatal(err)
	}
	s := stepScope(t, root, false)
	_, err := tl.Bind(t.Context(), s)
	notMade(t, "a version run", err, tl, 1, "lint-b, run before it, "+mayLeave)
}
