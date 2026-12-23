package coreapi_test

import (
	"errors"
	"io/fs"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// failingOwned is an owned read that fails for a reason of the disk's, in words
// that name the path.
type failingOwned struct{ port.Owned }

func (failingOwned) ReadOwned(string) ([]byte, error) {
	return nil, &fs.PathError{Op: "read", Path: "/names/" + madeUpName, Err: errors.New("input/output error")}
}

// TestAPlanUnderAListThatFailsToReadIsNotReady: upgrade, plugin add and plugin
// upgrade end not ready where the read of the names list fails, as where a line
// of it is no pattern, and say that it could not be read and no more. So does an
// add of a folder it would refuse for a link.
//
// Risk: the run ends failed, as for a fault of gragas's own, or says the list's
// path. Planted: the error of the read given back as it is, for each command.
func TestAPlanUnderAListThatFailsToReadIsNotReady(t *testing.T) {
	t.Parallel()
	u := underList(upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0"}, otherHash())
	project := upWorld(t, u)
	bundles, root, add := addNamed(t, otherHash())
	bundles.Seed("/work/src", map[string]string{madeUpName + "/1.1.0/manifest.json": "{}"})
	folder := bundles.Seed("/work/one/"+madeUpName+"/1.1.0", map[string]string{"manifest.json": "{}"})
	linked := bundles.Seed("/work/two/"+madeUpName+"/1.1.0", map[string]string{"plugin.wasm": "a"})
	bundles.Link(linked, "manifest.json", "../../../elsewhere")
	up := upAsk(root, "gragas plugin upgrade", "up-1")
	up.NamesFile = "/names"
	for name, c := range map[string]struct {
		w    *porttest.World
		made func(p port.Ports) (*coreapi.Change, *model.Refusal, error)
	}{
		"upgrade": {project, func(p port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return upgradeWith(t, p, project, u)
		}},
		"plugin add": {bundles, func(p port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAdd(t.Context(), p, add)
		}},
		"plugin add of a folder": {bundles, func(p port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAddFrom(t.Context(), p, string(folder), up)
		}},
		"plugin add of a folder it refuses": {bundles, func(p port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAddFrom(t.Context(), p, string(linked), up)
		}},
		"plugin upgrade": {bundles, func(p port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginUpgradeFrom(t.Context(), p, "/work/src", madeUpName, up)
		}},
	} {
		p := c.w.Ports()
		p.Owned = failingOwned{p.Owned}
		ch, r, err := c.made(p)
		if ch != nil || r != nil || !errors.Is(err, coreapi.ErrNotReady) || coreapi.Reason(err) != "the names file could not be read" {
			t.Errorf("%s: change %v, refusal %v, err %v; want it not ready on the list alone", name, ch != nil, r, err)
		}
		if n := len(c.w.Writes); n != 0 {
			t.Errorf("%s: the run wrote %d files", name, n)
		}
	}
}
