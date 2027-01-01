package sandbox_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	gosandbox "github.com/birdtable/go-proc/sandbox"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/sandbox"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldCase is one held child's argv over fresh folders, with its code file
// made empty as the parent makes it. Its temporary variables are go-proc's
// (configtest.TempNames), the only names the child takes, so that no test
// names a system's variable, and set records what the child sets through
// setenv in place of this process's environment, so each test runs in
// parallel.
type heldCase struct {
	h    exit.Held
	argv []string
	set  map[string]string
}

// setenv is the child's Setenv for c: it records, and changes nothing.
func (c heldCase) setenv(k, v string) error {
	c.set[k] = v
	return nil
}

func newHeld(t *testing.T) heldCase {
	t.Helper()
	w, s, bin := cache(t), cache(t), cache(t)
	h := exit.Held{Code: filepath.Join(w, "code"), Temp: w, TempNames: slices.Collect(configtest.TempNames(t)), ReadWrite: []string{s}, ReadOnly: []string{bin},
		Path: filepath.Join(bin, "tool"), Args: []string{"--flag", "x"}}
	if err := os.WriteFile(h.Code, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return heldCase{h: h, argv: h.Argv()[1:], set: map[string]string{}}
}

// answer is the code file's content.
func (c heldCase) answer(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(c.h.Code)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestTheHeldChildIsArmedBeforeTheBlockAndHandsItTheArgvAlone: the child
// writes armed before it asks for the block, hands the block exactly the
// folders, the tool and the words of its argv, and the environment it was
// started with, its own temporary folder set for itself alone. Risk: a tool
// run with a folder, a word or a variable the parent never gave it, or a
// probe folder made inside a grant.
func TestTheHeldChildIsArmedBeforeTheBlockAndHandsItTheArgvAlone(t *testing.T) {
	t.Parallel()
	c := newHeld(t)
	environ := []string{"A=1", "LANG=C.UTF-8"}
	var (
		atCall, path string
		tmp          map[string]string
		folders      gosandbox.Folders
		args, env    []string
	)
	block := func(f gosandbox.Folders, p string, a, e []string) error {
		atCall, tmp, folders, path, args, env = c.answer(t), maps.Clone(c.set), f, p, a, e
		return fmt.Errorf("landlock: %w", gosandbox.ErrNoBlock)
	}
	var stderr bytes.Buffer
	if code := sandbox.Child(c.argv, environ, c.setenv, &stderr, block); code != exit.Failed {
		t.Errorf("Child = %d, want %d", code, exit.Failed)
	}
	if atCall != string(exit.HeldArmed) {
		t.Errorf("the code file held %q when the block was asked for, want %q", atCall, exit.HeldArmed)
	}
	if !slices.Equal(folders.ReadWrite, c.h.ReadWrite) || !slices.Equal(folders.ReadOnly, c.h.ReadOnly) || path != c.h.Path || !slices.Equal(args, c.h.Args) {
		t.Errorf("the block was handed %+v, %q, %q; want %v %v, %q, %q", folders, path, args, c.h.ReadWrite, c.h.ReadOnly, c.h.Path, c.h.Args)
	}
	if !slices.Equal(env, environ) {
		t.Errorf("the tool's environment = %q, want %q alone", env, environ)
	}
	want := map[string]string{}
	for _, n := range c.h.TempNames {
		want[n] = c.h.Temp
	}
	if !maps.Equal(tmp, want) {
		t.Errorf("the child had set %q at the block, want %q, each of its argv's names at its folder alone", tmp, want)
	}
	if got := c.answer(t); got != string(exit.HeldNoBlock) {
		t.Errorf("after ErrNoBlock the code file holds %q, want %q", got, exit.HeldNoBlock)
	}
	if !strings.Contains(stderr.String(), "landlock") {
		t.Errorf("stderr = %q, want the block's reason", stderr.String())
	}
}

// TestABlockRefusedOnASystemThatGivesItNamesOneAroundIt: where the system
// gives the block and did not set it, the child's line keeps the block's
// reason and names two causes, a block already around gragas and a null device
// that is not the system's own, and the run is the sandbox missing, never one
// without its block. A system that gives no block has one cause, and the line
// names no other.
// Risk: a person who runs one gragas inside another's sandboxed step, or in a
// container with a device folder of its own, told only what the system's
// sandbox says.
func TestABlockRefusedOnASystemThatGivesItNamesOneAroundIt(t *testing.T) {
	t.Parallel()
	const around = "a block already set around gragas"
	const null = "a " + os.DevNull + " that is missing, a file, a link or another device"
	for _, row := range []struct {
		name  string
		err   error
		named bool
	}{
		{"not set", fmt.Errorf("the dry run exited 71: %w", gosandbox.ErrNoBlock), true},
		{"no system", errors.Join(gosandbox.ErrNoSystem, gosandbox.ErrNoBlock), false},
	} {
		c := newHeld(t)
		var stderr bytes.Buffer
		code := sandbox.Child(c.argv, nil, c.setenv, &stderr, func(gosandbox.Folders, string, []string, []string) error { return row.err })
		if got := c.answer(t); code != exit.Failed || got != string(exit.HeldNoBlock) {
			t.Errorf("%s: Child = %d with the code file %q, want %d and %q", row.name, code, got, exit.Failed, exit.HeldNoBlock)
		}
		if said := stderr.String(); !strings.Contains(said, row.err.Error()) || strings.Contains(said, around) != row.named || strings.Contains(said, null) != row.named {
			t.Errorf("%s: stderr = %q; want the block's reason, and a block around gragas and the null device named: %v", row.name, said, row.named)
		}
	}
}

// TestABlockThatReturnsIsNeverArmed: every return of the block but
// ErrNoBlock, nil among them, leaves the code file not started, and the
// child never runs the tool itself. Risk: a sandboxed cell that ran with no
// block (the guard "no sandboxed run without the block").
func TestABlockThatReturnsIsNeverArmed(t *testing.T) {
	t.Parallel()
	for name, ret := range map[string]error{
		"nil":        nil,
		"usage":      fmt.Errorf("x: %w", gosandbox.ErrUsage),
		"any other":  errors.New("exec format error"),
		"a deadline": context.DeadlineExceeded,
	} {
		c := newHeld(t)
		code := sandbox.Child(c.argv, nil, c.setenv, &bytes.Buffer{}, func(gosandbox.Folders, string, []string, []string) error { return ret })
		if got := c.answer(t); code != exit.Failed || got != string(exit.HeldNotStarted) {
			t.Errorf("%s: Child = %d with the code file %q, want %d and %q", name, code, got, exit.Failed, exit.HeldNotStarted)
		}
	}
}

// TestTheHeldChildSetsNothingOnABadArgvOrACodeFileItDidNotGet: a bad argv
// and a code file that is not there are usage, the block is never asked for,
// and nothing is made or written. Risk: a child that makes its own answer
// file.
func TestTheHeldChildSetsNothingOnABadArgvOrACodeFileItDidNotGet(t *testing.T) {
	t.Parallel()
	asked := false
	block := func(gosandbox.Folders, string, []string, []string) error { asked = true; return nil }

	c := newHeld(t)
	if code := sandbox.Child(c.argv[:len(c.argv)-3], nil, c.setenv, &bytes.Buffer{}, block); code != exit.Usage || c.answer(t) != "" {
		t.Errorf("a cut argv: Child = %d, code file %q; want usage and nothing written", code, c.answer(t))
	}

	c = newHeld(t)
	if err := os.Remove(c.h.Code); err != nil {
		t.Fatal(err)
	}
	if code := sandbox.Child(c.argv, nil, c.setenv, &bytes.Buffer{}, block); code != exit.Usage {
		t.Errorf("no code file: Child = %d, want usage", code)
	}
	if _, err := os.Lstat(c.h.Code); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the child made the code file: %v", err)
	}

	if asked {
		t.Error("the block was asked for")
	}
}

// TestTheHeldChildWritesNothingThroughALinkedCodeFile: a code file that is
// a link is usage, the block is never asked for, and the link's target is
// not written. Risk: a child that writes armed through a planted link.
func TestTheHeldChildWritesNothingThroughALinkedCodeFile(t *testing.T) {
	t.Parallel()
	asked := false
	block := func(gosandbox.Folders, string, []string, []string) error { asked = true; return nil }
	c := newHeld(t)
	target := filepath.Join(cache(t), "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(c.h.Code); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, target, c.h.Code)
	if code := sandbox.Child(c.argv, nil, c.setenv, &bytes.Buffer{}, block); code != exit.Usage {
		t.Errorf("a linked code file: Child = %d, want usage", code)
	}
	if b, err := os.ReadFile(target); err != nil || len(b) != 0 {
		t.Errorf("the link's target holds %q, %v; want nothing written", b, err)
	}
	if asked {
		t.Error("the block was asked for")
	}
}

// TestASandboxedPrepareAnswersTheLevelOnlyOnceTheStartCheckPassed: with
// netblock set, a start check that fails is the sandbox missing
// (ErrUnavailable) with its reason, and leaves no folder; one that passes
// makes the level sandboxed, with the linked folder named, and is not asked
// again; with no start check wired the level is missing. Risk: a cell
// recorded as sandboxed on a machine whose chain never ran a program behind
// the block.
func TestASandboxedPrepareAnswersTheLevelOnlyOnceTheStartCheckPassed(t *testing.T) {
	t.Parallel()
	dir, deps := cache(t), cache(t)
	if sc, err := sandbox.New(sandbox.Config{Dir: dir, Block: true, Gives: linuxBlock}).Prepare(t.Context(), model.Prepare{Level: model.Sandboxed}); !errors.Is(err, port.ErrUnavailable) || !reflect.DeepEqual(sc, model.Scratch{}) {
		t.Errorf("no start check: %+v, %v; want unavailable", sc, err)
	}
	var asked []string
	pass := false
	s := sandbox.New(sandbox.Config{Dir: dir, Block: true, Gives: linuxBlock, StartCheck: func(_ context.Context, d string) error {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			t.Errorf("the start check was handed %q, which is no folder: %v", d, err)
		}
		asked = append(asked, d)
		if !pass {
			return errors.New("the held child answered no block: landlock ABI 3")
		}
		return nil
	}})
	p := model.Prepare{Level: model.Sandboxed, Resolve: model.Link{Path: "node_modules", Dir: filepath.ToSlash(deps)}}
	sc, err := s.Prepare(t.Context(), p)
	if !errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), "landlock ABI 3") || !reflect.DeepEqual(sc, model.Scratch{}) {
		t.Errorf("a failed check: %+v, %v; want unavailable with its reason", sc, err)
	}
	if left := runs(t, dir); len(left) != 0 {
		t.Errorf("a failed check left %v", left)
	}
	pass = true
	sc, err = s.Prepare(t.Context(), p)
	if err != nil || sc.Level != model.Sandboxed || sc.Linked != filepath.ToSlash(deps) {
		t.Fatalf("a passed check: %+v, %v; want the sandboxed level with %s linked", sc, err, deps)
	}
	// A second folder that is none refuses the whole run, naming it.
	gone := filepath.ToSlash(filepath.Join(deps, "gone"))
	two := p
	two.Above = []model.Link{{Path: "up/node_modules", Dir: gone}}
	if _, err := s.Prepare(t.Context(), two); err == nil || !strings.Contains(err.Error(), gone) {
		t.Errorf("a missing second folder: %v; want a refusal naming %s", err, gone)
	}
	// Each scratch is released, which lets go of its lock: Windows refuses to remove a folder
	// that holds a file open.
	if err := s.Release(sc); err != nil {
		t.Errorf("Release = %v", err)
	}
	again, err := s.Prepare(t.Context(), p)
	if err != nil || len(asked) != 2 {
		t.Errorf("a second Prepare: %v, the check asked %d times; want it asked twice in all", err, len(asked))
	}
	if err == nil {
		if err := s.Release(again); err != nil {
			t.Errorf("Release of the second = %v", err)
		}
	}
}

// linuxBlock is the block go-proc gives on Linux, for a start check tried on
// any host.
func linuxBlock() (gosandbox.Block, error) {
	return gosandbox.Block{Network: true, Daemons: true, Terminal: true, Signals: true, ServiceManager: true}, nil
}

// macBlock is the block go-proc gives on macOS: launchd open, the network,
// the daemons, the terminal and the signals closed.
func macBlock() (gosandbox.Block, error) {
	return gosandbox.Block{Network: true, Daemons: true, Terminal: true, Signals: true}, nil
}

// TestABlockThatLeavesTheServiceManagerOpenIsProvedByTheStartCheck: macOS's
// block, which leaves launchd open and has no probe of its
// own, reaches the sandboxed level when the start check passes, and is the
// sandbox missing, naming the check's reason, when it does not. Risk: the
// macOS cell missing for good, or recorded as sandboxed with nothing that
// proved the block.
func TestABlockThatLeavesTheServiceManagerOpenIsProvedByTheStartCheck(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		check error
		level model.Level
	}{
		"the check passes": {nil, model.Sandboxed},
		"the check fails":  {fmt.Errorf("the listener was reached 1 times, not 0: %w", port.ErrUnavailable), ""},
	} {
		dir := cache(t)
		asked := 0
		s := sandbox.New(sandbox.Config{Dir: dir, Block: true, Gives: macBlock, StartCheck: func(context.Context, string) error { asked++; return row.check }})
		sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
		switch {
		case asked != 1:
			t.Errorf("%s: the check asked %d times, want once", name, asked)
		case row.check == nil && (err != nil || sc.Level != model.Sandboxed):
			t.Errorf("%s: %+v, %v; want the sandboxed level", name, sc, err)
		case row.check != nil && (!errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), "reached 1 times") || sc.Level != row.level):
			t.Errorf("%s: %+v, %v; want unavailable naming the check's reason", name, sc, err)
		}
		if row.check == nil {
			if err := s.Release(sc); err != nil {
				t.Errorf("%s: Release = %v", name, err)
			}
		}
		if left := runs(t, dir); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

// TestASandboxedPrepareAsksTheStartCheckOnlyOfABlockThatClosesTheNetwork:
// a system that gives no block, and one whose block leaves the network
// open, are the sandbox missing, naming why, and the start check is never
// asked and no folder is left. Risk: a cell recorded as sandboxed behind a
// block that lets the tool reach the network.
func TestASandboxedPrepareAsksTheStartCheckOnlyOfABlockThatClosesTheNetwork(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		gives func() (gosandbox.Block, error)
		says  string
	}{
		"no block": {func() (gosandbox.Block, error) {
			return gosandbox.Block{}, fmt.Errorf("landlock ABI 4: %w", gosandbox.ErrNoBlock)
		}, "landlock ABI 4"},
		"the network open": {func() (gosandbox.Block, error) {
			return gosandbox.Block{Daemons: true, Terminal: true, Signals: true, ServiceManager: true}, nil
		}, "network open"},
	} {
		dir := cache(t)
		asked := false
		s := sandbox.New(sandbox.Config{Dir: dir, Block: true, Gives: row.gives, StartCheck: func(context.Context, string) error { asked = true; return nil }})
		sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
		if !errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), row.says) || !reflect.DeepEqual(sc, model.Scratch{}) || asked {
			t.Errorf("%s: %+v, %v, the check asked %v; want unavailable naming %q, the check never asked", name, sc, err, asked, row.says)
		}
		if left := runs(t, dir); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

// TestWorksAsksTheStartCheckWhateverTheSettingSays: with the block not turned
// on, Works runs the start check in a folder of its own and answers what it
// answers, no folder is left after a pass, a miss or a cancelled run, and a
// sandboxed Prepare is refused after a pass as before it. A system with no
// block, or one that leaves the network open, is unavailable with the check
// never asked. Risk: init names a block that does not work here, or asking
// turns it on.
func TestWorksAsksTheStartCheckWhateverTheSettingSays(t *testing.T) {
	t.Parallel()
	pass := func(context.Context, string) error { return nil }
	for name, row := range map[string]struct {
		gives func() (gosandbox.Block, error)
		check func(context.Context, string) error
		works bool
		asked int
	}{
		"the check passes on Linux": {linuxBlock, pass, true, 1},
		"the check passes on macOS": {macBlock, pass, true, 1},
		"the check fails":           {linuxBlock, func(context.Context, string) error { return errors.New("landlock ABI 3") }, false, 1},
		"no check":                  {linuxBlock, nil, false, 0},
		"no block": {func() (gosandbox.Block, error) {
			return gosandbox.Block{}, fmt.Errorf("landlock ABI 4: %w", gosandbox.ErrNoBlock)
		}, pass, false, 0},
		"the network open": {func() (gosandbox.Block, error) { return gosandbox.Block{Daemons: true, Terminal: true}, nil }, pass, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, asked := cache(t), 0
			cfg := sandbox.Config{Dir: dir, Gives: row.gives}
			if row.check != nil {
				cfg.StartCheck = func(ctx context.Context, d string) error {
					asked++
					if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
						t.Errorf("the check was handed %q, which is no folder: %v", d, err)
					}
					return row.check(ctx, d)
				}
			}
			s := sandbox.New(cfg)
			err := s.Works(t.Context())
			if (err == nil) != row.works || !row.works && !errors.Is(err, port.ErrUnavailable) || asked != row.asked {
				t.Errorf("Works = %v, the check asked %d times; want works %v, asked %d", err, asked, row.works, row.asked)
			}
			if left := runs(t, dir); len(left) != 0 {
				t.Errorf("Works left %v", left)
			}
			if sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed}); !errors.Is(err, port.ErrUnavailable) || !reflect.DeepEqual(sc, model.Scratch{}) {
				t.Errorf("a sandboxed Prepare after Works = %+v, %v; want it refused, the setting is off", sc, err)
			}
		})
	}
}

// TestOnePassedStartCheckStandsForWorksAndPrepare: once Works passed, a second
// Works makes no folder and runs no check, and a sandboxed Prepare of the same
// adapter runs none either; a check that failed is asked again. Risk: two
// probe runs before every version run of a run.
// Planted: Works that does not look at a passed check first (red: a folder).
func TestOnePassedStartCheckStandsForWorksAndPrepare(t *testing.T) {
	t.Parallel()
	dir, asked := cache(t), 0
	s := sandbox.New(sandbox.Config{Dir: dir, Block: true, Gives: linuxBlock, StartCheck: func(context.Context, string) error {
		asked++
		if asked == 1 {
			return errors.New("not yet")
		}
		return nil
	}})
	if err := s.Works(t.Context()); !errors.Is(err, port.ErrUnavailable) {
		t.Errorf("the first Works = %v, want port.ErrUnavailable", err)
	}
	if err := s.Works(t.Context()); err != nil || asked != 2 {
		t.Fatalf("the second Works = %v, asked %d; want a pass, asked again", err, asked)
	}
	base := filepath.Join(dir, sandbox.Folder)
	if err := os.RemoveAll(base); err != nil {
		t.Fatal(err)
	}
	if err := s.Works(t.Context()); err != nil {
		t.Errorf("Works after a pass = %v", err)
	}
	if _, err := os.Lstat(base); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Works after a pass made a folder (%v)", err)
	}
	made, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
	if err != nil || asked != 2 {
		t.Fatalf("a sandboxed Prepare after Works = %v, asked %d; want it reached with no more checks", err, asked)
	}
	if err := s.Release(made); err != nil {
		t.Error(err)
	}
}

// TestWorksEndsWithACancelledRun: a run cancelled during the check is an
// error, and its folder is gone.
func TestWorksEndsWithACancelledRun(t *testing.T) {
	t.Parallel()
	dir := cache(t)
	ctx, cancel := context.WithCancel(t.Context())
	s := sandbox.New(sandbox.Config{Dir: dir, Gives: linuxBlock, StartCheck: func(ctx context.Context, _ string) error { cancel(); return ctx.Err() }})
	if err := s.Works(ctx); err == nil {
		t.Error("Works = nil for a cancelled run")
	}
	if left := runs(t, dir); len(left) != 0 {
		t.Errorf("Works left %v", left)
	}
}

// TestASecondFolderThatIsALinkIsRefused: a folder above the first is held to
// what the first is held to.
// Planted: the first link checked alone (red: the second is linked).
func TestASecondFolderThatIsALinkIsRefused(t *testing.T) {
	t.Parallel()
	dir, deps, beside := cache(t), cache(t), cache(t)
	link := filepath.Join(beside, "node_modules")
	testenv.Link(t, deps, link)
	_, err := sandbox.New(sandbox.Config{Dir: dir}).Prepare(t.Context(), model.Prepare{Level: model.Isolated,
		Resolve: model.Link{Path: "pkg/node_modules", Dir: filepath.ToSlash(deps)},
		Above:   []model.Link{{Path: "node_modules", Dir: filepath.ToSlash(link)}}})
	if !errors.Is(err, port.ErrRefused) {
		t.Errorf("a second folder that is a link = %v, want it refused", err)
	}
	if left := runs(t, dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

// TestWithTheBlockSetAMissingBlockNamesTheWayOut: with the setting netblock, a
// sandboxed Prepare on a system whose block does not work says the setting none
// is the way out, and stays the sandbox missing. Risk: a person with no block
// is left with no way to run a tool.
func TestWithTheBlockSetAMissingBlockNamesTheWayOut(t *testing.T) {
	t.Parallel()
	s := sandbox.New(sandbox.Config{Dir: testenv.TempDir(t), Block: true, Gives: linuxBlock,
		StartCheck: func(context.Context, string) error { return errors.New("the control was denied") }})
	_, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
	if !errors.Is(err, port.ErrUnavailable) || !strings.Contains(fmt.Sprint(err), "sandbox set to none") {
		t.Errorf("Prepare with no block = %v, want unavailable naming the setting none", err)
	}
}

// TestWithTheBlockSetAClaimWithNoBlockIsOfferedNoWayOut: a claim's folder on a
// system whose block does not work is the sandbox missing and names no setting,
// since a claim's command runs behind the block or not at all. Risk: a person
// sets none and the claim still does not run.
func TestWithTheBlockSetAClaimWithNoBlockIsOfferedNoWayOut(t *testing.T) {
	t.Parallel()
	s := sandbox.New(sandbox.Config{Dir: testenv.TempDir(t), Block: true, Gives: linuxBlock,
		StartCheck: func(context.Context, string) error { return errors.New("the control was denied") }})
	_, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed, Claim: true})
	if !errors.Is(err, port.ErrUnavailable) || strings.Contains(fmt.Sprint(err), "sandbox set to none") {
		t.Errorf("a claim's Prepare with no block = %v, want unavailable with no way out", err)
	}
}
