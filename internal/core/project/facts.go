package project

import (
	"cmp"
	"path"
	"slices"
)

// A Dependency is one dependency the project's manifests name, as the
// dependency reader gave it: the facts a dependency matcher reads.
type Dependency struct {
	Name      string
	Version   string
	Ecosystem string
	// Manifest is the path of the file that names it.
	Manifest string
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
	out.Packages = m.declared(out.Packages, f.Declared, seenTag)
	slices.SortStableFunc(out.Packages, func(x, y PackageTag) int { return cmp.Compare(x.Tag, y.Tag) })
	return out
}

// declared is tags with the tag of each declared name that no matcher gave.
func (m Matchers) declared(tags []PackageTag, names []string, seen map[string]bool) []PackageTag {
	for _, name := range names {
		for _, tag := range m.declares[name] {
			if !seen[tag] {
				seen[tag] = true
				tags = append(tags, PackageTag{Tag: tag, Evidence: name})
			}
		}
	}
	return tags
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

// Rows are the rows of the project's tables (contract.ProjectTables). They are
// made again from the project's files and are never written as truth.
type Rows struct {
	Packages    []PackageRow
	Files       []FileRow
	FileTags    []FileTagRow
	PackageTags []PackageTagRow
	Answers     []AnswerRow
	Globs       []AnswerGlobRow
	GlobFiles   []GlobFileRow
}

// A PackageRow is a row of packages. Its number is the database's, which
// numbers the rows in their order, so no line holds it.
type PackageRow struct {
	ID   int64  `json:"-"`
	Path string `json:"path"`
}

// A FileRow is a row of files.
type FileRow struct {
	Path    string `json:"path"`
	Package int64  `json:"package_id"`
}

// A FileTagRow is a row of file_tags.
type FileTagRow struct {
	Path     string `json:"path"`
	Tag      string `json:"tag_id"`
	Matcher  int64  `json:"matcher_id"`
	Evidence string `json:"evidence"`
}

// A PackageTagRow is a row of package_tags.
type PackageTagRow struct {
	Package  int64  `json:"package_id"`
	Tag      string `json:"tag_id"`
	Matcher  int64  `json:"matcher_id,omitempty"` // none for a declaration no matcher gave
	Evidence string `json:"evidence"`
}

// InFolders is rows with, for each package, the tags the path matchers give
// its folder, which is what check matches an exemption's globs against: the
// folder from the repository's root, folder being the project's, and the root
// itself empty. A tag the package already has keeps its row.
func (m Matchers) InFolders(folder string, pkgs []Package, rows Rows) Rows {
	has := map[PackageTagRow]bool{}
	for _, t := range rows.PackageTags {
		has[PackageTagRow{Package: t.Package, Tag: t.Tag}] = true
	}
	for _, pkg := range pkgs {
		dir := path.Join(folder, pkg.Path)
		if dir == "." {
			dir = ""
		}
		for i, r := range m.rows {
			key := PackageTagRow{Package: pkg.ID, Tag: r.Tag}
			if r.Evidence == EvidencePath && !has[key] && m.globs[i].Match(dir) {
				has[key] = true
				rows.PackageTags = append(rows.PackageTags, PackageTagRow{Package: pkg.ID, Tag: r.Tag, Matcher: r.ID, Evidence: path.Join(".", dir)})
			}
		}
	}
	return rows
}

// Rows are the facts of a project of pkgs as rows: each file in its nearest
// package with the tags the path matchers give it, and each package's tags
// from its own files, its own manifests' dependencies and what it declares.
// The paths of f are from the project's root, as the matchers' patterns are.
func (m Matchers) Rows(pkgs []Package, f Facts) Rows {
	var out Rows
	for _, t := range m.Tag(Facts{Paths: f.Paths}).Files {
		out.FileTags = append(out.FileTags, FileTagRow(t))
	}
	// Each file and manifest finds its package once, however many packages
	// there are.
	ids := packageIDs(pkgs)
	paths, deps := map[int64][]string{}, map[int64][]Dependency{}
	for _, p := range f.Paths {
		id := packageOf(ids, p)
		out.Files = append(out.Files, FileRow{Path: p, Package: id})
		paths[id] = append(paths[id], p)
	}
	for _, d := range f.Dependencies {
		id := packageOf(ids, d.Manifest)
		deps[id] = append(deps[id], d)
	}
	for _, pkg := range pkgs {
		out.Packages = append(out.Packages, PackageRow{ID: pkg.ID, Path: pkg.Path})
		own := Facts{Declared: pkg.Tags, Paths: paths[pkg.ID], Dependencies: deps[pkg.ID]}
		for _, t := range m.Tag(own).Packages {
			out.PackageTags = append(out.PackageTags, PackageTagRow{Package: pkg.ID, Tag: t.Tag, Matcher: t.Matcher, Evidence: t.Evidence})
		}
	}
	return out
}
