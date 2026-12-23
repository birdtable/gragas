package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
)

// Risk: a yes to one set taken for another, or an entry written by hand taken
// for a yes.
func TestAYesHoldsForTheSetItListedAlone(t *testing.T) {
	t.Parallel()
	const who, when = "gragas docs", "2026-01-02T03:04:05Z"
	yes := func(fields ...string) model.Acceptance {
		return model.Acceptance{Fields: fields, Set: OmissionDigest(fields), Who: who, When: when}
	}
	line := func(a model.Acceptance) model.HistoryEntry {
		return model.HistoryEntry{Kind: model.DocsKind, Entity: "docs:x", Who: a.Who, When: a.When,
			Changed: []model.FieldChange{{Field: "omissions", After: model.Digest(a.Set)}}}
	}
	both := yes("owner", "type")
	// The fields and the digest changed by hand, with who and when kept.
	edited := yes("owner", "type")
	otherWho, otherWhen := both, both
	otherWho.Who, otherWhen.When = "somebody", "2026-01-03T03:04:05Z"
	otherProfile, otherKind := line(both), line(both)
	otherProfile.Entity, otherKind.Kind = "docs:y", "upgrade"
	for name, c := range map[string]struct {
		accepted []model.Acceptance
		history  []model.HistoryEntry
		found    int
	}{
		"the set":            {[]model.Acceptance{both}, []model.HistoryEntry{line(both)}, 0},
		"none":               {nil, nil, 1},
		"a smaller set":      {[]model.Acceptance{yes("owner")}, []model.HistoryEntry{line(yes("owner"))}, 1},
		"a larger set":       {[]model.Acceptance{yes("owner", "status", "type")}, []model.HistoryEntry{line(yes("owner", "status", "type"))}, 1},
		"edited to fit":      {[]model.Acceptance{edited}, []model.HistoryEntry{line(yes("owner"))}, 2},
		"the line gone":      {[]model.Acceptance{both}, nil, 2},
		"another who":        {[]model.Acceptance{otherWho}, []model.HistoryEntry{line(both)}, 2},
		"another when":       {[]model.Acceptance{otherWhen}, []model.HistoryEntry{line(both)}, 2},
		"another profile":    {[]model.Acceptance{both}, []model.HistoryEntry{otherProfile}, 2},
		"another kind":       {[]model.Acceptance{both}, []model.HistoryEntry{otherKind}, 2},
		"an old one and new": {[]model.Acceptance{yes("owner"), both}, []model.HistoryEntry{line(yes("owner")), line(both)}, 0},
	} {
		m := model.RenderingManifest{Accepted: c.accepted, Renderings: []model.Rendering{{Omitted: []string{"type"}}, {Omitted: []string{"owner", "type"}}}}
		if got := omissionFindings("x", m, c.history); len(got) != c.found {
			t.Errorf("%s: %v, want %d findings", name, slices.Clone(got), c.found)
		}
	}
}

// TestAnAcceptedOmissionIsOnePlanUnderEveryNamesList: the plan is made of the
// true profile, so its digest is the same under every list, and the profile as
// a list lets it be said stands beside the title.
//
// Risk: the digest a person agrees to depends on their names list, or the
// title says the name. Planted: the delta or the title made of the shown name.
func TestAnAcceptedOmissionIsOnePlanUnderEveryNamesList(t *testing.T) {
	t.Parallel()
	const profile = "zorbquux"
	of := func(shown string) model.Plan {
		return docsAcceptance{profile: profile, shown: shown, fields: []string{"owner", "type"}}.plan("docs", "gragas docs", 1)
	}
	want, err := apply.Digest(of(profile))
	if err != nil {
		t.Fatal(err)
	}
	for _, shown := range []string{"<name>", "<name>quux"} {
		p := of(shown)
		if got, err := apply.Digest(p); err != nil || got != want {
			t.Errorf("shown as %s the digest is %s, %v; want %s", shown, got, err, want)
		}
		if s := p.Sections[0]; s.Title != "left out by the profile "+profile || s.Shown == nil || s.Shown.Title != "left out by the profile "+shown {
			t.Errorf("shown as %s the section is %+v, shown %+v", shown, s, s.Shown)
		}
	}
}
