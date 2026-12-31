package coreapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestAQuerysPathIsReadFromTheWorkingFolder: a path is typed from the working
// folder and handed on from the project's folder, and one no file there can
// have is refused.
// Risk: a query is answered for another file than the one that was typed.
func TestAQuerysPathIsReadFromTheWorkingFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		typed, here, folder, want, refused string
	}{
		"at the root":                 {typed: "a/x.go", want: "a/x.go"},
		"below the root":              {typed: "x.go", here: "a", want: "a/x.go"},
		"a folder up":                 {typed: "../b/x.go", here: "a", want: "b/x.go"},
		"in a project below the root": {typed: "x.go", here: "app/a", folder: "app", want: "a/x.go"},
		"SQL in the name":             {typed: `x'); DROP TABLE rules; --`, want: `x'); DROP TABLE rules; --`},
		"empty":                       {refused: "is empty"},
		"absolute":                    {typed: "/outside/hosts", refused: "is absolute"},
		"above the root":              {typed: "../../x.go", here: "a", refused: "leaves the repository"},
		"beside the project":          {typed: "../other/x.go", here: "app", folder: "app", refused: "is not below the project's folder app"},
		"a folder named alike":        {typed: "../app2/x.go", here: "app", folder: "app", refused: "is not below the project's folder app"},
		"a control character":         {typed: "a\x1b[2Jb.go", refused: "cannot be shown"},
		"a character that turns text": {typed: "a\u202eb.go", refused: "cannot be shown"},
		"bytes that are no text":      {typed: "a\xffb.go", refused: "cannot be shown"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := queryPaths([]string{c.typed}, c.here, c.folder)
			if c.refused == "" {
				if err != nil || !slices.Equal(got, []string{c.want}) {
					t.Errorf("%q = %q, %v, want %q", c.typed, got, err, c.want)
				}
				return
			}
			if _, ok := errors.AsType[*model.QueryRefused](err); !ok || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%q = %q, %v, want a refusal that it %s", c.typed, got, err, c.refused)
			}
		})
	}
	if got, err := queryPaths(nil, "a", ""); got != nil || err != nil {
		t.Errorf("no path = %q, %v, want none, which binds no $files", got, err)
	}
	if got, err := queryPaths([]string{}, "a", ""); got == nil || len(got) != 0 || err != nil {
		t.Errorf("an empty list = %#v, %v, want an empty list, which binds $files", got, err)
	}
}

// TestAQuerysParameterIsANameAndAValue: the value is all after the first
// equals sign, and a text with no name a query can hold is a usage error.
// Risk: a value is cut, or a parameter takes the place of $files.
func TestAQuerysParameterIsANameAndAValue(t *testing.T) {
	t.Parallel()
	got, err := QueryParams([]string{"s=must", "where=a=b", "none=", "a_1=' OR '1'='1"})
	want := []model.QueryParam{{Name: "s", Value: "must"}, {Name: "where", Value: "a=b"}, {Name: "none"}, {Name: "a_1", Value: "' OR '1'='1"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("the parameters = %q, %v, want %q", got, err, want)
	}
	for name, typed := range map[string][]string{
		"no equals sign": {"must"}, "no name": {"=must"}, "a capital": {"S=must"}, "a digit first": {"1=must"},
		"SQL for a name": {"s) OR (1=1"}, "the list of paths": {"files=a.go"}, "given twice": {"s=must", "s=may"},
	} {
		if got, err := QueryParams(typed); err == nil {
			t.Errorf("%s: %q = %q, want a usage error", name, typed, got)
		} else if _, ok := errors.AsType[*model.QueryUsage](err); !ok {
			t.Errorf("%s: %q = %v, want a usage error", name, typed, err)
		}
	}
}

// TestAQuerysDocumentIsWrittenForEveryNumber: a number JSON has no form for is
// its name, and an answer of nothing has empty lists and no null.
// Risk: one odd cell, or no row, leaves a caller with no document.
func TestAQuerysDocumentIsWrittenForEveryNumber(t *testing.T) {
	t.Parallel()
	data, err := json.Marshal(QueryDocument(model.QueryAnswer{Rows: model.StoreRows{Columns: []string{"a", "a", "b", "c", "d"},
		Rows: [][]any{{math.NaN(), math.Inf(1), math.Inf(-1), 1.5, nil}}}}))
	if want := `"columns":["a","a","b","c","d"],"rows":[["NaN","+Inf","-Inf",1.5,null]],"undecided_rules":0,"undeclared":[],"findings":[]}`; err != nil || !strings.Contains(string(data), want) {
		t.Errorf("the document = %s, %v, want %s in it", data, err, want)
	}
	data, err = json.Marshal(QueryDocument(model.QueryAnswer{}))
	if want := `"columns":[],"rows":[],"undecided_rules":0,"undeclared":[],"findings":[]}`; err != nil || !strings.Contains(string(data), want) {
		t.Errorf("the document of no answer = %s, %v, want %s in it", data, err, want)
	}
}

// heldRows is a rulebook that answers every query with rows or err.
type heldRows struct {
	port.Rulebook
	rows [][]any
	err  error
}

func (h heldRows) Select(context.Context, string, ...any) (model.StoreRows, error) {
	return model.StoreRows{Columns: []string{"other_rulebook"}, Rows: h.rows}, h.err
}

// TestAProjectsQueryIsNotAnsweredFromAPartOfTheRules: a rulebook that takes
// rules from another is not ready, naming the other where its name may be shown.
// Risk: a query says no rule applies where the parent has one.
func TestAProjectsQueryIsNotAnsweredFromAPartOfTheRules(t *testing.T) {
	t.Parallel()
	if err := wholeBook(t.Context(), heldRows{}, nil, "the rulebook"); err != nil {
		t.Errorf("a rulebook of its own rules = %v, want none", err)
	}
	if err := wholeBook(t.Context(), heldRows{rows: [][]any{{"base"}}}, nil, "the rulebook"); !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), "takes rules from base") {
		t.Errorf("a rulebook with a parent = %v, want not ready naming base", err)
	}
	for _, name := range []string{"https://someone:kumquat@host.example/r", "host.example/r?token=kum:quat"} {
		err := wholeBook(t.Context(), heldRows{rows: [][]any{{name}}}, nil, "the rulebook")
		if !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), "its name is not shown") || strings.Contains(err.Error(), "quat") {
			t.Errorf("a rulebook with a parent named by an address = %v, want not ready and the address nowhere", err)
		}
	}
	if err := wholeBook(t.Context(), heldRows{err: port.ErrClosed}, nil, "the rulebook"); !errors.Is(err, port.ErrClosed) || errors.Is(err, ErrNotReady) {
		t.Errorf("a store that failed = %v, want its failure", err)
	}
}

// TestAReleasesTablesAreReadAsItsListHoldsThem: the tables a release lists are
// read, and no other file; a release that lists none is not ready, and neither
// is one whose table changed after its list was held.
// Risk: a query answers from a file the release's fingerprint does not cover.
func TestAReleasesTablesAreReadAsItsListHoldsThem(t *testing.T) {
	t.Parallel()
	const book, rules, tags = `{"name":"example"}` + "\n", `{"rule_id":"go.a.1"}` + "\n", "{}\n"
	const ruleFile = "core/go/rules/a.jsonl"
	pin := model.Pin{Rulebook: "example", Version: "1.0.0"}
	entry := func(name, data string) release.Entry {
		return release.Entry{Path: name, Digest: digest.Hex([]byte(data))}
	}
	tables := func(entries ...release.Entry) ([]model.StoreFile, error) {
		w := porttesting.NewWorld(t)
		root := w.Seed("/release", map[string]string{format.RulebookFile: book, ruleFile: rules, "tags.jsonl": tags})
		return releaseTables(w.Ports().Tree, release.Fetched{Root: root, List: release.List{Files: entries}}, pin)
	}
	got, err := tables(entry(ruleFile, rules), entry(format.RulebookFile, book), entry("tags.jsonl", tags))
	names := make([]string, len(got))
	for i, f := range got {
		names[i] = f.Name
	}
	if err != nil || !slices.Equal(names, []string{format.RulebookRowFile, "tags.jsonl", format.RuleLinesFile}) || string(got[2].Data) != rules {
		t.Errorf("the tables = %v, %v, want the rulebook's row, the tags and the rule lines", names, err)
	}
	if got, err := tables(entry("tags.jsonl", tags)); !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), "release 1.0.0 of example holds no rulebook.json") {
		t.Errorf("a release without the rulebook's file = %v, %v, want not ready with the reason", got, err)
	}
	for says, changed := range map[string][]release.Entry{
		" changed after the release":    {entry(format.RulebookFile, book), entry(ruleFile, "{}\n"), entry("tags.jsonl", tags)},
		" was put in the release after": {entry(format.RulebookFile, book), entry("tags.jsonl", tags)},
	} {
		if got, err := tables(changed...); !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), ruleFile+says) {
			t.Errorf("a rule file not as listed = %v, %v, want not ready naming it", got, err)
		}
	}
	const gone = "core/go/rules/b.jsonl"
	if got, err := tables(entry(format.RulebookFile, book), entry(ruleFile, rules), entry(gone, rules), entry("tags.jsonl", tags)); !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), gone+" is gone since the release") {
		t.Errorf("a listed file that is gone = %v, %v, want not ready naming it", got, err)
	}
}

// TestAQueryReadsARulebookKeptAsTablesAlone: a rulebook kept as YAML is not
// ready, with its file named, and one kept as tables is read.
// Risk: a query of a rulebook in the old form answers that it has no rules.
func TestAQueryReadsARulebookKeptAsTablesAlone(t *testing.T) {
	t.Parallel()
	const book = `{"name":"example"}` + "\n"
	tables := func(name, data string) (string, []model.StoreFile, error) {
		w := porttesting.NewWorld(t)
		root := w.Seed("/book", map[string]string{"rules/" + name: data})
		return bookTables(w.Ports().Tree, root)
	}
	if dir, got, err := tables(format.IdentityFile, "name: example\n"); !errors.Is(err, ErrOldForm) || !strings.Contains(err.Error(), "rules/"+format.IdentityFile) {
		t.Errorf("a rulebook kept as YAML = %q, %v, %v, want it refused, naming its file", dir, got, err)
	}
	if dir, got, err := tables("rulebook.jsonl", book); err != nil || dir != "rules" || len(got) != 1 || string(got[0].Data) != book {
		t.Errorf("a rulebook kept as tables = %q, %v, %v, want its one table", dir, got, err)
	}
}

// TestAnAnswerHidesAListedName: a listed name is hidden in every text an
// answer holds, and a value that is no text stays as it is.
// Risk: a cell prints a name every other command hides.
func TestAnAnswerHidesAListedName(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	const said = "of zorbquux"
	of := func(text string) model.QueryAnswer {
		return model.QueryAnswer{Dir: text, Release: text, Refused: text,
			Undeclared: []model.Undeclared{{Dimension: text, DeclaredIn: text, Tags: []string{text}}},
			Rows:       model.StoreRows{Columns: []string{text}, Rows: [][]any{{text, int64(1), nil}}}}
	}
	got, want := maskAnswer(names, of(said)), of("of <name>")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the answer = %+v, want %+v", got, want)
	}
}

// TestAStoppedQuerySaysWhy: what the store answers a query with is the query's
// refusal, but for a store that is closed and a run that was stopped, which
// are the run's own failures.
// Risk: a mistake in a query ends as a fault of gragas, or a fault as a
// mistake.
func TestAStoppedQuerySaysWhy(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		want string // "" when it is no refusal
	}{
		"not one SELECT":      {port.ErrNotSelect, "one SELECT that only reads"},
		"past its time":       {context.DeadlineExceeded, "ran longer than a query may"},
		"past its own time":   {&model.QueryStopped{Why: "ran longer than a query may (10s); ask for less", Err: context.DeadlineExceeded}, "(10s); ask for less"},
		"a file, or a spill":  {errors.Join(port.ErrNotSelect, port.ErrReachesFile), "needs more memory than a query may take"},
		"stopped":             {&model.QueryStopped{Why: "no such table"}, "no such table"},
		"an error of no type": {errors.New("have 0 want 1"), "each $name in it has a value"},
		"a closed store":      {port.ErrClosed, ""},
	} {
		got, ok := errors.AsType[*model.QueryRefused](notAnswered(t.Context(), model.QueryAsk{}, c.err))
		if ok != (c.want != "") || ok && !strings.Contains(got.Msg, c.want) {
			t.Errorf("%s: %+v, want a refusal with %q", name, got, c.want)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := notAnswered(ctx, model.QueryAsk{}, port.ErrNotSelect); !errors.Is(err, context.Canceled) {
		t.Errorf("a run that was stopped = %v, want it stopped", err)
	}
}

// TestARefusedQueryHidesAListedName: the refusal's own words, which a command
// prints alone, and the error beneath are said with the name hidden.
// Risk: the engine quotes a row in a refusal, and the name with it.
func TestARefusedQueryHidesAListedName(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := errors.AsType[*model.QueryRefused](maskQueryErr(names, &model.QueryRefused{Msg: "no table zorbquux", Err: errors.New("at zorbquux")}))
	if !ok || got.Msg != "no table <name>" || strings.Contains(got.Err.Error(), "zorbquux") {
		t.Errorf("the refusal = %+v, want the name hidden in both", got)
	}
}

// TestAQueryIsAskedAboutAtMostMaxQueryPaths (boundary: MaxQueryPaths): as many
// paths as the cap are read, and one more is refused.
// Risk: a query takes paths without end.
func TestAQueryIsAskedAboutAtMostMaxQueryPaths(t *testing.T) {
	t.Parallel()
	asked := slices.Repeat([]string{"a"}, MaxQueryPaths)
	if got, err := queryPaths(asked, "", ""); err != nil || len(got) != MaxQueryPaths {
		t.Errorf("%d paths: %d read, %v; want all of them", MaxQueryPaths, len(got), err)
	}
	_, err := queryPaths(append(asked, "a"), "", "")
	if _, ok := errors.AsType[*model.QueryRefused](err); !ok {
		t.Errorf("%d paths: %v, want the query refused", MaxQueryPaths+1, err)
	}
}
