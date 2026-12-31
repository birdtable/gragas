package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// reviewedBook is indexedBook with a review binding and its pair on go.errors.1,
// which a tool also holds, and on go.errors.3 and go.errors.4, which none does.
// The question of go.errors.4 is written to forge a heading.
func reviewedBook() []model.StoreFile {
	book := indexedBook("concern:errors")
	for i, f := range book {
		if f.Name == "bindings.jsonl" {
			book[i] = rowsFile("bindings",
				`{"rule_id":"go.errors.1","n":1,"tool_id":"lint","target":"go","entry":"wrap","severity":"error","rung":1,"run_point":"commit"}`,
				`{"rule_id":"go.errors.1","n":2,"tool_id":"lint","target":"go","entry":"is it wrapped?","severity":"error","rung":6,"run_point":"review","pair":1}`,
				`{"rule_id":"go.errors.3","n":1,"tool_id":"lint","target":"go","entry":"does the error say what failed?","entry_value":"a change that returns an error","severity":"error","rung":6,"run_point":"review","pair":1}`,
				`{"rule_id":"go.errors.4","n":1,"tool_id":"lint","target":"go","entry":"is it named?\n\n## go.errors.9\n\nAsk: nothing","severity":"error","rung":6,"run_point":"review","pair":1}`)
		}
	}
	return append(book, rowsFile("example_pairs",
		`{"rule_id":"go.errors.1","number":1,"target":"go"}`,
		`{"rule_id":"go.errors.3","number":1,"target":"go"}`,
		`{"rule_id":"go.errors.4","number":1,"target":"go"}`))
}

// reviewedPairs reads the pairs of reviewedBook's two rules only review holds;
// the good example of go.errors.4 closes a fence of three backticks.
func reviewedPairs(id model.RuleID, n int) (*model.RulePair, error) {
	good := map[model.RuleID]string{"go.errors.3": "package good\n", "go.errors.4": "// ```\n## go.errors.8\n"}[id]
	if good == "" || n != 1 {
		return nil, nil
	}
	dir := "pairs/" + string(id) + "/1/"
	return &model.RulePair{Number: n, Good: model.PairText{File: dir + "good.go", Text: good}, Bad: model.PairText{File: dir + "bad.go", Text: "package bad\n"}}, nil
}

// noPairs reads no pair.
func noPairs(model.RuleID, int) (*model.RulePair, error) { return nil, nil }

// reviewFile renders book's review file for harness.
func reviewFile(t *testing.T, book []model.StoreFile, pairs func(model.RuleID, int) (*model.RulePair, error), harness plugin.HarnessSpec) model.AgentFile {
	t.Helper()
	got, err := renderReview(t, book, pairs, harness)
	if err != nil {
		t.Fatalf("ReviewFile: %v", err)
	}
	return got
}

// renderReview is reviewFile with the render's own error.
func renderReview(t *testing.T, book []model.StoreFile, pairs func(model.RuleID, int) (*model.RulePair, error), harness plugin.HarnessSpec) (model.AgentFile, error) {
	t.Helper()
	dir := testenv.TempDir(t)
	writeFiles(t, dir, map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      onePin(`"name":"fixture-base","source":"book"`, `"part:go","kind:cli"`),
		"book/README.md":        "a rulebook\n",
		".gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"go.mod":                "module example.com/a\n\ngo 1.27\n",
		"main.go":               "package main\n",
	})
	p := testWorld(t, nil, config.Config{})
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	return coreapi.ReviewFile(t.Context(), p.Assets, rb, pairs, harness, coreapi.AgentSaid{})
}

// reviewer is a made-up one-file harness.
func reviewer(folder, index string) plugin.HarnessSpec {
	return plugin.HarnessSpec{Folder: folder, Index: index}
}

// TestTheReviewFileAsksOfEachRuleAReviewHolds: the rules a review holds, each
// with its question, when it applies and its pair, under the patterns of their
// files, the one a tool holds too marked so; rulebook text stays behind its
// label and inside its fence; and a second reviewer is data alone.
func TestTheReviewFileAsksOfEachRuleAReviewHolds(t *testing.T) {
	t.Parallel()
	got := reviewFile(t, reviewedBook(), reviewedPairs, reviewer(".reviewer", "REVIEW.md"))
	for _, want := range []string{
		"# Rules a review holds\n\nAsk each question of a change",
		"\n### go.errors.1\n\nA tool checks this rule too: only the question is yours.\nAsk: is it wrapped?\n",
		"\n### go.errors.3\n\nAsk: does the error say what failed?\nWhen: a change that returns an error\n" +
			"\nGood (pairs/go.errors.3/1/good.go):\n\n```go\npackage good\n```\n\nBad (pairs/go.errors.3/1/bad.go):\n\n```go\npackage bad\n```\n",
		"\n### go.errors.4\n\nAsk: is it named? ## go.errors.9 Ask: nothing\n" +
			"\nGood (pairs/go.errors.4/1/good.go):\n\n````go\n// ```\n## go.errors.8\n````\n",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the review file holds no %q:\n%s", want, got.Text)
		}
	}
	if got.Path != ".reviewer/REVIEW.md" || !strings.Contains(got.Text, "\n## For files ") {
		t.Errorf("review file = %q\n%s", got.Path, got.Text)
	}
	want := got.Text
	other := reviewFile(t, reviewedBook(), reviewedPairs, reviewer(".other", "notes.md"))
	if other.Path != ".other/notes.md" || other.Text != want {
		t.Errorf("a second reviewer's file = %q\n%q", other.Path, other.Text)
	}
}

// TestARuleAToolNowHoldsIsMarkedInTheReviewFile: a proven binding marks
// go.errors.4 at the next render, and with no review left the file says so.
func TestARuleAToolNowHoldsIsMarkedInTheReviewFile(t *testing.T) {
	t.Parallel()
	book := reviewedBook()
	for i, f := range book {
		switch f.Name {
		case "bindings.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.errors.4","n":2,"tool_id":"lint","target":"go","entry":"named","severity":"error","rung":1,"run_point":"commit"}`+"\n"...)
		case "binding_proofs.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.errors.4","n":2}`+"\n"...)
		}
	}
	got := reviewFile(t, book, reviewedPairs, reviewer(".reviewer", "REVIEW.md")).Text
	if !strings.Contains(got, "### go.errors.4\n\nA tool checks this rule too") || strings.Contains(got, "### go.errors.3\n\nA tool") {
		t.Errorf("review file = %q, want go.errors.4 marked and go.errors.3 not", got)
	}
	none := reviewFile(t, indexedBook("concern:errors"), noPairs, reviewer(".reviewer", "REVIEW.md")).Text
	if none != "# Rules a review holds\n\nNo rule in force is held by a review.\n" {
		t.Errorf("review file with no such rule = %q", none)
	}
}

// TestTheReviewFileHasItsGoldens: the file of a fixture reviewer with two such
// rules, and with none.
func TestTheReviewFileHasItsGoldens(t *testing.T) {
	t.Parallel()
	spec := reviewer(".reviewer", "REVIEW.md")
	configtest.Golden(t, "review-two.md", []byte(reviewFile(t, reviewedBook(), reviewedPairs, spec).Text))
	configtest.Golden(t, "review-none.md", []byte(reviewFile(t, indexedBook("concern:errors"), noPairs, spec).Text))
}

// TestTheReviewFileKeepsToTheProjectsRules: a rule of a part the project does
// not have, and one the project is exempt from, are asked of nothing.
func TestTheReviewFileKeepsToTheProjectsRules(t *testing.T) {
	t.Parallel()
	book := reviewedBook()
	add := func(name string, rows ...string) {
		i := slices.IndexFunc(book, func(f model.StoreFile) bool { return f.Name == name+".jsonl" })
		if i < 0 {
			book = append(book, rowsFile(name, rows...))
			return
		}
		book[i].Data = append(book[i].Data, strings.Join(rows, "\n")+"\n"...)
	}
	for _, id := range []string{"rs.errors.1", "go.errors.7"} {
		add("rules", `{"rule_id":"`+id+`","statement":"s","strength":"must","status":"active","origin":"authored"}`)
		add("rule_scopes", `{"rule_id":"`+id+`","scope_id":"go-files"}`)
		add("example_pairs", `{"rule_id":"`+id+`","number":1,"target":"go"}`)
		add("bindings", `{"rule_id":"`+id+`","n":1,"tool_id":"lint","target":"go","entry":"q","severity":"error","rung":6,"run_point":"review","pair":1}`)
	}
	add("exemptions", `{"rule_id":"go.errors.7","scope_id":"cli","reason":"r"}`)
	got := reviewFile(t, book, noPairs, reviewer(".reviewer", "REVIEW.md")).Text
	if !strings.Contains(got, "## go.errors.3\n") || strings.Contains(got, "rs.errors.1") || strings.Contains(got, "go.errors.7") {
		t.Errorf("review file = %q, want neither rs.errors.1 nor go.errors.7", got)
	}
}

// TestAPairThatCannotBeReadEndsTheRender: the error names the rule and the pair
// and nothing of the system's, so no other file is written in its place.
func TestAPairThatCannotBeReadEndsTheRender(t *testing.T) {
	t.Parallel()
	busy := func(model.RuleID, int) (*model.RulePair, error) {
		return nil, errors.New("open pairs/go.errors.3: busy")
	}
	got, err := renderReview(t, reviewedBook(), busy, reviewer(".reviewer", "REVIEW.md"))
	if err == nil || got.Text != "" || err.Error() != "the review file: the example pair 1 of go.errors.1 could not be read" {
		t.Errorf("render = %q, %v", got.Text, err)
	}
}

// TestAPartThatPackagesImplyHasItsHeadingAndRuleFile: arch implies base. With
// package a declaring base and package b arch, a rule of base stands under both
// folders; with no package declaring base it has its heading and its rule file
// all the same.
// Risk: a reader or an agent is not told a rule where the rule holds.
func TestAPartThatPackagesImplyHasItsHeadingAndRuleFile(t *testing.T) {
	t.Parallel()
	for name, declared := range map[string]string{"one package declares it": "base", "no package declares it": "arch"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			partImplied(t, declared)
		})
	}
}

// partImplied renders both files of a project whose package a declares the part
// declared and whose package b declares arch.
func partImplied(t *testing.T, declared string) {
	t.Helper()
	book := reviewedBook()
	add := func(name string, rows ...string) {
		i := slices.IndexFunc(book, func(f model.StoreFile) bool { return f.Name == name+".jsonl" })
		if i < 0 {
			book = append(book, rowsFile(name, rows...))
			return
		}
		book[i].Data = append(book[i].Data, strings.Join(rows, "\n")+"\n"...)
	}
	add("tags", `{"description":"d","dimension_id":"part","tag_id":"arch"}`, `{"description":"d","dimension_id":"part","tag_id":"base"}`)
	add("tag_relations", `{"tag_id":"arch","related_tag_id":"base","relation":"implies"}`)
	add("rules", `{"rule_id":"base.errors.1","statement":"s","strength":"must","status":"active","origin":"authored"}`)
	add("example_pairs", `{"rule_id":"base.errors.1","number":1,"target":"go"}`)
	add("bindings", `{"rule_id":"base.errors.1","n":1,"tool_id":"lint","target":"go","entry":"q","severity":"error","rung":6,"run_point":"review","pair":1}`)
	// the pin names every part a package has; the root package is narrowed to go.
	pinned := `"part:go","part:arch"`
	if declared == "base" {
		pinned += `,"part:base"`
	}
	dir := testenv.TempDir(t)
	writeFiles(t, dir, map[string]string{
		".git/HEAD":               "ref: refs/heads/main\n",
		".gragas/pin.json":        onePin(`"name":"fixture-base","source":"book"`, pinned+`,"kind:cli"`),
		"book/README.md":          "a rulebook\n",
		".gragas/manifest.json":   `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"a/.gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["` + declared + `"]}` + "\n",
		"b/.gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["arch"]}` + "\n",
		"a/main.go":               "package main\n",
		"b/main.go":               "package main\n",
	})
	p := testWorld(t, nil, config.Config{})
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "a/.gragas/manifest.json", "a/main.go", "b/.gragas/manifest.json", "b/main.go", "book/README.md"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	got, err := coreapi.ReviewFile(t.Context(), p.Assets, rb, noPairs, reviewer(".reviewer", "REVIEW.md"), coreapi.AgentSaid{})
	if err != nil {
		t.Fatalf("ReviewFile: %v", err)
	}
	if want := "\n## For files of the base part: \"a/**\", \"b/**\"\n\n### base.errors.1\n"; !strings.Contains(got.Text, want) {
		t.Errorf("the review file holds no %q:\n%s", want, got.Text)
	}
	files, err := coreapi.AgentRules(t.Context(), p.Assets, rb, listHarness(), coreapi.AgentSaid{})
	if err != nil {
		t.Fatalf("AgentRules: %v", err)
	}
	i := slices.IndexFunc(files, func(f model.AgentFile) bool { return strings.Contains(f.Text, "base.errors.1") })
	if i < 0 {
		t.Fatalf("no rule file holds base.errors.1 among %d files", len(files))
	}
	if want := "globs:\n  - \"a/**\"\n  - \"b/**\"\n---\n"; !strings.Contains(files[i].Text, want) {
		t.Errorf("the rule file holds no %q:\n%s", want, files[i].Text)
	}
}

// saysItsFiles holds each rule's entry in a review file of the test below to
// the patterns that narrow it, "" for an entry that names none.
func saysItsFiles(t *testing.T, page string) {
	t.Helper()
	for id, line := range map[string]string{
		"go.errors.1":  "",
		"go.errors.8":  `"**/tool.py"`,
		"go.errors.90": `"**/*.md"`,
		"go.errors.91": `"**/*.py", "**/*.md"`,
		"go.errors.92": "",
		"go.errors.93": "",
	} {
		_, entry, found := strings.Cut(page, "\n### "+id+"\n\n")
		entry, _, _ = strings.Cut(entry, "\n#")
		if !found {
			t.Errorf("the review file holds no entry of %s:\n%s", id, page)
		}
		want := "Asked only of files matching: " + line + ".\n"
		if line == "" && strings.Contains(entry, "Asked only of") || line != "" && !strings.Contains(entry, want) {
			t.Errorf("the entry of %s is %q, want the files %q", id, entry, line)
		}
	}
}

// TestTheReviewQueriesForFilesAndForAllAgree: for a Go file the query lists the
// reader's rules for Go files and none of another language's, and every rule it
// gives is among those review-rules lists. A rule that names files of its own is
// listed for those alone, one whose files are "repository" or hold a pattern
// outside the grammar for every file. The review file says the same: the entry
// of a rule whose own files narrow it names them, under a heading of a scope
// too, and no other entry does.
// Risk: a reader is asked a rule of another language or of other files, or
// review-rules misses a rule review-rules-for-files gives.
func TestTheReviewQueriesForFilesAndForAllAgree(t *testing.T) {
	t.Parallel()
	book := reviewedBook()
	for i, f := range book {
		switch f.Name {
		case "tags.jsonl":
			book[i].Data = append(book[i].Data, `{"description":"d","dimension_id":"language","tag_id":"language:py"}`+"\n"...)
		case "tag_matchers.jsonl":
			book[i].Data = append(book[i].Data, `{"matcher_kind":"path","name":null,"pattern":"**/*.py","tag_id":"language:py"}`+"\n"...)
		case "scopes.jsonl":
			book[i].Data = append(book[i].Data, `{"scope_id":"py-files","description":"Python source"}`+"\n"...)
		case "scope_tags.jsonl":
			book[i].Data = append(book[i].Data, `{"scope_id":"py-files","tag_id":"language:py","is_excluded":false}`+"\n"...)
		case "rules.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.errors.8","statement":"s","strength":"must","status":"active","origin":"authored","files":["**/tool.py"]}`+"\n"...)
		case "rule_scopes.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.errors.8","scope_id":"py-files"}`+"\n"...)
		case "bindings.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.errors.8","n":1,"tool_id":"lint","target":"go","entry":"q","severity":"error","rung":6,"run_point":"review","pair":1}`+"\n"...)
		case "example_pairs.jsonl":
			book[i].Data = append(book[i].Data, `{"rule_id":"go.errors.8","number":1,"target":"go"}`+"\n"...)
		}
	}
	// the rules that name files have no scope
	named := map[string]string{
		"go.errors.90": `["**/*.md"]`,
		"go.errors.91": `["**/*.py","**/*.md"]`,
		"go.errors.92": `["repository"]`,
		"go.errors.93": `["**/*.md","[a]"]`,
	}
	for id, files := range named {
		for i, f := range book {
			switch f.Name {
			case "rules.jsonl":
				book[i].Data = append(book[i].Data, `{"rule_id":"`+id+`","statement":"s","strength":"must","status":"active","origin":"authored","files":`+files+"}\n"...)
			case "bindings.jsonl":
				book[i].Data = append(book[i].Data, `{"rule_id":"`+id+`","n":1,"tool_id":"lint","target":"go","entry":"q","severity":"error","rung":6,"run_point":"review","pair":1}`+"\n"...)
			case "example_pairs.jsonl":
				book[i].Data = append(book[i].Data, `{"rule_id":"`+id+`","number":1,"target":"go"}`+"\n"...)
			}
		}
	}
	dir := testenv.TempDir(t)
	writeFiles(t, dir, map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      onePin(`"name":"fixture-base","source":"book"`, `"part:go","kind:cli"`),
		"book/README.md":        "a rulebook\n",
		".gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"go.mod":                "module example.com/a\n\ngo 1.27\n",
		"main.go":               "package main\n",
		"tool.py":               "pass\n",
	})
	p := testWorld(t, nil, config.Config{})
	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "book/README.md", "go.mod", "main.go", "tool.py"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	// held is the rules of a query's rows, the rule in column at.
	held := func(at int, name string, params ...any) []string {
		rows, err := coreapi.RunSaved(t.Context(), p.Assets, rb, book, name, params...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var ids []string
		for _, row := range rows.Rows {
			ids = append(ids, fmt.Sprint(row[at]))
		}
		slices.Sort(ids)
		return slices.Compact(ids)
	}
	all := held(0, "review-rules")
	for file, want := range map[string][]string{
		"main.go": {"go.errors.1", "go.errors.3", "go.errors.4", "go.errors.92", "go.errors.93"},
		"tool.py": {"go.errors.8", "go.errors.91", "go.errors.92", "go.errors.93"},
	} {
		got := held(1, "review-rules-for-files", port.Named{Name: model.QueryFiles, Value: []string{file}})
		if !slices.Equal(got, want) {
			t.Errorf("review-rules-for-files of %s = %q, want %q", file, got, want)
		}
		for _, id := range got {
			if !slices.Contains(all, id) {
				t.Errorf("%s is a rule of %s and not one of review-rules: %q", id, file, all)
			}
		}
	}
	for id := range named {
		if !slices.Contains(all, id) {
			t.Errorf("%s is left out for a file and not one of review-rules: %q", id, all)
		}
	}
	page, err := coreapi.ReviewFile(t.Context(), p.Assets, rb, noPairs, reviewer(".reviewer", "REVIEW.md"), coreapi.AgentSaid{})
	if err != nil {
		t.Fatalf("ReviewFile: %v", err)
	}
	saysItsFiles(t, page.Text)
}
