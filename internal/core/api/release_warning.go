package coreapi

import (
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// warningsOf says of a tool that its plugin of by has no warning level, and
// that by has no plugin for it, from the manifests read now: by is emptied
// when its plugins are closed.
func warningsOf(by map[string]port.Plugin) (noWarning, noPlugin func(tool string) bool) {
	warns := map[string]bool{}
	for tool, pl := range by {
		warns[tool] = pl.Manifest().Warning
	}
	noWarning = func(tool string) bool {
		w, ok := warns[tool]
		return ok && !w
	}
	noPlugin = func(tool string) bool {
		_, ok := warns[tool]
		return !ok
	}
	return noWarning, noPlugin
}

// lostWarningOf says of a tool that the plugin in the folder of the last
// release had a warning level and the one of this release has none, nil for a
// first release. Only the member is read of the old manifest, which may be of
// an earlier form.
func lostWarningOf(p port.Ports, ask ReleaseAsk, prev *model.Bundle, noWarning func(string) bool) (func(tool string) bool, error) {
	if prev == nil {
		return nil, nil
	}
	files, err := previousPluginFiles(p, ask.Previous)
	if err != nil {
		return nil, err
	}
	had := map[string]bool{}
	for _, f := range files {
		at := strings.Split(f.Path, "/")
		if len(at) != 4 || at[0] != folderPlugins || at[3] != pluginbundle.ManifestFile || !noWarning(at[1]) {
			continue
		}
		v, err := canon.Decode(f.Data)
		if err != nil {
			return nil, fmt.Errorf("read the previous release's manifest %s: %w", plugin.Shown(path.Join(at[1], at[2])), err)
		}
		o, ok := v.(canon.Object)
		if !ok {
			return nil, fmt.Errorf("the previous release's manifest %s is no object", plugin.Shown(path.Join(at[1], at[2])))
		}
		if w, ok := o["warning"].(canon.Bool); !ok || bool(w) {
			had[at[1]] = true
		}
	}
	return func(tool string) bool { return had[tool] }, nil
}
