package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARowOfTheProgramsOwnChecksNamesItsMustRules: a check of the program that
// could not be made ends the run, and its row names each must rule it judges
// under, each once. A should rule, a trial one
// and one the project clears are not named, and end the run as before.
// Planted failures: the ids are left out with no git, for a repository not
// opened or for a folder not named; a should or a cleared rule is named.
// Risk: a run that ends not ready leaves which rules went unjudged unsaid.
func TestARowOfTheProgramsOwnChecksNamesItsMustRules(t *testing.T) {
	t.Parallel()
	const waiver = `{"exemptions": [{"rule": "go.errors.2", "reason": "moving", "exit": "made", "owner": "a", "expires": "2027-01-01"}]}` + "\n"
	should := func(r model.Rule) model.Rule {
		return changed(r, func(r *model.Rule) { r.Strength = model.Should })
	}
	both := changed(rule("go.errors.3", "active", "gragas", "link"), func(r *model.Rule) {
		fold := r.Bindings[0]
		fold.Key = "fold"
		r.Bindings = append(r.Bindings, fold)
	})
	scripts := rule("go.errors.2", "active", "gragas", "uncalled-scripts")
	for _, c := range []struct {
		name   string
		rules  []model.Rule
		waived string
		skip   bool
		git    string // "none", "refused" or "" for one that reads
		tool   string
		ends   string
	}{
		{name: "no folder", rules: goRules(scripts), tool: "gragas uncalled-scripts", ends: "; not judged: go.errors.2"},
		{name: "no git", rules: goRules(both, rule("go.errors.4", "active", "gragas", "fold")), git: "none", tool: "gragas tracked", ends: "; not judged: go.errors.3, go.errors.4"},
		{name: "not opened", rules: goRules(both), git: "refused", tool: "gragas tracked", ends: "; not judged: go.errors.3"},
		{name: "a should rule beside it", rules: goRules(both, should(rule("go.errors.4", "active", "gragas", "fold"))), git: "none", tool: "gragas tracked", ends: "; not judged: go.errors.3"},
		{name: "a trial rule beside it", rules: goRules(both, rule("go.errors.4", "trial", "gragas", "fold")), git: "none", tool: "gragas tracked", ends: "; not judged: go.errors.3"},
		{name: "a should rule alone", rules: goRules(should(both)), git: "none", tool: "gragas tracked", ends: "cannot be read"},
		{name: "its rule is exempt", rules: goRules(changed(both, func(r *model.Rule) { r.ID = "go.errors.2" })), waived: waiver, git: "none", tool: "gragas tracked", ends: "cannot be read"},
		{name: "its rule is skipped", rules: goRules(both), skip: true, git: "none", tool: "gragas tracked", ends: "cannot be read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"Taskfile.yml": taskfileWith, "a.go": "package p\n"}
			if c.waived != "" {
				files["gate/exemptions.json"] = c.waived
			}
			w, l := projectOf(t, c.rules, files, "go")
			if c.skip {
				l.Pin.Skips = []model.Skip{{Rule: "go.errors.3", Reason: "not here"}}
			}
			a := tracked(t, w, l, files)
			switch c.git {
			case "none":
				a.OpenHistory = nil
			case "refused":
				a.OpenHistory = func() (port.History, error) { return nil, errors.New("git is not trusted") }
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if row, _ := rowOf(got, c.tool); got.Word() != model.NotReady || !strings.HasSuffix(row.Msg, c.ends) {
				t.Errorf("ended %q with the row %q, want not ready and %q at its end; all rows %+v", got.Word(), row.Msg, c.ends, got.NotChecked)
			}
		})
	}
}
