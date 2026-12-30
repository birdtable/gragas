package plugins

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// judgeRootFile holds root_file and the feature root-file to each other, and
// the name to what a file at a project's root must be: one the plugin builds,
// that the tool takes by itself, of a tool that extends nothing.
func judgeRootFile(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureRootFile)
	switch {
	case m.RootFile == nil && need < 0:
		return nil
	case m.RootFile == nil:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no root_file: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureRootFile))}
	case need < 0:
		return &ManifestError{Path: "/root_file", Why: fmt.Sprintf("root_file is held and needs does not name %s, so an engine that does not know the field would not refuse the plugin", plugin.Shown(plugin.FeatureRootFile))}
	}
	name := *m.RootFile
	why := ""
	switch {
	case m.Extends:
		why = "the plugin extends, so the project's own config takes the release's in and no built file stands at the root"
	case m.Build == nil || !slices.Contains(m.Build.Names, name):
		why = fmt.Sprintf("%s is not one of build.names, and only a built file can stand at the root", plugin.Shown(name))
	case m.Config == nil || !slices.Contains(m.Config.Files, name):
		why = fmt.Sprintf("%s is not one of config.files, so the tool does not take it at the root by itself", plugin.Shown(name))
	}
	if why != "" {
		return &ManifestError{Path: "/root_file", Why: why}
	}
	return nil
}
