package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/model"
)

// TestThePageTakesFromAReleaseWhatItDraws: risk: text somebody else wrote,
// checker code most of all, reaches the page as markup, or a document is
// handed on changed.
func TestThePageTakesFromAReleaseWhatItDraws(t *testing.T) {
	t.Parallel()
	const script = `</script><script>window.__ran=1</script>`
	release := []model.File{
		{Path: "bundle.json", Data: []byte(`{"secret":"not drawn"}`)},
		{Path: "changelog.json", Data: []byte(`{"releases":[{"version":"1.1.0","date":"2026-01-02","bump":"minor","release_note":"n",` +
			`"entries":[{"release":"1.1.0","entity":"rule:go.errors.1","change":"added","sentence":"` + script + `","consumer_action":"","remedy":""}]}]}`)},
		{Path: "checkers/c/main.go", Data: []byte(script)},
		{Path: "checkers/</script>.go", Data: []byte(script)},
		{Path: "health.json", Data: []byte(`{"numbers":[{"name":"a","value":0},{"name":"b","value":null,"reason":"why"}]}`)},
		{Path: "presets/lint/.lint.yml", Data: []byte(script)},
		// A name that closes the block: its "/" is a folder's.
		{Path: "presets/lint/</script>.yml", Data: []byte(script)},
		{Path: "proof.json", Data: []byte(`{"cells":[{"binding":"go.errors.1#1","result":"pass","inputs":"x"}]}`)},
		{Path: "rulemap/other.json", Data: []byte(`{"format":1,"rulebook":"n","toward":"other","rows":[{"left":"go.errors.1","mark":"gone","reason":"r","declared":true}]}`)},
	}
	documents := func(files []model.File) (string, string) {
		doc, err := coreapi.PageRows(t.Context(), assets.New(), pageRulebook(t, ""), files, "v0.0.0-dev", false)
		if err != nil {
			t.Fatalf("the rows: %v", err)
		}
		page, err := coreapi.PutRows([]byte(emptyRowsBlock), doc)
		if err != nil {
			t.Fatalf("put: %v", err)
		}
		var got struct {
			Documents json.RawMessage `json:"documents"`
		}
		if err := json.Unmarshal(doc, &got); err != nil {
			t.Fatalf("read: %v", err)
		}
		return string(got.Documents), string(page)
	}

	got, page := documents(release)
	if n := strings.Count(page, "<"); n != 2 {
		t.Errorf("the block holds %d of \"<\", want the two of its own tags:\n%s", n, page)
	}
	want := `{"changelog":[{"version":"1.1.0","date":"2026-01-02","bump":"minor","entries":[{"entity":"rule:go.errors.1","change":"added",` +
		`"sentence":"\u003c/script\u003e\u003cscript\u003ewindow.__ran=1\u003c/script\u003e","consumer_action":"","remedy":"","diff":""}]}],` +
		`"health":[{"name":"a","value":0,"reason":""},{"name":"b","value":null,"reason":"why"}],` +
		`"proof":[{"binding":"go.errors.1#1","result":"pass"}],` +
		`"rule_maps":[{"toward":"other","rows":[{"left":"go.errors.1","arrived":"","mark":"gone"}]}],` +
		`"presets":[{"tool":"lint","path":"presets/lint/.lint.yml","size":40,"hash":"sha256:998540f1c6117316ce05df4584cf73de9f5c6be151fc1f51b3bedd49d2fd2201"},` +
		`{"tool":"lint","path":"presets/lint/\u003c/script\u003e.yml","size":40,"hash":"sha256:998540f1c6117316ce05df4584cf73de9f5c6be151fc1f51b3bedd49d2fd2201"}],` +
		`"checkers":[{"path":"checkers/c/main.go","size":40,"hash":"sha256:998540f1c6117316ce05df4584cf73de9f5c6be151fc1f51b3bedd49d2fd2201"},` +
		`{"path":"checkers/\u003c/script\u003e.go","size":40,"hash":"sha256:998540f1c6117316ce05df4584cf73de9f5c6be151fc1f51b3bedd49d2fd2201"}]}`
	if got != want {
		t.Errorf("the documents are\n%s\nwant\n%s", got, want)
	}

	const none = `{"changelog":[],"health":[],"proof":[],"rule_maps":[],"presets":[],"checkers":[]}`
	if got, _ := documents(nil); got != none {
		t.Errorf("a rulebook with no release has %s, want %s", got, none)
	}
}

// TestThePageSchemaIsOfTheDocumentsType: risk: the generated schema and the
// type the program writes drift apart, and the page refuses its own rows.
func TestThePageSchemaIsOfTheDocumentsType(t *testing.T) {
	t.Parallel()
	gen, err := os.ReadFile("../../explorer/packages/core/data/rows.gen.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := "\n  documents: " + zodOf(t, reflect.TypeFor[model.PageDocuments](), "  ") + ",\n"
	if !strings.Contains(string(gen), want) {
		t.Errorf("rows.gen.ts holds no%s", want)
	}
}

// zodOf is the zod schema of the JSON a value of typ is written as, its lines
// after the first at indent.
func zodOf(t *testing.T, typ reflect.Type, indent string) string {
	t.Helper()
	switch typ.String() {
	case "string":
		return "z.string()"
	case "int":
		return "z.int()"
	case "*float64":
		return "z.number().nullable()"
	}
	if typ.Kind() == reflect.Slice {
		return "z.array(" + zodOf(t, typ.Elem(), indent) + ")"
	}
	if typ.Kind() != reflect.Struct {
		t.Fatalf("%s has no place in rows.json", typ)
	}
	var b strings.Builder
	b.WriteString("z.strictObject({\n")
	for _, f := range reflect.VisibleFields(typ) {
		if !f.Anonymous {
			name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
			schema := zodOf(t, f.Type, indent+"  ")
			if options == "omitempty" {
				schema += ".exactOptional()"
			}
			fmt.Fprintf(&b, "%s  %s: %s,\n", indent, name, schema)
		}
	}
	b.WriteString(indent + "})")
	return b.String()
}
