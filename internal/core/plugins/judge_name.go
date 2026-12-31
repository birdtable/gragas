package plugins

import "github.com/birdtable/gragas/internal/model/plugin"

// JudgeName refuses the one tool name that no plugin may take, gragas's own.
// Judge asks it first, and approval asks it before anything is shown. The
// schema's pattern already refuses the name in any other case of letters. The
// error is a *ManifestError.
func JudgeName(m plugin.Tool) error {
	if m.Tool == "gragas" {
		return &ManifestError{Path: "/tool", Why: "gragas is gragas's own name, and no plugin takes it: give the tool another"}
	}
	return nil
}
