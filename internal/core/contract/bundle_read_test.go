package contract_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// TestABundleThatListsEachPathAndKindOnItsOwnReadsBackOneToAnExemption: the
// writer lists each path and each kind of an exemption as an entry of its own,
// so the book read from a bundle holds one path or one kind to an exemption,
// the reason with it, and the reasoning, replacement and translations the
// bundle carries.
func TestABundleThatListsEachPathAndKindOnItsOwnReadsBackOneToAnExemption(t *testing.T) {
	t.Parallel()
	kind := mc.Slug("test")
	replaced := mc.ID("a.b.2")
	doc := mc.BundleDocument{Rules: []mc.Rule{{
		ID: "a.b.1", ReplacedBy: &replaced, Reasoning: "because",
		Exemptions: []mc.RuleExemptions{{Path: "gen/**", Reason: "generated"}, {Kind: &kind, Reason: "generated"}},
	}}}
	b := contract.BookOf(doc)
	if len(b.Rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(b.Rules))
	}
	r := b.Rules[0]
	if len(r.Exemptions) != 2 || !slices.Equal(r.Exemptions[0].Paths, []string{"gen/**"}) || len(r.Exemptions[0].Kinds) != 0 ||
		!slices.Equal(r.Exemptions[1].Kinds, []string{"test"}) || len(r.Exemptions[1].Paths) != 0 || r.Exemptions[0].Reason != "generated" {
		t.Errorf("exemptions = %+v, want a path and a kind, each on its own with the reason", r.Exemptions)
	}
	if r.ReplacedBy != "a.b.2" || r.Reasoning == nil {
		t.Errorf("replaced_by = %q, reasoning = %v, want both read", r.ReplacedBy, r.Reasoning)
	}
}
