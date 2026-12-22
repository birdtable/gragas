package contracttest

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SealsSetup is what the Seals suite is run over: A and B, two runs over one
// machine that keeps no digest yet, and Carried, a Seals whose state folder a
// clone carries. Loosen makes the digest A kept for name one another account
// can write.
type SealsSetup struct {
	A, B, Carried port.Seals
	Loosen        func(t *testing.T, name string)
}

// Seals runs the suite of the Seals port: a digest is answered for its own
// file alone, to another run too; the later one stands; KeepOnly forgets the
// rest; a name or a digest in another form, a digest another account can
// write and a state folder a clone carries are each refused.
func Seals(t *testing.T, build func(*testing.T) SealsSetup) {
	t.Helper()
	for _, c := range []struct {
		name string
		run  func(*testing.T, SealsSetup)
	}{
		{"a digest is answered for its own file alone, in another run too", sealsOwnFile},
		{"a digest kept again takes the place of the one before", sealsReplace},
		{"KeepOnly forgets every digest but those named", sealsKeepOnly},
		{"a machine that keeps none has none to answer or forget", sealsNone},
		{"a name or a digest in another form matches fs.ErrInvalid", sealsForms},
		{"a digest another account can write is not answered", sealsLoose},
		{"a state folder a clone carries matches ErrCarried", sealsCarried},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, build(t)) })
	}
}

func seal(t *testing.T, s port.Seals, name string, d model.Digest) {
	t.Helper()
	if err := s.Seal(name, d); err != nil {
		t.Fatalf("Seal(%s) = %v", name, err)
	}
}

func sealedAs(t *testing.T, s port.Seals, name string, want model.Digest) {
	t.Helper()
	if got, err := s.Sealed(name); err != nil || got != want {
		t.Errorf("Sealed(%s) = %q, %v; want %q", name, got, err, want)
	}
}

func notSealed(t *testing.T, s port.Seals, name string) {
	t.Helper()
	if got, err := s.Sealed(name); !errors.Is(err, fs.ErrNotExist) || got != "" {
		t.Errorf("Sealed(%s) = %q, %v; want none, matching fs.ErrNotExist", name, got, err)
	}
}

func sealsOwnFile(t *testing.T, s SealsSetup) {
	t.Helper()
	seal(t, s.A, "explain/a", DigestOf(1))
	seal(t, s.A, "config/a", DigestOf(2))
	sealedAs(t, s.B, "explain/a", DigestOf(1))
	sealedAs(t, s.B, "config/a", DigestOf(2))
	notSealed(t, s.B, "explain/b")
}

func sealsReplace(t *testing.T, s SealsSetup) {
	t.Helper()
	seal(t, s.A, "explain/a", DigestOf(1))
	seal(t, s.B, "explain/a", DigestOf(2))
	sealedAs(t, s.A, "explain/a", DigestOf(2))
}

func sealsKeepOnly(t *testing.T, s SealsSetup) {
	t.Helper()
	for i, name := range []string{"explain/a", "explain/b", "config/a"} {
		seal(t, s.A, name, DigestOf(i))
	}
	if err := s.B.KeepOnly([]string{"explain/b", "explain/never-kept"}); err != nil {
		t.Fatalf("KeepOnly = %v", err)
	}
	notSealed(t, s.A, "explain/a")
	notSealed(t, s.A, "config/a")
	sealedAs(t, s.A, "explain/b", DigestOf(1))
	if err := s.B.KeepOnly(nil); err != nil {
		t.Fatalf("KeepOnly(nil) = %v", err)
	}
	notSealed(t, s.A, "explain/b")
}

func sealsNone(t *testing.T, s SealsSetup) {
	t.Helper()
	notSealed(t, s.A, "explain/a")
	if err := s.A.KeepOnly(nil); err != nil {
		t.Errorf("KeepOnly with none kept = %v", err)
	}
}

func sealsForms(t *testing.T, s SealsSetup) {
	t.Helper()
	for _, name := range []string{"", ".", "/explain/a", "../a", "explain/../../a", "explain//a"} {
		if err := s.A.Seal(name, DigestOf(1)); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Seal(%q) = %v, want fs.ErrInvalid", name, err)
		}
		if _, err := s.A.Sealed(name); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Sealed(%q) = %v, want fs.ErrInvalid", name, err)
		}
		if err := s.A.KeepOnly([]string{name}); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("KeepOnly(%q) = %v, want fs.ErrInvalid", name, err)
		}
	}
	if err := s.A.Seal("explain/a", "sha256:short"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("Seal of a digest cut short = %v, want fs.ErrInvalid", err)
	}
	notSealed(t, s.A, "explain/a")
}

func sealsLoose(t *testing.T, s SealsSetup) {
	t.Helper()
	seal(t, s.A, "explain/a", DigestOf(1))
	s.Loosen(t, "explain/a")
	if got, err := s.B.Sealed("explain/a"); !errors.Is(err, port.ErrNotOwned) || got != "" {
		t.Errorf("Sealed of a digest another account can write = %q, %v; want ErrNotOwned", got, err)
	}
}

func sealsCarried(t *testing.T, s SealsSetup) {
	t.Helper()
	if err := s.Carried.Seal("explain/a", DigestOf(1)); !errors.Is(err, port.ErrCarried) {
		t.Errorf("Seal = %v, want ErrCarried", err)
	}
	if _, err := s.Carried.Sealed("explain/a"); !errors.Is(err, port.ErrCarried) {
		t.Errorf("Sealed = %v, want ErrCarried", err)
	}
	if err := s.Carried.KeepOnly(nil); !errors.Is(err, port.ErrCarried) {
		t.Errorf("KeepOnly = %v, want ErrCarried", err)
	}
}
