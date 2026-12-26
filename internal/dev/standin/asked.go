package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// required is what the entries of p ask the project to have: the name an
// entry's options give as "needs", for that entry's rules.
func required(p plugin.BuildPackage) []plugin.Requirement {
	var out []plugin.Requirement
	for _, e := range p.Entries {
		options := get[canon.Object](e.Options)
		if name, ok := options["needs"].(canon.String); ok && name != "" && len(e.Rules) > 0 {
			out = append(out, plugin.Requirement{Name: string(name), Rules: e.Rules})
		}
	}
	return out
}

// added is the line the project adds to the file it named as "include", for
// the config of the package at folder.
func added(folder string, places canon.Object) []plugin.AddLine {
	file, ok := places["include"].(canon.String)
	if !ok || file == "" {
		return nil
	}
	return []plugin.AddLine{{Folder: folder, File: string(file), Form: "string", Target: builtPath(folder)}}
}

// refused is the failure for the files of own at the places of all, the first
// one met first and the rest by path; one alone is no list.
func refused(all []plugin.Refusal) []byte {
	slices.SortStableFunc(all[1:], func(x, y plugin.Refusal) int { return strings.Compare(x.Path, y.Path) })
	e := plugin.Error{Code: plugin.CodeRefused, Message: all[0].Message, Path: &all[0].Path}
	if len(all) > 1 {
		e.Refusals = all
	}
	body, err := wire.Canonical(e.ToCanon())
	if err != nil {
		return failure(plugin.CodeBug, "", "%s", "the error cannot be written")
	}
	return []byte(`{"error":` + string(body) + "}\n")
}

// untold is answer without the list of refusals, for a request whose features
// do not say the engine reads one.
func untold(answer []byte, features []string) []byte {
	if slices.Contains(features, plugin.FeatureRefusalList) {
		return answer
	}
	v, err := canon.Decode(answer)
	if err != nil {
		return answer
	}
	doc := get[canon.Object](v)
	e := get[canon.Object](doc["error"])
	if e["refusals"] == nil {
		return answer
	}
	delete(e, "refusals")
	body, err := wire.Canonical(doc)
	if err != nil {
		return answer
	}
	return append(body, '\n')
}
