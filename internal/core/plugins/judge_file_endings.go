package plugins

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// judgeFileEndings holds the member file_endings and the feature file-endings
// to each other.
func judgeFileEndings(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureFileEndings)
	switch {
	case m.FileEndings == nil && need >= 0:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: "needs names " + plugin.FeatureFileEndings + " and the manifest holds no file_endings: a feature is needed only by a manifest that uses it"}
	case m.FileEndings != nil && need < 0:
		return &ManifestError{Path: "/file_endings", Why: "the manifest holds file_endings and needs does not name " + plugin.FeatureFileEndings}
	}
	return nil
}
