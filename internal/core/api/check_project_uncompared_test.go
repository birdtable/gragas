package coreapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// at is one binding of tool at rung.
func at(tool string, rung int) string {
	point := "push"
	if rung == 6 {
		point = "review"
	}
	return "      - {tool: " + tool + ", target: config, key: k, severity: error, rung: " + string(rune('0'+rung)) + ", run_point: " + point + "}\n"
}

// keyless is at with no key: a binding no config is compared with.
func keyless(tool string, rung int) string {
	return strings.Replace(at(tool, rung), ", key: k", "", 1)
}

// bound is an active rule of the go part with extra lines and its bindings.
func bound(id, extra string, bindings ...string) string {
	return "  - id: " + id + "\n    statement: Hold it.\n    strength: must\n    status: active\n    origin: authored\n" +
		"    sources:\n      - {ref: effective-go, backs: rule}\n" + extra + "    bindings:\n" + strings.Join(bindings, "")
}

// uncompared is the rows that start "tool rules: ", and the whole run.
func uncompared(t *testing.T, rules []string) ([]model.NotChecked, model.ProjectCheck) {
	t.Helper()
	w, l := projectOf(t, goRules(rules...), map[string]string{"Taskfile.yml": taskfileWith}, "go")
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
		rules []string
		want  string
	}{
		"every rule compared":   {rules: []string{bound("go.errors.1", "", at("task", 0))}},
		"compared above rung 0": {rules: []string{bound("go.errors.1", "", at("task", 1), at("eslint", 5))}},
		"no rule of a tool":     {rules: []string{bound("go.errors.1", "", at("gragas", 1), at("review", 6))}},
		"one tool, compared by one of its bindings": {
			rules: []string{bound("go.errors.1", "", at("task", 0), keyless("task", 1))},
			want:  "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (task 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"compared by one of its tools": {
			rules: []string{bound("go.errors.1", "", at("task", 0), keyless("eslint", 1))},
			want:  "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (eslint 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"one": {
			rules: []string{bound("go.errors.1", "", at("task", 0)), bound("go.errors.2", "", keyless("eslint", 1))},
			want:  "tool rules: 1 of the 2 rules bound to a tool was not compared with this project's own config (eslint 1). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"several, most first": {
			rules: []string{
				bound("go.errors.1", "", keyless("eslint", 1)), bound("go.errors.2", "", keyless("ast-grep", 2)),
				bound("go.errors.3", "", keyless("ast-grep", 2)), bound("go.errors.4", "", at("gragas", 1), at("review", 6)),
			},
			want: "tool rules: 3 of the 3 rules bound to a tool were not compared with this project's own config (ast-grep 2, eslint 1). A tool holds them only where its config or its command names the files gragas placed and leaves their rules on, and this count doesn't say whether it does",
		},
		"one rule of two tools": {
			rules: []string{bound("go.errors.1", "", keyless("eslint", 1), keyless("ast-grep", 2))},
			want:  "tool rules: 1 of the 1 rule bound to a tool was not compared with this project's own config (ast-grep 1, eslint 1; some by more than one tool). A tool holds it only where its config or its command names the files gragas placed and leaves its rule on, and this count doesn't say whether it does",
		},
		"out of scope and exempt": {
			rules: []string{
				bound("go.errors.1", "    scope: {parts: [ts]}\n", keyless("eslint", 1)),
				bound("go.errors.2", "    exemptions:\n      - {paths: [\"**\"], reason: none}\n", keyless("eslint", 1)),
				bound("go.errors.3", "", keyless("ast-grep", 2)),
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
	rows, got := uncompared(t, []string{bound("go.errors.1", "", keyless("eslint", 1))})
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
