package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseHoldsWhatTheViewSays: another answer of rule_standing is another
// held list and another coverage in the release, so the release decides no
// standing of its own. The control is the same release over the view as it is.
func TestAReleaseHoldsWhatTheViewSays(t *testing.T) {
	t.Parallel()
	golden := fixtureFacts(t)
	assembled := func(planted bool) model.Bundle {
		p, root := fixtureWorldIn(t, "/held", nil, porttest.Repo{})
		if planted {
			p.Store = porttest.Reanswer(p.Store, func(query string, got model.StoreRows) {
				if !strings.Contains(query, "blocked_bindings(") {
					return
				}
				for _, row := range got.Rows {
					row[1] = string(model.StandingAdvisory)
				}
			})
		}
		b, err := coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
			Root:      root,
			Engine:    string(golden.Versions.Engine),
			Release:   model.BundleRelease{Version: string(golden.Release.Version), Date: string(golden.Release.Date)},
			Contracts: p.Schema,
			Derive:    true,
			Toward:    fixtureToward(golden),
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	as, other := assembled(false), assembled(true)
	if reflect.DeepEqual(as.Held, other.Held) {
		t.Error("the release holds the same rules the same way under another view")
	}
	if reflect.DeepEqual(as.Coverage, other.Coverage) {
		t.Error("the release's coverage is the same under another view")
	}
}
