package trust

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// kinds is one folder of each kind a caller keeps its temp folder apart from,
// each there, by the names the callers give them.
func kinds(t *testing.T) []Apart {
	t.Helper()
	out := []Apart{WorkTree(filestest.Private(t))}
	for _, name := range []string{"the releases cache", "the source folder", "the release folder",
		"the step's scratch folder", "the version run's folder", "a folder the run is granted"} {
		out = append(out, Apart{Name: name, Dir: filestest.Private(t)})
	}
	return out
}

// sayings is what the refusal of a temp folder in, at or around a is to say, and
// its one step, with all of apart held.
func sayings(a Apart, apart []Apart) (seen, step string) {
	var all []string
	for _, b := range apart {
		all = append(all, b.Name+" "+Quote(b.Dir))
	}
	last := len(all) - 1
	return "the temp folder is, or is inside, or holds, " + a.Name + " " + Quote(a.Dir) + a.why + ": ",
		"set the temp folder (TMPDIR, or TMP on Windows) to a folder outside " + strings.Join(all[:last], ", ") + " and " + all[last]
}

// TestARefusedTempFolderIsNamedByTheFolderItMeets: with the temp folder inside a
// folder of each kind, and with one of each kind inside the temp folder, a fresh
// folder is refused in words that name that folder and what it is, and the step
// names every folder held apart; nothing is made. A head can commit a file in
// the work tree alone, and of no other is it said. It sets the temp folder, so
// it cannot be parallel. Planted failures: the first folder named for each; the
// name of the walk not looked at; the folders not asked one by one where the
// temp folder holds one.
//
// Risk: a person moves the temp folder out of the work tree, where it never was,
// and is refused again.
func TestARefusedTempFolderIsNamedByTheFolderItMeets(t *testing.T) {
	t.Setenv(ownHomes(t))
	names := configtest.TempNames(t)
	// each name of the temp folder, as Windows reads TMP before TMPDIR
	setTemp := func(dir string) {
		for _, name := range names {
			t.Setenv(name, dir)
		}
	}
	apart := kinds(t)
	for i, a := range apart {
		setTemp(a.Dir)
		_, made, err := FreshFolder(apart, nil, testPrefix)
		if err == nil {
			defer func() { _ = made() }()
		}
		seen, step := sayings(a, apart)
		u, ok := errors.AsType[*Unsafe](err)
		if !ok || !strings.HasPrefix(u.Observed, seen) || !slices.Equal(u.Fix, []string{step}) {
			t.Errorf("the temp folder in %s: %v, %+v; want it to begin %q, with the step %q", a.Name, err, u, seen, step)
		}
		if left, err := os.ReadDir(a.Dir); err != nil || len(left) != 0 {
			t.Errorf("the temp folder in %s: %v, %v is in it; want nothing made", a.Name, err, left)
		}
		// the temp folder of the account holds the folder of this row alone
		setTemp(filestest.Private(t))
		holds, remove, err := FreshFolder(nil, nil, testPrefix)
		if err != nil {
			t.Fatal(err)
		}
		held := slices.Clone(apart)
		held[i].Dir = holds
		_, over, err := FreshFolder(held, nil, testPrefix)
		if err == nil {
			defer func() { _ = over() }()
		}
		seen, step = sayings(held[i], held)
		u, ok = errors.AsType[*Unsafe](err)
		if !ok || !strings.HasPrefix(u.Observed, seen) || !slices.Equal(u.Fix, []string{step}) {
			t.Errorf("the temp folder around %s: %v, %+v; want it to begin %q, with the step %q", a.Name, err, u, seen, step)
		}
		if err := remove(); err != nil {
			t.Error(err)
		}
	}
}

// TestAFolderKeptApartThatCannotBeCheckedIsNamed: a folder that is not there is
// refused by its own name, with a step that is true of it, before anything is
// made. Planted failure: the work tree's step for each.
func TestAFolderKeptApartThatCannotBeCheckedIsNamed(t *testing.T) {
	t.Parallel()
	for _, a := range kinds(t) {
		a.Dir = filepath.Join(a.Dir, "gone")
		named := a.Name + " " + Quote(a.Dir)
		step := "make sure that " + named + " is there and that this account can read it"
		if a.Name == "the work tree" {
			step = "run in a folder that exists"
		}
		_, _, err := FreshFolder([]Apart{a}, nil, testPrefix)
		u, ok := errors.AsType[*Unsafe](err)
		if !ok || !strings.HasPrefix(u.Observed, named+" cannot be checked: ") || !slices.Equal(u.Fix, []string{step}) {
			t.Errorf("%s gone: %v, %+v; want it named %q, with the step %q", a.Name, err, u, named, step)
		}
	}
}

// TestWhatCouldNotBeClearedIsSaidBesideTheRefusal: where a fresh folder cannot
// be made and what earlier runs left cannot be taken away either, the error
// holds both, the refusal first, and the second is a *NotCleared that
// says the first folder left and how many more there are. A call that gets
// its folder says nothing of them. It sets the temp folder, so it cannot be
// parallel. Planted failures: the sweep's answer dropped by FreshFolder; the
// count left out.
//
// Risk: a temp folder fills with what is never taken away, and nobody is told.
func TestWhatCouldNotBeClearedIsSaidBesideTheRefusal(t *testing.T) {
	t.Setenv(ownHomes(t))
	parent, work, err := accountRoot(workApp, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := work.Close(); err != nil {
			t.Error(err)
		}
	})
	// a folder where a lock file goes is never taken away
	for _, tail := range []string{"0123456789abcdef", "123456789abcdef0"} {
		if err := work.Mkdir(testPrefix+tail+".lock", 0o700); err != nil {
			t.Fatal(err)
		}
	}
	made, remove, err := FreshFolder(nil, nil, testPrefix)
	if err != nil {
		t.Fatalf("FreshFolder beside what cannot be taken away = %s, %v; want it made", made, err)
	}
	if err := remove(); err != nil {
		t.Error(err)
	}
	if !testenv.KeepsModes(t) {
		return
	}
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(parent, 0o700); err != nil {
			t.Error(err)
		}
	})
	_, _, err = FreshFolder(nil, nil, testPrefix)
	n, ok := errors.AsType[*NotCleared](err)
	if !ok {
		t.Fatalf("FreshFolder = %v; want a *NotCleared in it", err)
	}
	said := n.Error()
	if !strings.Contains(said, testPrefix+"0123456789abcdef") || !strings.HasSuffix(said, " (and 1 more)") {
		t.Errorf("it says %q; want it to name the first folder and one more", said)
	}
	if !errors.Is(err, fs.ErrPermission) || strings.Index(err.Error(), "in the temp folder "+parent) > strings.Index(err.Error(), said) {
		t.Errorf("FreshFolder = %v; want the refusal of its own folder first", err)
	}
}
