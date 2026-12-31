package release_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// TestEachMoveOfABaseIsAStep: a release made over another release of a layer
// says so, a new layer is a minor and one gone a major, and nothing moved is no
// step.
//
// Risk: a release says nothing changed while the base moved, so a withdrawn
// base can't be left; or a base goes in a patch.
func TestEachMoveOfABaseIsAStep(t *testing.T) {
	t.Parallel()
	layer := func(name, version, hash string) model.Base {
		return model.Base{Name: name, Version: version, Fingerprint: model.Digest(hash)}
	}
	over := func(layers ...model.Base) model.RulebookIdentity { return model.RulebookIdentity{Bases: layers} }
	root, up := layer("root", "1.0.0", "t2:r"), layer("up", "1.0.0", "t2:a")
	for name, c := range map[string]struct {
		was, now model.RulebookIdentity
		want     []release.PluginStep
	}{
		"the same":               {over(root, up), over(root, up), nil},
		"no base":                {over(), over(), nil},
		"a version":              {over(up), over(layer("up", "2.0.0", "t2:b")), []release.PluginStep{{Line: "the base up 1.0.0 to 2.0.0", Level: release.LevelPatch}}},
		"a hash":                 {over(up), over(layer("up", "1.0.0", "t2:b")), []release.PluginStep{{Line: "the base up 1.0.0 has another fingerprint", Level: release.LevelPatch}}},
		"a new one":              {over(), over(up), []release.PluginStep{{Line: "the base up 1.0.0 is new", Level: release.LevelMinor}}},
		"gone":                   {over(up), over(), []release.PluginStep{{Line: "the base up 1.0.0 is no longer under it", Level: release.LevelMajor}}},
		"below moved":            {over(root, up), over(layer("root", "1.0.1", "t2:s"), up), []release.PluginStep{{Line: "the base root 1.0.0 to 1.0.1", Level: release.LevelPatch}}},
		"text no terminal shows": {over(layer("up", "1.0.0\x1b[2J", "t2:a")), over(up), []release.PluginStep{{Line: `the base up 1.0.0\x1b[2J to 1.0.0`, Level: release.LevelPatch}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := release.BaseSteps(c.was, c.now); !slices.Equal(got, c.want) {
				t.Errorf("BaseSteps = %+v, want %+v", got, c.want)
			}
		})
	}
}
