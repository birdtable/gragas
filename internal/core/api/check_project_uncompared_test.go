package coreapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// at is one binding of tool at rung.
func at(tool string, rung int) model.Binding {
	point := model.RunPoint("push")
	if rung == 6 {
		point = "review"
	}
	return model.Binding{Tool: tool, Target: "config", Key: "k", Severity: "error", Rung: model.Rung(rung), RunPoint: point}
}

// keyless is at with no key: a binding no config is compared with.
func keyless(tool string, rung int) model.Binding {
	b := at(tool, rung)
	b.Key = ""
	return b
}

// bound is an active rule of the go part with its bindings, changed by edit.
func bound(id string, edit func(*model.Rule), bindings ...model.Binding) model.Rule {
	r := model.Rule{ID: model.RuleID(id), Statement: "Hold it.", Strength: model.Must, Status: "active", Origin: model.Authored,
		Sources: []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}}, Bindings: bindings}
	if edit != nil {
		edit(&r)
	}
	return r
}

// uncompared is the rows that start "tool rules: ", and the whole run.
func uncompared(t *testing.T, rules []model.Rule) ([]model.NotChecked, model.ProjectCheck) {
	t.Helper()
	w, l := projectOf(t, rules, map[string]string{"Taskfile.yml": taskfileWith}, "go")
	// The units' files are listed where a manifest has a name, as in a command.
	ask := asked()
	ask.Files.Manifest = ".gragas/manifest.yaml"
	got, err := checkIn(t, w, l, ask)
	if err != nil {
		t.Fatal(err)
	}
	var out []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "tool rules: ") {
			out = append(out, n)
		}
	}
	return out, got
}

const holds = " names the files gragas placed and leaves "

// Planted failure: a rule whose binding no config is compared with passes with
// no word of it.
func TestCheckProjectSaysWhichToolRulesItDidNotCompare(t *testing.T) {
	t.Parallel()
	for label, c := range map[string]struct {
		rules []model.Rule
		want  string
	}{
		"every rule compared":   {rules: []model.Rule{bound("go.errors.1", nil, at("task", 0))}},
		"compared above rung 0": {rules: []model.Rule{bound("go.errors.1", nil, at("task", 1), at("eslint", 5))}},
		"no rule of a tool":     {rules: []model.Rule{bound("go.errors.1", nil, at("gragas", 1), at("review", 6))}},
		"one tool, compared by one of its bindings": {
			rules: []model.Rule{bound("go.errors.1", nil, at("task", 0), keyless("task", 1))},
			want:  "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (task 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"compared by one of its tools": {
			rules: []model.Rule{bound("go.errors.1", nil, at("task", 0), keyless("eslint", 1))},
			want:  "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (eslint 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"one": {
			rules: []model.Rule{bound("go.errors.1", nil, at("task", 0)), bound("go.errors.2", nil, keyless("eslint", 1))},
			want:  "tool rules: 1 of the 2 rules bound to a tool was not compared with this project's own config (eslint 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"several, most first": {
			rules: []model.Rule{
				bound("go.errors.1", nil, keyless("eslint", 1)), bound("go.errors.2", nil, keyless("ast-grep", 2)),
				bound("go.errors.3", nil, keyless("ast-grep", 2)), bound("go.errors.4", nil, at("gragas", 1), at("review", 6)),
			},
			want: "tool rules: 3 of the 3 rules bound to a tool were not compared with this project's own config (ast-grep 2, eslint 1). A tool holds them only where its config or its command names the files gragas placed and leaves their rules on, and this count doesn't say whether it does",
		},
		"one rule of two tools": {
			rules: []model.Rule{bound("go.errors.1", nil, keyless("eslint", 1), keyless("ast-grep", 2))},
			want:  "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (ast-grep 1, eslint 1; some by more than one tool). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"out of scope and exempt": {
			rules: []model.Rule{
				bound("go.errors.1", func(r *model.Rule) { r.Scope = &model.RuleScope{Parts: []string{"ts"}} }, keyless("eslint", 1)),
				bound("go.errors.2", func(r *model.Rule) { r.Exemptions = []model.Exemption{{Paths: []string{"**"}, Reason: "none"}} }, keyless("eslint", 1)),
				bound("go.errors.3", nil, keyless("ast-grep", 2)),
			},
			want: "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (ast-grep 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			rows, _ := uncompared(t, c.rules)
			switch {
			case c.want == "" && len(rows) != 0:
				t.Errorf("rows = %+v, want none", rows)
			case c.want != "" && (len(rows) != 1 || rows[0].Msg != c.want):
				t.Errorf("rows = %+v\nwant %s", rows, c.want)
			}
		})
	}
}

// Planted failure: the row moves the ending, is left out of --json, or says
// "none of the rules binds a tool" of rules bound above rung 0.
func TestCheckProjectsUncomparedRowMovesNoEnding(t *testing.T) {
	t.Parallel()
	rows, got := uncompared(t, []model.Rule{bound("go.errors.1", nil, keyless("eslint", 1))})
	if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, holds) {
		t.Fatalf("rows = %+v", got.NotChecked)
	}
	if got.Word() != model.Done {
		t.Errorf("a row with no tool changed the ending: %s", got.Word())
	}
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "binds a tool") {
			t.Errorf("said of a rule that is bound: %s", n.Msg)
		}
	}
	doc, err := json.Marshal(coreapi.ProjectDocOf(got, got.Word()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "tool rules: 1 of the 1 rule") {
		t.Errorf("--json has no row: %s", doc)
	}
}
