package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// keyAsked is a store that records whether a load let a relation name a rule
// that isn't among the files.
type keyAsked struct {
	port.Store
	open *[]bool
}

func (s keyAsked) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	*s.open = append(*s.open, slices.ContainsFunc(checks, func(c port.TableCheck) bool {
		return strings.Contains(c.Name, "rule_relations(related_rule_id)") && strings.Contains(c.Query, "rulebook_bases")
	}))
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// TestAPinnedReleaseIsLoadedUnderEveryKey: the release a project pins is read
// with each relation held to a rule among its files; a folder it pins is read
// as the rulebook's own files are.
//
// Risk: a fetched release is taken with a relation to a rule it doesn't hold.
func TestAPinnedReleaseIsLoadedUnderEveryKey(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		version string
		open    bool
	}{
		"a release": {version: "1.0.0"},
		"a folder":  {open: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, sum := porttest.BookFiles(proveBookValue()), map[string]string{}
			for at, text := range files {
				sum[at] = digest.Hex([]byte(text))
			}
			w := tableWorld(t)
			root := w.Seed("/pinned", files)
			ports := w.Ports()
			var open []bool
			ports.Store = keyAsked{Store: ports.Store, open: &open}
			err := coreapi.PinnedBook(t.Context(), ports, root, c.version, sum)
			if len(open) == 0 || slices.Contains(open, !c.open) {
				t.Errorf("the loads left the key open %v, want each %v (%v)", open, c.open, err)
			}
		})
	}
}
