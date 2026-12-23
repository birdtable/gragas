package project

// The parts a project's files show, by the signs of a rulebook: what init
// proposes. --parts decides, and a sign only proposes.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// A SeenPart is a part whose signs some files show.
type SeenPart struct {
	Part string
	// File is the first of the files by name, Dependency the one it was seen by,
	// empty where its path is a sign, and More how many more files show the part.
	File       string
	Dependency string
	More       int
}

// Seen are the parts the files at paths and the dependencies of their manifests
// show, ordered by part: a file that shows a part twice counts once. A pattern
// outside the grammar matches nothing.
func Seen(signs []model.Sign, paths []string, deps []Dependency) []SeenPart {
	shown := showings{}
	// the dependencies first, so a file whose path is a sign is said by its path
	for _, s := range signs {
		shown.byDependency(s, deps)
	}
	for _, s := range signs {
		shown.byPath(s, paths)
	}
	var out []SeenPart
	for part, files := range shown {
		first := ""
		for at := range files {
			if first == "" || at < first {
				first = at
			}
		}
		out = append(out, SeenPart{Part: part, File: first, Dependency: files[first], More: len(files) - 1})
	}
	slices.SortFunc(out, func(a, b SeenPart) int { return strings.Compare(a.Part, b.Part) })
	return out
}

// showings are the files that show each part, each with the dependency it was
// seen by, empty for a path.
type showings map[string]map[string]string

func (sh showings) show(part, at, by string) {
	if sh[part] == nil {
		sh[part] = map[string]string{}
	}
	sh[part][at] = by
}

func (sh showings) byDependency(s model.Sign, deps []Dependency) {
	for _, d := range deps {
		if s.Dependency != "" && d.Name == s.Dependency {
			sh.show(s.Part, d.Manifest, s.Dependency)
		}
	}
}

func (sh showings) byPath(s model.Sign, paths []string) {
	g, err := pathglob.Parse(s.Pattern)
	if s.Pattern == "" || err != nil {
		return
	}
	for _, at := range paths {
		if g.Match(at) {
			sh.show(s.Part, at, "")
		}
	}
}

// Tick is the picker with each part of seen ticked too.
func Tick(cs []model.LayerChoice, seen []SeenPart) []model.LayerChoice {
	out := make([]model.LayerChoice, len(cs))
	for i, l := range cs {
		l.Parts = slices.Clone(l.Parts)
		for j := range l.Parts {
			l.Parts[j].On = l.Parts[j].On || slices.ContainsFunc(seen, func(s SeenPart) bool { return s.Part == l.Parts[j].Slug })
		}
		out[i] = l
	}
	return out
}
