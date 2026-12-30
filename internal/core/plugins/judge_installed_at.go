package plugins

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// The bounds the manifest schema states on installed_at, held here for a
// manifest built in Go, which has met no schema.
const (
	maxInstalledAt     = 16
	maxInstalledAtPath = 256
)

// installedAtPath is one path of installed_at: relative, slash-separated, no
// step . or .., and {version} inside one step, as the schema says.
var installedAtPath = regexp.MustCompile(`^(\.{0,2}[A-Za-z0-9_@+-][A-Za-z0-9._@+-]*/)*(\.{0,2}[A-Za-z0-9_@+-][A-Za-z0-9._@+-]*)?\{version\}[A-Za-z0-9._@+-]*(/\.{0,2}[A-Za-z0-9_@+-][A-Za-z0-9._@+-]*)*$`)

// judgeInstalledAt holds installed_at and the feature installed-at to each
// other, and each path to the schema's form with {version} once.
func judgeInstalledAt(m plugin.Tool) error {
	need := slices.Index(m.Needs, plugin.FeatureInstalledAt)
	switch {
	case m.InstalledAt == nil && need < 0:
		return nil
	case m.InstalledAt == nil:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no installed_at: a feature is needed only by a manifest that uses it", plugin.Shown(plugin.FeatureInstalledAt))}
	case need < 0:
		return &ManifestError{Path: "/installed_at", Why: fmt.Sprintf("installed_at is held and needs does not name %s, so an engine that does not know the field would not refuse the plugin", plugin.Shown(plugin.FeatureInstalledAt))}
	case len(m.InstalledAt) == 0 || len(m.InstalledAt) > maxInstalledAt:
		return &ManifestError{Path: "/installed_at", Why: fmt.Sprintf("installed_at holds %d paths, and it holds 1 to %d", len(m.InstalledAt), maxInstalledAt)}
	}
	for i, p := range m.InstalledAt {
		if why := installedAtWhy(p); why != "" {
			return &ManifestError{Path: fmt.Sprintf("/installed_at/%d", i), Why: why}
		}
		if j := slices.Index(m.InstalledAt, p); j < i {
			return &ManifestError{Path: fmt.Sprintf("/installed_at/%d", i), Why: fmt.Sprintf("the path %s is also installed_at %d's, and a path is given once", plugin.Shown(p), j)}
		}
	}
	return nil
}

// installedAtWhy is why p is no path of installed_at, "" where it is one.
func installedAtWhy(p string) string {
	if len(p) > maxInstalledAtPath {
		return fmt.Sprintf("the path is %d bytes, and it is at most %d", len(p), maxInstalledAtPath)
	}
	holes, err := plugin.Holes(p, plugin.HoleVersion)
	switch {
	case err != nil:
		return err.Error()
	case len(holes) != 1:
		return fmt.Sprintf("%s holds {version} %d times, and a path holds it once", plugin.Shown(p), len(holes))
	case !installedAtPath.MatchString(p):
		return fmt.Sprintf("%s is not a path relative to the project's folder: slash-separated, no leading slash, no drive, no backslash, no step that is . or .., and only letters, digits, ., _, @, +, - and / beside {version}", plugin.Shown(p))
	}
	return ""
}
