package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// LoadFacts loads the store with the rulebook's files and the project's facts:
// its packages, its files and the tags of each, read from the project's files
// now and written nowhere in the project. The files are those HEAD holds and
// those of named, so one written and not yet committed is in the facts when it
// is named; each is read as it is on disk, and a named one with no file there
// is refused. The project is found from start by its pin. A change of the
// project changes the facts' files alone, so the store's copy is named anew
// and built once, under its lock. The answer is the store, which the caller
// closes, and a row for each package that declares no tag of a dimension that
// refuses or warns of that.
func LoadFacts(ctx context.Context, p port.Ports, start string, names ProjectNames, book []model.StoreFile, named []string) (port.Rulebook, []model.MissingTag, error) {
	f, err := loadFacts(ctx, p, factsFrom{start: start}, names, book, namedFiles{here: named})
	return f.rb, f.missing, err
}

// loadedFacts is the store with a project's facts in it, the path of the
// project's pin, its packages and the rows of those that declare no tag asked
// for.
type loadedFacts struct {
	rb      port.Rulebook
	pinPath string
	pkgs    []project.Package
	missing []model.MissingTag
	// release is the version of the pin the facts' project was read by, whose
	// copy was held to the lock; "" for a pin that names a folder.
	release string
}

// factsFrom is where the facts are read from, for the command of ask: a refusal
// is masked by its names list, and the project's release is read as it reads it.
type factsFrom struct {
	ask   ProjectAsk
	start string
	// added are skips the pin is about to take, judged with its own
	added []model.Skip
	// skips are the pin's own skips as the run leaves them, nil for as they are
	skips []model.Skip
}

// namedFiles are the files a run names, paths from the project's folder: those
// on disk, and those with no file yet, which are in the facts by their paths
// alone.
type namedFiles struct{ here, absent []string }

func loadFacts(ctx context.Context, p port.Ports, from factsFrom, names ProjectNames, book []model.StoreFile, named namedFiles) (loadedFacts, error) {
	l, err := loadLocked(ctx, p, from.ask.readers(p), from.ask.NamesFile, from.start, projectPinPath)
	if err != nil {
		return loadedFacts{}, projectNotReady(err)
	}
	if from.skips != nil {
		l.Pin.Skips = from.skips
	}
	l.Pin.Skips = slices.Concat(l.Pin.Skips, from.added)
	matchers, dims, rules, patterns, vocabulary, err := readTagging(ctx, p.Store, book)
	if err != nil {
		return loadedFacts{}, err
	}
	// A tag the rulebook lacks would put rules out of scope with no word.
	if err := pinTagRefusal(model.Book{Vocabulary: vocabulary}, l); err != nil {
		return loadedFacts{}, err
	}
	paths, err := factPaths(ctx, p.History, l, named.here)
	if err != nil {
		return loadedFacts{}, fmt.Errorf("facts: %w", err)
	}
	all, err := project.Gather(p.Dependencies, l.Root, l.Folder, paths, nil)
	if err != nil {
		return loadedFacts{}, fmt.Errorf("facts: %w", err)
	}
	facts := belowFolder(all, l.Folder)
	pkgs, err := projectPackages(p, from.ask.NamesFile, l, project.Names(names), facts.Paths)
	if err != nil {
		// In check's words, which reads the same manifests.
		return loadedFacts{}, projectNotReady(err)
	}
	rows := matchers.Rows(pkgs, facts)
	// a path with no file tags that path and nothing else: it is no file that
	// is present in its package
	more := matchers.Rows(pkgs, project.Facts{Paths: named.absent})
	rows.Files, rows.FileTags = append(rows.Files, more.Files...), append(rows.FileTags, more.FileTags...)
	answered := project.Answered(rules, l.Folder, pkgs, skippedScope(l, rules, dateOf(from.ask.Today), project.ImplicationsOf(vocabulary)), matchers.InFolders(l.Folder, pkgs, rows), folderGlob)
	files, err := factFiles(project.PatternFiles(patterns, l.Folder, answered, folderGlob))
	if err != nil {
		return loadedFacts{}, err
	}
	rb, err := p.Store.Load(ctx, slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), contract.TableChecks(), link.Definitions(), append(slices.Clone(book), files...))
	if err != nil {
		return loadedFacts{}, fmt.Errorf("facts: load: %w", err)
	}
	return loadedFacts{rb: rb, pinPath: l.PinPath, pkgs: pkgs, missing: project.Undeclared(dims, pkgs), release: l.Pin.Version}, nil
}

// factPaths are the paths of the facts, from the project's root, in order and
// once each: the files HEAD holds that are on disk, and the named ones. A
// history with no commit holds none.
func factPaths(ctx context.Context, h port.History, l project.Loaded, named []string) ([]string, error) {
	head, err := h.Files(ctx, l.Root, "HEAD")
	if err != nil && !errors.Is(err, port.ErrNoRev) {
		return nil, fmt.Errorf("the files of HEAD: %w", err)
	}
	paths := make([]string, 0, len(head)+len(named))
	for _, n := range named {
		if !fs.ValidPath(n) || n == "." {
			return nil, fmt.Errorf("%q is no file's path from the project's folder", n)
		}
		paths = append(paths, path.Join(l.Folder, n))
	}
	for _, e := range head {
		paths = append(paths, e.Path)
	}
	objects, err := h.WorkObjects(ctx, l.Root, paths)
	if err != nil {
		return nil, fmt.Errorf("the files on disk: %w", err)
	}
	for i, n := range named {
		if objects[i] == "" {
			return nil, fmt.Errorf("%s: no such file on disk", n)
		}
	}
	onDisk := paths[:0]
	for i, p := range paths {
		if objects[i] != "" {
			onDisk = append(onDisk, p)
		}
	}
	slices.Sort(onDisk)
	return slices.Compact(onDisk), nil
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

// readTagging reads the rulebook's matchers, dimensions and rules, with the
// patterns of the rules' own files, out of a load of its files alone, so they
// are the rows the store accepts.
func readTagging(ctx context.Context, s port.Store, book []model.StoreFile) (m project.Matchers, dims []project.Dimension, rules []model.Rule, patterns []string, vocabulary model.Vocabulary, err error) {
	rb, err := s.Load(ctx, slices.Concat(contract.Tables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), contract.TableChecks(), link.StandingDefinitions(), book)
	if err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: the rulebook does not load: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	got, err := rb.Select(ctx, "SELECT matcher_id, tag_id, matcher_kind, pattern, name FROM tag_matchers ORDER BY matcher_id")
	if err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: the tag matchers: %w", err)
	}
	var rows []project.Matcher
	for _, r := range got.Rows {
		rows = append(rows, project.Matcher{ID: cell[int64](r[0]), Tag: cell[string](r[1]),
			Evidence: project.Evidence(cell[string](r[2])), Pattern: cell[string](r[3]), Name: cell[string](r[4])})
	}
	if m, err = project.NewMatchers(rows); err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: %w", err)
	}
	declares, err := declarable(ctx, rb)
	if err != nil {
		return m, nil, nil, nil, vocabulary, err
	}
	m = m.Declaring(declares)
	got, err = rb.Select(ctx, "SELECT dimension_id, when_missing FROM dimensions ORDER BY dimension_id")
	if err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: the dimensions: %w", err)
	}
	for _, r := range got.Rows {
		dims = append(dims, project.Dimension{ID: cell[string](r[0]), WhenMissing: cell[string](r[1])})
	}
	if rules, err = format.ScopedRules(ctx, rb); err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: the rules: %w", err)
	}
	if vocabulary, err = format.Implied(ctx, rb); err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: what a tag implies: %w", err)
	}
	got, err = rb.Select(ctx, "SELECT DISTINCT unnest(files) AS pattern FROM rules ORDER BY pattern")
	if err != nil {
		return m, nil, nil, nil, vocabulary, fmt.Errorf("facts: the files of the rules: %w", err)
	}
	for _, r := range got.Rows {
		patterns = append(patterns, cell[string](r[0]))
	}
	return m, dims, rules, patterns, vocabulary, nil
}

// declarable is the tag of each value of the rulebook by the name a project
// declares it with (model.TagName).
func declarable(ctx context.Context, rb port.Rulebook) (map[string]string, error) {
	got, err := rb.Select(ctx, "SELECT dimension_id, tag_id FROM tags ORDER BY tag_id")
	if err != nil {
		return nil, fmt.Errorf("facts: the tags: %w", err)
	}
	out := map[string]string{}
	for _, r := range got.Rows {
		dimension, tag := cell[string](r[0]), cell[string](r[1])
		out[model.TagName(dimension, tag)] = tag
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
		add("rule_answers", anyRows(rows.Answers)),
		add("rule_globs", anyRows(rows.Globs)),
		add("glob_files", anyRows(rows.GlobFiles)),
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

// skippedScope is the scope of a package's tags under the pin's lines of skip.
// The tables hold no aliases, so a line is matched by its rule's id.
func skippedScope(l project.Loaded, rules []model.Rule, day string, imp project.Implications) func([]string) project.Scope {
	skips := project.SkipsByRuleID(l.Pin.Skips, rules)
	return func(tags []string) project.Scope {
		return project.ScopeFrom(tags).Implying(imp).Under(l.Folder, l.Pin.Take, skips, day)
	}
}
