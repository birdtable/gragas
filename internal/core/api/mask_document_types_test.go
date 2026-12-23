package coreapi

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
)

// documentTypes are the types a command prints under --json.
func documentTypes() []any {
	return []any{
		Result{}, Help{}, Check{}, ProjectDoc{}, CoverageDoc{}, ExplainDoc{}, ResolveDoc{}, ProjectExplainDoc{},
		StatusDocument{}, ConflictsDoc{}, ToolsDoc{}, ProjectToolsDoc{}, Validation{}, Version{}, PluginContract{},
		model.QueryDoc{}, model.PluginApproval{}, []model.PluginApproval{}, model.ExplorerExport{}, model.DocsExport{},
		model.Handbook{}, model.CacheListing{}, model.ClearPlan{}, model.Cleared{}, model.PluginTest{},
		model.JournalListing{}, model.Restoration{}, model.Recovery{}, model.Recovered{}, model.SchemaTables{},
		model.ContractCheck{}, model.ContractFields{}, model.ContractFixture{},
		Init{}, CommandTree{}, model.Fetch{}, model.ProjectWiring{}, model.HistoryListing{},
	}
}

// plant writes text into every string v holds, giving each list, map and
// pointer one element, down to depth.
func plant(t *testing.T, v reflect.Value, text string, depth int) {
	t.Helper()
	if depth == 0 || !v.CanSet() {
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(text)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		plant(t, v.Elem(), text, depth-1)
	case reflect.Interface:
		if v.NumMethod() != 0 {
			t.Fatalf("nothing is planted in a %s: say how in plant", v.Type())
		}
		v.Set(reflect.ValueOf(map[string]any{text: text}))
	case reflect.Struct:
		for _, f := range v.Fields() {
			plant(t, f, text, depth-1)
		}
	case reflect.Slice:
		if v.Type() == reflect.TypeFor[json.RawMessage]() {
			b, _ := json.Marshal(map[string]string{text: text})
			v.SetBytes(b)
			return
		}
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		plant(t, v.Index(0), text, depth-1)
	case reflect.Map:
		key, val := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		plant(t, key, text, depth-1)
		plant(t, val, text, depth-1)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, val)
	}
}

// saying are the paths of doc whose key or string holds word.
func saying(doc any, path, word string, out []string) []string {
	switch d := doc.(type) {
	case string:
		if strings.Contains(d, word) {
			out = append(out, path)
		}
	case []any:
		for _, e := range d {
			out = saying(e, path+"[]", word, out)
		}
	case map[string]any:
		for k, e := range d {
			p := strings.TrimPrefix(path+"."+k, ".")
			if strings.Contains(k, word) {
				out = append(out, "key "+p)
			}
			out = saying(e, p, word, out)
		}
	}
	return out
}

// TestEveryDocumentTypeHidesAPlantedName: with a listed word in every string
// of every document a command prints, the mask leaves it nowhere, plain or by
// hash, beside a quote or an escape. One listed word is also a closed word and
// the run's command, one has a run id's form and one a digest's: each stays in
// its own members alone.
//
// Risk: a member is left as it was because of its name. Planted: a kept form
// for a member that holds free text.
func TestEveryDocumentTypeHidesAPlantedName(t *testing.T) {
	t.Parallel()
	names := hiding(t)
	// the members that keep each word of a kept form: "done" is a closed word
	// and here the command too
	done := map[string][]string{
		"Result": {"command", "ended"}, "Help": {"command"}, "SchemaTables": {"command"},
		"DocsExport": {"word"}, "ExplorerExport": {"word"}, "Recovery": {"word"},
		"Check": {"command", "word"}, "ProjectDoc": {"command", "word"}, "ConflictsDoc": {"command", "word"},
		"CoverageDoc": {"command", "word"}, "ExplainDoc": {"command", "word"}, "ResolveDoc": {"command", "word"},
		"ProjectExplainDoc": {"command", "word"}, "ProjectToolsDoc": {"command", "word"}, "ToolsDoc": {"command", "word"},
		"Validation": {"command", "word"}, "QueryDoc": {"command", "word"},
	}
	const run, digest = "cafe0000", "abababababababababababababababababababab"
	kept := map[string]map[string][]string{
		"done": done,
		run:    {"Result": {"run"}, "Recovery": {"run"}, "Restoration": {"run"}, "Recovered": {"run"}},
		digest: {"PluginApproval": {"digest", "grants_digest"}},
	}
	for _, zero := range documentTypes() {
		typ := reflect.TypeOf(zero)
		kind := typ.Name()
		if typ.Kind() == reflect.Slice {
			kind = typ.Elem().Name()
		}
		for word, texts := range map[string][]string{
			"blivet":   {"blivet", `a "blivet`, "a\nblivet"},
			"zorbquux": {"zorbquux", `a "zorbquux`, "a\nzorbquux"},
			"done":     {"done"},
			run:        {run},
			digest:     {digest},
		} {
			for _, text := range texts {
				v := reflect.New(typ).Elem()
				plant(t, v, text, 12)
				in, err := json.Marshal(v.Interface())
				if err != nil {
					t.Fatalf("%s: %v", kind, err)
				}
				m := documentMask{mask: names.Mask, kind: kind, command: "done"}
				out, _, err := m.hide(in)
				var doc any
				if err != nil || json.Unmarshal(out, &doc) != nil {
					t.Fatalf("%s, %q: %s, %v", kind, text, out, err)
				}
				got := saying(doc, "", word, nil)
				slices.Sort(got)
				var want []string
				for _, member := range kept[word][kind] {
					if strings.Contains(string(in), `"`+member+`":"`+word+`"`) {
						if typ.Kind() == reflect.Slice {
							member = "[]." + member
						}
						want = append(want, member)
					}
				}
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("%s, %q: the word is said at %q, want %q", kind, text, got, want)
				}
			}
		}
	}
}

// TestEveryKindTheKeptTableNamesIsInTheTypesRow reads keptForm's own names, so
// a kind added to it is held by the row above. It reads text literals alone: a
// kind given as a constant, as Encoded is, is not asked for.
//
// Risk: a kept form nobody planted a word in. Planted: a kind in keptForm that
// documentTypes does not list.
func TestEveryKindTheKeptTableNamesIsInTheTypesRow(t *testing.T) {
	t.Parallel()
	file, err := parser.ParseFile(token.NewFileSet(), "mask_document.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, zero := range documentTypes() {
		typ := reflect.TypeOf(zero)
		if typ.Kind() == reflect.Slice {
			typ = typ.Elem()
		}
		listed[typ.Name()] = true
	}
	named := 0
	for _, decl := range file.Decls {
		f, ok := decl.(*ast.FuncDecl)
		if !ok || f.Name.Name != "keptForm" {
			continue
		}
		ast.Inspect(f.Body, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			kind, _, _ := strings.Cut(strings.Trim(lit.Value, `"`), ".")
			// a kind is a type's name; a form and a path start lower case
			if kind == "" || !unicode.IsUpper(rune(kind[0])) {
				return true
			}
			named++
			if !listed[kind] {
				t.Errorf("the kept table names %s, and documentTypes does not list it", kind)
			}
			return true
		})
	}
	if named == 0 {
		t.Error("no kind was read from keptForm")
	}
}
