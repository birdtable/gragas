package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/port"
)

// oldList is a withdrawn list under the name no read answers.
const oldList = "format: 1\nwithdrawn:\n  - release: 1.2.3\n    reason: broken\n    date: 2026-12-01\n"

// isOldList fails the test unless err is port.ErrOldList and does not match
// fs.ErrNotExist, which a caller takes for "none withdrawn".
func isOldList(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, port.ErrOldList) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s = %v; want port.ErrOldList, and no error matching fs.ErrNotExist", what, err)
	}
}

// TestAFoldersListAtTheOldNameIsSaid: a versions folder with withdrawn.yaml
// and no withdrawn.json is port.ErrOldList, also where the old name is a link,
// and its versions are listed with no note on it. With both files the JSON
// one is read. A folder of the old name is no list.
// Planted failure: the old name not looked for, which reads as none withdrawn.
func TestAFoldersListAtTheOldNameIsSaid(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	ctx := t.Context()

	dir := versions(t, map[string]string{"bundle.json": "{}"})
	writeFile(t, filepath.Join(dir, "withdrawn.yaml"), oldList)
	_, err := g.Withdrawn(ctx, dir)
	isOldList(t, "Withdrawn of a folder with withdrawn.yaml alone", err)
	if got, notes, err := g.Versions(ctx, dir); err != nil || len(got) != 1 || len(notes) != 0 {
		t.Errorf("Versions = %v, notes %q, %v; want 1.2.3 and no note", got, notes, err)
	}

	writeFile(t, filepath.Join(dir, "withdrawn.json"), theWithdrawn)
	if got, err := g.Withdrawn(ctx, dir); err != nil || string(got.Bytes) != theWithdrawn {
		t.Errorf("Withdrawn of a folder with both files = %q, %v; want withdrawn.json's bytes", got.Bytes, err)
	}

	linked := versions(t, map[string]string{"bundle.json": "{}"})
	testenv.Link(t, filepath.Join(dir, "withdrawn.yaml"), filepath.Join(linked, "withdrawn.yaml"))
	_, err = g.Withdrawn(ctx, linked)
	isOldList(t, "Withdrawn of a folder where withdrawn.yaml is a link", err)

	asDir := versions(t, map[string]string{"bundle.json": "{}"})
	if err := os.Mkdir(filepath.Join(asDir, "withdrawn.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Withdrawn(ctx, asDir); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrOldList) {
		t.Errorf("Withdrawn beside a folder named withdrawn.yaml = %v; want an error matching fs.ErrNotExist", err)
	}
}

// TestATipsListAtTheOldNameIsSaid: a git source whose tip holds withdrawn.yaml
// and no withdrawn.json is port.ErrOldList, live and, with the source gone,
// from the kept tip. With both files the JSON one is read.
// Planted failure: the old name not looked for, live or at the kept tip.
func TestATipsListAtTheOldNameIsSaid(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{"withdrawn.yaml": oldList, "withdrawn.json": theWithdrawn}, "both")
	g := w.adapter(t)
	if got, err := g.Withdrawn(t.Context(), w.src); err != nil || string(got.Bytes) != theWithdrawn || got.Cached {
		t.Errorf("Withdrawn of a tip with both files = %q, cached %v, %v; want withdrawn.json's bytes, live", got.Bytes, got.Cached, err)
	}

	commitAll(t, w.home, w.src, map[string]string{"withdrawn.yaml": oldList}, "the old name alone")
	_, err := g.Withdrawn(t.Context(), w.src)
	isOldList(t, "Withdrawn of a tip with withdrawn.yaml alone", err)

	w.gone(t)
	_, err = g.Withdrawn(t.Context(), w.src)
	isOldList(t, "Withdrawn of the kept tip with withdrawn.yaml alone", err)
}
