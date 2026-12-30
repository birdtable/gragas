package project

// The tags a project's files show, by the signs of a rulebook: what init
// proposes and check compares with the pin. The pin decides, and a sign only
// proposes.

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// A SeenTag is a tag whose signs some files show.
type SeenTag struct {
	// Dimension and Tag are the tag as a project declares it, dimension:name.
	Dimension string
	Tag       string
	// File is the first of the files by name, Dependency the one it was seen by,
	// empty where its path is a sign, and More how many more files show the tag.
	File       string
	Dependency string
	More       int
}

// SignsIn are the signs of the tags of one dimension.
func SignsIn(signs []model.Sign, dimension string) []model.Sign {
	return slices.DeleteFunc(slices.Clone(signs), func(s model.Sign) bool { return s.Dimension != dimension })
}

// Seen are the tags the files at paths and the dependencies of their manifests
// show, ordered by dimension and tag: a file that shows a tag twice counts once.
// A pattern outside the grammar matches nothing. folder is the pin's: the
// project is that folder, so a file outside it shows nothing, by its path, by
// its bare name or by what it depends on. A file is said by its path as it is
// given.
func Seen(signs []model.Sign, folder string, paths []string, deps []Dependency) []SeenTag {
	if folder != "" && folder != "." {
		outside := func(p string) bool { return !strings.HasPrefix(p, folder+"/") }
		paths = slices.DeleteFunc(slices.Clone(paths), outside)
		deps = slices.DeleteFunc(slices.Clone(deps), func(d Dependency) bool { return outside(d.Manifest) })
	}
	shown := showings{}
	// the dependencies first, so a file whose path is a sign is said by its path
	for _, s := range signs {
		shown.byDependency(s, deps)
	}
	for _, s := range signs {
		shown.byPath(s, folder, paths)
	}
	var out []SeenTag
	for tag, files := range shown {
		first := ""
		for at := range files {
			if first == "" || at < first {
				first = at
			}
		}
		out = append(out, SeenTag{Dimension: tag.dimension, Tag: tag.name, File: first, Dependency: files[first], More: len(files) - 1})
	}
	slices.SortFunc(out, func(a, b SeenTag) int {
		return cmp.Or(strings.Compare(a.Dimension, b.Dimension), strings.Compare(a.Tag, b.Tag))
	})
	return out
}

// shownTag names a tag: two dimensions can each hold one name.
type shownTag struct{ dimension, name string }

// showings are the files that show each tag, each with the dependency it was
// seen by, empty for a path.
type showings map[shownTag]map[string]string

func (sh showings) show(s model.Sign, at, by string) {
	tag := shownTag{s.Dimension, s.Tag}
	if sh[tag] == nil {
		sh[tag] = map[string]string{}
	}
	sh[tag][at] = by
}

func (sh showings) byDependency(s model.Sign, deps []Dependency) {
	for _, d := range deps {
		if s.Dependency != "" && d.Name == s.Dependency {
			sh.show(s, d.Manifest, s.Dependency)
		}
	}
}

func (sh showings) byPath(s model.Sign, folder string, paths []string) {
	g, err := pathglob.Parse(s.Pattern)
	if s.Pattern == "" || err != nil {
		return
	}
	for _, at := range paths {
		if signFits(g, folder, at) {
			sh.show(s, at, "")
		}
	}
}

// signFits says whether a file at p fits the sign g, for a pin in folder: by
// its path from that folder, or by its bare name.
func signFits(g pathglob.Glob, folder, p string) bool {
	if folder != "" && folder != "." {
		p = strings.TrimPrefix(p, folder+"/")
	}
	return g.Match(p) || g.Match(path.Base(p))
}

// Tick is the picker with each part of seen ticked too.
func Tick(cs []model.LayerChoice, seen []SeenTag) []model.LayerChoice {
	out := make([]model.LayerChoice, len(cs))
	for i, l := range cs {
		l.Parts = slices.Clone(l.Parts)
		for j := range l.Parts {
			l.Parts[j].On = l.Parts[j].On || slices.ContainsFunc(seen, func(s SeenTag) bool {
				return s.Dimension == model.PartDimension && s.Tag == l.Parts[j].Slug
			})
		}
		out[i] = l
	}
	return out
}
