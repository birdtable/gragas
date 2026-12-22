package main

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// indexedBook is scopedBook with its rules filed under subjects: a file's rule
// a tool checks and one none does, both under subject, and the rule of the
// package alone under another, which a guide is filed under.
func indexedBook(subject string) []model.StoreFile {
	book := scopedBook()
	for i, f := range book {
		switch f.Name {
		case "dimensions.jsonl":
			book[i] = rowsFile("dimensions",
				`{"description":"d","dimension_id":"kind","when_missing":"refuse"}`,
				`{"description":"d","dimension_id":"language","when_missing":"refuse"}`,
				`{"description":"d","dimension_id":"part","when_missing":"nothing"}`,
				`{"description":"d","dimension_id":"uses","when_missing":"nothing"}`,
				`{"description":"d","dimension_id":"concern","when_missing":"nothing"}`)
		case "tags.jsonl":
			book[i].Data = append(book[i].Data, []byte(
				`{"description":"d","dimension_id":"concern","tag_id":"`+subject+`"}`+"\n"+
					`{"description":"d","dimension_id":"concern","tag_id":"concern:exit"}`+"\n"+
					`{"description":"d","dimension_id":"concern","tag_id":"concern:held"}`+"\n")...)
		case "rules.jsonl":
			book[i].Data = append(book[i].Data, []byte(
				`{"rule_id":"go.errors.3","statement":"name an error","strength":"must","status":"active","origin":"authored"}`+"\n")...)
		case "rule_scopes.jsonl":
			book[i].Data = append(book[i].Data, []byte(`{"rule_id":"go.errors.3","scope_id":"go-files"}`+"\n")...)
		}
	}
	return append(book,
		rowsFile("rule_tags",
			`{"rule_id":"go.errors.1","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.3","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.1","tag_id":"concern:held"}`,
			`{"rule_id":"go.errors.2","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.exit.1","tag_id":"concern:exit"}`),
		rowsFile("tools", `{"tool_id":"lint","description":"d","hand_written_presets":false}`),
		rowsFile("bindings",
			`{"rule_id":"go.errors.1","n":1,"tool_id":"lint","target":"go","entry":"wrap","severity":"error","rung":1,"run_point":"commit"}`),
		rowsFile("sources", `{"source_id":"s","title":"t","kind":"guide","locator":"l"}`),
		rowsFile("documents", `{"document_id":"exits","source_id":"s","title":"Exit codes"}`),
		rowsFile("document_tags", `{"document_id":"exits","tag_id":"concern:exit"}`))
}

// TestTheAgentIndexListsEverySubjectWithWhatNoToolChecks: of a subject's two
// rules in force a tool checks one, so it counts one; a proposed rule counts
// nowhere; a rule of no source file is the repository's; a guide's tag is
// marked, in a dimension that is not named part; and a tag renamed in the
// vocabulary is renamed in the index and in the store's answer alike.
func TestTheAgentIndexListsEverySubjectWithWhatNoToolChecks(t *testing.T) {
	t.Parallel()
	for _, subject := range []string{"concern:errors", "concern:names"} {
		t.Run(subject, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				".git/HEAD":             "ref: refs/heads/main\n",
				".gragas/pin.json":      `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","kind:cli"]}` + "\n",
				"book/README.md":        "a rulebook\n",
				".gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
				"go.mod":                "module example.com/a\n\ngo 1.27\n",
				"main.go":               "package main\n",
			})
			p := world(nil, config.Config{})
			p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go"}}
			// the store keeps the last rulebook until it is closed itself.
			t.Cleanup(func() {
				if err := p.Store.(io.Closer).Close(); err != nil {
					t.Error(err)
				}
			})
			rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, indexedBook(subject), nil)
			if err != nil {
				t.Fatalf("LoadFacts: %v", err)
			}
			t.Cleanup(func() {
				if err := rb.Close(); err != nil {
					t.Error(err)
				}
			})

			got, err := coreapi.AgentIndex(t.Context(), p.Assets, rb, plugin.HarnessSpec{Folder: ".harness", Index: "rules.md"})
			if err != nil {
				t.Fatalf("AgentIndex: %v", err)
			}
			if got.Path != ".harness/rules.md" {
				t.Errorf("path = %q", got.Path)
			}
			_, body, found := strings.Cut(got.Text, "\n## ")
			want := "Source files\n\n- " + subject + ": 1 not checked by a tool\n  - go.errors.3: name an error\n" +
				"- concern:held: 0 not checked by a tool\n\n" +
				"## The repository\n\n- concern:exit: 1 not checked by a tool, has a guide\n  - go.exit.1: exit with a code\n"
			if subject == "concern:names" {
				want = "Source files\n\n- concern:held: 0 not checked by a tool\n- " + subject + ": 1 not checked by a tool\n  - go.errors.3: name an error\n\n" +
					"## The repository\n\n- concern:exit: 1 not checked by a tool, has a guide\n  - go.exit.1: exit with a code\n"
			}
			if !found || body != want {
				t.Errorf("index = %q\nwant after the head %q", got.Text, want)
			}
			filed, err := rb.Select(t.Context(), "SELECT DISTINCT tag_id FROM rule_tags WHERE rule_id = 'go.errors.1'")
			if err != nil || !slices.ContainsFunc(filed.Rows, func(r []any) bool { return r[0] == subject }) {
				t.Errorf("the store files go.errors.1 under %v, %v; want %s", filed.Rows, err, subject)
			}
		})
	}
}
