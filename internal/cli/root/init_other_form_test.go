package root

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEveryFlagOfInitIsOnAFormsList: a flag init has is read by both forms, as
// named here, or is on the list of the one form that doesn't read it. Risk: a
// new flag is in the lines of a form that never judges it.
func TestEveryFlagOfInitIsOnAFormsList(t *testing.T) {
	t.Parallel()
	both := []string{"version", "apply"}
	// the rulebook form refuses these as a usage error and repeats no value
	refused := []string{"agents", "no-agents", "fresh"}
	runs(t, initProcess(t, nil), exit.Usage, "init", "--kind", "rulebook", "--name", "demo", "--owner", "team-a", "--fresh")
	var has []string
	(&session{}).initCmd(t.Context()).Flags().VisitAll(func(f *pflag.Flag) {
		has = append(has, f.Name)
		lists := 0
		for _, l := range [][]string{both, refused, projectOnly()[1:], rulebookOnly()[1:]} {
			if slices.Contains(l, f.Name) {
				lists++
			}
		}
		if lists != 1 && f.Name != "kind" {
			t.Errorf("--%s is on %d lists, want one: both forms', or the form's that alone reads it", f.Name, lists)
		}
	})
	for _, n := range slices.Concat(both, refused, projectOnly(), rulebookOnly()) {
		if !slices.Contains(has, n) {
			t.Errorf("--%s is on a list, and init has no such flag", n)
		}
	}
}

// TestInitRepeatsNoFlagOfTheOtherForm: each flag only the other form reads,
// given an address with a login, changes nothing: the run plans or applies,
// and the password is in nothing it says, plans, journals or writes. Planted
// failure: a flag taken off its list.
func TestInitRepeatsNoFlagOfTheOtherForm(t *testing.T) {
	t.Parallel()
	const at = "https://someone:" + "hunter2" + "@host.example/r"
	_, hash := releasedInit(t, nil)
	project := func(args ...string) *journalProcess {
		j, _ := releasedInit(t, nil, append([]string{"--rulebook", "demo", "--from", lineFrom, "--parts", "base"}, args...)...)
		return j
	}
	forms := map[string]struct {
		others []string
		start  func(args ...string) *journalProcess
	}{
		"rulebook": {projectOnly()[1:], func(args ...string) *journalProcess {
			return initProcess(t, nil, append([]string{"--kind", "rulebook", "--name", "demo", "--owner", "team-a"}, args...)...)
		}},
		"project": {rulebookOnly()[1:], project},
		"project, its hash given": {rulebookOnly()[1:], func(args ...string) *journalProcess {
			return project(append([]string{"--content-hash", hash}, args...)...)
		}},
	}
	for form, c := range forms {
		for _, other := range c.others {
			for want, apply := range map[int][]string{exit.Declined: nil, exit.Done: {"--apply"}} {
				j := c.start(append([]string{"--" + other, at}, apply...)...)
				var log porttest.Fake
				var out strings.Builder
				j.p.Runs, j.p.Stdout = log.RunLog(), &out
				if code := j.run(); code != want {
					t.Errorf("%s with --%s %v: exit %d, want %d\n%s", form, other, apply, code, want, j.told())
				}
				all := j.told() + sayOf(j) + out.String()
				for _, r := range log.Runs {
					all += fmt.Sprintf("%+v", *r)
				}
				runs := j.runs()
				if len(runs) == 0 && apply != nil {
					t.Errorf("%s with --%s: the applied run is not in the journal", form, other)
				}
				for _, r := range runs {
					all += string(r.Extra)
				}
				files, err := j.p.World.Tree.List(j.root, "", model.Every)
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range files {
					all += "\n" + f.Path + ": " + j.file(f.Path)
				}
				if strings.Contains(all, "hunter2") {
					t.Errorf("%s with --%s %v: the password is in what the run says or holds", form, other, apply)
				}
			}
		}
	}
}
