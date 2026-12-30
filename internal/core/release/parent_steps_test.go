package release_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// TestEachMoveOfTheParentIsAStep (S64): each field of the pin that moved is said,
// a content hash alone where the version stayed, and nothing where none did. A
// parent taken away or put in another's place is not a patch.
//
// Risk: a release says the parent moved and not that it comes from elsewhere, or
// a parent's rules leave in a patch. Planted: each comparison left out.
func TestEachMoveOfTheParentIsAStep(t *testing.T) {
	t.Parallel()
	over := func(name, version, source, hash string) model.RulebookIdentity {
		return model.RulebookIdentity{Kind: model.KindOverlay, Extends: &model.Extends{Rulebook: name, Version: version, Source: source, ContentHash: model.Digest(hash)}}
	}
	was, base := over("up", "1.0.0", "here", "t2:a"), model.RulebookIdentity{Kind: model.KindBase}
	for name, c := range map[string]struct {
		was, now model.RulebookIdentity
		want     []release.PluginStep
	}{
		"the same":         {was, over("up", "1.0.0", "here", "t2:a"), nil},
		"no parent at all": {base, base, nil},
		"a version, with its hash": {was, over("up", "2.0.0", "here", "t2:b"), []release.PluginStep{
			{Line: "the parent up 1.0.0 to 2.0.0", Level: release.LevelPatch}}},
		"a hash alone": {was, over("up", "1.0.0", "here", "t2:b"), []release.PluginStep{
			{Line: "the parent up 1.0.0 has another content hash", Level: release.LevelPatch}}},
		"a version and a source": {was, over("up", "1.0.1", "there", "t2:b"), []release.PluginStep{
			{Line: "the parent up 1.0.0 to 1.0.1", Level: release.LevelPatch},
			{Line: "the parent up 1.0.1 is from another source", Level: release.LevelPatch}}},
		"new": {base, was, []release.PluginStep{
			{Line: "the parent up 1.0.0 is new", Level: release.LevelMinor}}},
		"gone": {was, base, []release.PluginStep{
			{Line: "the parent up 1.0.0 is no longer extended", Level: release.LevelMajor}}},
		"another in its place": {was, over("other", "1.0.0", "here", "t2:a"), []release.PluginStep{
			{Line: "the parent up 1.0.0 is no longer extended", Level: release.LevelMajor},
			{Line: "the parent other 1.0.0 is new", Level: release.LevelMinor}}},
		"text no terminal shows": {over("up", "1.0.0\x1b[2J", "here", "t2:a"), was, []release.PluginStep{
			{Line: `the parent up 1.0.0\x1b[2J to 1.0.0`, Level: release.LevelPatch}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := release.ParentSteps(c.was, c.now); !slices.Equal(got, c.want) {
				t.Errorf("ParentSteps = %+v, want %+v", got, c.want)
			}
		})
	}
}
