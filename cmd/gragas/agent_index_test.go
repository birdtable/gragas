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
	"github.com/birdtable/gragas/internal/port"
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
				`{"rule_id":"go.errors.3","statement":"name\nan error","strength":"must","status":"active","origin":"authored"}`+"\n"+
					`{"rule_id":"go.errors.4","statement":"say which error","strength":"should","status":"active","origin":"authored"}`+"\n"+
					`{"rule_id":"go.errors.5","statement":"log it once","strength":"should","status":"active","origin":"authored"}`+"\n"+
					`{"rule_id":"go.errors.6","statement":"keep the cause","strength":"should","status":"active","origin":"authored"}`+"\n")...)
		case "rule_scopes.jsonl":
			book[i].Data = append(book[i].Data, []byte(`{"rule_id":"go.errors.3","scope_id":"go-files"}`+"\n"+
				`{"rule_id":"go.errors.4","scope_id":"go-files"}`+"\n"+
				`{"rule_id":"go.errors.5","scope_id":"go-files"}`+"\n"+
				`{"rule_id":"go.errors.6","scope_id":"go-files"}`+"\n")...)
		}
	}
	return append(book,
		model.StoreFile{Name: "binding_proofs.jsonl", Data: []byte(`{"rule_id":"go.errors.1","n":1}` + "\n" + `{"rule_id":"go.errors.6","n":1}` + "\n")},
		model.StoreFile{Name: "blocked_bindings.jsonl", Data: []byte(`{"rule_id":"go.errors.6","n":1}` + "\n")},
		rowsFile("rule_tags",
			`{"rule_id":"go.errors.5","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.6","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.1","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.3","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.1","tag_id":"concern:held"}`,
			`{"rule_id":"go.errors.4","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.errors.2","tag_id":"`+subject+`"}`,
			`{"rule_id":"go.exit.1","tag_id":"concern:exit"}`),
		rowsFile("tools", `{"tool_id":"lint","description":"d","hand_written_presets":false}`),
		rowsFile("bindings",
			`{"rule_id":"go.errors.1","n":1,"tool_id":"lint","target":"go","entry":"wrap","severity":"error","rung":1,"run_point":"commit"}`,
			`{"rule_id":"go.errors.1","n":2,"tool_id":"lint","target":"go","entry":"is it wrapped?","severity":"error","rung":6,"run_point":"review"}`,
			`{"rule_id":"go.errors.5","n":1,"tool_id":"lint","target":"go","entry":"once","severity":"error","rung":1,"run_point":"commit"}`,
			`{"rule_id":"go.errors.6","n":1,"tool_id":"lint","target":"go","entry":"cause","severity":"error","rung":1,"run_point":"commit"}`,
			`{"rule_id":"go.errors.4","n":1,"tool_id":"lint","target":"go","entry":"is it named?","severity":"error","rung":6,"run_point":"review"}`),
		rowsFile("sources", `{"source_id":"s","title":"t","kind":"guide","locator":"l"}`),
		rowsFile("documents", `{"document_id":"exits","source_id":"s","title":"Exit codes"}`),
		rowsFile("document_tags", `{"document_id":"exits","tag_id":"concern:exit"}`),
		rowsFile("rulebook", `{"only_row":1,"rule_file_dimensions":["part"],"contract":3,"language":"en","kind":"base","name":"fixture-base","version":"1.0.0","docs_url":"https://rules.example/","statement_words":0,"reasoning_words":0,"contribution":"closed","checker_second_reviewer":false,"decision_required":false,"trial_releases":1,"review_days":1,"licence_rules":"MIT"}`))
}

// TestTheAgentIndexListsEverySubjectWithWhatNoToolChecks: of a subject's three
// rules in force a tool checks one, so it counts the unbound one and the one
// only a review holds; a proposed rule counts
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
			p := world(t, nil, config.Config{})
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
			none := "Source files\n\n- rules with no subject: 1 not checked by a tool\n  - go.docs.1: say what it does\n"
			want := none + "- " + subject + ": 4 not checked by a tool\n  - go.errors.3: name an error\n  - go.errors.4: say which error\n  - go.errors.5: log it once\n  - go.errors.6: keep the cause\n" +
				"- concern:held: 0 not checked by a tool\n\n" +
				"## The repository\n\n- concern:exit: 1 not checked by a tool, has a guide\n  - go.exit.1: exit with a code\n"
			if subject == "concern:names" {
				want = none + "- concern:held: 0 not checked by a tool\n- " + subject + ": 4 not checked by a tool\n  - go.errors.3: name an error\n  - go.errors.4: say which error\n  - go.errors.5: log it once\n  - go.errors.6: keep the cause\n\n" +
					"## The repository\n\n- concern:exit: 1 not checked by a tool, has a guide\n  - go.exit.1: exit with a code\n"
			}
			if !found || body != want {
				t.Errorf("index = %q\nwant after the head %q", got.Text, want)
			}
			wantRuleFiles(t, p.Assets, rb)
			filed, err := rb.Select(t.Context(), "SELECT DISTINCT tag_id FROM rule_tags WHERE rule_id = 'go.errors.1'")
			if err != nil || !slices.ContainsFunc(filed.Rows, func(r []any) bool { return r[0] == subject }) {
				t.Errorf("the store files go.errors.1 under %v, %v; want %s", filed.Rows, err, subject)
			}
		})
	}
}

// wantRuleFiles: the rule file of the Go files holds what the index lists of
// them, each rule no tool is proven to check: unbound, held by a review alone,
// bound with no pass, or passed and in an open conflict; and no rule a proven
// binding holds, by a review too or not. The rule with no scope is in the
// part's file, attached to the folders of its packages.
func wantRuleFiles(t *testing.T, assets port.Assets, rb port.Rulebook) {
	t.Helper()
	got, err := coreapi.AgentRules(t.Context(), assets, rb, listHarness())
	if err != nil || len(got) != 2 {
		t.Fatalf("AgentRules = %q, %v; want two files", got, err)
	}
	page := func(id, statement string) string {
		return id + ": " + statement + " https://rules.example/" + id + "\n"
	}
	head := func(pattern, of string) string {
		return "---\nglobs:\n  - \"" + pattern + "\"\n---\n# Rules no tool is proven to check\n\n" + of + ". No tool is proven to check these: hold them yourself.\n\n"
	}
	for i, want := range []model.AgentFile{
		{Path: ".harness/fixture-base-go.md", Text: head("**", "For files of the go part") + page("go.docs.1", "say what it does")},
		{Path: ".harness/fixture-base-go-language-go.md", Text: head("**/*.go", "For files tagged language:go") +
			page("go.errors.3", "name an error") + page("go.errors.4", "say which error") + page("go.errors.5", "log it once") + page("go.errors.6", "keep the cause")},
	} {
		if got[i] != want {
			t.Errorf("rule file = %q\n%q\nwant %q\n%q", got[i].Path, got[i].Text, want.Path, want.Text)
		}
	}
}

// listHarness is a harness whose rule files list their patterns under globs.
func listHarness() plugin.HarnessSpec {
	return plugin.HarnessSpec{Folder: ".harness", Index: "rules.md", FilePattern: &plugin.FilePattern{Field: "globs", Form: plugin.FilePatternFormList}}
}
