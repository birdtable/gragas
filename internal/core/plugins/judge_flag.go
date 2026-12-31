package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// judgeFlag holds a member whose one value is true and its feature to each
// other: says is the member, nil where the manifest leaves it out, at is where
// it stands, as config.at_repository, and unfit says what to leave out.
func judgeFlag(m plugin.Tool, feature string, says *bool, at, unfit string) error {
	need := slices.Index(m.Needs, feature)
	word := plugin.Shown(feature)
	in, member, _ := strings.Cut(at, ".")
	path := "/" + in + "/" + member
	switch {
	case says == nil && need < 0:
		return nil
	case says == nil:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no %s: a feature is needed only by a manifest that uses it", word, at)}
	case !*says:
		return &ManifestError{Path: path, Why: member + " takes only true; " + unfit + " leaves the member out"}
	case need < 0:
		return &ManifestError{Path: path, Why: fmt.Sprintf("%s holds %s and needs does not name %s", in, member, word)}
	}
	return nil
}
