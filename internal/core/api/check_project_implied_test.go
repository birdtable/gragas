package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Planted failure: a unit is made with the declared tags alone, so what reads
// the units after the book is scoped knows no implied tag.
func TestAUnitHasWhatItsTagsImply(t *testing.T) {
	t.Parallel()
	l := project.Loaded{Pin: model.Pin{Tags: []string{"part:go", "framework:gin"}}}
	units, _, _, err := projectUnits(t.Context(), port.Ports{}, nil, l, ProjectAsk{}, project.Implications{"framework:gin": {"kind:service"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := unitKinds(units); !slices.Equal(got, []string{"service"}) {
		t.Errorf("kinds = %q, want service", got)
	}
}
