package fs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// seals is a run's Seals over m, its roots the project alone.
func (m machine) seals(t *testing.T) hostfs.Seals {
	t.Helper()
	return hostfs.Seals{Tree: newTree(t), Dir: m.dir, Roots: func() ([]string, error) { return []string{m.project}, nil }}
}

// sealFile is where m keeps the digest of the cache file name.
func (m machine) sealFile(name string) string {
	return filepath.Join(m.dir, "kept", filepath.FromSlash(name))
}

func TestTheSealsAdapterPassesTheSealsSuite(t *testing.T) {
	t.Parallel()
	contracttest.Seals(t, func(t *testing.T) contracttest.SealsSetup {
		t.Helper()
		m := newMachine(t)
		inside := machine{dir: filepath.Join(m.project, ".gragas", "state"), project: m.project}
		return contracttest.SealsSetup{A: m.seals(t), B: m.seals(t), Carried: inside.seals(t), Loosen: func(t *testing.T, name string) {
			t.Helper()
			trusttest.Loosen(t, m.sealFile(name), trusttest.GroupWrites)
		}}
	})
}

// TestReadingADigestMakesNoStateFolder: a machine with no state folder is left
// without one by a read and by KeepOnly, and a state folder in the project is
// not made by a refused Seal.
func TestReadingADigestMakesNoStateFolder(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	s := m.seals(t)
	if _, err := s.Sealed("explain/a"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Sealed = %v, want fs.ErrNotExist", err)
	}
	if err := s.KeepOnly(nil); err != nil {
		t.Errorf("KeepOnly = %v", err)
	}
	inside := machine{dir: filepath.Join(m.project, "state"), project: m.project}
	if err := inside.seals(t).Seal("explain/a", contracttest.DigestOf(1)); err == nil {
		t.Error("Seal in the project = nil, want it refused")
	}
	for _, dir := range []string{m.dir, inside.dir} {
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is there: %v", dir, err)
		}
	}
}

// TestADigestFileThatHoldsNoDigestIsNotAnswered: a digest cut short, one with
// more after it and a folder at its name are errors, and no digest comes with
// them.
func TestADigestFileThatHoldsNoDigestIsNotAnswered(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	s := m.seals(t)
	d := contracttest.DigestOf(1)
	for name, content := range map[string]string{"empty": "", "short": string(d[:20]), "more": string(d) + "\n"} {
		if err := s.Seal("explain/"+name, d); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(m.sealFile("explain/"+name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Sealed("explain/" + name); err == nil || got != "" {
			t.Errorf("Sealed over a file that is %s = %q, %v; want an error alone", name, got, err)
		}
	}
	if err := os.Mkdir(m.sealFile("explain/folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Sealed("explain/folder"); err == nil || got != "" {
		t.Errorf("Sealed over a folder = %q, %v; want an error alone", got, err)
	}
}

// TestALinkAtADigestsNameIsNotFollowed: a link to a file that holds a digest
// answers none, and no digest is kept through it: Seal is an error, the link
// still answers none, and the file it names is as it was.
func TestALinkAtADigestsNameIsNotFollowed(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	s := m.seals(t)
	if err := s.Seal("explain/a", contracttest.DigestOf(1)); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, m.sealFile("explain/a"), m.sealFile("explain/b"))
	if got, err := s.Sealed("explain/b"); err == nil || got != "" {
		t.Errorf("Sealed over a link = %q, %v; want an error alone", got, err)
	}
	if err := s.Seal("explain/b", contracttest.DigestOf(2)); err == nil {
		t.Error("Seal over a link = nil, want an error")
	}
	if got, err := s.Sealed("explain/b"); err == nil || got != "" {
		t.Errorf("Sealed over a link after Seal = %q, %v; want an error alone", got, err)
	}
	if got, err := s.Sealed("explain/a"); err != nil || got != contracttest.DigestOf(1) {
		t.Errorf("the digest the link names = %q, %v; want it as it was, %q", got, err, contracttest.DigestOf(1))
	}
}

// TestAStateFolderThatIsAFileIsAnErrorOfEachCall: a state folder that can be
// neither made nor read, here a file at its name, is an error of every call,
// and the file stays as it was.
func TestAStateFolderThatIsAFileIsAnErrorOfEachCall(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	if err := os.WriteFile(m.dir, []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := m.seals(t)
	if err := s.Seal("explain/a", contracttest.DigestOf(1)); err == nil {
		t.Error("Seal = nil, want an error")
	}
	if got, err := s.Sealed("explain/a"); err == nil || got != "" {
		t.Errorf("Sealed = %q, %v; want an error alone", got, err)
	}
	if err := s.KeepOnly(nil); err == nil {
		t.Error("KeepOnly = nil, want an error")
	}
	if got, err := os.ReadFile(m.dir); err != nil || string(got) != "a file" {
		t.Errorf("the file at the state folder's name = %q, %v", got, err)
	}
}
