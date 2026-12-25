package plugins

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// JudgeBuild holds a plugin's build answer to its manifest: each file's path,
// below the tool's folder, is one named says build.names matches, and each package
// it requires is one build.requires lists, in a package's form, since the name
// ends up in an install line. The paths' own form and that none is answered
// twice are the codec's. The refusal is an *plugin.AnswerError, answered before
// anything is written.
func JudgeBuild(m plugin.Tool, r plugin.BuildResponse, named func(path string) bool) error {
	if m.Build == nil {
		return &plugin.AnswerError{Why: "the manifest names no build, so there is no file to write"}
	}
	for i, f := range r.Files {
		if !named(f.Path) {
			return &plugin.AnswerError{Path: fmt.Sprintf("/files/%d/path", i), Why: "matches no pattern of the manifest's build.names"}
		}
	}
	for i, q := range r.Requires {
		listed := func(p plugin.RequiredPackage) bool { return p.Name == q.Name }
		if !IsPackageName(q.Name) || !slices.ContainsFunc(m.Build.Requires, listed) {
			return &plugin.AnswerError{Path: fmt.Sprintf("/requires/%d/name", i), Why: "is no package the manifest's build.requires lists"}
		}
	}
	return nil
}
