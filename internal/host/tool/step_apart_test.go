package tool_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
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
