package release_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// TestAnArchiveIsWrittenIntoTheListAndKeepsItsWithdrawals: the list written
// holds the archive and each entry it held; an archive of no list writes one
// with no entry. Planted failure: the entries left out of what WithArchive
// writes.
func TestAnArchiveIsWrittenIntoTheListAndKeepsItsWithdrawals(t *testing.T) {
	t.Parallel()
	a := release.Archived{Successor: "next-rules", Date: "2026-12-04"}
	for name, kept := range map[string]release.Withdrawn{"a list": parsed(t, oneWithdrawn), "no list": {}} {
		data, err := release.WithArchive(kept, a)
		if err != nil {
			t.Fatalf("%s: WithArchive = %v; want the list", name, err)
		}
		back := parsed(t, string(data))
		if back.Archived == nil || *back.Archived != a {
			t.Errorf("%s: archived = %+v; want %+v", name, back.Archived, a)
		}
		if got, want := release.Releases(back), release.Releases(kept); !slices.Equal(got, want) {
			t.Errorf("%s: withdraws %v; want %v kept", name, got, want)
		}
	}
}

// TestAnArchiveTheListCannotHoldIsRefused: a list archived already, with the
// same successor or another, an archive with no successor, and one of no real
// day are refused, and no bytes come back. Planted failure: any one check of
// WithArchive taken out.
func TestAnArchiveTheListCannotHoldIsRefused(t *testing.T) {
	t.Parallel()
	archived := parsed(t, listOf(of122, archivedAs("next-rules", "2026-12-02")))
	for name, c := range map[string]struct {
		kept release.Withdrawn
		a    release.Archived
	}{
		"twice":        {archived, release.Archived{Successor: "next-rules", Date: "2026-12-04"}},
		"another":      {archived, release.Archived{Successor: "other-rules", Date: "2026-12-04"}},
		"no successor": {release.Withdrawn{}, release.Archived{Successor: " ", Date: "2026-12-04"}},
		"no day":       {release.Withdrawn{}, release.Archived{Successor: "next-rules", Date: "2026-02-30"}},
	} {
		data, err := release.WithArchive(c.kept, c.a)
		refusedFor(t, err, release.WithdrawnMalformed, name)
		if data != nil {
			t.Errorf("%s: WithArchive wrote %q; want nothing", name, data)
		}
	}
}

// TestAnActiveRuleTheMapHoldsNoRowForIsUnmapped: an active rule with no row
// is named; one with a row, one with a row to nothing, a retired rule its
// replaced_by answers for, and a rule that is not active are not. Planted
// failure: the status not asked, or the rows not looked in.
func TestAnActiveRuleTheMapHoldsNoRowForIsUnmapped(t *testing.T) {
	t.Parallel()
	here := mapBook("a", mapRule("go.x.1", model.Active, ""), mapRule("go.x.2", model.Active, ""), mapRule("go.x.3", model.Active, ""),
		mapRule("go.x.4", model.Retired, "go.x.1"), mapRule("go.x.5", model.Proposed, ""), mapRule("go.x.6", model.Trial, ""))
	there := mapBook("b", mapRule("go.y.1", model.Active, ""))
	decl := model.RuleMapDecl{Toward: "b", Rows: []model.RuleMapRow{row("go.x.1", "go.y.1", model.MapSame, "why"), row("go.x.2", "", model.MapNone, "gone")}}
	m, findings, err := release.RuleMapOf(here, decl, there, computes(""))
	if err != nil || len(findings) != 0 {
		t.Fatalf("RuleMapOf: %v, %v", findings, err)
	}
	if got := release.Unmapped(here, m); !slices.Equal(got, []model.RuleID{"go.x.3"}) {
		t.Errorf("Unmapped = %v; want go.x.3 alone", got)
	}
}
