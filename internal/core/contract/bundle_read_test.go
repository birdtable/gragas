package contract_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// TestABundleThatListsEachPathAndKindOnItsOwnReadsBackOneToAnExemption: the
// writer lists each path and each kind of an exemption as an entry of its own,
// so the book read from a bundle holds one path or one kind to an exemption,
// the reason with it, and the reasoning and replacement the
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

// TestABundlesParentIsReadWithoutAnAddressThatIsNotShown: the name and the
// source of a bundle's parent are another party's text, and one that holds a
// login is not read into the book, which every message of the parent is made
// from. Risk: a release's own bundle puts a login in a log.
func TestABundlesParentIsReadWithoutAnAddressThatIsNotShown(t *testing.T) {
	t.Parallel()
	const kept = "ssh://git@host.example/r"
	for _, hidden := range []string{"https://someone:made-up@host.example/r", "https://someone:made/up@host.example/r", "made-up@host.example/r", "//someone:made-up/r", "https://someone:made-up/r", "https://bob:made"} {
		for _, extends := range []mc.RulebookExtends{{Rulebook: mc.Text(hidden), Version: "1.0.0", Source: kept}, {Rulebook: "base", Version: "1.0.0", Source: mc.TextOrEmpty(hidden)}} {
			doc := mc.BundleDocument{}
			doc.Identity.Extends = &extends
			got := contract.BookOf(doc).Identity.Extends
			if got == nil || strings.Contains(got.Rulebook+got.Source, "made") || got.Rulebook == "" || got.Version != "1.0.0" {
				t.Fatalf("the parent of %+v is read as %+v, want the address nowhere", extends, got)
			}
			if named := extends.Rulebook == "base"; named != (got.Rulebook == "base") || named != got.SourceRefused || named == (got.Source == kept) {
				t.Errorf("the parent of %+v is read as %+v, want the other field as it is", extends, got)
			}
		}
	}
	const ported = "https://host.example:443/r"
	doc := mc.BundleDocument{}
	doc.Identity.Extends = &mc.RulebookExtends{Rulebook: mc.Text(ported), Version: "1.0.0", Source: mc.TextOrEmpty(ported)}
	if got := contract.BookOf(doc).Identity.Extends; got == nil || got.Rulebook != ported || got.Source != ported || got.SourceRefused {
		t.Errorf("the parent at %q is read as %+v, want it as it is", ported, got)
	}
}
