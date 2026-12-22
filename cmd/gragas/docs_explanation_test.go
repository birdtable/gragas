package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestARulesPageCarriesItsReasoningAndExamplesAsText: what a rulebook wrote in
// them runs nothing, ends no fence and shows no listed name, and a rule with
// neither gets no heading.
func TestARulesPageCarriesItsReasoningAndExamplesAsText(t *testing.T) {
	t.Parallel()
	p := namedProject(t)
	var rule struct {
		ID string `json:"rule_id"`
	}
	first, _, _ := strings.Cut(p.rules, "\n")
	if err := json.Unmarshal([]byte(first), &rule); err != nil {
		t.Fatal(err)
	}
	export := func(out string) string {
		t.Helper()
		if code, said := p.run("docs", "--profile", "docusaurus", "--out", filepath.Join(p.dir, out)); code != 0 {
			t.Fatalf("docs: exit %d\n%s", code, said)
		}
		page, err := os.ReadFile(filepath.Join(p.dir, out, "rules", rule.ID+".md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(page)
	}
	p.commit()
	if page := export("bare"); strings.Contains(page, "## Reasoning") || strings.Contains(page, "## Examples") {
		t.Errorf("a rule with neither has a heading over nothing:\n%s", page)
	}

	writeIn(t, p.dir, "decisions.jsonl", `{"decision_id":"why","title":"Why","text":"Because.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"sam","decided_on":"2026-01-02"}`+"\n")
	writeIn(t, p.dir, "rule_reasoning.jsonl", `{"rule_id":"`+rule.ID+`","definition":"<Evil/> [a](javascript:b)","pros":["a\n## Forged"],"cons":[],"decision":"why"}`+"\n")
	writeIn(t, p.dir, "pairs/"+rule.ID+"/1/bad.go", "a := \"```\"\r\n~~~~\n<Evil/> "+listedName+"\n")
	writeIn(t, p.dir, "pairs/"+rule.ID+"/1/good.go", "good()\n")
	p.commit()
	p.run("validate", "--apply")
	p.commit()
	page := export("full")
	for _, want := range []string{
		"\n## Reasoning\n\n\\<Evil/\\> \\[a\\]",
		"\nFor:\n\n- a \\#\\# Forged\n",
		"(../decisions/why.md).\n",
		"\n## Examples\n\nBad:\n\n~~~~~go\na := \"```\"\n~~~~\n<Evil/> ",
		"\n~~~~~\n\nGood:\n\n~~~go\ngood()\n~~~\n",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
	for _, not := range []string{listedName, "Against:", "\r", "\n## Forged"} {
		if strings.Contains(page, not) {
			t.Errorf("the page holds %q:\n%s", not, page)
		}
	}
}

// TestARulebookInASubfolderExportsItsExamples: the pairs are read below the
// rulebook's own folder, not the repository's root.
func TestARulebookInASubfolderExportsItsExamples(t *testing.T) {
	t.Parallel()
	p := namedProject(t)
	var rule struct {
		ID string `json:"rule_id"`
	}
	first, _, _ := strings.Cut(p.rules, "\n")
	if err := json.Unmarshal([]byte(first), &rule); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(p.dir, "book"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := os.Rename(filepath.Join(p.dir, e.Name()), filepath.Join(p.dir, "book", e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	writeIn(t, p.dir, "book/pairs/"+rule.ID+"/1/bad.go", "bad()\n")
	writeIn(t, p.dir, "book/pairs/"+rule.ID+"/1/good.go", "good()\n")
	p.commit()
	out := filepath.Join(p.dir, "site")
	if code, said := p.run("docs", "--profile", "docusaurus", "--out", out); code != 0 {
		t.Fatalf("docs: exit %d\n%s", code, said)
	}
	page, err := os.ReadFile(filepath.Join(out, "rules", rule.ID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "\n## Examples\n\nBad:\n\n~~~go\nbad()\n~~~\n"; !strings.Contains(string(page), want) {
		t.Errorf("the page lacks %q:\n%s", want, page)
	}
}
