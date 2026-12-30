package release

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// ParentSteps is how the release of its parent that now pins differs from the
// one was pins: another version, source or content hash is a patch, as nothing
// here reads what the parent's own rules did. A content hash is named only where
// the version stayed, since it moves with every version. A parent that is new is
// a minor, and one no longer extended a major.
func ParentSteps(was, now model.RulebookIdentity) []PluginStep {
	before, after := parentOf(was), parentOf(now)
	var out []PluginStep
	if before != nil && (after == nil || after.Rulebook != before.Rulebook) {
		out = append(out, PluginStep{"the parent " + pinSaid(*before) + " is no longer extended", LevelMajor})
		before = nil
	}
	if after == nil {
		return out
	}
	if before == nil {
		return append(out, PluginStep{"the parent " + pinSaid(*after) + " is new", LevelMinor})
	}
	switch {
	case before.Version != after.Version:
		out = append(out, PluginStep{"the parent " + pinSaid(*before) + " to " + plugin.Shown(after.Version), LevelPatch})
	case before.ContentHash != after.ContentHash:
		out = append(out, PluginStep{"the parent " + pinSaid(*after) + " has another content hash", LevelPatch})
	}
	if before.Source != after.Source {
		out = append(out, PluginStep{"the parent " + pinSaid(*after) + " is from another source", LevelPatch})
	}
	return out
}

// parentOf is the parent id pins, nil for a rulebook that is no overlay.
func parentOf(id model.RulebookIdentity) *model.Extends {
	if id.Kind != model.KindOverlay {
		return nil
	}
	return id.Extends
}

// pinSaid is the parent e by name and version, as the plan and the note say it:
// the last release's come from its folder.
func pinSaid(e model.Extends) string {
	return plugin.Shown(e.Rulebook) + " " + plugin.Shown(e.Version)
}
