package coreapi

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestAFolderTakesThePinnedReleasesPlaceAndCIIsRefused(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed("/repo", map[string]string{
		".git":             "gitdir: elsewhere\n",
		".gragas/pin.json": `{"format":1,"rulebooks":[{"name":"example","source":"https://example.com/book.git","version":"1.1.0"}],"tags":["part:go"]}` + "\n",
	})
	book := w.Seed("/book", map[string]string{"rulebook.json": "{}\n"})

	l, err := loadTried(w.Ports(), ProjectAsk{Unreleased: "/book"}, "/repo", projectPinPath)
	if err != nil {
		t.Fatal(err)
	}
	if l.Rulebook != book || l.Pin.Version != "" {
		t.Errorf("rulebook = %q at version %q, want the folder and no version", l.Rulebook, l.Pin.Version)
	}

	// the folder is not there, so a run that opened it would say so instead
	_, err = loadTried(w.Ports(), ProjectAsk{Unreleased: "/absent", CI: true}, "/repo", projectPinPath)
	if err == nil || !strings.Contains(err.Error(), "a CI run is not judged by one") {
		t.Errorf("CI: err = %v, want the refusal", err)
	}

	ports := w.Ports()
	ports.Tree = noOpenTree{ports.Tree}
	_, err = loadTried(ports, ProjectAsk{Unreleased: "https://user:secret@example.com/book"}, "/repo", projectPinPath)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a login in the folder's path: err = %v, want it not shown", err)
	}
}

// TestAHookLineWithARulebookFolderIsNotTheCheckLine: the line init prints is
// found as a part of a longer one, and a run of an unreleased rulebook is no
// run of the check.
func TestAHookLineWithARulebookFolderIsNotTheCheckLine(t *testing.T) {
	t.Parallel()
	for line, held := range map[string]bool{
		"gragas check":                                       true,
		"      run: gragas check":                            true,
		"gragas check --try-rulebook x":                      false,
		"gragas check --try-rulebook=x":                      false,
		"gragas check --try-rulebook\tx":                     false,
		"gragas check --try-rulebook x\ngragas check":        true,
		"gragas check --try-rulebook x # then: gragas check": false,
		`gragas check "--try-rulebook" x`:                    false,
		`gragas check '--try-rulebook=x'`:                    false,
		"gragas check \\\n  --try-rulebook x":                false,
		"# try: --try-rulebook x \\\ngragas check":           true,
	} {
		if got := holdsLine("#!/bin/sh\n"+line+"\n", "gragas check", ""); got != held {
			t.Errorf("holdsLine(%q) = %t, want %t", line, got, held)
		}
	}
}

// TestAHookLineThatChecksAnotherFolderIsNotTheCheckLine: a check that names a
// folder is this project's line only where the folder is the project's own.
//
// Risk: a hook that checks another project is said to be this one's.
func TestAHookLineThatChecksAnotherFolderIsNotTheCheckLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		line, folder string
		held         bool
	}{
		{"gragas check ../other", "", false},
		{"gragas check ../other", "services/api", false},
		{"gragas check services/api", "services/api", true},
		{"gragas check ./services/api/", "services/api", true},
		{"gragas check services/api", "", false},
		{"gragas check", "services/api", true},
		{"gragas check .", "", true},
		{"gragas check --ci ../other", "", false},
		{"gragas check \\\n  ../other", "", false},
		{`gragas check "$DIR"`, "", false},
		{`gragas check "$@"`, "", true},
		{`gragas check "${@}"`, "", true},
		{"gragas check --config x.yaml", "", true},
		{"gragas check --fail-on counts", "", true},
		{"gragas check --fail-on counts ../other", "", false},
		{"gragas check 2>&1", "", true},
		{"gragas check && make test", "", true},
		{"script: [gragas check]", "", true},
		{"gragas check ../other\ngragas check", "", true},
		{"gragas check ../", "", false},
	} {
		if got := holdsLine("#!/bin/sh\n"+c.line+"\n", "gragas check", c.folder); got != c.held {
			t.Errorf("holdsLine(%q) in %q = %t, want %t", c.line, c.folder, got, c.held)
		}
	}
}

// TestTheDocumentSaysAFoldersPathMaskedAndALoginNotAtAll: zorbquux stands in
// for a listed name.
func TestTheDocumentSaysAFoldersPathMaskedAndALoginNotAtAll(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := triedSaid("", names); got != nil {
		t.Errorf("no flag: %+v, want no field", got)
	}
	if got := triedSaid("/work/zorbquux/book", names); got == nil || strings.Contains(got.Folder, "zorbquux") {
		t.Errorf("a listed name: %+v, want it masked", got)
	}
	if got := triedSaid("https://user:secret@example.com/book", names); got == nil || strings.Contains(got.Folder, "secret") {
		t.Errorf("a login: %+v, want it not shown", got)
	}
	// a hook's text is read with no screen to strip it
	if got := triedSaid("/work/a\nb/book", names); got == nil || got.Folder != `/work/a\nb/book` {
		t.Errorf("a line break: %+v, want it escaped", got)
	}

	w := porttest.NewWorld(t)
	repo := w.Seed("/work/zorbquux", map[string]string{
		".git":             "gitdir: elsewhere\n",
		".gragas/pin.json": `{"format":1,"rulebooks":[{"name":"example","source":"https://example.com/book.git","version":"1.1.0"}],"tags":["part:go"]}` + "\n",
	})
	w.SeedOutside("/names", "zorbquux\n")
	got := triedRun(w.Ports(), "/names", "/book", projectAt{start: string(repo), pinFile: projectPinPath}, names)
	if got == nil || got.Project == "" || strings.Contains(got.Project, "zorbquux") {
		t.Errorf("a listed name in the project's path: %+v, want it masked", got)
	}
}

// noOpenTree opens no folder, and says which one it did not.
type noOpenTree struct{ port.Tree }

func (noOpenTree) Open(dir string) (model.Root, error) {
	return "", &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
}
