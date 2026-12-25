package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// The saved queries run here, where the store adapter, the embedded shipped
// rows and the operations meet.

func rowsFile(table string, rows ...string) model.StoreFile {
	return model.StoreFile{Name: contract.TableFiles()[table], Data: []byte(strings.Join(rows, "\n") + "\n")}
}

// partedBook is factsBook with the part of go: a rule applies only where its
// own part, the first word of its id, is a tag of the package.
func partedBook() []model.StoreFile {
	book := factsBook()
	for i := range book {
		switch book[i].Name {
		case "dimensions.jsonl":
			// a dimension that refuses needs a tag a project can declare, and language has none here
			book[i].Data = []byte(strings.ReplaceAll(string(book[i].Data),
				`"dimension_id":"language","when_missing":"refuse"`, `"dimension_id":"language","when_missing":"nothing"`))
			book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"part","when_missing":"nothing"}`+"\n"...)
		case "tag_matchers.jsonl":
			// a rulebook spells a kind's tag id kind.<slug>, which a project declares as kind:<slug>
			book[i].Data = []byte(strings.ReplaceAll(string(book[i].Data), `"tag_id":"kind:`, `"tag_id":"kind.`))
			// a scope matches a file by its paths, and no tag may match both ways
			book[i].Data = []byte(strings.ReplaceAll(string(book[i].Data),
				`{"matcher_kind":"declared","name":"language:go","pattern":null,"tag_id":"language:go"}`+"\n", ""))
			book[i].Data = append(book[i].Data, `{"matcher_kind":"declared","name":"part:go","pattern":null,"tag_id":"go"}`+"\n"...)
		case "tags.jsonl":
			book[i].Data = []byte(strings.ReplaceAll(string(book[i].Data), `"tag_id":"kind:`, `"tag_id":"kind.`))
			book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"part","tag_id":"go"}`+"\n"...)
		}
	}
	return book
}

// scopedBook is factsBook with rules: a scope of a file's language and one of a
// package's kind, a rule in each, a rule with no scope, a proposed rule, and a
// saved query of its own.
func scopedBook() []model.StoreFile {
	return append(partedBook(),
		rowsFile("scopes",
			`{"scope_id":"go-files","description":"Go source"}`,
			`{"scope_id":"cli","description":"a command line program"}`),
		rowsFile("scope_tags",
			`{"scope_id":"go-files","tag_id":"language:go","is_excluded":false}`,
			`{"scope_id":"cli","tag_id":"kind.cli","is_excluded":false}`),
		rowsFile("rules",
			`{"rule_id":"go.errors.1","statement":"wrap an error","strength":"must","status":"active","origin":"authored"}`,
			`{"rule_id":"go.exit.1","statement":"exit with a code","strength":"must","status":"trial","origin":"authored"}`,
			`{"rule_id":"go.errors.2","statement":"not yet a rule","strength":"may","status":"proposed","origin":"authored"}`,
			`{"rule_id":"go.docs.1","statement":"say what it does","strength":"should","status":"active","origin":"authored"}`),
		rowsFile("rule_scopes",
			`{"rule_id":"go.errors.1","scope_id":"go-files"}`,
			`{"rule_id":"go.exit.1","scope_id":"cli"}`,
			`{"rule_id":"go.errors.2","scope_id":"go-files"}`),
		rowsFile("saved_queries",
			`{"name":"rule-count","description":"how many rules the rulebook holds","sql":"SELECT count(*) AS rules FROM rules"}`))
}

// TestTheRulesForAFileAreGroupedByEachScopeThatHeld: on a project of one
// package, a rule that applies by the file's language and one that applies by
// the package's kind are each in the group of their scope, a rule with no scope is in a group of its own, a proposed
// rule is in none, and a path the tree does not have is named as not
// understood.
func TestTheRulesForAFileAreGroupedByEachScopeThatHeld(t *testing.T) {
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
	p := testWorld(t, nil, config.Config{})
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go"}}
	book := scopedBook()
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})

	got, err := coreapi.RulesForFiles(t.Context(), p.Assets, rb, []string{"main.go", "gone.go"}, false)
	if err != nil {
		t.Fatalf("RulesForFiles: %v", err)
	}
	var groups []string
	for _, g := range got.Groups {
		var ids []string
		for _, r := range g.Rows {
			ids = append(ids, r.ID)
		}
		groups = append(groups, strings.Join([]string{g.ID, g.Level.String(), g.Description, strings.Join(g.Tags, ","), strings.Join(ids, ",")}, "|"))
	}
	want := []string{
		"(no scope)|file|rules with no scope, which apply wherever their part is||go.docs.1",
		"cli|package|a command line program|kind.cli|go.exit.1",
		"go-files|file|Go source|language:go|go.errors.1",
	}
	if !slices.Equal(groups, want) {
		t.Errorf("groups = %q\nwant %q", groups, want)
	}
	if !slices.Equal(got.Unknown, []string{"gone.go"}) {
		t.Errorf("unknown = %q, want gone.go", got.Unknown)
	}

	count, err := coreapi.RunSaved(t.Context(), p.Assets, rb, book, "rule-count")
	if err != nil || len(count.Rows) != 1 || count.Rows[0][0] != int64(4) {
		t.Errorf("the rulebook's own query = %v, %v; want 4", count.Rows, err)
	}
	if _, err := coreapi.RunSaved(t.Context(), p.Assets, rb, book, "no-such"); err == nil {
		t.Error("a name no query has: no error")
	}
}

// TestARulebooksQueryWithAShippedNameIsAFinding: the shipped query stands, and
// validate says the rulebook's row is not used.
func TestARulebooksQueryWithAShippedNameIsAFinding(t *testing.T) {
	t.Parallel()
	p := testWorld(t, nil, config.Config{})
	book := []model.StoreFile{rowsFile("saved_queries",
		`{"name":"rules-for-files","description":"mine","sql":"SELECT 1"}`,
		`{"name":"mine","description":"mine","sql":"SELECT 1"}`)}
	set, findings, err := coreapi.SavedQueries(p.Assets, book)
	if err != nil {
		t.Fatalf("SavedQueries: %v", err)
	}
	if len(findings) != 1 || findings[0].Entity != "saved query:rules-for-files" {
		t.Errorf("findings = %+v, want one for rules-for-files", findings)
	}
	var names []string
	for _, q := range set {
		names = append(names, q.Name)
		if q.Name == "rules-for-files" && q.SQL == "SELECT 1" {
			t.Error("the rulebook's row replaced the shipped query")
		}
	}
	if !slices.Equal(names, []string{"agent-index", "agent-rules", "document", "find", "mine", "review-rules", "rules-for-files", "section", "sections"}) {
		t.Errorf("queries = %q", names)
	}
}

// TestTheRulesForTheRealPathAreGroupedInFull: cmd/tool/root.go with as many
// rules as the real rulebook holds for it, 155 by its language and 124 by its
// package's kind, is answered in one group per scope with every rule.
func TestTheRulesForTheRealPathAreGroupedInFull(t *testing.T) {
	t.Parallel()
	const byFile, byPackage = 155, 124
	rules := []string{}
	held := []string{}
	for i := range byFile + byPackage {
		id := fmt.Sprintf("go.style.%03d", i+1)
		rules = append(rules, `{"rule_id":"`+id+`","statement":"one rule","strength":"must","status":"active","origin":"authored"}`)
		if i < byFile {
			held = append(held, `{"rule_id":"`+id+`","scope_id":"go-files"}`)
		}
		if i >= byFile {
			held = append(held, `{"rule_id":"`+id+`","scope_id":"cli"}`)
		}
	}
	book := append(partedBook(),
		rowsFile("scopes",
			`{"scope_id":"go-files","description":"Go source"}`,
			`{"scope_id":"cli","description":"a command line program"}`),
		rowsFile("scope_tags",
			`{"scope_id":"go-files","tag_id":"language:go","is_excluded":false}`,
			`{"scope_id":"cli","tag_id":"kind.cli","is_excluded":false}`),
		rowsFile("rules", rules...),
		rowsFile("rule_scopes", held...))
	const root = "cmd/tool/root.go"
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","kind:cli"]}` + "\n",
		"book/README.md":        "a rulebook\n",
		".gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"go.mod":                "module example.com/a\n\ngo 1.27\n",
		root:                    "package main\n",
	})
	p := testWorld(t, nil, config.Config{})
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", root, "go.mod"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})

	got, err := coreapi.RulesForFiles(t.Context(), p.Assets, rb, []string{root}, false)
	if err != nil {
		t.Fatalf("RulesForFiles: %v", err)
	}
	var groups []string
	in := map[string]int{}
	for _, g := range got.Groups {
		groups = append(groups, fmt.Sprintf("%s|%s|%d", g.ID, g.Level, len(g.Rows)))
		for _, r := range g.Rows {
			in[r.ID]++
		}
	}
	if want := []string{fmt.Sprintf("cli|package|%d", byPackage), fmt.Sprintf("go-files|file|%d", byFile)}; !slices.Equal(groups, want) {
		t.Errorf("groups = %q, want %q", groups, want)
	}
	if len(in) != byFile+byPackage {
		t.Errorf("%d rules, want %d, each in one group", len(in), byFile+byPackage)
	}
}
