package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheViewsHoldTheRulesCheckHoldsInForce: over one rulebook with a rule of
// each status, file_rules and package_rules give the rules that a project
// check judges, and no other. Each rule is bound to a task the project lacks,
// so the check names each rule it judges. Risk: a query gives a proposed or a
// retired rule as one to follow.
func TestTheViewsHoldTheRulesCheckHoldsInForce(t *testing.T) {
	t.Parallel()
	_, made, run, _ := tablesProject(t)
	for range 3 {
		if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say why.", "--strength", "must", "--apply"); code != 0 {
			t.Fatalf("gragas rule new: exit %d\n%s", code, said)
		}
	}
	var rules, bindings string
	for i, status := range []string{"active", "trial", "proposed", "retired"} {
		n := strconv.Itoa(i + 1)
		rules += `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"base.general.` + n + `","statement":"Say why.","status":"` + status + `","strength":"must"}` + "\n"
		bindings += `{"entry":"gate-` + n + `","n":1,"rule_id":"base.general.` + n + `","run_point":"commit","rung":0,"severity":"error","target":"config","tool_id":"task"}` + "\n"
	}
	writeIn(t, made, "rules.jsonl", rules)
	writeIn(t, made, "bindings.jsonl", bindings)
	writeIn(t, made, "tools.jsonl", `{"description":"the task runner","hand_written_presets":false,"tool_id":"task"}`+"\n")
	writeIn(t, made, "tag_matchers.jsonl", `{"matcher_kind":"declared","name":"part:base","pattern":null,"tag_id":"base"}`+"\n")

	entries, err := os.ReadDir(made)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      `{"format":1,"rulebook":"my-rules","source":"book","tags":["part:base"]}` + "\n",
		".gragas/manifest.json": `{"format":1,"parts":["base"]}` + "\n",
		"Taskfile.yml":          "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n",
		"main.go":               "package main\n",
	}
	var book []model.StoreFile
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		body := readIn(t, made, e.Name())
		files["book/"+e.Name()] = body
		// the history is a file of the rulebook and no table of the views
		if e.Name() != "history.jsonl" {
			book = append(book, model.StoreFile{Name: e.Name(), Data: []byte(body)})
		}
	}
	writeFiles(t, dir, files)

	p := world(nil, config.Config{StateDir: filepath.Join(t.TempDir(), "state")})
	t.Cleanup(func() {
		if err := p.Store.(io.Closer).Close(); err != nil {
			t.Error(err)
		}
		if err := p.Tree.(*hostfs.Tree).Close(); err != nil {
			t.Error(err)
		}
	})
	checked, err := coreapi.CheckProjectAt(t.Context(), p, dir, ".gragas/pin.json", coreapi.ProjectAsk{Readers: coreapi.LoadReaders(p.Assets), Today: func() string { return "2026-11-22" }})
	if err != nil {
		t.Fatalf("CheckProjectAt: %v", err)
	}
	var judged []string
	for _, f := range checked.Findings {
		if f.Kind == model.GateToolConfig {
			judged = append(judged, regexp.MustCompile(`base\.general\.\d`).FindString(f.Msg))
		}
	}
	slices.Sort(judged)
	judged = slices.Compact(judged)
	if len(judged) == 0 {
		t.Fatalf("check judged no rule; findings %+v", checked.Findings)
	}

	p.History = headHolds{paths: &[]string{".gragas/manifest.json", ".gragas/pin.json", "Taskfile.yml", "main.go"}}
	rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, book, nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, view := range []string{"file_rules", "package_rules", "rule_packages"} {
		got := selected(t, rb, "SELECT DISTINCT rule_id FROM "+view+" ORDER BY rule_id")
		// none of the rules has a scope, so package_rules holds none
		want := judged
		if view == "package_rules" {
			want = []string{}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s gives %q, check judges %q", view, got, judged)
		}
	}
}
