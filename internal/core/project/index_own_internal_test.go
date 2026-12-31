package project

import "testing"

// TestARuleOfALaterRulebookHasItsOwnAddresses: the index, kept and read back,
// answers a later rulebook's addresses and id for its rule, cut at the last
// ':' of the written id. Risk: a kept index links every rule at the first
// rulebook's site.
func TestARuleOfALaterRulebookHasItsOwnAddresses(t *testing.T) {
	t.Parallel()
	later := Site{DocsURL: "https://second.example/d", ExplorerURL: "https://second.example/x"}
	body, err := encodeIndex(Index{ExplorerURL: "https://first.example/x", Others: map[string]Site{"a:b": later}})
	if err != nil {
		t.Fatal(err)
	}
	idx, ok := decodeIndex(body)
	if !ok {
		t.Fatal("the index is not read back")
	}
	if site, own := idx.Own("a:b:go.errors.1"); site != later || own != "go.errors.1" {
		t.Errorf("the later rule: %v %q", site, own)
	}
	if site, own := idx.Own("go.errors.1"); site.ExplorerURL != "https://first.example/x" || own != "go.errors.1" {
		t.Errorf("the first rule: %v %q", site, own)
	}
}
