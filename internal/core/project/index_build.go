package project

// What a cold explain index is built from: the rules of the book and the
// package manifests of the repository, each by its digest.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Manifests lists the package manifests of l's repository, name being a
// manifest's path relative to its package's folder, with the digest of each:
// what a kept index is held to on a warm read. It lists the whole repository
// once, so it is the cold path's alone. A nested project's manifests are not
// the outer project's.
func Manifests(tree port.Tree, names port.FileNames, l Loaded, name string) ([]ManifestDigest, error) {
	if name == "" {
		return nil, nil
	}
	entries, err := tree.List(l.Root, "", model.Every)
	if err != nil {
		return nil, fmt.Errorf("the repository could not be listed for its manifests: %w", err)
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.Dir {
			paths = append(paths, e.Path)
		}
	}
	nested := NestedOf(tree, names, l, paths)
	var out []ManifestDigest
	for _, e := range entries {
		dir, below := strings.CutSuffix(e.Path, "/"+name)
		if e.Dir || !below && e.Path != name || below && nested.Holds(dir) {
			continue
		}
		data, err := tree.Read(l.Root, e.Path)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", e.Path, err)
		}
		out = append(out, ManifestDigest{Path: e.Path, Digest: digest.Hex(data)})
	}
	return out, nil
}

// IndexOf is the index of book's rules over manifests: for each rule its id,
// aliases, the tool entries that hold it (tool:key), its statement, its status
// as the book holds it and the paths it is scoped to, and the book's resolved
// chain as the preset a warm explain observes against.
func IndexOf(book model.Book, manifests []ManifestDigest, resolved model.Resolved) Index {
	idx := Index{Manifests: manifests, Rows: make([]IndexRow, 0, len(book.Rules)), Preset: presetOf(book, resolved),
		ByHand:  book.Identity.HandWrittenPresets,
		DocsURL: book.Identity.DocsURL, ExplorerURL: book.Identity.ExplorerURL, Implies: ImplicationsOf(book.Vocabulary)}
	for name, other := range book.Others {
		if idx.Others == nil {
			idx.Others = map[string]Site{}
		}
		idx.Others[name] = Site{DocsURL: other.DocsURL, ExplorerURL: other.ExplorerURL}
	}
	for _, r := range book.Rules {
		row := IndexRow{ID: string(r.ID), Statement: r.Statement, Standing: string(r.Status),
			Aliases: []string{}, Entries: []string{}, Scope: []string{}, ScopeParts: []string{}, ScopeKinds: []string{}, ScopeTags: []string{}, Exemptions: []IndexExemption{}, Subjects: []string{}}
		for _, t := range r.Tags {
			if t.Dimension == model.SubjectDimension {
				row.Subjects = append(row.Subjects, t.Tag)
			}
		}
		for _, a := range r.Aliases {
			row.Aliases = append(row.Aliases, string(a))
		}
		for _, b := range r.Bindings {
			row.Entries = append(row.Entries, b.Tool+":"+b.Key)
		}
		if r.Scope != nil {
			row.Scope = append(row.Scope, r.Scope.Paths...)
			row.ScopeParts = append(row.ScopeParts, r.Scope.Parts...)
			row.ScopeKinds = append(row.ScopeKinds, r.Scope.Kinds...)
			row.ScopeTags = append(row.ScopeTags, r.Scope.Tags...)
		}
		for _, e := range r.Exemptions {
			row.Exemptions = append(row.Exemptions, IndexExemption{Paths: slices.Clone(e.Paths), Kinds: slices.Clone(e.Kinds), Tags: slices.Clone(e.Tags)})
		}
		idx.Rows = append(idx.Rows, row)
	}
	return idx
}
