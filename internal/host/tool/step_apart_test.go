package tool_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/port"
)

// TestAStepsRefusedTempFolderIsNamedByTheFolderItIsIn: a held step whose temp
// folder is in its scratch folder starts nothing and is refused in words that
// name that folder by what it is to the run: the step's scratch folder where the
// step's Home is made, a folder the run is granted where the held run's own
// folder is. With the temp folder outside, the tool runs. It sets the temp
// folder, so it cannot be parallel. Planted failures: the scratch folder named
// as the work tree; the grants with no name.
//
// Risk: a person moves the temp folder out of a work tree it was never in.
func TestAStepsRefusedTempFolderIsNamedByTheFolderItIsIn(t *testing.T) {
	// serial: it sets the temp folder of this process, which the step is judged by
	t.Setenv(configtest.TempNames(t)[0], os.TempDir()) // set again below, by setTemp
	for _, c := range []struct{ name, home string }{
		{"the step's scratch folder", ""},
		{"a folder the run is granted", private(t)},
	} {
		r, tl, s, mark := heldStep(t, c.home)
		scratch, good := filepath.FromSlash(s.Scratch.Dir), private(t)
		before := len(tl.Ran())
		in := filepath.Join(scratch, "tmp")
		setTemp(t, in)
		_, err := stepRunOf(t, r)
		want := "the temp folder is, or is inside, or holds, " + c.name + " " + hosttrust.Quote(scratch) + ": "
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the temp folder in %s = %v; want a refusal that says %q", c.name, err, want)
		}
		if fileThere(mark) || len(tl.Ran()) != before {
			t.Errorf("the temp folder in %s: something started: the mark there %v, runs %d after %d", c.name, fileThere(mark), len(tl.Ran()), before)
		}
		setTemp(t, filepath.FromSlash(good))
		if err := os.RemoveAll(in); err != nil {
			t.Fatal(err)
		}
		if _, err := stepRunOf(t, r); err != nil || !fileThere(mark) {
			t.Errorf("the temp folder outside %s = %v, the tool ran %v; want it run", c.name, err, fileThere(mark))
		}
	}
}

// TestAStepWithNoSafeHomeIsRefused: a step whose Home would be made in its
// scratch folder is a refusal of gragas, in the words and with the fix of the
// folder that is not safe, and is no limit that could not be held. It sets the
// temp folder, so it cannot be parallel.
//
// Risk: what no example can mend is said of each example, as a plugin that
// failed, and the folder to move is not named. Planted failure: the folder's
// error is answered as it came.
func TestAStepWithNoSafeHomeIsRefused(t *testing.T) {
	// serial: it sets the temp folder of this process, which the step is judged by
	t.Setenv(configtest.TempNames(t)[0], os.TempDir()) // set again below, by setTemp
	r, _, s, mark := heldStep(t, "")
	setTemp(t, filepath.Join(filepath.FromSlash(s.Scratch.Dir), "tmp"))
	_, err := stepRunOf(t, r)
	unsafe, ok := errors.AsType[*hosttrust.Unsafe](err)
	if !ok || !errors.Is(err, port.ErrRefused) || errors.Is(err, port.ErrNotHeld) || fileThere(mark) {
		t.Fatalf("a step with no safe Home = %v, its tool ran %v; want a refusal that holds the folder's, nothing started", err, fileThere(mark))
	}
	if want := "trust run home: " + unsafe.Error() + ": " + strings.Join(unsafe.Fix, ""); err.Error() != want {
		t.Errorf("the refusal says %q, want %q", err, want)
	}
	fix, ok := errors.AsType[interface {
		error
		Steps() []string
	}](err)
	if !ok || len(unsafe.Fix) == 0 || !slices.Equal(fix.Steps(), unsafe.Fix) {
		t.Errorf("the refusal lost its fix %q", unsafe.Fix)
	}
}

// setTemp sets this process's temp folder to one in base, made here: every
// variable a system reads for it, as go-proc gives a run's.
func setTemp(t *testing.T, base string) {
	t.Helper()
	for _, kv := range proc.HomeEnv(base) {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	if err := os.MkdirAll(os.TempDir(), 0o700); err != nil {
		t.Fatal(err)
	}
}
