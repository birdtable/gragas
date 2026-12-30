package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// failingHistory is a history that gives no answer to one question about HEAD.
type failingHistory struct {
	execHistory
	fails string
}

func (h failingHistory) HeadTree(ctx context.Context, root model.Root) (model.HeadTree, error) {
	if h.fails == "head" {
		return model.HeadTree{}, errors.New("no HEAD")
	}
	return h.execHistory.HeadTree(ctx, root)
}

func (h failingHistory) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if h.fails == "files" && rev == strings.Repeat("d", 40) {
		return nil, errors.New("no files")
	}
	return h.execHistory.Files(ctx, root, rev)
}

// TestANameANeighbourGivesItselfIsNeverAskedFor checks a project below the root whose package.json asks for a name that
// a manifest outside the project gives itself.
//
// Risk: a private name has to be asked of a public registry before the run can pass, or it is said in the answer.
func TestANameANeighbourGivesItselfIsNeverAskedFor(t *testing.T) {
	t.Parallel()
	const name, manifest = "quokka-ui", "ui/package.json"
	in := func(eco model.Ecosystem, more ...string) supplyCase {
		return supplyCase{folder: "sub", asks: []string{name}, more: more, tracked: map[string]string{manifest: "u"},
			says: map[string]model.DependencyManifest{manifest: {Name: name, Ecosystem: eco}}}
	}
	item := `{"item":"dependency","path":"sub/web/package.json","ecosystem":"npm","name":"` + name + `","released":"2026-10-01"}`
	unread := in(model.EcosystemNode)
	unread.unread, unread.says = manifest, nil
	linked := in(model.EcosystemNode)
	linked.tracked, linked.says, linked.links = nil, nil, map[string]string{manifest: "../a.go"}
	lag := supplyCase{judge: "module-lag", folder: "sub", unread: manifest, recorded: model.HeldRecorded{Shared: "shared.txt"},
		tracked: map[string]string{manifest: "u", "shared.txt": "a.test/a\n"}}
	holdSupply(t, map[string]supplyRow{
		"no item for it":                     {in(model.EcosystemNode), model.RecordedIsShown, "another manifest of the repository has their name, 1", name},
		"an item for it":                     {in(model.EcosystemNode, item), model.RecordedIsRefused, "no dependency its manifest has a run ask after", name},
		"a name of the other ecosystem":      {in(model.EcosystemGo), model.RecordedIsRefused, "a dependency has no item", name},
		"a neighbour that can't be read":     {unread, model.RecordedIsRefused, manifest, name},
		"a neighbour that is a link":         {linked, model.RecordedIsRefused, "is a link", name},
		"a judge that asks for no such name": {lag, model.RecordedIsShown, "", manifest},
	})
}

// TestARowThatNoRunIsHeldToIsALineOnTrial checks a rule on trial whose row, or a file its judge needs, can't be read.
//
// Risk: a rule on trial stops a project, or its row is passed over in silence.
func TestARowThatNoRunIsHeldToIsALineOnTrial(t *testing.T) {
	t.Parallel()
	const list = "supply/private.txt"
	holdSupply(t, map[string]supplyRow{
		"a manifest that can't be read": {supplyCase{status: "trial", tracked: map[string]string{"tools/package.json": "x"}, unread: "tools/package.json"},
			model.RecordedIsRefused, "tools/package.json", ""},
		"a name its rule does not read": {supplyCase{status: "trial", recorded: model.HeldRecorded{Folder: "notes"}},
			model.RecordedIsRefused, "recorded.folder is not read for this rule", ""},
		"a list HEAD lacks": {supplyCase{status: "trial", recorded: model.HeldRecorded{Private: list}}, model.RecordedIsRefused, "is no file of HEAD's tree", ""},
		"a list with a line that is no path": {supplyCase{status: "trial", tracked: map[string]string{list: "zorb quux\n"}, recorded: model.HeldRecorded{Private: list}},
			model.RecordedIsRefused, "a list its row names was not read", "zorb"},
	})
}
