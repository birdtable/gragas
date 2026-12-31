package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// TestALocksProvenanceIsOfTheMoveThatMadeIt: a lock written again at the
// release it holds keeps the record of the move that made it; one an upgrade
// moves records that upgrade and no map, from the pin's rulebook where the lock
// names none; and one of another rulebook records nothing. Risk: a project once
// switched that can never upgrade, since its next lock is refused.
func TestALocksProvenanceIsOfTheMoveThatMadeIt(t *testing.T) {
	t.Parallel()
	was := model.LockProvenance{
		From: model.LockRelease{Release: "acme", Version: "1.2.0"}, To: model.LockRelease{Release: "house", Version: "1.4.0"},
		On: "2026-12-30", Map: "acme",
	}
	house := func(from, to string) *model.LockProvenance {
		return &model.LockProvenance{From: model.LockRelease{Release: "house", Version: from}, To: model.LockRelease{Release: "house", Version: to}, On: "2026-12-31"}
	}
	for name, c := range map[string]struct {
		names string // the rulebook the lock names
		to    project.UpgradeInput
		want  *model.LockProvenance
	}{
		"the same release":    {"house", project.UpgradeInput{Rulebook: "house", To: "1.4.0"}, &was},
		"another version":     {"house", project.UpgradeInput{Rulebook: "house", To: "1.5.0"}, house("1.4.0", "1.5.0")},
		"another rulebook":    {"house", project.UpgradeInput{Rulebook: "other", To: "1.4.0"}, nil},
		"none named, moved":   {"", project.UpgradeInput{Rulebook: "house", To: "1.5.0"}, house("1.4.0", "1.5.0")},
		"none named, no move": {"", project.UpgradeInput{Rulebook: "house", To: "1.4.0"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			held := was
			w := upgradeWrite{by: model.Stamp{On: "2026-12-31"}, r: upgradeRead{lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: c.names, Version: "1.4.0", Provenance: &held}}}}}
			next := w.nextLock(c.to, release.Fetched{})
			got := next.First().Provenance
			if (got != nil) != (c.want != nil) || got != nil && *got != *c.want {
				t.Errorf("the next lock's provenance is %+v, want %+v", got, c.want)
			}
			if w.r.lock.First().Provenance == nil || *w.r.lock.First().Provenance != was {
				t.Error("the lock that was read lost its provenance")
			}
		})
	}
}
