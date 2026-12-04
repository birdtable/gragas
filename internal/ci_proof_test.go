package internal

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// ciGrant is the part of a workflow job that says what it may read and what it is given: its needs (a name or a
// list), its permissions (a map, or read-all or write-all), and the whole job as read, for the expressions that
// read another job's outputs.
type ciGrant struct {
	needs []string
	perms map[string]string
	all   string // every scope at once: "read-all" or "write-all", "" when the job lists them
	text  string
}

// ciDocInto decodes the workflow doc into v as workflowInto decodes a file: through internal/ordered, the one
// package that imports the YAML library, then its JSON into v's json fields.
func ciDocInto(t *testing.T, doc string, v any) {
	t.Helper()
	tree, err := ordered.ParseTextKeys([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(ordered.JSON(tree, 0)), v); err != nil {
		t.Fatal(err)
	}
}

// ciGrantsOf reads the grants of the jobs of the workflow doc.
func ciGrantsOf(t *testing.T, doc string) map[string]ciGrant {
	t.Helper()
	var w struct {
		Jobs map[string]json.RawMessage `json:"jobs"`
	}
	ciDocInto(t, doc, &w)
	jobs := make(map[string]ciGrant, len(w.Jobs))
	for name, raw := range w.Jobs {
		var j struct {
			Needs       json.RawMessage `json:"needs"`
			Permissions json.RawMessage `json:"permissions"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			t.Fatalf("job %s: %v", name, err)
		}
		job := ciGrant{text: string(raw)}
		if len(j.Needs) != 0 {
			var one string
			if json.Unmarshal(j.Needs, &one) == nil {
				job.needs = []string{one}
			} else if err := json.Unmarshal(j.Needs, &job.needs); err != nil {
				t.Fatalf("job %s's needs: %v", name, err)
			}
		}
		if len(j.Permissions) != 0 {
			if json.Unmarshal(j.Permissions, &job.all) != nil {
				if err := json.Unmarshal(j.Permissions, &job.perms); err != nil {
					t.Fatalf("job %s's permissions: %v", name, err)
				}
			}
		}
		jobs[name] = job
	}
	return jobs
}

// ciProofHeld is what the workflow doc does that the one proof per tree forbids: a job other than decide and
// the verdict that holds the actions scope (it reads run records and artifacts, which decide's word rests on),
// any job that holds a scope of every kind or a write, and a job other than the test legs and the verdict that
// needs decide or reads its outputs (it would be skipped, or act, on decide's word).
func ciProofHeld(t *testing.T, doc string) []string {
	t.Helper()
	var bad []string
	jobs := ciGrantsOf(t, doc)
	for _, name := range slices.Sorted(maps.Keys(jobs)) {
		j := jobs[name]
		if j.all != "" {
			bad = append(bad, name+" holds "+j.all)
		}
		for scope, level := range j.perms {
			if level != "read" && level != "none" {
				bad = append(bad, name+" holds "+scope+": "+level)
			}
		}
		if _, ok := j.perms["actions"]; ok && name != "decide" && name != "verdict" && name != "baseline" {
			bad = append(bad, name+" holds actions, which only decide, the baseline and the verdict may")
		}
		reads := slices.Contains(j.needs, "decide") || strings.Contains(j.text, "needs.decide")
		if reads && name != "test" && name != "verdict" {
			bad = append(bad, name+" reads what decide decides, which only the test legs and the verdict may")
		}
	}
	return bad
}

// TestOnlyTheLegsAndTheVerdictReadWhatDecideDecides (one proof per tree): in test.yml, decide and the verdict
// alone hold the actions scope, no job holds a write or every scope, the workflow's own token reads contents
// alone, and only the test legs and the verdict need decide or read its outputs. Planted failures: a cache-save
// job that saves only when decide found the tree proved, a test job given actions: read, and a job given
// write-all, are each named. Risk: a job other than the legs skipped, or set going, by decide's word (a cache
// saved, or not, for a tree nobody tested), or a job that can read or delete the records decide rests on.
func TestOnlyTheLegsAndTheVerdictReadWhatDecideDecides(t *testing.T) {
	t.Parallel()
	doc := read(t, ".github/workflows/test.yml")
	if bad := ciProofHeld(t, doc); len(bad) != 0 {
		t.Errorf("test.yml:\n%s", strings.Join(bad, "\n"))
	}
	var top struct {
		Permissions map[string]string `json:"permissions"`
	}
	ciDocInto(t, doc, &top)
	if want := map[string]string{"contents": "read"}; !maps.Equal(top.Permissions, want) {
		t.Errorf("the workflow's token holds %v, want %v", top.Permissions, want)
	}
	jobs := ciGrantsOf(t, doc)
	if _, ok := jobs["decide"]; !ok {
		t.Fatal("test.yml has no decide job")
	}
	if got := jobs["test"].needs; !slices.Equal(got, []string{"decide", "baseline"}) {
		t.Errorf("the test legs need %q, want decide and baseline", got)
	}
	for _, tc := range []struct {
		name, job, want string
	}{
		{"a cache-save job that reads decide", `
  cache-save:
    needs: [decide]
    if: ${{ needs.decide.outputs.proved != 'true' }}
    runs-on: ubuntu-latest
    steps:
      - run: echo save
`, "cache-save reads what decide decides"},
		{"a cache-save job that reads decide through its if alone", `
  cache-save:
    needs: [test]
    if: ${{ always() && needs.decide.outputs.proved == 'true' }}
    runs-on: ubuntu-latest
    steps:
      - run: echo save
`, "cache-save reads what decide decides"},
		{"a job given write-all", `
  publish:
    runs-on: ubuntu-latest
    permissions: write-all
    steps:
      - run: echo publish
`, "publish holds write-all"},
	} {
		planted := strings.Replace(doc, "\njobs:\n", "\njobs:"+tc.job, 1)
		if planted == doc {
			t.Fatal("test.yml has no jobs: line to plant a job under")
		}
		if bad := strings.Join(ciProofHeld(t, planted), "\n"); !strings.Contains(bad, tc.want) {
			t.Errorf("%s: the check says\n%s\nwant it to name %q", tc.name, bad, tc.want)
		}
	}
	planted := strings.Replace(doc, "  test:\n    needs: [decide, baseline]\n", "  test:\n    needs: [decide, baseline]\n    permissions:\n      actions: read\n", 1)
	if planted == doc {
		t.Fatal("test.yml's test job does not start with needs: [decide, baseline], so actions: read cannot be planted on it")
	}
	if bad := strings.Join(ciProofHeld(t, planted), "\n"); !strings.Contains(bad, "test holds actions") {
		t.Errorf("a test job given actions: read: the check says\n%s", bad)
	}
}

// TestTheLegsRunOnEveryPushAndNeverOnATag: the test legs' condition is written once, and reads a tag and a
// cancelled run alone; which legs run is the matrix's, held by TestTheTestWorkflowRunsTheJobsEachKindOfRunNeeds,
// so a tree a drain proved still runs Windows and macOS. decide asks gragas-dev proved on a push alone: on main as
// push, with the tree it named, and on a tag as tag, with the run's own sha and no tree, since a drain's record
// never stands for a tag. The token is given to that step alone, not to the build. Risk: legs skipped on a pull
// request or a push; a tag released on a drain's record, which ran no Windows or macOS leg; or a token that reaches
// code the build runs.
func TestTheLegsRunOnEveryPushAndNeverOnATag(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	if want := "${{ !cancelled() && !startsWith(github.ref, 'refs/tags/') }}"; w.Jobs["test"].If != want {
		t.Errorf("the test legs' condition is\n%s\nwant\n%s", w.Jobs["test"].If, want)
	}
	var proved, tokens int
	for _, s := range w.Jobs["decide"].Steps {
		if _, ok := s.Env["GH_TOKEN"]; ok {
			tokens++
		}
		if s.ID != "proved" {
			continue
		}
		proved++
		if s.If != "github.event_name == 'push'" {
			t.Errorf("decide's proved step runs on %q, want a push alone", s.If)
		}
		for k, v := range map[string]string{
			"GH_TOKEN": "${{ github.token }}",
			"REPO":     "${{ github.repository }}",
			"TREE":     "${{ steps.tree.outputs.tree }}",
			"SHA":      "${{ github.sha }}",
			"TAG":      "${{ startsWith(github.ref, 'refs/tags/') }}",
		} {
			if s.Env[k] != v {
				t.Errorf("decide's proved step's %s is %q, want %q", k, s.Env[k], v)
			}
		}
		for _, line := range []string{
			`proved --on tag --repo "$REPO" --sha "$SHA" >> "$GITHUB_OUTPUT"`,
			`proved --on push --repo "$REPO" --tree "$TREE" >> "$GITHUB_OUTPUT"`,
		} {
			if !strings.Contains(s.Run, line) {
				t.Errorf("decide's proved step does not run %q", line)
			}
		}
		if strings.Contains(s.Run, `--on tag --repo "$REPO" --tree`) {
			t.Error("decide's proved step gives a tag a tree, which a drain's record would answer")
		}
	}
	if proved != 1 || tokens != 1 {
		t.Errorf("decide has %d proved steps and %d steps given the token, want one, the same", proved, tokens)
	}
}
