package porttest

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// standinRequired is what the entries of p ask the project to have: the name an
// entry's options give as "needs", for that entry's rules.
func standinRequired(p plugin.BuildPackage) []plugin.Requirement {
	var out []plugin.Requirement
	for _, e := range p.Entries {
		options, ok := e.Options.(canon.Object)
		if !ok {
			continue
		}
		if name, ok := options["needs"].(canon.String); ok && name != "" && len(e.Rules) > 0 {
			out = append(out, plugin.Requirement{Name: string(name), Rules: e.Rules})
		}
	}
	return out
}

// standinAdded is the line the project adds to the file it named as "include",
// for the config of the package at folder.
func standinAdded(folder string, places canon.Object) []plugin.AddLine {
	file, ok := places["include"].(canon.String)
	if !ok || file == "" {
		return nil
	}
	return []plugin.AddLine{{Folder: folder, File: string(file), Form: "string", Target: standinBuiltPath(folder)}}
}

// standinRefused is the error for the files of own that all names, the first
// one met first and the rest by path; one alone is no list.
func standinRefused(all []plugin.Refusal) error {
	slices.SortStableFunc(all[1:], func(x, y plugin.Refusal) int { return strings.Compare(x.Path, y.Path) })
	e := &plugin.CallError{Code: plugin.CodeRefused, Message: all[0].Message, Path: all[0].Path}
	if len(all) > 1 {
		e.Refusals = all
	}
	return e
}
