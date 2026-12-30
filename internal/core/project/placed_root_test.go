package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// TestARootFileIsAPlacedFileByItsNameAlone: a file placed in the folder itself
// is written there and held by the lock; a changed one is refused; one the
// release places no more is taken away; and a row at a name no tool of the
// release takes stays in the lock, its file untouched.
// Risk: an upgrade keeps a stale config at the root for ever, or a row written
// into a lock by hand makes gragas delete a file of the project's.
func TestARootFileIsAPlacedFileByItsNameAlone(t *testing.T) {
	t.Parallel()
	const name = ".lintel.yml"
	roots := map[string]string{name: "lintel"}
	want := []byte("a: 1\n")
	held := []model.LockFile{{Path: name, Digest: digest.Prefixed(want)}}
	file := []project.PlaceFile{{Tool: "lintel", Name: name, Data: want, Root: true}}

	out, err := project.PlaceRooted("svc", file, nil, nil, project.Leaving{Roots: roots})
	if err != nil || len(out.Targets) != 1 || out.Targets[0].Path != "svc/"+name || len(out.Tools) != 1 || out.Tools[0] != held[0] {
		t.Fatalf("placing gave %+v, %v; want %s written in the folder and held", out, err, name)
	}
	if _, err := project.PlaceRooted("", file, nil, map[string][]byte{name: []byte("b: 2\n")}, project.Leaving{Roots: roots}); err == nil {
		t.Error("a file of the project's own at the name was written over")
	}
	if _, err := project.PlaceRooted("", file, held, map[string][]byte{name: []byte("b: 2\n")}, project.Leaving{Roots: roots}); err == nil {
		t.Error("a changed root file was written over")
	}
	out, err = project.PlaceRooted("", nil, held, map[string][]byte{name: want}, project.Leaving{Roots: roots})
	if err != nil || len(out.Targets) != 1 || !out.Targets[0].Delete || len(out.Tools) != 0 {
		t.Errorf("a root file the release places no more gave %+v, %v; want it taken away", out, err)
	}
	other := []model.LockFile{{Path: "Makefile", Digest: digest.Prefixed(want)}}
	out, err = project.PlaceRooted("", nil, other, map[string][]byte{"Makefile": want}, project.Leaving{Roots: roots})
	if err != nil || len(out.Targets) != 0 || len(out.Tools) != 1 {
		t.Errorf("a row at a name no tool takes gave %+v, %v; want it kept and nothing written", out, err)
	}
}
