package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestATableRulebooksOtherFilesAreHeldToTheNamesList: the rule maps and
// history.jsonl lie beside the tables, and no table holds them, so the names
// check reads each of them and its path as well. A table's row is read by its
// decoded values too: a name written with an escape is in no line. Control: the same files with
// another word in the name's place are no names finding.
func TestATableRulebooksOtherFilesAreHeldToTheNamesList(t *testing.T) {
	t.Parallel()
	const plant = "quorvex"
	ruleMap := func(toward, reason string) string {
		return `{"format": 3, "toward": "` + toward + `", "rows": [{"left": "go.style.1", "mark": "none", "reason": "` + reason + `"}]}` + "\n"
	}
	entry := func(who string) string {
		return `{"after":{"status":"proposed"},"entity":"rule:go.style.1","format":3,"kind":"init","number":1,` +
			`"plan":"sha256:6988e53c48a5ec3528cfdf8d4676191340f7f07e0855d2e3fb31fd6c66f15a71","when":"2026-09-01T09:00:00Z","who":"` + who + `"}` + "\n"
	}
	for name, c := range map[string]struct {
		path, data, msg, file string
	}{
		"a rule map's reason":                        {"rulemap/other.json", ruleMap("other", "ask "+plant), format.NamesMsg, "rulemap/other.json"},
		"a rule map's name":                          {"rulemap/" + plant + ".json", ruleMap(plant, "it has none"), format.NamesPathMsg, "rulemap/" + format.MaskedName + ".json"},
		"a rule map's reason written with an escape": {"rulemap/other.json", ruleMap("other", `ask \/ \u0071uorvex`), format.NamesValueMsg, "rulemap/other.json"},
		"a history entry":                            {"history.jsonl", entry(plant), format.NamesMsg, "history.jsonl"},
		"a table row's value written with an escape": {"lang/go/rules/style.jsonl",
			`{"statement":"ask \u0071uorvex"}` + "\n", format.NamesValueMsg, "lang/go/rules/style.jsonl"},
		"the control": {"rulemap/other.json", ruleMap("other", "it has none"), "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttesting.NewWorld(t)
			w.SeedSchemas("v3/rulemap.schema.json", "v3/history.schema.json")
			root := w.Seed("/book", map[string]string{"history.jsonl": "", "rulebook.json": "{}\n", c.path: c.data})
			w.SeedOutside("/work/scratch/names.txt", "\\b"+plant+"\\b\n")
			p := w.Ports()
			p.Store = storeOfNoRows(contract.Tables())
			r, err := coreapi.LoadBookNamed(t.Context(), p, root, "/work/scratch/names.txt")
			if err != nil || r.NamesOff != "" {
				t.Fatalf("LoadBookNamed: %v, names off %q", err, r.NamesOff)
			}
			found := r.NamesFound()
			if c.msg == "" {
				if len(found) != 0 {
					t.Errorf("control: names findings %+v", found)
				}
				return
			}
			is := func(i int) bool { return found[i].Msg == c.msg && found[i].File == c.file }
			if !slices.ContainsFunc(indexes(len(found)), is) {
				t.Errorf("names findings %+v, want %q in %q", found, c.msg, c.file)
			}
		})
	}
}

// readingTree is a Tree that keeps the path of every file read through it.
type readingTree struct {
	port.Tree
	read map[string]bool
}

func (r readingTree) Read(root model.Root, path string) ([]byte, error) {
	data, err := r.Tree.Read(root, path)
	if err == nil {
		r.read[path] = true
	}
	return data, err
}

func (r readingTree) ReadWithin(root model.Root, path string, limit int64, names port.Names) ([]byte, error) {
	data, err := r.Tree.ReadWithin(root, path, limit, names)
	if err == nil {
		r.read[path] = true
	}
	return data, err
}

// TestEveryFileATableRulebookIsReadFromIsHeldToTheNamesList: a list that
// holds the extensions makes a path finding of each file the names check
// is given, so a file the load reads and the check is not given is a file
// with no finding, whichever part of the load read it.
func TestEveryFileATableRulebookIsReadFromIsHeldToTheNamesList(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedSchemas("v3/rulemap.schema.json", "v3/history.schema.json")
	root := w.Seed("/book", map[string]string{
		"history.jsonl": "", "rulebook.json": "{}\n", "lang/go/rules/style.jsonl": "{}\n",
		"rulemap/other.json": `{"format": 3, "toward": "other", "rows": []}`,
	})
	w.SeedOutside("/work/scratch/names.txt", "\\bjsonl\\b\n\\bjson\\b\n")
	p := w.Ports()
	p.Store = storeOfNoRows(contract.Tables())
	tree := readingTree{Tree: p.Tree, read: map[string]bool{}}
	p.Tree = tree
	r, err := coreapi.LoadBookNamed(t.Context(), p, root, "/work/scratch/names.txt")
	if err != nil || r.NamesOff != "" {
		t.Fatalf("LoadBookNamed: %v, names off %q", err, r.NamesOff)
	}
	var found, read []string
	for _, f := range r.NamesFound() {
		if f.Msg == format.NamesPathMsg {
			found = append(found, f.Entity)
		}
	}
	mask := strings.NewReplacer("jsonl", format.MaskedName, "json", format.MaskedName)
	for path := range tree.read {
		read = append(read, mask.Replace(path))
	}
	slices.Sort(found)
	slices.Sort(read)
	if len(read) < 4 || !slices.Equal(found, read) {
		t.Errorf("path findings %q, want one for each file read %q", found, read)
	}
}

// storeOfNoRows is an emptyStore of the contract's table type, which is taken
// from the tables given: its package is the contract context's to import.
func storeOfNoRows[T any]([]T) port.Store {
	s, _ := any(emptyStore[T]{}).(port.Store)
	return s
}

// emptyStore is a Store that takes any files and answers every other query
// with no row, under the columns the query names.
type emptyStore[T any] struct{}

func (emptyStore[T]) Load(context.Context, []T, []port.TableCheck, []port.Definition, []model.StoreFile) (port.Rulebook, error) {
	return emptyStore[T]{}, nil
}

func (emptyStore[T]) Select(_ context.Context, query string, _ ...any) (model.StoreRows, error) {
	list, _, _ := strings.Cut(strings.TrimPrefix(query, "SELECT "), " FROM ")
	var out model.StoreRows
	// A comma inside brackets parts no columns.
	depth := 0
	for _, column := range strings.FieldsFunc(list, func(c rune) bool {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		}
		return c == ',' && depth == 0
	}) {
		words := strings.Fields(column)
		name := words[len(words)-1]
		out.Columns = append(out.Columns, strings.Trim(name[strings.LastIndex(name, ".")+1:], `"`))
	}
	// The rulebook table alone must hold its one row.
	if strings.HasSuffix(query, " FROM rulebook") {
		out.Rows = [][]any{{"base", "base", "1.0.0", "en", "0.1.0", nil, nil, nil, "open", nil, "MIT", nil, "MIT",
			int64(0), int64(0), int64(3), int64(90), nil, false, false, nil}}
	}
	return out, nil
}

func (emptyStore[T]) Close() error { return nil }

func indexes(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}
