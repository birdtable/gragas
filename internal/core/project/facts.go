package project

import (
	"cmp"
	"slices"
)

// A Dependency is one dependency the project's manifests name, as the
// dependency reader gave it: the facts a dependency matcher reads.
type Dependency struct {
	Name      string
	Version   string
	Ecosystem string
}

// Facts are what a project shows, read once: the paths of its files, slash
// separated and relative to the project (Walk), its dependencies, and the names
// it declares of itself. Matchers tag them.
type Facts struct {
	Paths        []string
	Dependencies []Dependency
	Declared     []string
}

// A FileTag is one row of file_tags: a file, the tag it has, and the matcher
// that gave it with the evidence the matcher read, the path itself.
type FileTag struct {
	Path     string
	Tag      string
	Matcher  int64
	Evidence string
}

// A PackageTag is one row of package_tags for a tag the whole project has: the
// matcher that gave it and the evidence it read (the first path that is there,
// the dependency with its version, the declared name).
type PackageTag struct {
	Tag      string
	Matcher  int64
	Evidence string
}

// Tagged are the rows the facts give: Files for the path matchers, Packages
// for the others.
type Tagged struct {
	Files    []FileTag
	Packages []PackageTag
}

// Tag gives the facts their tags. A file has a tag once, by the first matcher
// (in the order of its rows) that matches its path, and a project has a tag
// once for each of the other three kinds' first matcher. Files come in the order
// of Facts.Paths, packages by tag.
func (m Matchers) Tag(f Facts) Tagged {
	var out Tagged
	type key struct{ path, tag string }
	seenFile := map[key]bool{}
	for i, r := range m.rows {
		if r.Evidence != EvidencePath {
			continue
		}
		g := m.globs[i]
		for _, p := range f.Paths {
			if k := (key{p, r.Tag}); !seenFile[k] && g.Match(p) {
				seenFile[k] = true
				out.Files = append(out.Files, FileTag{Path: p, Tag: r.Tag, Matcher: r.ID, Evidence: p})
			}
		}
	}
	order := map[string]int{}
	for i, p := range f.Paths {
		order[p] = i
	}
	slices.SortStableFunc(out.Files, func(x, y FileTag) int {
		if x.Path != y.Path {
			return cmp.Compare(order[x.Path], order[y.Path])
		}
		return cmp.Compare(x.Tag, y.Tag)
	})
	seenTag := map[string]bool{}
	for i, r := range m.rows {
		if r.Evidence == EvidencePath || seenTag[r.Tag] {
			continue
		}
		if ev, ok := m.evidence(i, f); ok {
			seenTag[r.Tag] = true
			out.Packages = append(out.Packages, PackageTag{Tag: r.Tag, Matcher: r.ID, Evidence: ev})
		}
	}
	slices.SortStableFunc(out.Packages, func(x, y PackageTag) int { return cmp.Compare(x.Tag, y.Tag) })
	return out
}

// evidence is what the matcher at row i reads in the facts, and whether it is
// there: a file present's first matching path, a dependency's name with its
// version, a declared name.
func (m Matchers) evidence(i int, f Facts) (string, bool) {
	r := m.rows[i]
	switch r.Evidence {
	case EvidencePath:
		// A path matcher gives a file its tag, in Tag; it has no evidence for a package.
	case EvidenceFilePresent:
		for _, p := range f.Paths {
			if m.globs[i].Match(p) {
				return p, true
			}
		}
	case EvidenceDependency:
		for _, d := range f.Dependencies {
			if d.Name == r.Name {
				return d.Name + " " + d.Version, true
			}
		}
	case EvidenceDeclared:
		for _, n := range f.Declared {
			if n == r.Name {
				return n, true
			}
		}
	}
	return "", false
}
