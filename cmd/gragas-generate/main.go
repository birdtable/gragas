// Command gragas-generate writes the models of the contract from its
// schemas: Go types, TypeScript types, zod schemas, the field reference, the
// explorer's field list, the engine's SQL for the explorer's tests and the types
// of the explorer page's rows. It is its
// own program, apart from gragas-dev, so
// the program that judges a change links no generator.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/dev/generate"
	"github.com/birdtable/gragas/internal/dev/generate/pluginwire"
	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/exit"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"

	"github.com/birdtable/go-files/confine"
	whole "github.com/birdtable/go-files/write"
)

const usage = `usage: gragas-generate [--check] [-C dir]

  Writes the Go types, the TypeScript types, the zod schemas, the field
  reference and the explorer's field list from the contract schemas, and the
  explorer's module of the engine's tables, views and saved queries, and of
  the page's rows.json. With
  --check, writes nothing and fails on a generated file that differs, is
  missing or is left over.
`

func main() {
	// Ctrl+C and SIGTERM are the kit's: its Main cancels the context the run is
	// given, on every system. Only the store that describes the page queries
	// takes it.
	os.Exit(term.Main(context.Background(), "gragas-generate", os.Stderr, func(ctx context.Context, args []string) int {
		return run(ctx, args, os.Stdout, os.Stderr)
	}))
}

// run is the program with its streams, so a test drives it without a process.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runGenerate(ctx, args, stdout, stderr)
}

// replaceIn writes data to path in root whole, through go-files/write's FileIn:
// a file beside it, then a rename, so an interrupted run leaves the old file
// or the new one. Every step walks from root again, so a path that leaves
// root, or a link or folder that leads out of it at any moment, is refused
// and nothing is written outside it: a check
// made once before the write would not hold that. The file keeps the mode of the one it replaces, or is 0644.
// What it writes is made again from its sources, so neither the file nor the
// folder is flushed (whole.NoSync).
func replaceIn(root *os.Root, path string, data []byte) error {
	if err := whole.FileIn(root, path, data, whole.KeepMode(), whole.Mode(0o644), whole.NoSync()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

const (
	exitDone   = exit.Done
	exitFailed = exit.Failed
	exitUsage  = exit.Usage
)

// errGenerate is --check finding a generated file that is not what the
// schemas make.
var errGenerate = errors.New("stale; run task gen")

// runGenerate is the generate command with its flags.
func runGenerate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("generate", flag.ContinueOnError)
	fl.SetOutput(stderr)
	check := fl.Bool("check", false, "write nothing; fail when a generated file is not what the schemas make")
	dir := fl.String("C", ".", "the repository holding the contract schemas")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	if err := generateCommand(ctx, *dir, *check, &say.Speaker{W: stdout}); err != nil {
		talk.Text("gragas-generate: " + err.Error() + "\n")
		return exitFailed
	}
	return exitDone
}

// generatedOwned says whether the generator owns the name of path: a generated file in
// the contract model package, or a generated file or the index of the contract package.
// One of them that the schemas no longer make is a leftover, and goes.
func generatedOwned(path string) bool {
	switch filepath.ToSlash(filepath.Dir(path)) + "/" {
	case generate.GoDir, pluginwire.GoDir:
		return strings.HasSuffix(path, ".gen.go")
	case generate.TSDir:
		return strings.HasSuffix(path, ".gen.ts") || filepath.Base(path) == "index.ts"
	}
	return false
}

func generateCommand(ctx context.Context, dir string, check bool, out *say.Speaker) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	in, err := readGenerateInput(ctx, root)
	if err != nil {
		return err
	}
	made, err := generate.Generate(in)
	if err != nil {
		return fmt.Errorf("generate generate: %w", err)
	}
	if err := refuseHandWritten(root, made, out); err != nil {
		return err
	}
	paths, stale, err := staleFiles(root, made)
	if err != nil {
		return err
	}
	gone, err := leftovers(root, made)
	if err != nil {
		return err
	}
	if len(stale)+len(gone) == 0 {
		out.Text("the generated files are current\n")
		if check {
			// The count line: the files it compared, which the
			// gate runner holds to the generated-files member's floor.
			out.Text(fmt.Sprintf("count: %d files\n", len(paths)))
		}
		return out.Err
	}
	if check {
		for _, p := range stale {
			out.Text("stale " + p + "\n")
		}
		for _, p := range gone {
			out.Text("leftover " + p + "\n")
		}
		return errors.Join(errGenerate, out.Err)
	}
	return writeGenerated(root, made, stale, gone, out)
}

// staleFiles lists the paths the generator makes, sorted, and those of them
// whose file is missing or differs from what it makes.
func staleFiles(root *os.Root, made map[string][]byte) (paths, stale []string, err error) {
	paths = make([]string, 0, len(made))
	for p := range made {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		have, err := root.ReadFile(filepath.FromSlash(p))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("root read file: %w", err)
		}
		if err != nil || !bytes.Equal(have, made[p]) {
			stale = append(stale, p)
		}
	}
	return paths, stale, nil
}

func writeGenerated(root *os.Root, made map[string][]byte, stale, gone []string, out *say.Speaker) error {
	for _, p := range stale {
		full := filepath.FromSlash(p)
		if err := root.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return fmt.Errorf("root mkdir all: %w", err)
		}
		if err := replaceIn(root, full, made[p]); err != nil {
			return err
		}
		out.Text("wrote " + p + "\n")
	}
	for _, p := range gone {
		if err := confine.Remove(root, filepath.FromSlash(p)); err != nil {
			return fmt.Errorf("remove: %w", err)
		}
		out.Text("removed " + p + "\n")
	}
	return out.Err
}

// refuseHandWritten fails on each Go file directly in the contract model's folder,
// tests aside, that the generator does not make and does not own by name. The
// decides walk does not walk that package, for its generated codec
// (internal/decides_test.go, displayOnly), so a hand file there could read a
// display-only field in a decision nobody walks. Both modes refuse one and
// write nothing, and neither removes it, as it is somebody's work.
func refuseHandWritten(root *os.Root, made map[string][]byte, out *say.Speaker) error {
	hand, err := handWritten(root, made)
	if err != nil || len(hand) == 0 {
		return err
	}
	for _, p := range hand {
		out.Text("hand-written " + p + ": " + generate.GoDir + " holds only the Go gragas-generate makes, and tests\n")
	}
	return errors.Join(errGenerate, out.Err)
}

// handWritten is refuseHandWritten's list.
func handWritten(root *os.Root, made map[string][]byte) ([]string, error) {
	folder := strings.TrimSuffix(generate.GoDir, "/")
	entries, err := fs.ReadDir(root.FS(), folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read dir: %w", err)
	}
	var hand []string
	for _, e := range entries {
		p := folder + "/" + e.Name()
		if _, ok := made[p]; ok || e.IsDir() || generatedOwned(p) || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			continue
		}
		hand = append(hand, p)
	}
	return hand, nil
}

// leftovers lists the files in the generated folders that the generator owns
// by name and no longer makes.
func leftovers(root *os.Root, made map[string][]byte) ([]string, error) {
	var gone []string
	for _, folder := range []string{strings.TrimSuffix(generate.GoDir, "/"), strings.TrimSuffix(pluginwire.GoDir, "/"), strings.TrimSuffix(generate.TSDir, "/")} {
		entries, err := fs.ReadDir(root.FS(), folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read dir: %w", err)
		}
		for _, e := range entries {
			p := folder + "/" + e.Name()
			if _, ok := made[p]; !ok && !e.IsDir() && generatedOwned(p) {
				gone = append(gone, p)
			}
		}
	}
	more, err := mirrorLeftovers(root, made)
	return append(gone, more...), err
}

// readGenerateInput reads the schemas and the consumers' lists under dir.
func readGenerateInput(ctx context.Context, root *os.Root) (generate.Input, error) {
	in := generate.Input{Schemas: map[string][]byte{}, Consumers: map[string][]byte{}}
	for _, r := range []struct {
		folder string
		into   map[string][]byte
		suffix string
	}{{generate.SchemaDir, in.Schemas, ".schema.json"}, {generate.ConsumersDir, in.Consumers, ".json"}} {
		entries, err := fs.ReadDir(root.FS(), strings.TrimSuffix(r.folder, "/"))
		if err != nil {
			return in, fmt.Errorf("read dir: %w", err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), r.suffix) {
				continue
			}
			b, err := root.ReadFile(filepath.Join(filepath.FromSlash(r.folder), e.Name()))
			if err != nil {
				return in, fmt.Errorf("%s: %w", e.Name(), err)
			}
			r.into[e.Name()] = b
		}
	}
	plugin, err := readTree(root, pluginwire.SchemaDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return in, err
	}
	if len(plugin) > 0 {
		in.PluginSchemas = map[string][]byte{}
		for _, f := range pluginwire.Files() {
			in.PluginSchemas[f] = plugin[f]
		}
	}
	fixture, err := readTree(root, generate.FixtureDir)
	if err != nil {
		return in, err
	}
	in.Fixture = fixture
	if in.SharedSQL, err = readSharedSQL(root); err != nil {
		return in, err
	}
	in.PageQueries, err = readPageQueries(ctx, root)
	return in, err
}

// readSharedSQL is the engine's tables and views with the shipped saved
// queries of the repository under root, none where it holds no queries.
func readSharedSQL(root *os.Root) (generate.SharedSQL, error) {
	queries, err := root.ReadFile(filepath.FromSlash(generate.SavedQueriesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return generate.SharedSQL{}, nil
	}
	if err != nil {
		return generate.SharedSQL{}, fmt.Errorf("root read file: %w", err)
	}
	s := generate.SharedSQL{SavedQueries: queries}
	// Those of a load with facts: the views and the shipped find read tables
	// that are no file of a rulebook.
	tables := slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables())
	slices.SortFunc(tables, func(a, b contract.Table) int { return strings.Compare(a.Name, b.Name) })
	for _, t := range tables {
		out := generate.SharedTable{Name: t.Name}
		for _, c := range t.Columns {
			out.Columns = append(out.Columns, generate.SharedColumn{Name: c.Name, Type: string(c.Type), Identity: c.Identity})
		}
		s.Tables = append(s.Tables, out)
	}
	for _, v := range link.Definitions() {
		s.Views = append(s.Views, generate.SharedView{Name: v.Name, SQL: v.Query})
	}
	return s, nil
}

// readPageQueries is the explorer page's queries of the repository under root,
// none where it holds none, each with the columns the engine's store says it
// gives on the engine's empty tables and views.
func readPageQueries(ctx context.Context, root *os.Root) (queries []generate.PageQuery, err error) {
	data, err := root.ReadFile(filepath.FromSlash(generate.PageQueriesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("root read file: %w", err)
	}
	queries, err = generate.PageQueries(data)
	if err != nil {
		return nil, fmt.Errorf("the page queries: %w", err)
	}
	tables := slices.Concat(contract.Tables(), contract.StandingTables(), contract.HistoryTables())
	rb, err := hoststore.New(contract.TableFiles(), nil).Load(ctx, tables, nil, link.StandingDefinitions(), nil)
	if err != nil {
		return nil, fmt.Errorf("load the empty tables: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	for i, q := range queries {
		got, err := rb.Select(ctx, "SELECT column_name, column_type FROM (DESCRIBE "+q.SQL+")")
		if err != nil {
			return nil, fmt.Errorf("the page query %q: %w", q.Name, err)
		}
		for _, r := range got.Rows {
			name, named := r[0].(string)
			typ, typed := r[1].(string)
			if !named || !typed {
				return nil, fmt.Errorf("the page query %q: the store describes a column as %T and %T, not text", q.Name, r[0], r[1])
			}
			queries[i].Columns = append(queries[i].Columns, generate.SharedColumn{Name: name, Type: typ})
		}
	}
	if err := pageWords(queries, link.PageWords()); err != nil {
		return nil, err
	}
	return queries, nil
}

// pageWords gives each query of queries the closed sets of words of its
// columns. A query that has lost such a column is refused, as the page's types
// would hold any text in it.
func pageWords(queries []generate.PageQuery, words map[string]map[string][]string) error {
	for i, q := range queries {
		for column := range words[q.Name] {
			if !slices.ContainsFunc(q.Columns, func(c generate.SharedColumn) bool { return c.Name == column }) {
				return fmt.Errorf("the page query %q gives no column %q, which holds a closed set of words", q.Name, column)
			}
		}
		queries[i].Words = words[q.Name]
	}
	return nil
}

// readTree reads every file below folder, by its path below it.
func readTree(root *os.Root, folder string) (map[string][]byte, error) {
	out := map[string][]byte{}
	base := strings.TrimSuffix(folder, "/")
	err := fs.WalkDir(root.FS(), base, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := root.ReadFile(filepath.FromSlash(p))
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		out[strings.TrimPrefix(p, folder)] = b
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("walk dir: %w", err)
	}
	return out, nil
}

// mirrorLeftovers lists the files of the fixture's mirror that no file of the
// fixture makes any more.
func mirrorLeftovers(root *os.Root, made map[string][]byte) ([]string, error) {
	have, err := readTree(root, generate.FixtureMirrorDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var gone []string
	for p := range have {
		if _, ok := made[generate.FixtureMirrorDir+p]; !ok {
			gone = append(gone, generate.FixtureMirrorDir+p)
		}
	}
	slices.Sort(gone)
	return gone, err
}
