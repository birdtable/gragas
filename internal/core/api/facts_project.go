package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// LoadFacts loads the store with the rulebook's files and the project's facts:
// its packages, its files and the tags of each, read from the project's files
// now and written nowhere in the project. The project is the one the pin at
// pinFile holds, found from start. A change of the project changes the
// facts' files alone, so the store's copy is named anew and built once, under
// its lock. The answer is the store, which the caller closes, and the refusal
// rows of the packages that declare no tag of a dimension that refuses that.
func LoadFacts(ctx context.Context, p port.Ports, start, pinFile string, names ProjectNames, book []model.StoreFile) (port.Rulebook, []model.MissingTag, error) {
	l, err := project.Load(ctx, p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, start, pinFile)
	if err != nil {
		return nil, nil, projectNotReady(err)
	}
	matchers, dims, err := readTagging(ctx, p.Store, book)
	if err != nil {
		return nil, nil, err
	}
	all, err := project.Gather(p.Tree, p.Dependencies, l.Root, model.Every, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("facts: %w", err)
	}
	facts := belowFolder(all, l.Folder)
	pkgs, err := project.Packages(p.Tree, l, project.Names(names), facts.Paths)
	if err != nil {
		return nil, nil, fmt.Errorf("facts: %w", err)
	}
	files, err := factFiles(matchers.InFolders(l.Folder, pkgs, matchers.Rows(pkgs, facts)))
	if err != nil {
		return nil, nil, err
	}
	rb, err := p.Store.Load(ctx, slices.Concat(contract.Tables(), contract.ProjectTables(), contract.CopyTables()), contract.TableChecks(), link.StandingDefinitions(), append(slices.Clone(book), files...))
	if err != nil {
		return nil, nil, fmt.Errorf("facts: load: %w", err)
	}
	return rb, project.Undeclared(dims, pkgs), nil
}

// belowFolder is f held to the project's folder, its paths from there.
func belowFolder(f project.Facts, folder string) project.Facts {
	if folder == "" {
		return f
	}
	var out project.Facts
	for _, p := range f.Paths {
		if rel, ok := strings.CutPrefix(p, folder+"/"); ok {
			out.Paths = append(out.Paths, rel)
		}
	}
	for _, d := range f.Dependencies {
		if rel, ok := strings.CutPrefix(d.Manifest, folder+"/"); ok {
			d.Manifest = rel
			out.Dependencies = append(out.Dependencies, d)
		}
	}
	return out
}

// readTagging reads the rulebook's matchers and dimensions out of a load of
// its files alone, so they are the rows the store accepts.
func readTagging(ctx context.Context, s port.Store, book []model.StoreFile) (m project.Matchers, dims []project.Dimension, err error) {
	rb, err := s.Load(ctx, append(contract.Tables(), contract.CopyTables()...), contract.TableChecks(), link.StandingDefinitions(), book)
	if err != nil {
		return m, nil, fmt.Errorf("facts: the rulebook does not load: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	got, err := rb.Select(ctx, "SELECT matcher_id, tag_id, matcher_kind, pattern, name FROM tag_matchers ORDER BY matcher_id")
	if err != nil {
		return m, nil, fmt.Errorf("facts: the tag matchers: %w", err)
	}
	var rows []project.Matcher
	for _, r := range got.Rows {
		rows = append(rows, project.Matcher{ID: cell[int64](r[0]), Tag: cell[string](r[1]),
			Evidence: project.Evidence(cell[string](r[2])), Pattern: cell[string](r[3]), Name: cell[string](r[4])})
	}
	if m, err = project.NewMatchers(rows); err != nil {
		return m, nil, fmt.Errorf("facts: %w", err)
	}
	declares, err := declarable(ctx, rb)
	if err != nil {
		return m, nil, err
	}
	m = m.Declaring(declares)
	got, err = rb.Select(ctx, "SELECT dimension_id, when_missing FROM dimensions ORDER BY dimension_id")
	if err != nil {
		return m, nil, fmt.Errorf("facts: the dimensions: %w", err)
	}
	for _, r := range got.Rows {
		dims = append(dims, project.Dimension{ID: cell[string](r[0]), WhenMissing: cell[string](r[1])})
	}
	return m, dims, nil
}

// declarable is the tag of each part and kind of the rulebook by the name a
// project declares it with: a part's tag is its slug, a kind's "kind." and its
// slug.
func declarable(ctx context.Context, rb port.Rulebook) (map[string]string, error) {
	got, err := rb.Select(ctx, "SELECT dimension_id, tag_id FROM tags WHERE dimension_id IN ('part', 'kind') ORDER BY tag_id")
	if err != nil {
		return nil, fmt.Errorf("facts: the parts and kinds: %w", err)
	}
	out := map[string]string{}
	for _, r := range got.Rows {
		dimension, tag := cell[string](r[0]), cell[string](r[1])
		out[dimension+":"+strings.TrimPrefix(tag, model.KindDimension+".")] = tag
	}
	return out, nil
}

// cell is a store's cell as a T, the zero T for a null.
func cell[T any](c any) T {
	v, ok := c.(T)
	if !ok {
		var none T
		return none
	}
	return v
}

// factFiles is rows as the files of the project's tables, one row a line.
func factFiles(rows project.Rows) ([]model.StoreFile, error) {
	names := contract.ProjectTableFiles()
	var out []model.StoreFile
	add := func(table string, lines []any) error {
		var data []byte
		for _, line := range lines {
			b, err := jsonl.Marshal(line)
			if err != nil {
				return fmt.Errorf("facts: write a row of %s: %w", table, err)
			}
			data = append(data, b...)
		}
		out = append(out, model.StoreFile{Name: names[table], Data: data})
		return nil
	}
	err := errors.Join(
		add("packages", anyRows(rows.Packages)),
		add("files", anyRows(rows.Files)),
		add("file_tags", anyRows(rows.FileTags)),
		add("package_tags", anyRows(rows.PackageTags)),
	)
	return out, err
}

func anyRows[T any](rows []T) []any {
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out
}
