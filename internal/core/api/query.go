package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// QuerySchema is the schema number of QueryDoc.
const QuerySchema = 1

// MaxQueryPaths is the most paths one query is asked about.
const MaxQueryPaths = 100_000

// queryName says whether a parameter may be called name: a word the query's
// text can hold after a $ as it stands.
func queryName(name string) bool {
	for i, r := range name {
		letter := 'a' <= r && r <= 'z'
		if !letter && (i == 0 || r != '_' && (r < '0' || r > '9')) {
			return false
		}
	}
	return name != ""
}

// QueryUsage is a query that was not typed as one can be: it ends usage.
type QueryUsage struct{ Msg string }

func (e *QueryUsage) Error() string { return e.Msg }

// QueryRefused is a query that is not answered: a path no file of the project
// can have, or a statement the store does not run. It ends refused.
type QueryRefused struct {
	Msg string
	Err error
}

func (e *QueryRefused) Error() string { return e.Msg }
func (e *QueryRefused) Unwrap() error { return e.Err }

// QueryParams reads each text, typed as name=value, as a parameter.
func QueryParams(typed []string) ([]model.QueryParam, error) {
	var out []model.QueryParam
	seen := map[string]bool{}
	for _, t := range typed {
		name, value, ok := strings.Cut(t, "=")
		switch {
		case !ok:
			return nil, &QueryUsage{Msg: fmt.Sprintf("--param takes name=value, and %q has no equals sign", t)}
		case !queryName(name):
			return nil, &QueryUsage{Msg: fmt.Sprintf("--param %q is not a name: a name is lower-case letters, digits and underscores, a letter first", name)}
		case name == model.QueryFiles:
			return nil, &QueryUsage{Msg: "--param cannot be named files: $files is the list of the paths given with --file or --files-from"}
		case seen[name]:
			return nil, &QueryUsage{Msg: fmt.Sprintf("--param %s is given twice", name)}
		}
		seen[name] = true
		out = append(out, model.QueryParam{Name: name, Value: value})
	}
	return out, nil
}

// Query answers q from the tables of the rulebook at root, which holds no
// project: a query of a project's tables is refused there. A rulebook kept in
// the old form is ErrNotReady, since the store reads tables alone, and so is
// one the store refuses. It writes nothing.
func Query(ctx context.Context, p port.Ports, root model.Root, namesFile string, q model.QueryAsk) (model.QueryAnswer, error) {
	if err := ctx.Err(); err != nil {
		return model.QueryAnswer{}, err
	}
	names, _, err := readBookNames(p.Owned, namesFile)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	out, err := queryBook(ctx, p, root, q)
	return maskAnswer(names, out), maskErr(names, err)
}

func queryBook(ctx context.Context, p port.Ports, root model.Root, q model.QueryAsk) (model.QueryAnswer, error) {
	files, err := queryPaths(q.Files, "", "")
	if err != nil {
		return model.QueryAnswer{}, err
	}
	if err := refuseOpenRun(ctx, p, root); err != nil {
		return model.QueryAnswer{}, err
	}
	dir, tables, err := bookTables(p.Tree, root, "the rulebook")
	if err != nil {
		return model.QueryAnswer{}, err
	}
	rb, err := loadTables(ctx, p.Store, tables)
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	rows, err := selected(ctx, rb, q, files)
	return model.QueryAnswer{Dir: dir, Rows: rows}, err
}

// QueryProject answers q from the rulebook the pin of the project at start
// names, as the lock holds it, and from the project's own packages and files.
// The paths of q are typed from the working folder. A project whose rulebook
// is not there as tables, all of its rules in them, is ErrNotReady: nothing is
// answered from a part of the rules. It writes nothing in the project.
func QueryProject(ctx context.Context, p port.Ports, start, pinFile string, q model.QueryAsk, ask ProjectAsk) (model.QueryAnswer, error) {
	if err := ctx.Err(); err != nil {
		return model.QueryAnswer{}, err
	}
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	out, err := queryProject(ctx, p, start, pinFile, q, ask)
	return maskAnswer(names, out), maskErr(names, err)
}

// maskAnswer is a with each name of the list hidden in every text it holds, as
// a report's findings are: a row can quote a rule, a title or a path that
// holds one. No list leaves it as it is.
func maskAnswer(names *format.Names, a model.QueryAnswer) model.QueryAnswer {
	if names == nil {
		return a
	}
	a.Dir, a.Release = names.Mask(a.Dir), names.Mask(a.Release)
	for i, c := range a.Rows.Columns {
		a.Rows.Columns[i] = names.Mask(c)
	}
	for _, r := range a.Rows.Rows {
		for i, c := range r {
			r[i] = maskValue(names, c)
		}
	}
	for i, m := range a.Missing {
		a.Missing[i] = model.MissingTag{Package: names.Mask(m.Package), Dimension: names.Mask(m.Dimension)}
	}
	return a
}

func queryProject(ctx context.Context, p port.Ports, start, pinFile string, q model.QueryAsk, ask ProjectAsk) (model.QueryAnswer, error) {
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	here, err := hereOf(p.Tree, l.Root, start)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	files, err := queryPaths(q.Files, here, l.Folder)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	dir, tables, err := pinnedTables(ctx, p, l, ask)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	rb, missing, err := LoadFacts(ctx, p, start, pinFile, ask.Files, tables)
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	if err := wholeBook(ctx, rb); err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	rows, err := selected(ctx, rb, q, files)
	return model.QueryAnswer{Dir: dir, Release: l.Pin.Version, Rows: rows, Missing: missing}, err
}

// queryPaths are the paths asked, each typed from the folder here, as the store
// has a project's files: from folder, both below the repository's root. A path
// no file there can have is refused, and none is opened: a path is a value of
// the query. nil stays nil, so a query learns whether paths were given.
func queryPaths(asked []string, here, folder string) ([]string, error) {
	if asked == nil {
		return nil, nil
	}
	out := make([]string, 0, len(asked))
	for _, a := range asked {
		refuse := func(why string) error { return &QueryRefused{Msg: fmt.Sprintf("the path %q %s", a, why)} }
		rel := path.Join(here, a)
		switch {
		case a == "":
			return nil, refuse("is empty")
		case !utf8.ValidString(a) || strings.ContainsFunc(a, model.Unshowable):
			return nil, refuse("holds a character that cannot be shown")
		case strings.HasPrefix(a, "/"):
			return nil, refuse("is absolute: give it from the working folder")
		case !fs.ValidPath(rel):
			return nil, refuse("leaves the repository")
		}
		if folder != "" {
			below, ok := strings.CutPrefix(rel, folder+"/")
			if !ok {
				return nil, refuse("is not below the project's folder " + folder)
			}
			rel = below
		}
		out = append(out, rel)
	}
	return out, nil
}

// bookTables are the table files of the rulebook at root and their folder.
// whose is what the refusal of another form calls it.
func bookTables(tree port.Tree, root model.Root, whose string) (string, []model.StoreFile, error) {
	at, err := findBook(tree, root)
	if err != nil {
		return "", nil, err
	}
	if !at.tables {
		return "", nil, fmt.Errorf("%w: %s is kept as YAML (%s), and a query reads a rulebook kept as tables", ErrNotReady, whose, at.identity())
	}
	return tableFiles(tree, root)
}

// pinnedTables are the table files of the rulebook l's pin names, once it can
// judge the project: a folder's own, or those a release lists at its root,
// each with the digest the list gives it. A release that lists none holds its
// rules in its bundle alone.
func pinnedTables(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (string, []model.StoreFile, error) {
	if l.Pin.Version == "" {
		if _, err := pinnedBook(ctx, p, l, ask.NamesFile); err != nil {
			return "", nil, err
		}
		return bookTables(p.Tree, l.Rulebook, "the rulebook the pin names")
	}
	got, err := releaseAtLock(ctx, p, l, ask)
	if err != nil {
		return "", nil, err
	}
	listed := map[string]string{}
	for _, e := range got.held.List.Files {
		listed[e.Path] = e.Digest
	}
	names := contract.TableFiles()
	if listed[names["rulebook"]] == "" {
		return "", nil, fmt.Errorf("%w: the release %s of %s holds its rules as a built bundle, and a query reads a rulebook kept as tables", ErrNotReady, l.Pin.Version, l.Pin.Rulebook)
	}
	var files []model.StoreFile
	for _, name := range names {
		want, ok := listed[name]
		if !ok {
			continue
		}
		data, err := p.Tree.ReadWithin(got.held.Root, name, release.MaxFile, port.AnyName)
		if err != nil {
			return "", nil, fmt.Errorf("read %s of the release: %w", name, err)
		}
		if digest.Hex(data) != want {
			return "", nil, &ParentError{Msg: fmt.Sprintf("%s of the release %s of %s changed after the release was held to its fingerprint, and it is not read", name, l.Pin.Version, l.Pin.Rulebook),
				Err: &release.Refused{Cause: release.FileChanged, Msg: name + " changed"}}
		}
		files = append(files, model.StoreFile{Name: name, Data: data})
	}
	slices.SortFunc(files, func(a, b model.StoreFile) int { return strings.Compare(a.Name, b.Name) })
	return "", files, nil
}

// wholeBook refuses a rulebook that takes rules from another: its tables hold
// its own rules alone, so an answer for a project would be from a part.
func wholeBook(ctx context.Context, rb port.Rulebook) error {
	got, err := rb.Select(ctx, "SELECT other_rulebook FROM rulebook_extends UNION ALL SELECT other_rulebook FROM rulebook_imports ORDER BY 1")
	if err != nil {
		return fmt.Errorf("read what the rulebook takes from others: %w", err)
	}
	if len(got.Rows) == 0 {
		return nil
	}
	return fmt.Errorf("%w: the rulebook the pin names takes rules from %s, which its tables do not hold, so a query would answer from a part of the rules", ErrNotReady, cell[string](got.Rows[0][0]))
}

// storeNotReady is a load's error: a rulebook the store refuses is one to mend
// first, and any other is the engine's own.
func storeNotReady(err error) error {
	if errors.Is(err, port.ErrRulebookRefused) {
		return fmt.Errorf("%w: the store refuses the rulebook: %w", ErrNotReady, err)
	}
	return err
}

// QueryReason is why a query found no rules ready to read, without the closing
// word it ends on.
func QueryReason(err error) string {
	return strings.TrimPrefix(Reason(err), ErrNotReady.Error()+": ")
}

// QueryNext is the line to type after a query that found no rules ready to
// read; pinned says a project's were asked.
func QueryNext(err error, pinned bool) string {
	if !pinned && errors.Is(err, port.ErrRulebookRefused) {
		return "gragas validate"
	}
	if next := ProjectNext(err, "gragas query"); next != "" {
		return next
	}
	return "gragas version"
}

// selected runs q on rb, every value bound, and closes rb.
func selected(ctx context.Context, rb port.Rulebook, q model.QueryAsk, files []string) (model.StoreRows, error) {
	var params []any
	if files != nil {
		params = append(params, port.Named{Name: model.QueryFiles, Value: files})
	}
	for _, v := range q.Params {
		params = append(params, port.Named{Name: v.Name, Value: v.Value})
	}
	rows, err := rb.Select(ctx, q.SQL, params...)
	if err != nil {
		return model.StoreRows{}, errors.Join(notAnswered(ctx, err), rb.Close())
	}
	if err := rb.Close(); err != nil {
		return model.StoreRows{}, fmt.Errorf("close the store: %w", err)
	}
	return rows, nil
}

// notAnswered is err, which the store answered a query with, as the query's
// refusal: the query was typed by the caller, so what stops it is theirs to
// mend. A caller that stopped, or a store that is closed, is the run's failure.
func notAnswered(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, port.ErrClosed):
		return fmt.Errorf("run the query: %w", err)
	case errors.Is(err, port.ErrNotSelect):
		return &QueryRefused{Err: err, Msg: "a query is one SELECT that only reads the tables: it parses, it changes nothing, it opens no file and no address, and it calls no function that runs other SQL"}
	case errors.Is(err, context.DeadlineExceeded):
		return &QueryRefused{Err: err, Msg: "the query ran longer than a query may"}
	}
	return &QueryRefused{Err: err, Msg: engineWords(err)}
}

// engineWords is what the engine itself said, on one line: the wrapping of the
// layers around it and the excerpt that points into the query are left out.
func engineWords(err error) string {
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	text, _, _ := strings.Cut(err.Error(), "\n\nLINE ")
	return strings.Join(strings.Fields(strings.TrimPrefix(text, "query: ")), " ")
}

// QueryDoc is a query's answer as the document under --json. A row is a list
// in the columns' order, since two columns may have one name.
type QueryDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	// Word is the closing word: always done, also for no rows.
	Word string `json:"word"`
	// Dir is the folder of the rulebook below its root, "" for the root.
	Dir string `json:"dir"`
	// Release is the pinned release that was read, "" for a folder.
	Release string   `json:"release"`
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	// MissingTags are the packages whose rules are not known in full.
	MissingTags []QueryMissingTag `json:"missing_tags"`
}

// QueryMissingTag is a package that declares no tag of a dimension that asks
// for one.
type QueryMissingTag struct {
	Package   string `json:"package"`
	Dimension string `json:"dimension"`
}

// QueryDocument is a as the document.
func QueryDocument(a model.QueryAnswer) QueryDoc {
	doc := QueryDoc{Schema: QuerySchema, Contract: model.ContractVersion, Command: "query", Word: string(model.Done), Dir: a.Dir, Release: a.Release,
		Columns: append([]string{}, a.Rows.Columns...), Rows: make([][]any, 0, len(a.Rows.Rows)), MissingTags: []QueryMissingTag{}}
	for _, r := range a.Rows.Rows {
		row := make([]any, len(r))
		for i, c := range r {
			row[i] = c
			if f, ok := c.(float64); ok {
				// JSON has no number for these
				switch s := strconv.FormatFloat(f, 'g', -1, 64); s {
				case "NaN", "+Inf", "-Inf":
					row[i] = s
				}
			}
		}
		doc.Rows = append(doc.Rows, row)
	}
	for _, m := range a.Missing {
		doc.MissingTags = append(doc.MissingTags, QueryMissingTag{Package: m.Package, Dimension: m.Dimension})
	}
	return doc
}
