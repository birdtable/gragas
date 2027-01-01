package tool_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// askedBehind is what every refusal of a version run behind the block says.
const askedBehind = "asked its version behind the block"

// versionIn makes every version run of tl take the folder it answers, one of
// the test's own that stays after the run, with the fake child's mode in it,
// so a test reads there what the run was held to. A held run's own folder is
// a new one each time.
func versionIn(t *testing.T, tl *tool.Tool, mode string) string {
	t.Helper()
	dir := private(t)
	setMode(t, dir, mode)
	tool.FreshIn(tl, func(_ []string, prefix string) (string, func() error, error) {
		if strings.HasPrefix(prefix, "gragas-version-") {
			return filepath.FromSlash(dir), func() error { return nil }, nil
		}
		d, err := os.MkdirTemp(filepath.FromSlash(private(t)), prefix)
		return d, func() error { return os.RemoveAll(d) }, err
	})
	return dir
}

// blocked is a Tool with the block set and a start check that passes, that
// finds lint-a for root at prog.
func blocked(t *testing.T, root, prog string) tool.Config {
	t.Helper()
	return tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Block: true,
		BlockWorks: func(context.Context) error { return nil }}
}

// TestNoToolIsAskedItsVersionBeforeTheStartCheckPassed: with the block set and
// a start check that does not pass, or none wired, no tool is asked its
// version, though the held child would say the block was set: the sandbox is
// missing, the words are those of a version run refused behind the block, no
// folder is made, nothing starts, and the tools file's place is not tried. A
// cancel during the check is the cancel. Risk: a version run that counts as
// held on the child's word alone, where the start check is what proves the
// block.
// Planted: versionBy that does not ask BlockWorks (every row red); its nil
// taken for a pass (the row with none wired red); a cancel told as the
// sandbox missing (its row red).
func TestNoToolIsAskedItsVersionBeforeTheStartCheckPassed(t *testing.T) {
	t.Parallel()
	for claim, check := range map[string]func(context.Context, context.CancelFunc) error{
		"the check fails": func(context.Context, context.CancelFunc) error {
			return fmt.Errorf("the control was denied: %w", port.ErrUnavailable)
		},
		"the check fails with an error of another kind": func(context.Context, context.CancelFunc) error { return errors.New("no folder") },
		"no check is wired":                             nil,
		"the run is cancelled during the check": func(ctx context.Context, cancel context.CancelFunc) error {
			cancel()
			return errors.Join(ctx.Err(), port.ErrUnavailable)
		},
	} {
		root := private(t)
		prog, other := private(t)+"/lint-a", private(t)+"/lint-a"
		prog, other = program(t, prog, marking(prog)), program(t, other, marking(other))
		c := blocked(t, root, prog)
		c.Machine = map[string]string{"lint-a@1.2.3": other}
		ctx, cancel := context.WithCancel(t.Context())
		c.BlockWorks = nil
		if check != nil {
			c.BlockWorks = func(ctx context.Context) error { return check(ctx, cancel) }
		}
		tl, folders := tool.New(c), 0
		tool.FreshIn(tl, func(_ []string, prefix string) (string, func() error, error) {
			folders++
			d, err := os.MkdirTemp(filepath.FromSlash(private(t)), prefix)
			return d, func() error { return os.RemoveAll(d) }, err
		})
		_, err := tl.Bind(ctx, scriptScope(t, root, stepManifest(), model.Isolated, &notes{}))
		if ctx.Err() != nil {
			if !errors.Is(err, context.Canceled) || errors.Is(err, port.ErrUnavailable) || errors.Is(err, port.ErrRefused) {
				t.Errorf("%s: %v; want the cancel alone", claim, err)
			}
		} else {
			refusedBehind(t, claim, err)
			if !errors.Is(err, port.ErrUnavailable) || !errors.Is(err, port.ErrStepNotReady) || errors.Is(err, port.ErrRefused) {
				t.Errorf("%s: %v; want the sandbox missing", claim, err)
			}
		}
		cancel()
		if asked(prog) || asked(other) || len(tl.Ran()) != 0 || folders != 0 {
			t.Errorf("%s: asked %v and %v, runs %+v, %d folders; want nothing started and no folder made", claim, asked(prog), asked(other), tl.Ran(), folders)
		}
	}
}

// TestTheStartCheckIsAskedOnlyWithTheBlockSet: with the block not set no
// version run asks the start check, and with it set each one does. Risk: a
// probe run on the machine of a person who set no block.
// Planted: BlockWorks asked with no regard to Block (red).
func TestTheStartCheckIsAskedOnlyWithTheBlockSet(t *testing.T) {
	t.Parallel()
	for block, want := range map[bool]int{false: 0, true: 1} {
		root, checks := private(t), 0
		c := blocked(t, root, program(t, private(t)+"/lint-a", answering()))
		c.Block = block
		c.BlockWorks = func(context.Context) error { checks++; return nil }
		bind(t, tool.New(c), scriptScope(t, root, stepManifest(), model.Isolated, &notes{}))
		if checks != want {
			t.Errorf("block %v: the start check asked %d times, want %d", block, checks, want)
		}
	}
}

// TestAHeldVersionRunThatIsEndedSaysItWasBehindTheBlock: a tool that runs past
// its deadline, or prints past its cap, when asked its version behind the
// block is told with the words that say where it was asked, since one that
// waits for what the block denies answers the same line typed by hand, and
// that the block may be the cause, with the way out. With the block not set
// the words are as they were.
// Planted: the words left as the open run's (the held rows red).
func TestAHeldVersionRunThatIsEndedSaysItWasBehindTheBlock(t *testing.T) {
	t.Parallel()
	for why, row := range map[string]struct {
		body []fake.Step
		wait time.Duration
		most int
	}{
		tool.EndedDeadline: {[]fake.Step{fake.Sleep(2 * time.Minute)}, time.Second, 1 << 20},
		tool.EndedCap:      {printing(strings.Repeat("x", 4096), 0), versionWait, 64},
	} {
		for _, block := range []bool{true, false} {
			root := private(t)
			c := blocked(t, root, program(t, private(t)+"/lint-a", row.body))
			c.Block, c.VersionWait = block, row.wait
			if block && why == tool.EndedDeadline {
				// Behind the block gragas's binary starts first and then the tool: a slow runner takes seconds to arm it.
				c.VersionWait = 15 * time.Second
			}
			tl := tool.New(c)
			tl.Bound(versionWait, row.most)
			_, err := tl.Bind(t.Context(), scriptScope(t, root, stepManifest(), model.Isolated, &notes{}))
			e, ok := errors.AsType[*tool.Ended](err)
			if !ok || e.Why != why || strings.Contains(err.Error(), askedBehind) != block || strings.Contains(err.Error(), model.MayBeTheBlock) != block || errors.Is(err, port.ErrMayBeTheBlock) != block {
				t.Errorf("%s, block %v: %v; want it ended so, saying %q and that the block may be the cause only behind it", why, block, err, askedBehind)
			}
		}
	}
}

// TestWithTheBlockSetEveryVersionRunIsHeld: with the block set, the run that
// asks a tool its version is held at each level a step can have, to the
// empty folder made for it and its Home, read-write, and the program's folder,
// read-only; the project is beneath none of them. With the block not set the
// run is as it was, at both levels. Risk: a program run with no block by a
// person whose settings ask for one.
// Planted: Config.Block not read by versionBy (the held rows red); the hold
// set with no regard to it (the open rows red); the root granted (the held
// rows red).
func TestWithTheBlockSetEveryVersionRunIsHeld(t *testing.T) {
	t.Parallel()
	for _, level := range []model.Level{model.Isolated, model.Sandboxed} {
		for _, block := range []bool{true, false} {
			claim := fmt.Sprintf("%s, block %v", level, block)
			root := private(t)
			prog := program(t, private(t)+"/lint-a", answering())
			c := blocked(t, root, prog)
			c.Block = block
			tl := tool.New(c)
			dir := versionIn(t, tl, "armed")
			r := bind(t, tl, scriptScope(t, root, stepManifest(), level, &notes{}))
			if got := r.Tool().Version; got != "1.2.3" {
				t.Errorf("%s: the version is %q, want 1.2.3", claim, got)
			}
			ran := tl.Ran()
			if len(ran) != 1 || ran[0].Shape != "version" {
				t.Fatalf("%s: runs = %+v, want the one version run", claim, ran)
			}
			if !block {
				if ran[0].Held != "" || fileThere(dir+"/"+fakeHeld) {
					t.Errorf("%s: the version run was held (%q)", claim, ran[0].Held)
				}
				continue
			}
			if ran[0].Held != tool.HeldArmed {
				t.Errorf("%s: Ran.Held = %q, want %q", claim, ran[0].Held, tool.HeldArmed)
				continue
			}
			h := heldTo(t, dir)
			if len(h.ReadWrite) != 2 || h.ReadWrite[0] != filepath.FromSlash(dir) {
				t.Errorf("%s: read-write = %q, want the run's empty folder and its Home", claim, h.ReadWrite)
			}
			if want := []string{realDir(t, filepath.Dir(prog))}; !slices.Equal(h.ReadOnly, want) {
				t.Errorf("%s: read-only = %q, want the program's folder alone, %q", claim, h.ReadOnly, want)
			}
			for _, d := range slices.Concat(h.ReadWrite, h.ReadOnly) {
				if beneath(d, filepath.FromSlash(root)) || beneath(filepath.FromSlash(root), d) {
					t.Errorf("%s: the granted folder %s holds the project or lies in it", claim, d)
				}
			}
		}
	}
}

// TestASecondProgramsVersionRunIsHeldToo: a program a later step names is
// asked its version when it is first named, and that run is held as the
// first is, and the step after it runs behind the block too. Risk: the hold set
// at Bind alone.
// The folders are the ones a real run is given, no stand-in's.
// Planted: Config.Block read for the first program alone (red); the held run's
// folder kept apart from the parent of the version run's (red).
func TestASecondProgramsVersionRunIsHeldToo(t *testing.T) {
	t.Parallel()
	root := private(t)
	c := blocked(t, root, program(t, private(t)+"/lint-a", answering()))
	c.Paths[root]["lint-b@1.2.3"] = program(t, private(t)+"/lint-b", answering(fake.Out("ran\n")))
	m := stepManifest()
	second := *m.Programs[0].Found
	second.ID = "lint-b"
	m.Programs = append(m.Programs, plugin.Program{Found: &second})
	tl := tool.New(c)
	sc := scriptScope(t, root, m, model.Sandboxed, &notes{})
	setMode(t, sc.Scratch.Dir, tool.HeldArmed)
	r := bind(t, tl, sc)
	s := runOf()
	s.Run.Program = "lint-b"
	if _, err := r.Run(t.Context(), 1, 1, s); err != nil {
		t.Fatalf("the step = %v", err)
	}
	var got []string
	for _, ran := range tl.Ran() {
		got = append(got, ran.Tool+" "+ran.Shape+" "+ran.Held)
	}
	if want := []string{"lint-a version armed", "lint-b version armed", "lint-b step armed"}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q: each version run held, and the step", got, want)
	}
}

// TestAVersionRunTheBlockDidNotHoldIsRefusedAndNothingFollows: a version run
// the block could not hold is the sandbox missing, any other answer of the
// child is a refusal, and each says the tool was asked its version behind the
// block, is no missing tool, and gives no advice to lower a step's level.
// The tool never runs, no run without the block follows, and the tools
// file's place, which holds the same program, is not tried. Risk: a run
// that falls back to the open one, or a person told to install what is there.
// Planted: a second start with no hold after a refusal (every row red); the
// step's words kept for a version run (every row red).
func TestAVersionRunTheBlockDidNotHoldIsRefusedAndNothingFollows(t *testing.T) {
	t.Parallel()
	for mode, missing := range map[string]bool{"no block": true, "not started": false, "empty": false, "extra": false, "unknown": false, "lies": false} {
		root := private(t)
		prog, other := private(t)+"/lint-a", private(t)+"/lint-a"
		prog, other = program(t, prog, marking(prog)), program(t, other, marking(other))
		c := blocked(t, root, prog)
		c.Machine = map[string]string{"lint-a@1.2.3": other}
		tl := tool.New(c)
		versionIn(t, tl, mode)
		n := &notes{}
		_, err := tl.Bind(t.Context(), scriptScope(t, root, stepManifest(), model.Isolated, n))
		refusedBehind(t, mode, err)
		if errors.Is(err, port.ErrUnavailable) != missing || errors.Is(err, port.ErrStepNotReady) != missing || errors.Is(err, port.ErrRefused) == missing {
			t.Errorf("%s: %v; want the sandbox missing %v, and refused otherwise", mode, err, missing)
		}
		if asked(prog) || asked(other) {
			t.Errorf("%s: a tool was started: the one named %v, the tools file's %v", mode, asked(prog), asked(other))
		}
		if ran := tl.Ran(); len(ran) != 1 || ran[0].Held == "" || ran[0].Held == tool.HeldArmed {
			t.Errorf("%s: runs = %+v, want the one held run that did not start the tool", mode, ran)
		}
		if got := len(n.asks()); got != 1 {
			t.Errorf("%s: %d version asks journalled, want 1", mode, got)
		}
	}
}

// refusedBehind holds err to the words of a version run refused behind the block.
func refusedBehind(t *testing.T, claim string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: the tool was bound; want it refused", claim)
		return
	}
	said := err.Error()
	if fix, ok := errors.AsType[interface {
		error
		Hint() string
	}](err); ok {
		said += " " + fix.Hint()
	}
	if !strings.Contains(said, askedBehind) || strings.Contains(said, "isolated level") || strings.Contains(said, "sandboxed level, and") {
		t.Errorf("%s: %q; want it to say %q, and nothing of a step's level", claim, said, askedBehind)
	}
	if _, ok := errors.AsType[*tool.NotFound](err); ok {
		t.Errorf("%s: %v is a tool that is not found", claim, err)
	}
}

// TestAVersionRunThatCannotBeHeldStartsNothing: with the block set, a build
// given no path to its own binary, and a program whose folder holds the
// project or is the account's home, are refused before anything starts. A
// program below the project never comes so far: the find passes it over.
// Risk: a grant wider than the program, or an open run where the held one
// cannot be made.
// Planted: tooWide left out of a version run (the folder rows red); a Self
// that is not absolute taken for no block (its row red).
func TestAVersionRunThatCannotBeHeldStartsNothing(t *testing.T) {
	t.Parallel()
	for claim, set := range map[string]func(c *tool.Config, folder string) (root string){
		"no path to gragas's own binary": func(c *tool.Config, _ string) string { c.Self = ""; return private(t) },
		"a folder that holds the root": func(_ *tool.Config, folder string) string {
			if err := os.Mkdir(filepath.FromSlash(folder+"/proj"), 0o700); err != nil {
				t.Fatal(err)
			}
			return folder + "/proj"
		},
		"a folder that is the home": func(c *tool.Config, folder string) string {
			c.AccountHome = filepath.FromSlash(folder)
			return private(t)
		},
	} {
		folder := private(t)
		prog := program(t, folder+"/lint-a", marking(folder+"/lint-a"))
		c := blocked(t, "", prog)
		root := set(&c, folder)
		c.Paths = map[string]map[string]string{root: {"lint-a@1.2.3": prog}}
		tl := tool.New(c)
		_, err := tl.Bind(t.Context(), scriptScope(t, root, stepManifest(), model.Isolated, &notes{}))
		refusedBehind(t, claim, err)
		if !errors.Is(err, port.ErrRefused) || asked(prog) || len(tl.Ran()) != 0 {
			t.Errorf("%s: %v, asked %v, runs %+v; want refused and nothing started", claim, err, asked(prog), tl.Ran())
		}
	}
}

// TestAVersionRunIsNotMadeWhenAFolderMadeForItIsAnother: the empty folder and
// the Home made for a held version run are each compared before the start: a
// run whose folder or Home is another by then is refused, naming which, and
// the tool is not asked.
// Risk: a version run that is granted another folder than the one made for it.
func TestAVersionRunIsNotMadeWhenAFolderMadeForItIsAnother(t *testing.T) {
	t.Parallel()
	for _, what := range []string{"its folder", "its Home"} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			root, prog := private(t), private(t)+"/lint-a"
			prog = program(t, prog, marking(prog))
			tl := tool.New(blocked(t, root, prog))
			parent, own := private(t), ""
			tool.FreshIn(tl, func(apart []string, prefix string) (string, func() error, error) {
				dir := filepath.Join(filepath.FromSlash(parent), prefix+"own")
				switch {
				case strings.HasPrefix(prefix, "gragas-version-"):
					own = dir
				case what == "its folder":
					exchange(t, own)
				default:
					// The version run's folder is left out here, so its Home is first.
					exchange(t, apart[0])
				}
				return dir, func() error { return os.RemoveAll(dir) }, os.Mkdir(dir, 0o700)
			})
			_, err := tl.Bind(t.Context(), scriptScope(t, root, stepManifest(), model.Isolated, &notes{}))
			notMade(t, what, err, tl, 0, "no longer the folder it was")
			if !strings.Contains(fmt.Sprint(err), what+" ") || asked(prog) {
				t.Errorf("%v, asked %v; want %s named and the tool not asked", err, asked(prog), what)
			}
		})
	}
}

// TestAHeldVersionRunThatFailsSaysItWasBehindTheBlock: a tool that runs behind
// the block and exits non-zero, or prints no version, is refused with the
// words that say where it was asked, since the same line typed by hand may
// answer. With the block not set the words are as they were. Risk: a person
// who runs the line, sees a version, and is told nothing of the block, or of
// the way out of it in a report that holds no fix line.
// Planted: the words left as the open run's (the held rows red).
func TestAHeldVersionRunThatFailsSaysItWasBehindTheBlock(t *testing.T) {
	t.Parallel()
	pattern := "lint-a ([0-9.]+)"
	for claim, row := range map[string]struct {
		body []fake.Step
		m    plugin.Tool
	}{
		"exits non-zero":          {printing("lint-a 1.2.3\n", exit.Failed), stepManifest()},
		"prints no version":       {printing("nothing here\n", 0), stepManifest()},
		"prints no pattern match": {printing("nothing here\n", 0), withPattern(stepManifest(), pattern)},
	} {
		for _, block := range []bool{true, false} {
			root := private(t)
			c := blocked(t, root, program(t, private(t)+"/lint-a", row.body))
			c.Block = block
			tl := tool.New(c)
			_, err := tl.Bind(t.Context(), scriptScope(t, root, row.m, model.Isolated, &notes{}))
			if !errors.Is(err, port.ErrRefused) || strings.Contains(err.Error(), askedBehind) != block ||
				strings.Contains(err.Error(), model.MayBeTheBlock) != block {
				t.Errorf("%s, block %v: %v; want refused, saying %q only behind it", claim, block, err, askedBehind)
			}
			if got := len(tl.Ran()); got != 1 {
				t.Errorf("%s, block %v: %d runs, want 1", claim, block, got)
			}
		}
	}
}

// TestAHeldScriptsVersionRunReadsItsPackages: a script is asked its version
// behind the block by the grant's interpreter, with the interpreter's folder
// and the script's packages read-only, as its step is. Risk: a node tool that
// cannot say its version with the block set.
// Planted: the script's packages not granted to a version run (red).
func TestAHeldScriptsVersionRunReadsItsPackages(t *testing.T) {
	t.Parallel()
	root, base := private(t), private(t)
	nodeAt := program(t, private(t)+"/node", node())
	at := script(t, base+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
	c := blocked(t, root, at)
	c.Path = filepath.Dir(nodeAt)
	tl := tool.New(c)
	dir := versionIn(t, tl, "armed")
	_, err := tl.Bind(t.Context(), scriptScope(t, root, scriptManifest(), model.Isolated, &notes{}))
	if startsNothing(t, at) {
		if err == nil {
			t.Error("a script no system starts was bound")
		}
		return
	}
	if err != nil {
		t.Fatalf("Bind = %v", err)
	}
	h := heldTo(t, dir)
	if want := []string{realDir(t, filepath.Dir(nodeAt)), realDir(t, base+"/node_modules")}; !slices.Equal(h.ReadOnly, want) {
		t.Errorf("read-only = %q, want the interpreter's folder and the script's packages, %q", h.ReadOnly, want)
	}
}
