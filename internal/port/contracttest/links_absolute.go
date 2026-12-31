package contracttest

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FromRoot begins a link's target that the maker plants as an absolute path:
// the root's own folder, then what follows.
const FromRoot = "$ROOT/"

// AbsoluteLinkPlants are the links the AbsoluteLinks suite plants beside
// LinkFiles.
func AbsoluteLinkPlants() map[string]string {
	return map[string]string{
		"abs":      FromRoot + "real",
		"via":      "abs",
		"abs-file": FromRoot + "beside.txt",
		"abs-gone": FromRoot + "real/gone",
		"out":      "../" + Beyond,
		"abs-out":  FromRoot + "../" + Beyond,
		"to-out":   FromRoot + "out",
	}
}

// AbsoluteLinks runs the suite of OpenIn over absolute links: one that stays
// inside the root opens as the folder it leads to, and one that leads out is
// ErrOutside, at any step of a chain.
func AbsoluteLinks(t *testing.T, build LinksMaker) {
	t.Helper()
	open := func(t *testing.T) (port.Tree, model.Root) {
		t.Helper()
		tr, _, dir := build(t, LinkFiles(), AbsoluteLinkPlants())
		root, err := tr.Open(dir)
		if err != nil {
			t.Fatalf("Open(%q) = %v", dir, err)
		}
		return tr, root
	}
	t.Run("an absolute link inside, and a relative one to it, open as the folder they lead to", func(t *testing.T) {
		tr, root := open(t)
		real, err := tr.OpenIn(root, "real")
		if err != nil {
			t.Fatalf("OpenIn(real) = %v", err)
		}
		for _, dir := range []string{"abs", "via"} {
			if got, err := tr.OpenIn(root, dir); err != nil || got != real {
				t.Errorf("OpenIn(%q) = %q, %v, want %q, the root of real", dir, got, err, real)
			}
		}
		holds(t, tr, real, "HEAD", "head\n")
	})
	t.Run("an absolute link out, and one to a link that leads out, are ErrOutside", func(t *testing.T) {
		tr, root := open(t)
		openInRefused(t, tr, root, []string{"abs-out", "to-out"})
	})
	t.Run("an absolute link to a file is refused as a file is, and one to nothing as missing", func(t *testing.T) {
		tr, root := open(t)
		if got, err := tr.OpenIn(root, "abs-file"); err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrOutside) {
			t.Errorf("OpenIn(abs-file) = %q, %v, want the refusal of a file", got, err)
		}
		if got, err := tr.OpenIn(root, "abs-gone"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("OpenIn(abs-gone) = %q, %v, want fs.ErrNotExist", got, err)
		}
	})
}
