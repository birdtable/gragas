package internal

import (
	"encoding/json"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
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

// ciProofHeld is what the workflow doc does that the one proof per tree forbids: a job other than decide, the
// baseline, buildcache and the verdict that holds the actions scope (it reads run records and artifacts, which
// decide's word rests on, and another run's build cache, which buildcache alone copies in), any job that holds a
// scope of every kind or a write, and a job other than the test legs and the verdict that needs decide or reads
// its outputs (it would be skipped, or act, on decide's word).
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
		if _, ok := j.perms["actions"]; ok && !slices.Contains([]string{"decide", "baseline", "buildcache", "verdict"}, name) {
			bad = append(bad, name+" holds actions, which only decide, the baseline, buildcache and the verdict may")
		}
		reads := slices.Contains(j.needs, "decide") || strings.Contains(j.text, "needs.decide")
		if reads && name != "test" && name != "verdict" {
			bad = append(bad, name+" reads what decide decides, which only the test legs and the verdict may")
		}
	}
	return bad
}

// TestOnlyTheLegsAndTheVerdictReadWhatDecideDecides (one proof per tree): in test.yml, decide, the baseline,
// buildcache and the verdict alone hold the actions scope, no job holds a write or every scope, the workflow's
// own token reads contents alone, and only the test legs and the verdict need decide or read its outputs.
// Planted failures: a cache-save job that saves only when decide found the tree proved, a test job, landing and
// the static job each given actions: read, and a job given write-all, are each named. Risk: a job other than
// the legs skipped, or set going, by decide's word (a cache saved, or not, for a tree nobody tested), or a job
// that builds the tree and can read or delete the records decide rests on, or another run's build cache.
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
	if got := jobs["test"].needs; !slices.Equal(got, []string{"decide", "baseline", "buildcache"}) {
		t.Errorf("the test legs need %q, want decide, baseline and buildcache", got)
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
	// The jobs that build the tree and take buildcache's word, each given actions: read below its needs.
	for _, p := range []struct{ job, head string }{
		{job: "test", head: "  test:\n    needs: [decide, baseline, buildcache]\n"},
		{job: "landing", head: "  landing:\n    needs: [buildcache]\n"},
		{job: "static", head: "  static:\n    needs: [buildcache]\n"},
	} {
		job, head := p.job, p.head
		planted := strings.Replace(doc, head, head+"    permissions:\n      actions: read\n", 1)
		if planted == doc {
			t.Fatalf("test.yml's %s job does not start with %q, so actions: read cannot be planted on it", job, head)
		}
		if bad := strings.Join(ciProofHeld(t, planted), "\n"); !strings.Contains(bad, job+" holds actions") {
			t.Errorf("a %s job given actions: read: the check says\n%s", job, bad)
		}
	}
}

// TestTheLegsRunOnEveryUnprovedPushAndNeverOnATag: the test legs' condition is written once, and reads a tag,
// a tree decide found proved and a cancelled run alone; which legs run is the matrix's, held by
// TestTheTestWorkflowRunsTheJobsEachKindOfRunNeeds. decide asks gragas-dev proved on a push alone: on main as
// push, with the tree it named, and on a tag as tag, with the run's own sha and no tree, since a drain's record
// never stands for a tag. The token is given to that step alone, not to the build. Risk: legs skipped on a pull
// request or a push; a tag released on a drain's record of a tree, not main's push at its commit; or a token that
// reaches code the build runs.
func TestTheLegsRunOnEveryUnprovedPushAndNeverOnATag(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	if want := "${{ !cancelled() && !startsWith(github.ref, 'refs/tags/') && needs.decide.outputs.proved != 'true' }}"; w.Jobs["test"].If != want {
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

// ciProvedPushJobs is a push's jobs as the verdict reads them, name, end and runner, when decide found its tree
// proved and the test job did not run; ran, when given, is a leg that ran beside them.
func ciProvedPushJobs(ran string) string {
	jobs := []string{"decide\tsuccess\tr1", "test\tskipped\t", "static\tskipped\t", "landing\tskipped\t", "cache\tsuccess\tr2"}
	if ran != "" {
		jobs = append(jobs, ran)
	}
	return strings.Join(jobs, "\n")
}

// TestAPushOfATreeADrainProvedRunsNoTestLeg (one proof per tree): on main's push of a tree decide found a
// drain's green run proved, the test job does not run, so no job of the matrix does, none of the ubuntu leg's
// four shards and neither Windows nor macOS, which are the nightly's; on main's push of a tree no drain
// proved, a drain's or a builder's pull request and a red push it runs, and on a tag never. The verdict, run
// on the jobs such a push leaves, names the test job "not run: tree proved by run <id>" and is green with no
// macOS leg, and is red when any job of the matrix ran all the same, one ubuntu shard alone among them.
// Planted failures: the test job's condition with its proved term taken out runs the legs on a proved push;
// the verdict with its proved clause taken out is red on the skipped test job; the verdict with its check of
// a leg that ran taken out is green on a Windows leg and on one ubuntu shard. Risk: main's push red on legs a drain's run stands
// for, so every tag read from it is red; or a proved push that runs a leg and reads green on the drain's word.
func TestAPushOfATreeADrainProvedRunsNoTestLeg(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	cond := w.Jobs["test"].If
	for _, tc := range []struct {
		e    ciEvent
		runs bool
	}{
		{ciMain(), true},
		{ciProvedMain(), false},
		{ciTag(), false},
		{ciDrain(), true},
		{ciBuilder(), true},
		{ciLabelled(), true},
		{ciRedPush(), true},
	} {
		if got := truthy(ciExpr(t, cond, tc.e, "")); got != tc.runs {
			t.Errorf("%s: the test job runs %v, want %v", tc.e.name, got, tc.runs)
		}
	}
	planted := strings.Replace(cond, " && needs.decide.outputs.proved != 'true'", "", 1)
	if planted == cond {
		t.Fatalf("the test job's condition has no proved term to take out: %q", cond)
	}
	for _, sh := range w.Jobs["test"].Strategy.Matrix.Shard {
		if truthy(ciShardExpr(t, cond, ciProvedMain(), "ubuntu-latest", sh)) {
			t.Errorf("the ubuntu leg's %s shard runs on a proved push", sh)
		}
		if !truthy(ciShardExpr(t, planted, ciProvedMain(), "ubuntu-latest", sh)) {
			t.Errorf("with its proved term taken out, the test job's condition still skips the %s shard of a proved push: the test reads nothing", sh)
		}
	}
	if len(w.Jobs["test"].Strategy.Matrix.Shard) != 4 {
		t.Errorf("the test job's shards are %q, want the ubuntu leg's four", w.Jobs["test"].Strategy.Matrix.Shard)
	}
	vstep := stepOf(t, w.Jobs["verdict"], "every job ran and passed, and macOS on at least one pool")
	noSkip := regexp.MustCompile(`(?m)^\s*elif \[ "\$PROVED" = true \] && \[ "\$end" = skipped \].*\n.*\n`).ReplaceAllString(vstep.Run, "")
	noRan := regexp.MustCompile(`(?m)^\s*if \[ "\$legs_ran" -ne 0 \]; then\n.*\n\s*fi\n`).ReplaceAllString(vstep.Run, "")
	if noSkip == vstep.Run || noRan == vstep.Run {
		t.Fatalf("the verdict has no proved clause or no check of a leg that ran to take out:\n%s", vstep.Run)
	}
	if why := ciBashRunsScripts(t); why != "" {
		t.Logf("the verdict script is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	for _, c := range []struct {
		name, script, jobs string
		green              bool
		says               string
	}{
		{"a proved push", vstep.Run, ciProvedPushJobs(""), true, "test: not run: tree proved by run 7"},
		{"the control: a proved push on which a leg ran", vstep.Run, ciProvedPushJobs("test (windows-latest, base)\tsuccess\tr3"), false, "a test leg ran on a tree a drain proved"},
		{"the control: a proved push on which one ubuntu shard ran", vstep.Run, ciProvedPushJobs("test (ubuntu-latest, internal-b)\tsuccess\tr3"), false, "a test leg ran on a tree a drain proved"},
		{"the plant: the proved clause taken out", noSkip, ciProvedPushJobs(""), false, "test: skipped"},
		{"the plant: the check of a leg that ran taken out", noRan, ciProvedPushJobs("test (windows-latest, base)\tsuccess\tr3"), true, ""},
		{"the plant: the check of a leg that ran taken out, one ubuntu shard left running", noRan, ciProvedPushJobs("test (ubuntu-latest, internal-b)\tsuccess\tr3"), true, ""},
	} {
		// The workflow's own verdict script, with gh shadowed by a function that prints the planted
		// jobs, reaches bash on its stdin: the command line is constant.
		cmd := exec.CommandContext(t.Context(), "bash", "-s")
		cmd.Stdin = strings.NewReader("gh() { printf '%s\\n' \"$JOBS\"; }\n" + c.script)
		cmd.Env = append(configtest.Inherited(), "JOBS="+c.jobs, "GITHUB_STEP_SUMMARY="+filepath.Join(t.TempDir(), "summary"),
			"EVENT=push", "FULL=true", "RED=false", "DRAIN=false", "MAIN=true", "TAG=false", "PROVED=true", "PROVED_RUN=7")
		out, err := cmd.CombinedOutput()
		if (err == nil) != c.green || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: the verdict ended %v; want green %v, saying %q\n%s", c.name, err, c.green, c.says, out)
		}
	}
}
