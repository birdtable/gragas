package plugin

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// interpreterPkg is the package of wazero's interpreter engine, at the
// version go.mod pins; a wazero that moves it turns
// TestTheRuntimeIsTheInterpreterWithNoCompilationCache red, never green.
const interpreterPkg = "github.com/tetratelabs/wazero/internal/engine/interpreter"

// writesNoFile is the mode of TestTheHelperRunsOnlyWhenRerun that compiles
// and calls a plugin and reports every file that appeared.
const writesNoFile = "writes-no-file"

// openAndCall is a rig over echo, asked for the compiler, opened (which
// compiles its module) and called once.
func openAndCall(t *testing.T) (*rig, port.Plugin) {
	t.Helper()
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	if err := r.host.Compile(); err != nil {
		t.Fatal(err)
	}
	return r, called(t, r)
}

// called is r's plugin, opened and called once.
func called(t *testing.T, r *rig) port.Plugin {
	t.Helper()
	p, err := r.open(t)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
		t.Fatal(err)
	}
	return p
}

// runsOnWithNoCache holds r's runtime to the engine of package pkg and to no
// compilation cache, reading its fields at the wazero go.mod pins.
func runsOnWithNoCache(t *testing.T, r *rig, pkg string) {
	t.Helper()
	rt := reflect.ValueOf(r.host.rt).Elem()
	if cache := rt.FieldByName("cache"); !cache.IsValid() || !cache.IsNil() {
		t.Error("the host's runtime has a compilation cache; neither config sets one")
	}
	if got := engineOf(r.host.rt); got != pkg {
		t.Errorf("the host's runtime runs on %s; want %s", got, pkg)
	}
}

// TestTheRuntimeIsTheInterpreterWithNoCompilationCache: the runtime a Host
// nobody asked for the compiler compiles and calls a plugin in is wazero's
// interpreter, with no compilation cache, so it writes no compiled code to
// keep. The lint's arch.ports.6 rows refuse every call that would set one; this
// row reads the one runtime made.
func TestTheRuntimeIsTheInterpreterWithNoCompilationCache(t *testing.T) {
	t.Parallel()
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	called(t, r)
	runsOnWithNoCache(t, r, interpreterPkg)
}

// TestTheRuntimeIsTheCompilerWithNoCompilationCache: the runtime a Host
// compiles and calls a plugin in once Compile asked, on a system that lets the
// compiler run, is compilerConfig's, with no compilation cache either.
// pick_test.go holds which of the two a host takes.
func TestTheRuntimeIsTheCompilerWithNoCompilationCache(t *testing.T) {
	t.Parallel()
	r, _ := openAndCall(t)
	runsOnWithNoCache(t, r, wazevoPkg)
}

// TestACompileAndACallWriteNoFile: a host that opens a
// plugin, which compiles its module, calls it and closes writes no file, under
// the person's home, configuration, cache, state or temp folder or anywhere
// else the test process's isolation set. It runs in a child of
// configtest.Rerun, where it is the only test, so a file that appears there is
// the host's.
func TestACompileAndACallWriteNoFile(t *testing.T) {
	t.Parallel()
	code, out, err := configtest.Rerun(t.Context(), writesNoFile)
	if err != nil || code != 0 {
		t.Errorf("the child that compiled and called a plugin ended %d (%v):\n%s", code, err, out)
	}
}

// TestTheHelperRunsOnlyWhenRerun is a second process, run only as a child of
// configtest.Rerun: writes-no-file lists every path beneath the folder the
// test isolation made the child's home, configuration, cache, state and temp
// folders in (testkit: one folder of the process's own, the temp folder among
// them), opens and calls a plugin, closes the host, and fails on each path that
// appeared; deepest-frame measures what a call to the deepest frame allocates
// (stack_test.go); widest-peak, widest-body and widest-branches measure what
// the deepest calls of the widest frame allocate (depth_test.go), and of that
// frame with its most locals kept and with its most branches (body_test.go).
// In a run of the tests it does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	t.Parallel() // in a rerun child this is the only test that runs
	args, ok := configtest.Helper()
	if !ok {
		return
	}
	switch {
	case len(args) == 1 && args[0] == writesNoFile:
		compileAndCallWritingNoFile(t)
	case len(args) == 1 && args[0] == deepestFrame:
		measureDeepestFrame(t)
	case len(args) == 1 && args[0] == widestPeak:
		measureWidestPeak(t)
	case len(args) == 1 && args[0] == widestBody:
		measureWidest(t, keeping, widestRounds)
	case len(args) == 1 && args[0] == widestBranching:
		measureWidest(t, shifting, widestBranches)
	default:
		t.Fatalf("the helper was rerun with %q; want %s, %s, %s, %s or %s",
			args, writesNoFile, deepestFrame, widestPeak, widestBody, widestBranching)
	}
}

// compileAndCallWritingNoFile is writes-no-file's run, made in its child: it
// lists every path beneath the isolation's folder, opens and calls a plugin,
// closes the host, and fails on each path that appeared.
func compileAndCallWritingNoFile(t *testing.T) {
	t.Helper()
	own := filepath.Dir(os.TempDir())
	before := pathsUnder(t, own)
	if len(before) < 2 {
		t.Fatalf("the isolation's folder %s holds %q; want the temp folder and the homes beside it", own, before)
	}
	r, p := openAndCall(t)
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.host.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, path := range pathsUnder(t, own) {
		if !slices.Contains(before, path) {
			t.Errorf("a compile and a call wrote %s; the runtime writes no file", path)
		}
	}
}

// pathsUnder is every path beneath root, relative to it.
func pathsUnder(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}
