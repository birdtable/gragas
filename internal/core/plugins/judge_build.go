package plugins

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// JudgeBuild holds a plugin's build answer to its manifest: each file's path,
// below the tool's folder, or below its own folder for a package's file, is one
// named says build.names matches, and each package
// it requires is one build.requires lists, in a package's form, since the name
// ends up in an install line. The paths' own form and that none is answered
// twice are the codec's. The refusal is an *plugin.AnswerError, answered before
// anything is written.
func JudgeBuild(m plugin.Tool, r plugin.BuildResponse, named func(path string) bool) error {
	if m.Build == nil {
		return &plugin.AnswerError{Why: "the manifest names no build, so there is no file to write"}
	}
	for i, f := range r.Files {
		if m.Build.Own != nil && model.SameName(f.Path, *m.Build.Own) {
			return &plugin.AnswerError{Path: fmt.Sprintf("/files/%d/path", i), Why: "is the name of build.own, the project's own file, which is never written"}
		}
		// a package's file lies below its folder, and is named there
		below := f.Path
		if rest, ok := strings.CutPrefix(f.Path, f.Folder+"/"); ok && f.Folder != "" {
			below = rest
		}
		if !named(below) {
			return &plugin.AnswerError{Path: fmt.Sprintf("/files/%d/path", i), Why: "matches no pattern of the manifest's build.names"}
		}
	}
	for i, q := range r.Requires {
		listed := func(p plugin.RequiredPackage) bool { return p.Name == q.Name }
		if !IsPackageName(q.Name) || !slices.ContainsFunc(m.Build.Requires, listed) {
			return &plugin.AnswerError{Path: fmt.Sprintf("/requires/%d/name", i), Why: "is no package the manifest's build.requires lists"}
		}
	}
	for i, l := range r.Lines {
		if err := judgeLine(m, r.Files, l); err != nil {
			err.Path = fmt.Sprintf("/lines/%d%s", i, err.Path)
			return err
		}
	}
	return nil
}

// lineTarget is the characters a target may hold besides its hole: none closes
// the quote a line in the form module stands the target in.
var lineTarget = regexp.MustCompile(`^[A-Za-z0-9@._/:+-]+$`)

// judgeLine holds one line a build answers for a person to paste, into a config
// that may be a program: its target is a file of the role built in the same
// answer, or {build}/ and a path below the located npm package; in the form
// module it is the second alone and the line names no key. The member's path is below the line's own.
func judgeLine(m plugin.Tool, files []plugin.BuiltFile, l plugin.AddLine) *plugin.AnswerError {
	if l.Form == plugin.LineFormModule && l.At != "" {
		return &plugin.AnswerError{Path: "/at", Why: "a line in the form module names no key of the config, so at is empty"}
	}
	refuse := func(why string) *plugin.AnswerError { return &plugin.AnswerError{Path: "/target", Why: why} }
	below, ofBuild := strings.CutPrefix(l.Target, "{"+plugin.HoleBuild+"}/")
	if !lineTarget.MatchString(below) {
		return refuse("holds a character a line's target may not, or a hole that is not the first step {" + plugin.HoleBuild + "}")
	}
	if !ofBuild {
		if l.Form == plugin.LineFormModule {
			return refuse("in the form module does not start with {" + plugin.HoleBuild + "}/, and a bare name is imported as an npm package")
		}
		built := func(f plugin.BuiltFile) bool { return f.Role == plugin.RoleBuilt && f.Path == l.Target }
		if !slices.ContainsFunc(files, built) {
			return refuse("is no file of the role built in this answer, and does not start with {" + plugin.HoleBuild + "}/")
		}
		return nil
	}
	if m.Locate == nil || m.Locate.Npm == nil {
		return refuse("names {" + plugin.HoleBuild + "}, and the manifest's locate names no npm package")
	}
	if slices.ContainsFunc(strings.Split(below, "/"), func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return refuse("holds a step below {" + plugin.HoleBuild + "} that is empty, . or ..")
	}
	return nil
}
