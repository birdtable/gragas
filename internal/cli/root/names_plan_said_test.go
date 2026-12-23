package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// saidFrom runs the command of j under a list of one line, and is what that
// run alone says.
func saidFrom(j *journalProcess, line string, args []string) (int, string) {
	j.sc.out.SeedOutside(namesAt(), line+"\n")
	j.p.Config.NamesFile = namesAt()
	j.p.Args = args
	var out strings.Builder
	j.p.Stdout = &out
	shown, printed, told := len(j.sc.out.Shown), len(j.sc.output()), len(j.sc.diag.Said)
	code := j.run()
	var b strings.Builder
	for _, s := range j.sc.out.Shown[shown:] {
		b.WriteString(said(s))
	}
	b.WriteString(j.sc.output()[printed:])
	b.WriteString(strings.Join(j.sc.diag.Said[told:], "\n"))
	b.WriteString(out.String())
	return code, b.String()
}

// TestOptingOutSaysNoListedPluginName: the plan of init --no-agents, and the
// run that applies it, name the plugin in their own lines, and a listed name
// is not said there, on screen or under --json, by a plain line of the list or
// an anchored one.
//
// Risk: gragas's own sentence says a listed name.
func TestOptingOutSaysNoListedPluginName(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"helper", "^helper$"} {
		for how, tc := range map[string]struct {
			args  []string
			code  int
			holds string
		}{
			"plan":          {nil, exit.Declined, "take <name> out of .gragas/lock.json"},
			"plan, --json":  {[]string{"--json"}, exit.Declined, `\u003cname\u003e`},
			"apply":         {[]string{"--apply", "--confirm", "helper"}, exit.Done, "2 removed"},
			"apply, --json": {[]string{"--apply", "--confirm", "helper", "--json"}, exit.Done, `\u003cname\u003e`},
		} {
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
			}
			code, got := saidFrom(j, line, slices.Concat([]string{"init", "--no-agents", "helper"}, tc.args))
			if code != tc.code || !strings.Contains(got, tc.holds) || strings.Contains(got, "helper") {
				t.Errorf("%s, %s: exit %d, want %d, %q said and no listed name\n%s", line, how, code, tc.code, tc.holds, got)
			}
		}
	}
}

// TestUpgradeSaysNoListedNameOfAPluginNotApproved: upgrade that ends at a
// plugin not approved on this machine does not say its listed name, on screen
// or under --json.
//
// Risk: the refusal says a listed name.
func TestUpgradeSaysNoListedNameOfAPluginNotApproved(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"helper", "^helper$"} {
		for how, tc := range map[string]struct {
			args  []string
			holds string
		}{
			"screen": {nil, "the harness plugin <name> 1.0.0 is not approved"},
			"--json": {[]string{"--json"}, `the harness plugin \u003cname\u003e 1.0.0 is not approved`},
		} {
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
			}
			nextRelease(t, j)
			seedPlugin(j, harnessManifest([]byte("changed")), []byte("changed"))
			code, got := saidFrom(j, line, slices.Concat([]string{"upgrade", "--apply"}, tc.args))
			if code != exit.NotReady || !strings.Contains(got, tc.holds) || strings.Contains(got, "helper") {
				t.Errorf("%s, %s: exit %d, want not ready, %q said and no listed name\n%s", line, how, code, tc.holds, got)
			}
		}
	}
}
