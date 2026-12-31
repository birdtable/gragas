package release

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// BaseSteps is how the rulebooks now was released over differ from those was
// was: another version or fingerprint of a layer is a patch, as what its rules
// did is counted rule by rule. A
// fingerprint is named only where the version stayed, since it moves with every
// version. A layer that is new is a minor, and one gone a major. Where a base
// comes from is no step: a release doesn't write it.
func BaseSteps(was, now model.RulebookIdentity) []PluginStep {
	said := func(b model.Base) string { return "the base " + plugin.Shown(b.Name) + " " + plugin.Shown(b.Version) }
	at := func(layers []model.Base, name string) int {
		return slices.IndexFunc(layers, func(b model.Base) bool { return b.Name == name })
	}
	var out []PluginStep
	for _, before := range was.Bases {
		if at(now.Bases, before.Name) < 0 {
			out = append(out, PluginStep{said(before) + " is no longer under it", LevelMajor})
		}
	}
	for _, after := range now.Bases {
		i := at(was.Bases, after.Name)
		switch {
		case i < 0:
			out = append(out, PluginStep{said(after) + " is new", LevelMinor})
		case was.Bases[i].Version != after.Version:
			out = append(out, PluginStep{said(was.Bases[i]) + " to " + plugin.Shown(after.Version), LevelPatch})
		case was.Bases[i].Fingerprint != after.Fingerprint:
			out = append(out, PluginStep{said(after) + " has another fingerprint", LevelPatch})
		}
	}
	return out
}
