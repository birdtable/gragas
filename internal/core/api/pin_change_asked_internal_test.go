package coreapi

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARuleThatSharesAKeyWithAnAskedOneIsAsked: a tool has one value a key, so
// the answer for a rule that shares it is one of the asked line's.
// Planted failure: only the line's own rule is counted, or every rule is.
func TestARuleThatSharesAKeyWithAnAskedOneIsAsked(t *testing.T) {
	t.Parallel()
	var to toPlace
	to.askedChanged("standin", []plugin.BuildPackage{{Entries: []plugin.BuildEntry{
		{Key: "a", Rules: []string{"std.errors.1", "std.errors.2"}},
		{Key: "b", Rules: []string{"std.errors.3"}},
	}}}, []plugin.RuleChange{{Rule: "std.errors.1", Key: "a"}})
	if got, want := slices.Sorted(maps.Keys(to.changing["standin"])), []string{"std.errors.1", "std.errors.2"}; !slices.Equal(got, want) {
		t.Errorf("asked are %v, want %v", got, want)
	}
}
