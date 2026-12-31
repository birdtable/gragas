package plugins

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// JudgeBuild holds a plugin's build answer to its manifest and to the packages
// asked for: each file's path, below the tool's folder, or below its own folder
// for a package's file, is one named says build.names matches, and each package
// it requires is one build.requires lists, in a package's form, since the name
// ends up in an install line. A line is held as judgeLine says, home being the
// folder of the tool's placed files. The paths' own form and that none is
// answered twice are the codec's. The refusal is an *plugin.AnswerError,
// answered before anything is written.
func JudgeBuild(m plugin.Tool, home string, asked []plugin.BuildPackage, r plugin.BuildResponse, named func(path string) bool) error {
	if m.Build == nil {
		return &plugin.AnswerError{Why: "the manifest names no build, so there is no file to write"}
	}
	if err := judgeOneShown(m, r.Files); err != nil {
		return err
	}
	for i, f := range r.Files {
		if m.Build.Own != nil && model.SameName(f.Path, *m.Build.Own) {
			return &plugin.AnswerError{Path: fmt.Sprintf("/files/%d/path", i), Why: "is the name of build.own, the project's own file, which is never written"}
		}
		below, refused := belowFolder(asked, f)
		if refused != nil {
			refused.Path = fmt.Sprintf("/files/%d%s", i, refused.Path)
			return refused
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
		if err := judgeLine(m, home, asked, r.Files, l); err != nil {
			err.Path = fmt.Sprintf("/lines/%d%s", i, err.Path)
			return err
		}
	}
	return nil
}

// judgeOneShown holds a plugin that gives wiring.run_line_shown to one file of
// the role shown in each folder, since the line runs one and check prints it for
// each.
func judgeOneShown(m plugin.Tool, files []plugin.BuiltFile) error {
	if m.Wiring == nil || m.Wiring.RunLineShown == nil {
		return nil
	}
	shown := map[string]bool{}
	for i, f := range files {
		if f.Role != plugin.RoleShown {
			continue
		}
		if shown[f.Folder] {
			return &plugin.AnswerError{Path: fmt.Sprintf("/files/%d/role", i), Why: "is a second shown file in its folder, and the manifest's wiring.run_line_shown runs one"}
		}
		shown[f.Folder] = true
	}
	return nil
}

const noPackage = "is the folder of no package the build was asked for"

// belowFolder is the path of f below the folder its file lies in: a package's
// file lies below its folder, and is named there.
func belowFolder(asked []plugin.BuildPackage, f plugin.BuiltFile) (string, *plugin.AnswerError) {
	if f.Folder == "" {
		return f.Path, nil
	}
	if !askedFor(asked, f.Folder) {
		return "", &plugin.AnswerError{Path: "/folder", Why: noPackage}
	}
	below, ok := strings.CutPrefix(f.Path, f.Folder+"/")
	if !ok {
		return "", &plugin.AnswerError{Path: "/path", Why: "does not lie below the folder the file names"}
	}
	return below, nil
}

// askedFor says whether folder is the folder of a package of asked.
func askedFor(asked []plugin.BuildPackage, folder string) bool {
	return slices.ContainsFunc(asked, func(p plugin.BuildPackage) bool { return p.Folder == folder })
}

// lineTarget is the characters a target may hold besides its hole: none closes
// the quote a line in the form module stands the target in.
var lineTarget = regexp.MustCompile(`^[A-Za-z0-9@._/:+-]+$`)

// judgeLine holds one line a build answers for a person to paste, into a config
// that may be a program. Its file is named from the project's folder, below the
// line's own folder, a package of the call. Its target is {build}/ and a path
// below the located npm package, or a path read from the file's folder that
// comes out at a file of the role built in this answer. A line in the form
// module names no key, and its path starts with ./ or ../, since a bare name is
// an npm package.
func judgeLine(m plugin.Tool, home string, asked []plugin.BuildPackage, files []plugin.BuiltFile, l plugin.AddLine) *plugin.AnswerError {
	if l.Form == plugin.LineFormModule && l.At != "" {
		return &plugin.AnswerError{Path: "/at", Why: "a line in the form module names no key of the config, so at is empty"}
	}
	if l.Folder != "" {
		if !askedFor(asked, l.Folder) {
			return &plugin.AnswerError{Path: "/folder", Why: noPackage}
		}
		if !strings.HasPrefix(l.File, l.Folder+"/") {
			return &plugin.AnswerError{Path: "/file", Why: "does not lie below the folder the line names"}
		}
	}
	refuse := func(why string) *plugin.AnswerError { return &plugin.AnswerError{Path: "/target", Why: why} }
	below, ofBuild := strings.CutPrefix(l.Target, "{"+plugin.HoleBuild+"}/")
	if !lineTarget.MatchString(below) {
		return refuse("holds a character a line's target may not, or a hole that is not the first step {" + plugin.HoleBuild + "}")
	}
	if ofBuild {
		return judgeOfBuild(m, below, refuse)
	}
	if l.Form == plugin.LineFormModule && !strings.HasPrefix(below, "./") && !strings.HasPrefix(below, "../") {
		return refuse("in the form module starts with neither ./ nor ../, and a bare name is imported as an npm package")
	}
	if !namesBuilt(home, files, l) {
		return refuse("is no path from the folder of the line's file to a file of the role built in this answer, and does not start with {" + plugin.HoleBuild + "}/")
	}
	return nil
}

// judgeOfBuild holds below, the path of a target under {build}.
func judgeOfBuild(m plugin.Tool, below string, refuse func(string) *plugin.AnswerError) *plugin.AnswerError {
	if m.Locate == nil || m.Locate.Npm == nil {
		return refuse("names {" + plugin.HoleBuild + "}, and the manifest's locate names no npm package")
	}
	if slices.ContainsFunc(strings.Split(below, "/"), noStep) {
		return refuse("holds a step below {" + plugin.HoleBuild + "} that is empty, . or ..")
	}
	return nil
}

// noStep says whether s is no step of a path that goes down.
func noStep(s string) bool { return s == "" || s == "." || s == ".." }

// namesBuilt says whether l's target, read from the folder of its file, is
// where a built file of this answer is written, below home, the
// folder of the tool's placed files, or in the form list
// the folder of one inside the tool's. The target steps up first, no further
// than its file lies deep, and then only down, so it passes through no folder
// on the way that it does not end in.
func namesBuilt(home string, files []plugin.BuiltFile, l plugin.AddLine) bool {
	from := path.Dir(l.File)
	rest, here := strings.CutPrefix(l.Target, "./")
	steps := strings.Split(rest, "/")
	for !here && len(steps) > 0 && steps[0] == ".." {
		if from == "." {
			return false
		}
		from, steps = path.Dir(from), steps[1:]
	}
	if slices.ContainsFunc(steps, noStep) {
		return false
	}
	at := path.Join(from, path.Join(steps...))
	return slices.ContainsFunc(files, func(f plugin.BuiltFile) bool {
		if f.Role != plugin.RoleBuilt {
			return false
		}
		built := path.Join(home, f.Path)
		if built == at {
			return true
		}
		dir := path.Dir(built)
		return l.Form == plugin.LineFormList && dir == at && (dir == home || strings.HasPrefix(dir, home+"/"))
	})
}
