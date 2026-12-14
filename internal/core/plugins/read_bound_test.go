package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// grew is a tree over a file that grew past its bound after its size was
// taken: Stat answers the size it had, and each whole Read is counted.
type grew struct {
	port.Tree
	path   string
	before int64
	whole  *int
}

func (g grew) Stat(root model.Root, p string) (model.Entry, error) {
	e, err := g.Tree.Stat(root, p)
	if p == g.path && err == nil {
		e.Size = g.before
	}
	return e, err
}

func (g grew) Read(root model.Root, p string) ([]byte, error) {
	if p == g.path {
		*g.whole++
	}
	return g.Tree.Read(root, p)
}

// TestALocatedFileThatGrewPastItsBoundIsNeverReadWhole: a manifest whose
// size was taken under the bound, and that grew past it before the read, is
// refused as over its bound, and never read whole. Planted failure: the size
// asked first and the file then read whole, which refuses it only after
// every byte is in memory.
func TestALocatedFileThatGrewPastItsBoundIsNeverReadWhole(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	grown := `{"name": "lintcfg", "pad": "` + strings.Repeat("x", 1<<20) + `"}`
	release := w.Seed("/rel", map[string]string{"package.json": grown})
	whole := 0
	tree := grew{Tree: w.Ports().Tree, path: "package.json", before: int64(len(`{"name": "lintcfg"}`)), whole: &whole}
	project := w.Seed("/proj", map[string]string{"node_modules/lintcfg/package.json": `{"name": "lintcfg", "version": "1.0.0"}`})
	got, err := plugins.LocateNpm(tree, release, project, "node_modules", npmLocate())
	if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over its bound") || got != (plugins.Located{}) {
		t.Errorf("got %q, %v; want refused as over its bound", got, err)
	}
	if whole != 0 {
		t.Errorf("the grown file was read whole %d times; want it read no further than its bound", whole)
	}
}
