package coreapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoWeakerRowHoldsAPrivateValue: a plugin names a weaker line by comparing
// the project's own lines with what the book binds. A lone private rulebook
// asks it nothing where the pin is not marked, since its files are held back,
// so no row can quote a value.
//
// Planted failure: the comparison is asked over the book as written.
func TestNoWeakerRowHoldsAPrivateValue(t *testing.T) {
	t.Parallel()
	for name, marked := range map[string]bool{"not marked": false, "marked": true} {
		// the harness writes the pin, so the member goes in behind its tags
		tags := ""
		if marked {
			tags = `],"private":true,"skip":[`
		}
		bound := boundStandin(t)
		var asked []plugin.CompareRequest
		got, _, err := placedProject{own: weakerText + "\n", tags: tags, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := readsPlaced(w, root)
			p.OnCompare = func(r plugin.CompareRequest) (plugin.CompareResponse, error) {
				asked = append(asked, r)
				return plugin.CompareResponse{}, nil
			}
			w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
			return p
		}, manifest: ownConfig(), wrap: readsScratch, bundle: func(book string) string {
			book = strings.Replace(bound(book), `"value": true`, `"value": "a ZQXMARK sentence"`, 1)
			with := strings.Replace(book, `"identity": {`, `"identity": {"private": true,`, 1)
			if with == book {
				t.Fatal("the stand-in book has another shape now: plant this again")
			}
			return with
		}}.check(t)
		if err != nil {
			t.Fatal(err)
		}
		handed, err := json.Marshal(asked)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(handed), "ZQXMARK") != marked || !marked && len(asked) != 0 {
			t.Errorf("%s: the plugin was handed %s; check says %+v %+v", name, handed, got.NotChecked, got.Findings)
		}
		if said := printed(t, got); !marked && strings.Contains(said, "ZQXMARK") {
			t.Errorf("%s: check says %s", name, said)
		}
	}
}
