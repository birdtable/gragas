package plugins

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// judgeNoProgram holds a manifest with no grant and the feature no-program to
// each other, so an empty programs is always said and never an oversight. Such
// a plugin's tool is the package its release is installed as, so tool_versions
// judges that package's version, and the manifest says where it lies: by
// resolve_from and an npm locate. Without either no version would be judged.
func judgeNoProgram(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureNoProgram)
	at := fmt.Sprintf("/needs/%d", need)
	word := plugin.Shown(plugin.FeatureNoProgram)
	switch {
	case need < 0 && len(m.Programs) == 0:
		return &ManifestError{Path: "/programs", Why: fmt.Sprintf("the manifest holds no grant and needs does not name %s: a plugin that starts no program says so, and any other grants its tool", word)}
	case need < 0:
		return nil
	case len(m.Programs) > 0:
		return &ManifestError{Path: at, Why: fmt.Sprintf("needs names %s and the manifest holds a grant: a feature is needed only by a manifest that uses it", word)}
	case m.ResolveFrom == nil || m.Locate == nil || m.Locate.Npm == nil:
		return &ManifestError{Path: at, Why: fmt.Sprintf("needs names %s and the manifest does not hold both resolve_from and an npm locate, so tool_versions would judge no installed package", word)}
	}
	return nil
}
