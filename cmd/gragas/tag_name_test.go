package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestATagOfAnyDimensionIsDeclaredWithoutItsDimensionsName: a tag language.go
// of the dimension language is declared as language:go, so check knows it and
// judges the rule whose scope names it.
// Planted failure: only "kind." is taken off a tag's id.
func TestATagOfAnyDimensionIsDeclaredWithoutItsDimensionsName(t *testing.T) {
	t.Parallel()
	_, dir := languageProject(t, `{"format":1,"rulebook":"my-rules","source":"book","tags":["part:base","language:go"]}`+"\n")

	p := testWorld(t, nil, config.Config{StateDir: filepath.Join(t.TempDir(), "state")})
	checked, err := coreapi.CheckProjectAt(t.Context(), p, dir, ".gragas/pin.json", coreapi.ProjectAsk{Readers: coreapi.LoadReaders(p.Assets), Today: func() string { return "2026-11-22" }})
	if err != nil {
		t.Fatalf("CheckProjectAt: %v", err)
	}
	judged := slices.ContainsFunc(checked.Findings, func(f model.GateFinding) bool {
		return f.Kind == model.GateToolConfig && f.Rule == "base.general.1"
	})
	unknown := slices.ContainsFunc(checked.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "language:go") })
	if !judged || unknown {
		t.Errorf("judged %v, the tag named %v; findings %+v", judged, unknown, checked.Findings)
	}
}

// languageProject is a project with pin as its pin, on a rulebook with a tag
// language.go of a dimension of its own, whose one rule is for it.
func languageProject(t *testing.T, pin string) (config.Config, string) {
	t.Helper()
	cfg, made, _, _ := tablesProject(t)
	for name, row := range map[string]string{
		"dimensions.jsonl":  `{"description":"d","dimension_id":"language","when_missing":"nothing"}`,
		"tags.jsonl":        `{"description":"d","dimension_id":"language","tag_id":"language.go"}`,
		"scopes.jsonl":      `{"description":"d","scope_id":"in-go"}`,
		"scope_tags.jsonl":  `{"is_excluded":false,"scope_id":"in-go","tag_id":"language.go"}`,
		"rule_scopes.jsonl": `{"rule_id":"base.general.1","scope_id":"in-go"}`,
		"tools.jsonl":       `{"description":"the task runner","hand_written_presets":false,"tool_id":"task"}`,
		"bindings.jsonl":    `{"entry":"say-why","n":1,"rule_id":"base.general.1","run_point":"commit","rung":0,"severity":"error","target":"config","tool_id":"task"}`,
	} {
		was, _ := os.ReadFile(filepath.Join(made, name))
		writeIn(t, made, name, string(was)+row+"\n")
	}
	// check judges an active or a trial rule, and rule new proposes one
	writeIn(t, made, "rules.jsonl", `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"base.general.1","statement":"Say why.","status":"active","strength":"must"}`+"\n")

	files := map[string]string{
		".git/HEAD":             "ref: refs/heads/main\n",
		".gragas/pin.json":      pin,
		".gragas/manifest.json": `{"format":1,"kinds":[],"parts":["base"]}` + "\n",
		"Taskfile.yml":          "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n",
	}
	err := fs.WalkDir(os.DirFS(made), ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case d.IsDir():
			return nil
		}
		b, err := os.ReadFile(filepath.Join(made, filepath.FromSlash(name)))
		files[path.Join("book", name)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFiles(t, dir, files)

	return cfg, dir
}
