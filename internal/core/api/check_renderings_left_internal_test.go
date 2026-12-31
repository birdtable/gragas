package coreapi

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/model"
)

// TestAFolderLeftOutIsTakenByItsOwnName: a folder is there only under its
// name byte for byte, and a link at it or on the way to it is told.
// Risk: a link or another case of a name hides an export the pin does not
// name.
func TestAFolderLeftOutIsTakenByItsOwnName(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"contract/fixture/rendering-manifest.json": {},
		"linked":          {Mode: fs.ModeSymlink, Data: []byte("contract")},
		"contract/linked": {Mode: fs.ModeSymlink, Data: []byte("fixture")},
	}
	for at, want := range map[string][2]bool{
		"contract/fixture": {true, false},
		"Contract/fixture": {false, false},
		"contract/Fixture": {false, false},
		"contract/gone":    {false, false},
		"linked":           {true, true},
		"linked/fixture":   {true, true},
		"contract/linked":  {true, true},
	} {
		if there, linked := byItsName(repo, at); there != want[0] || linked != want[1] {
			t.Errorf("byItsName(%q) = %t, %t; want %t, %t", at, there, linked, want[0], want[1])
		}
	}
}

// TestAnExportIntoALeftOutFolderIsToldSo: docs says that check won't judge
// pages written into a left-out folder or below one, and says nothing beside
// one that only begins alike.
// Risk: a writer takes pages nobody checks for checked ones.
func TestAnExportIntoALeftOutFolderIsToldSo(t *testing.T) {
	t.Parallel()
	left := []leftFolder{{name: "contract/fixture", root: "/proj/contract/fixture"}}
	const said = "gragas check won't judge these pages: the pin names contract/fixture in not_our_renderings"
	for root, want := range map[model.Root]string{
		"/proj/contract/fixture":      said,
		"/proj/contract/fixture/docs": said,
		"/proj/contract/fixture-two":  "",
		"/proj/contract":              "",
		"/proj/docs":                  "",
	} {
		if got := leftNote(left, root); got != want {
			t.Errorf("leftNote of %s = %q, want %q", root, got, want)
		}
	}
}
