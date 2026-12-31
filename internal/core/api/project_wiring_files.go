package coreapi

// The files that are not there yet, each whole, made of the lines that go into it.

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// newFiles are the files the lines name that are not there yet, in the order the lines first name them, each whole or
// with why gragas makes none. workflow is the text of a CI file, "" where the project cannot take it. A line that is
// offered and that no check reads for is left out.
func newFiles(lines []model.WiringLine, workflow string) []model.WiringFile {
	var names []string
	in := map[string][]model.WiringLine{}
	for _, l := range lines {
		p := l.Place
		if !p.New || p.File == "" || l.Optional && p.How != model.WiringAsHead && p.How != model.WiringAsFirst {
			continue
		}
		if _, seen := in[p.File]; !seen {
			names = append(names, p.File)
		}
		in[p.File] = append(in[p.File], l)
	}
	var out []model.WiringFile
	for _, name := range names {
		if in[name][0].Kind == model.WiringCI {
			out = append(out, newCIFile(name, workflow))
			continue
		}
		out = append(out, newFile(name, in[name]))
	}
	return out
}

// wholeAgain are the whole files of lines that changed after files was made of them. A hook script stays as it was:
// it may be held back for its first line, and no build changes it. A CI file stays too, the one that goes in place of
// a file already there among them, and the weekly one, which no line goes into: each is one shipped text, not made of
// lines. One that files does not hold is not made here.
func wholeAgain(files []model.WiringFile, lines []model.WiringLine) []model.WiringFile {
	var out []model.WiringFile
	for _, f := range newFiles(lines, "") {
		at := slices.IndexFunc(files, func(old model.WiringFile) bool {
			return (old.Executable || isWorkflow(old.File)) && old.File == f.File
		})
		switch {
		case at >= 0:
			out = append(out, files[at])
		case !isWorkflow(f.File):
			out = append(out, f)
		}
	}
	return append(out, slices.DeleteFunc(slices.Clone(files), func(old model.WiringFile) bool {
		return !old.Instead && old.File != upgradeWorkflowFile
	})...)
}

const noForm = "gragas makes no whole file of this form: put its lines in by their places"

// noCI is why a CI file is not given whole.
const noCI = "gragas gives the whole file for GitHub Actions alone, and for a project at its repository's root: " +
	"put the line into a job of yours, after the steps that install the gragas the lock names and fetch the release"

// newCIFile is the CI file name whole, where it is a GitHub workflow and there is a text for it. The install in it has
// to stand before the line, so the file is one shipped text, not made of its lines.
func newCIFile(name, workflow string) model.WiringFile {
	if workflow == "" || !isWorkflow(name) {
		return model.WiringFile{File: name, Unknown: noCI}
	}
	return model.WiringFile{File: name, Text: workflow}
}

// newFile is the file name made of lines, in the one form their places share.
func newFile(name string, lines []model.WiringLine) model.WiringFile {
	all := func(hows ...model.WiringHow) bool {
		return !slices.ContainsFunc(lines, func(l model.WiringLine) bool { return !slices.Contains(hows, l.Place.How) })
	}
	out := model.WiringFile{File: name}
	ok := false
	switch ext := path.Ext(name); {
	case lines[0].Kind == model.WiringHook && all(model.WiringAsHead, model.WiringAsFirst, model.WiringAsLine):
		out.Text, out.Executable, ok = script(lines), lines[0].Place.Executable, true
	case isModule(name) && all(model.WiringAsImport, model.WiringAsExported):
		out.Text, ok = module(lines), true
	case (ext == ".json" || ext == ".jsonc") && all(model.WiringAsValue, model.WiringAsEntry):
		out.Text, ok = document(lines)
	case (ext == ".yml" || ext == ".yaml") && all(model.WiringAsValue, model.WiringAsEntry):
		out.Text, ok = yamlDocument(lines)
	}
	if !ok {
		out.Text, out.Unknown = "", noForm
	}
	return out
}

// isModule says whether the config file name is a program.
func isModule(name string) bool {
	return slices.Contains([]string{".js", ".mjs", ".ts"}, path.Ext(name))
}

// script is a hook script: the line that names its shell, the one that stops it at a failure, then its commands.
func script(lines []model.WiringLine) string {
	var b strings.Builder
	for _, how := range []model.WiringHow{model.WiringAsHead, model.WiringAsFirst, model.WiringAsLine} {
		for _, l := range lines {
			if l.Place.How == how {
				b.WriteString(l.Text + "\n")
			}
		}
	}
	return b.String()
}

// module is a config that is a program: the imports, then the exported list of what they name.
func module(lines []model.WiringLine) string {
	var imports, exported strings.Builder
	for _, l := range lines {
		if l.Place.How == model.WiringAsImport {
			imports.WriteString(l.Text + "\n")
		} else {
			exported.WriteString("  " + l.Text + "\n")
		}
	}
	return imports.String() + "\nexport default [\n" + exported.String() + "];\n"
}

// document is a JSON config that holds each line's text at its pointer: as the value, or as one more entry of the
// list there. false where two lines cannot both stand.
func document(lines []model.WiringLine) (string, bool) {
	root := canon.Object{}
	for _, l := range lines {
		rest, ok := strings.CutPrefix(l.Place.At, "/")
		if !ok || !setAt(root, strings.Split(rest, "/"), l.Text, l.Place.How == model.WiringAsEntry) {
			return "", false
		}
	}
	text, err := canon.Encode(root, canon.Document)
	return string(text), err == nil
}

// yamlDocument is a YAML config that holds each line's text under a key at its top: as the value, or as one more
// entry of the list there. false where two lines cannot both stand, or a line goes deeper than the top.
func yamlDocument(lines []model.WiringLine) (string, bool) {
	root := canon.Object{}
	for _, l := range lines {
		rest, ok := strings.CutPrefix(l.Place.At, "/")
		if !ok || strings.Contains(rest, "/") || !setAt(root, strings.Split(rest, "/"), l.Text, l.Place.How == model.WiringAsEntry) {
			return "", false
		}
	}
	var b strings.Builder
	for _, key := range slices.Sorted(maps.Keys(root)) {
		switch held := root[key].(type) {
		case canon.String:
			b.WriteString(yamlScalar(key) + ": " + yamlScalar(string(held)) + "\n")
		case canon.Array:
			b.WriteString(yamlScalar(key) + ":\n")
			for _, v := range held {
				text, ok := v.(canon.String)
				if !ok {
					return "", false
				}
				b.WriteString("  - " + yamlScalar(string(text)) + "\n")
			}
		}
	}
	return b.String(), true
}

// yamlScalar is text as YAML reads it back: bare where it is a path, or a word of letters that YAML takes for
// nothing else, and quoted otherwise.
func yamlScalar(text string) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	path := strings.Contains(text, "/") && strings.Trim(text, letters+"0123456789_./-") == "" && strings.TrimLeft(text, letters+"_.") != text
	word := text != "" && strings.Trim(text, letters) == "" && !slices.ContainsFunc(
		[]string{"true", "false", "null", "yes", "no", "on", "off", "y", "n"},
		func(other string) bool { return strings.EqualFold(other, text) })
	if path || word {
		return text
	}
	return strconv.Quote(text)
}

// setAt puts text into in at the pointer's steps.
func setAt(in canon.Object, steps []string, text string, entry bool) bool {
	key := strings.ReplaceAll(strings.ReplaceAll(steps[0], "~1", "/"), "~0", "~")
	held, there := in[key]
	switch {
	case len(steps) > 1:
		if !there {
			held = canon.Object{}
			in[key] = held
		}
		next, ok := held.(canon.Object)
		return ok && setAt(next, steps[1:], text, entry)
	case entry:
		list, ok := held.(canon.Array)
		if there && !ok {
			return false
		}
		in[key] = append(list, canon.String(text))
	case there:
		return false
	default:
		in[key] = canon.String(text)
	}
	return true
}
