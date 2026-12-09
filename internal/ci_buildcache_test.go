package internal

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// ciBuildCacheFound is what a job that takes Go's build cache passes the tools action as
// build-cache, word for word: buildcache's word that it copied main's into this run.
const ciBuildCacheFound = "${{ needs.buildcache.outputs.found }}"

// ciToolsActionFile is the tools action every job of test.yml runs.
const ciToolsActionFile = ".github/actions/tools/action.yml"

// ciBuildCacheJob is the part of test.yml's buildcache job that says what it may read and what it
// hands on.
type ciBuildCacheJob struct {
	If          string            `json:"if"`
	Permissions map[string]string `json:"permissions"`
	Outputs     map[string]string `json:"outputs"`
	Steps       []ciStep          `json:"steps"`
}

// ciFlowStep is a step of any workflow, or of the tools action, as far as it moves a cache or an
// artifact.
type ciFlowStep struct {
	Name string  `json:"name"`
	Run  string  `json:"run"`
	Uses string  `json:"uses"`
	With ciTexts `json:"with"`
}

// ciFlows is every job's steps, by file and job: every workflow, and the tools action as the file of
// its action.yml, whose one job is ciToolsActionJob.
type ciFlows map[string]map[string][]ciFlowStep

// ciToolsActionJob names the tools action's steps in ciFlows, as one job of its own.
const ciToolsActionJob = "the action's steps"

// TestGoBuildCacheComesFromMainsPushRunAlone: Go's build cache reaches a job of test.yml only as
// the artifact of main's push. Its cache job packs what its cold tools step built and the one warm
// step, which runs the static members' vet and lint from main's tree, left, and nothing else,
// and uploads it as gocache-main, the one upload of a build cache in any workflow; no step of any
// workflow puts it in the Actions cache. buildcache, which holds actions: read alone, has no
// condition, checks nothing out and builds nothing, finds main's run from GitHub's record (test.yml,
// a push, branch main, this repository, success), and copies its one gocache-main into this run as
// gocache, or on any doubt nothing. The tools action downloads gocache from this run alone, after go
// mod verify and before the build, on Linux under restore and build-cache 'true', and clears what does
// not unpack. ci_proof_test holds that no other job holds the actions scope. Planted failures, each
// red here: buildcache given actions: write, a checkout, a condition, a build, or its relay unguarded;
// its script without the check of the run, which then takes a dispatch's; the download off Linux,
// from another run or repository, or after the build; the unpack that does not clear; a gocache-main
// upload in landing, a go-build path in an Actions cache, a gh run download or a gocache-main download
// in the static job, a build in the cache job before the pack, and the warm step given any command
// but task's vet-linux vet-other lint. release.yml's goreleaser alone,
// by name, may point GOCACHE at a new folder under RUNNER_TEMP for its cold second build; red are
// that step pointed at gocache or at RUNNER_TEMP's parent, a tar into its GOCACHE or its folder, an
// unpack, a download or a fill by the bare name into the folder before it, and its form in the
// static job. Risk: an object built from a pull
// request's head, by a dispatch on main or a cache any job on main may write, run unchecked by every
// later run.
func TestGoBuildCacheComesFromMainsPushRunAlone(t *testing.T) {
	t.Parallel()
	var w struct {
		Jobs map[string]ciBuildCacheJob `json:"jobs"`
	}
	workflowInto(t, ".github/workflows/test.yml", &w)
	job, ok := w.Jobs["buildcache"]
	if !ok {
		t.Fatal("test.yml has no buildcache job")
	}
	var a ciAction
	workflowInto(t, ciToolsActionFile, &a)
	t.Run("the buildcache job", func(t *testing.T) {
		t.Parallel()
		ciBuildCacheJobHeld(t, job)
	})
	t.Run("the find script", func(t *testing.T) {
		t.Parallel()
		ciBuildCacheFindHeld(t, stepOf(t, ciJob{Steps: job.Steps}, "find main's build cache"))
	})
	t.Run("the tools action", func(t *testing.T) {
		t.Parallel()
		ciBuildCacheActionHeld(t, a.Runs.Steps)
	})
	t.Run("who writes and reads it", func(t *testing.T) {
		t.Parallel()
		ciBuildCacheFlowHeld(t, ciFlowsOf(t))
	})
}

// ciBuildCacheJobHeld: buildcache is as ciBuildCacheJobFaults wants it, and each plant made of it
// is found.
func ciBuildCacheJobHeld(t *testing.T, job ciBuildCacheJob) {
	t.Helper()
	for _, f := range ciBuildCacheJobFaults(job) {
		t.Error(f)
	}
	plant := func(name string, change func(j *ciBuildCacheJob)) {
		p := job
		p.Permissions = maps.Clone(job.Permissions)
		p.Outputs = maps.Clone(job.Outputs)
		p.Steps = slices.Clone(job.Steps)
		change(&p)
		if len(ciBuildCacheJobFaults(p)) == 0 {
			t.Errorf("the plant %s: no fault found", name)
		}
	}
	plant("actions: write", func(j *ciBuildCacheJob) { j.Permissions = map[string]string{"actions": "write"} })
	plant("contents: read beside actions", func(j *ciBuildCacheJob) {
		j.Permissions = map[string]string{"actions": "read", "contents": "read"}
	})
	plant("a checkout", func(j *ciBuildCacheJob) {
		j.Steps = append([]ciStep{{Uses: "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"}}, j.Steps...)
	})
	plant("a condition on the job", func(j *ciBuildCacheJob) { j.If = "github.event_name == 'push'" })
	plant("a build in the find step", func(j *ciBuildCacheJob) {
		if len(j.Steps) > 0 {
			j.Steps[0].Run += "\ngo build ./...\n"
		}
	})
	plant("the relay unguarded", func(j *ciBuildCacheJob) {
		for i := range j.Steps {
			if j.Steps[i].ID == "relay" {
				j.Steps[i].If = ""
			}
		}
	})
}

// ciBuildCacheJobFaults is what lets buildcache reach other than main's build cache, or reach code:
// a condition (the jobs that take its word need it, so a skipped buildcache skips them), any grant
// but actions: read, an output but found from the relay, a step but find and relay, a find step that
// takes other than the token and the repository, asks GitHub for other than a push run of test.yml on
// main that passed, or builds, and a relay of other than the archive, or not guarded by find's run.
func ciBuildCacheJobFaults(job ciBuildCacheJob) []string {
	var f []string
	if job.If != "" {
		f = append(f, fmt.Sprintf("buildcache runs only if %s: the jobs that take its word need it, so a skipped buildcache skips them", job.If))
	}
	if want := map[string]string{"actions": "read"}; !maps.Equal(job.Permissions, want) {
		f = append(f, fmt.Sprintf("buildcache holds %v; want actions: read alone", job.Permissions))
	}
	if want := map[string]string{"found": "${{ steps.relay.outputs.artifact-id != '' }}"}; !maps.Equal(job.Outputs, want) {
		f = append(f, fmt.Sprintf("buildcache's outputs are %v; want found, from the relay's artifact-id alone", job.Outputs))
	}
	if len(job.Steps) != 2 {
		return append(f, fmt.Sprintf("buildcache has %d steps; want find and relay alone, no checkout and no build", len(job.Steps)))
	}
	find, relay := job.Steps[0], job.Steps[1]
	if find.ID != "find" || find.Uses != "" {
		f = append(f, fmt.Sprintf("buildcache's first step is %q (id %q, uses %q); want find, a script", find.Name, find.ID, find.Uses))
	}
	if want := (ciTexts{"GH_TOKEN": "${{ github.token }}", "REPO": "${{ github.repository }}"}); !maps.Equal(find.Env, want) {
		f = append(f, fmt.Sprintf("the find step's env is %v; want the token and this repository alone", find.Env))
	}
	if !strings.Contains(find.Run, `"repos/$REPO/actions/workflows/test.yml/runs?event=push&branch=main&status=success&per_page=1"`) {
		f = append(f, "the find step does not ask GitHub for the newest push run of test.yml on main that passed")
	}
	if regexp.MustCompile(`(^|[\s;&|(])(go|git|task|make|pnpm|npm|npx|node)\s`).MatchString(find.Run) {
		f = append(f, "the find step runs a build or a checkout tool; buildcache holds the actions scope, and reaches no code of the tree")
	}
	if relay.ID != "relay" || !strings.HasPrefix(relay.Uses, "actions/upload-artifact@") || relay.If != "steps.find.outputs.run != ''" ||
		relay.With["name"] != "gocache" || relay.With["path"] != "${{ runner.temp }}/gocache/gocache.tar.zst" {
		f = append(f, fmt.Sprintf("buildcache's relay (id %q, uses %q, if %q, with %v) is not the upload of the archive as gocache, only when find named a run",
			relay.ID, relay.Uses, relay.If, relay.With))
	}
	return f
}

// ciFakeGh shadows gh for the find step: the record of runs prints $RUNS, the count of a run's
// gocache-main prints $ARTIFACTS, and a download writes the files $FILES names. $FAIL names the call
// that fails. Any other call fails, so a script that asks GitHub for more is red.
const ciFakeGh = `gh() {
  case "$1 $2" in
  "api repos/$REPO/actions/workflows/test.yml/runs?"*)
    [ "$FAIL" != runs ] || return 1
    [ -z "$RUNS" ] || printf '%s\n' "$RUNS"
    ;;
  "api repos/$REPO/actions/runs/"*)
    printf '%s\n' "$ARTIFACTS"
    ;;
  "run download")
    [ "$FAIL" != download ] || return 1
    [ "$7" = gocache-main ] || return 1
    mkdir -p "$9"
    for f in $FILES; do : > "$9/$f"; done
    ;;
  *)
    echo "gh $*: a call the find step does not make" >&2
    return 1
    ;;
  esac
}
`

// ciBuildCacheFindHeld runs the find step's own script under bash, gh shadowed, as GitHub runs it
// (bash -eo pipefail): main's push run is found, and every doubt ends the step green with no run
// named, so the jobs build cold. With its check of the run cut out, it takes a dispatch's run.
func ciBuildCacheFindHeld(t *testing.T, find ciStep) {
	t.Helper()
	cut := regexp.MustCompile(`(?m)^\[ "\$event .*\n.*\n`).ReplaceAllString(find.Run, "")
	if cut == find.Run {
		t.Fatalf("the plant took nothing out of the find script's check of the run:\n%s", find.Run)
	}
	if why := ciBashRunsScripts(t); why != "" {
		t.Logf("the find script is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	const repo = "birdtable/gragas"
	mainRun := []string{"101", "push", "main", ".github/workflows/test.yml", repo, "success"}
	with := func(field int, v string) string {
		r := slices.Clone(mainRun)
		r[field] = v
		return strings.Join(r, "\t")
	}
	main := strings.Join(mainRun, "\t")
	dispatch := with(1, "workflow_dispatch")
	for _, c := range []struct {
		name, script, runs, artifacts, files, fail string
		found                                      bool
	}{
		{"main's push run", find.Run, main, "1", "gocache.tar.zst", "", true},
		{"a dispatch on main", find.Run, dispatch, "1", "gocache.tar.zst", "", false},
		{"a push to another branch", find.Run, with(2, "red/x"), "1", "gocache.tar.zst", "", false},
		{"another workflow's run", find.Run, with(3, ".github/workflows/pre-check.yml"), "1", "gocache.tar.zst", "", false},
		{"another repository's run", find.Run, with(4, "someone/gragas"), "1", "gocache.tar.zst", "", false},
		{"a run that failed", find.Run, with(5, "failure"), "1", "gocache.tar.zst", "", false},
		{"two runs", find.Run, main + "\n" + with(0, "102"), "1", "gocache.tar.zst", "", false},
		{"no run", find.Run, "", "1", "gocache.tar.zst", "", false},
		{"the record unread", find.Run, main, "1", "gocache.tar.zst", "runs", false},
		{"no artifact", find.Run, main, "0", "gocache.tar.zst", "", false},
		{"two artifacts", find.Run, main, "2", "gocache.tar.zst", "", false},
		{"a download that failed", find.Run, main, "1", "gocache.tar.zst", "download", false},
		{"the archive beside another file", find.Run, main, "1", "gocache.tar.zst other", "", false},
		{"the plant: the check of the run cut out, on a dispatch", cut, dispatch, "1", "gocache.tar.zst", "", true},
	} {
		dir := t.TempDir()
		output := filepath.Join(dir, "output")
		// The step's own script reaches bash on its stdin: the command line is constant.
		cmd := exec.CommandContext(t.Context(), "bash", "-s")
		cmd.Stdin = strings.NewReader("set -eo pipefail\n" + ciFakeGh + c.script)
		cmd.Env = append(configtest.Inherited(), "REPO="+repo, "RUNNER_TEMP="+dir, "GITHUB_OUTPUT="+output,
			"RUNS="+c.runs, "ARTIFACTS="+c.artifacts, "FILES="+c.files, "FAIL="+c.fail)
		log, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s: the find step failed, %v; a doubt must end it green, so the jobs build cold\n%s", c.name, err, log)
			continue
		}
		got, err := os.ReadFile(output)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if found := strings.Contains(string(got), "run=101\n"); found != c.found {
			t.Errorf("%s: the find step names run 101 %v; want %v\n%s", c.name, found, c.found, log)
		}
	}
}

// ciBuildCacheActionHeld: the tools action is as ciBuildCacheActionFaults wants it, and each plant
// made of it is found.
func ciBuildCacheActionHeld(t *testing.T, steps []ciStep) {
	t.Helper()
	for _, f := range ciBuildCacheActionFaults(t, steps) {
		t.Error(f)
	}
	d := slices.IndexFunc(steps, func(st ciStep) bool { return strings.HasPrefix(st.Uses, "actions/download-artifact@") })
	u := slices.IndexFunc(steps, func(st ciStep) bool { return strings.Contains(st.Run, "GOCACHE") })
	if d < 0 || u < 0 {
		t.Fatal("the action has no download or no unpack of Go's build cache to plant in")
	}
	plant := func(name string, change func([]ciStep) []ciStep) {
		planted := change(slices.Clone(steps))
		if len(ciBuildCacheActionFaults(t, planted)) == 0 {
			t.Errorf("the plant %s: no fault found", name)
		}
	}
	withAlso := func(key, v string) func([]ciStep) []ciStep {
		return func(s []ciStep) []ciStep {
			s[d].With = maps.Clone(s[d].With)
			s[d].With[key] = v
			return s
		}
	}
	plant("the download off Linux", func(s []ciStep) []ciStep {
		s[d].If = strings.Replace(s[d].If, "runner.os == 'Linux' && ", "", 1)
		return s
	})
	plant("the download from another run", withAlso("run-id", "${{ github.event.workflow_run.id }}"))
	plant("the download from another repository", withAlso("repository", "someone/gragas"))
	plant("the download with a token", withAlso("github-token", "${{ github.token }}"))
	plant("the download after the build", func(s []ciStep) []ciStep {
		st := s[d]
		return append(slices.Delete(s, d, d+1), st)
	})
	plant("the unpack that does not clear", func(s []ciStep) []ciStep {
		s[u].Run = strings.ReplaceAll(s[u].Run, "go clean -cache", "true")
		return s
	})
}

// ciBuildCacheActionFaults is what lets the tools action take a build cache it should not: other
// than one download, of the artifact gocache of this run alone (no run-id, repository or token), and
// one unpack after it; either before go mod verify or after the build; either off Linux, under
// restore 'false' or without build-cache 'true'; an unpack not guarded by the download's outcome, or
// one that leaves in place what did not unpack.
func ciBuildCacheActionFaults(t *testing.T, steps []ciStep) []string {
	t.Helper()
	var f []string
	at := func(match func(ciStep) bool) []int {
		var out []int
		for i, st := range steps {
			if match(st) {
				out = append(out, i)
			}
		}
		return out
	}
	downloads := at(func(st ciStep) bool { return strings.HasPrefix(st.Uses, "actions/download-artifact@") })
	unpacks := at(func(st ciStep) bool { return strings.Contains(st.Run, "GOCACHE") })
	if len(downloads) != 1 || len(unpacks) != 1 {
		return append(f, fmt.Sprintf("the action downloads in %d steps and unpacks Go's build cache in %d; want one of each", len(downloads), len(unpacks)))
	}
	d, u := downloads[0], unpacks[0]
	v := slices.IndexFunc(steps, func(st ciStep) bool { return st.Name == "verify the modules" })
	tools := slices.IndexFunc(steps, func(st ciStep) bool { return st.Name == "tools" })
	if v < 0 || v >= d || d >= u || u >= tools {
		f = append(f, fmt.Sprintf("the action verifies at step %d, downloads at %d, unpacks at %d and builds at %d; want them in that order", v, d, u, tools))
	}
	dl := steps[d]
	if keys := slices.Sorted(maps.Keys(dl.With)); !slices.Equal(keys, []string{"name", "path"}) || dl.With["name"] != "gocache" {
		f = append(f, fmt.Sprintf("the action's download takes %v; want name gocache and a path alone, so only this run's artifact is read", dl.With))
	}
	if dl.ID == "" || !strings.Contains(steps[u].If, "steps."+dl.ID+".outcome == 'success'") {
		f = append(f, fmt.Sprintf("the unpack runs if %q, not only when the download (id %q) succeeded", steps[u].If, dl.ID))
	}
	if !strings.Contains(steps[u].Run, "go clean -cache") {
		f = append(f, "the unpack does not clear a build cache that did not unpack")
	}
	for _, leg := range []string{"ubuntu-latest", "windows-latest", "macos-latest"} {
		for _, restore := range []string{"true", "false"} {
			for _, bc := range []string{"true", "false"} {
				want := leg == "ubuntu-latest" && restore == "true" && bc == "true"
				in := map[string]string{"restore": restore, "build-cache": bc}
				for _, i := range []int{d, u} {
					if got := truthy(ciExprIn(t, steps[i].If, ciBuilder(), leg, in)); got != want {
						f = append(f, fmt.Sprintf("the action's step %q on %s, restore %s, build-cache %s: runs %v; want %v", steps[i].Name, leg, restore, bc, got, want))
					}
				}
			}
		}
	}
	return f
}

// ciFlowsOf reads the steps of every workflow and of the tools action.
func ciFlowsOf(t *testing.T) ciFlows {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	flows := ciFlows{}
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".yml") && !strings.HasSuffix(e.Name(), ".yaml")) {
			continue
		}
		name := ".github/workflows/" + e.Name()
		var w struct {
			Jobs map[string]struct {
				Steps []ciFlowStep `json:"steps"`
			} `json:"jobs"`
		}
		workflowInto(t, name, &w)
		jobs := map[string][]ciFlowStep{}
		for j, job := range w.Jobs {
			jobs[j] = job.Steps
		}
		flows[name] = jobs
	}
	var a struct {
		Runs struct {
			Steps []ciFlowStep `json:"steps"`
		} `json:"runs"`
	}
	workflowInto(t, ciToolsActionFile, &a)
	flows[ciToolsActionFile] = map[string][]ciFlowStep{ciToolsActionJob: a.Runs.Steps}
	return flows
}

// ciBuildCacheFlowHeld: the workflows and the action are as ciBuildCacheFlowFaults wants them, and
// each plant made of them is found.
func ciBuildCacheFlowHeld(t *testing.T, flows ciFlows) {
	t.Helper()
	for _, f := range ciBuildCacheFlowFaults(flows) {
		t.Error(f)
	}
	const test = ".github/workflows/test.yml"
	changed := func(change func(c ciFlows)) ciFlows {
		c := ciFlows{}
		for file, jobs := range flows {
			c[file] = map[string][]ciFlowStep{}
			for j, s := range jobs {
				c[file][j] = slices.Clone(s)
			}
		}
		change(c)
		return c
	}
	plant := func(name string, change func(c ciFlows)) {
		if len(ciBuildCacheFlowFaults(changed(change))) == 0 {
			t.Errorf("the plant %s: no fault found", name)
		}
	}
	add := func(job string, st ciFlowStep) func(ciFlows) {
		return func(c ciFlows) { c[test][job] = append(c[test][job], st) }
	}
	plant("a gocache-main upload in landing", add("landing", ciFlowStep{Name: "keep", Uses: "actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9",
		With: ciTexts{"name": "gocache-main", "path": "${{ runner.temp }}/gocache.tar.zst"}}))
	plant("a go-build path in an Actions cache", add("static", ciFlowStep{Name: "restore", Uses: "actions/cache/restore@55cc8345863c7cc4c66a329aec7e433d2d1c52a9",
		With: ciTexts{"path": "~/.cache/go-build", "key": "k"}}))
	plant("a gh run download in the static job", add("static", ciFlowStep{Name: "fetch", Run: "gh run download 1 --name gocache-main\n"}))
	plant("a gocache-main download in the static job", add("static", ciFlowStep{Name: "fetch", Uses: "actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333",
		With: ciTexts{"name": "gocache-main", "run-id": "1"}}))
	// The cold build, admitted by name, is held clean by the faults of the tree itself, above. Each
	// change below to it, or its form anywhere else, is a fault.
	at := func(s []ciFlowStep) int {
		return slices.IndexFunc(s, func(st ciFlowStep) bool { return st.Name == ciColdStep })
	}
	coldStep := func(change func(run string) string) func(ciFlows) {
		return func(c ciFlows) {
			if i := at(c[ciColdFile][ciColdJob]); i >= 0 {
				c[ciColdFile][ciColdJob][i].Run = change(c[ciColdFile][ciColdJob][i].Run)
			}
		}
	}
	before := func(st ciFlowStep) func(ciFlows) {
		return func(c ciFlows) {
			if i := at(c[ciColdFile][ciColdJob]); i >= 0 {
				c[ciColdFile][ciColdJob] = slices.Insert(c[ciColdFile][ciColdJob], i, st)
			}
		}
	}
	plant("the cold build pointed at the unpacked gocache", coldStep(func(run string) string {
		return strings.ReplaceAll(run, "$RUNNER_TEMP/cache-b", "$RUNNER_TEMP/gocache")
	}))
	plant("a tar into GOCACHE in the cold build", coldStep(func(run string) string {
		return strings.Replace(run, "export GOCACHE\n", "export GOCACHE\ntar -xf x.tar -C \"$GOCACHE\"\n", 1)
	}))
	plant("a tar into the cold folder by its path in the cold build", coldStep(func(run string) string {
		return strings.Replace(run, "export GOCACHE\n", "export GOCACHE\ntar -xf x.tar -C \"$RUNNER_TEMP/cache-b\"\n", 1)
	}))
	plant("the cold build pointed at RUNNER_TEMP's parent", coldStep(func(run string) string {
		return strings.ReplaceAll(run, "$RUNNER_TEMP/cache-b", "$RUNNER_TEMP/..")
	}))
	plant("a fill of the cold folder by its bare name before the cold build", before(ciFlowStep{Name: "unpack", Run: "cd \"$RUNNER_TEMP\"\ntar -xf x.tar cache-b\n"}))
	plant("an unpack into the cold folder before the cold build", before(ciFlowStep{Name: "unpack", Run: "tar -xf x.tar -C \"$RUNNER_TEMP/cache-b\"\n"}))
	plant("a download into the cold folder before the cold build", before(ciFlowStep{Name: "fetch", Uses: "actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333",
		With: ciTexts{"name": "objects", "path": "${{ runner.temp }}/cache-b"}}))
	plant("the cold build's form in the static job", add("static", ciFlowStep{Name: ciColdStep, Run: "GOCACHE=\"$RUNNER_TEMP/cache-b\"\nexport GOCACHE\n"}))
	plant("the warm step with another command", func(c ciFlows) {
		s := slices.Clone(c[test]["cache"])
		for i := range s {
			if s[i].Name == ciWarmStep {
				s[i].Run += "\ngo build ./...\n"
			}
		}
		c[test]["cache"] = s
	})
	plant("a build in the cache job before the pack", func(c ciFlows) {
		s := c[test]["cache"]
		if p := slices.IndexFunc(s, func(st ciFlowStep) bool { return st.Name == "pack Go's build cache" }); p >= 0 {
			c[test]["cache"] = slices.Insert(s, p, ciFlowStep{Name: "build", Run: "go build ./...\n"})
		}
	})
}

// The cache job's one step between its cold tools step and its pack: the static members' go vet of
// five systems and its lint, run once from main's tree, so the artifact holds their objects.
//
// ciWarmTool is the pinned task program as the workflow's step names it, with the step's leading dot and slash apart:
// the tests' scan for a bare lookup of a pinned tool reads source for a quoted path of that form, and this is workflow
// text the guard compares, not a lookup.
const (
	ciWarmTool = ".tools/bin/task"
	ciWarmStep = "warm Go's build cache with the static members' builds"
	ciWarmRun  = "./" + ciWarmTool + " vet-linux vet-other lint"
)

// The cold build is the one step but find, the pack and the unpack whose script may name GOCACHE:
// release.yml's goreleaser, whose second build points it at a new folder so the two builds share
// nothing.
const (
	ciColdFile = ".github/workflows/release.yml"
	ciColdJob  = "build"
	ciColdStep = "goreleaser"
)

// ciColdBuildFaults is the cold build's script less its lines that point GOCACHE at a new folder,
// ciColdGoCache, and a fault for each step of its job that names one of those folders, itself
// included, and for a second step of its name.
func ciColdBuildFaults(flows ciFlows, names *regexp.Regexp) (string, []string) {
	steps := flows[ciColdFile][ciColdJob]
	i := slices.IndexFunc(steps, func(st ciFlowStep) bool { return st.Name == ciColdStep })
	if i < 0 {
		return "", nil
	}
	var f []string
	if slices.ContainsFunc(steps[i+1:], func(st ciFlowStep) bool { return st.Name == ciColdStep }) {
		f = append(f, fmt.Sprintf("%s: job %q has two steps %q; the cold build is one", ciColdFile, ciColdJob, ciColdStep))
	}
	rest, folders := ciColdGoCache(steps[i].Run, names)
	for j, st := range steps {
		texts := append([]string{st.Run}, slices.Collect(maps.Values(st.With))...)
		if j == i {
			texts[0] = rest
		}
		for _, d := range folders {
			// The name as a word, so a cd into RUNNER_TEMP and a fill by the bare name is seen.
			word := regexp.MustCompile(`(?:^|[^A-Za-z0-9._-])` + regexp.QuoteMeta(d) + `(?:$|[^A-Za-z0-9._-])`)
			if slices.ContainsFunc(texts, word.MatchString) {
				f = append(f, fmt.Sprintf("%s: job %q: step %q names %q, the new folder of %q's GOCACHE; nothing may fill it", ciColdFile, ciColdJob, st.Name, d, ciColdStep))
			}
		}
	}
	return rest, f
}

// ciColdGoCacheLine is a line of a script that points GOCACHE at a new folder of the job's own:
// GOCACHE="$RUNNER_TEMP/<name>", quoted, alone on its line and maybe exported, or a bare export
// GOCACHE. The name is one level and starts with no dot, so neither .. nor a hidden folder passes.
// The folder's name is its one group, empty for the bare export.
var ciColdGoCacheLine = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?GOCACHE="\$RUNNER_TEMP/([A-Za-z0-9_-][A-Za-z0-9._-]*)"[ \t]*$|^[ \t]*export[ \t]+GOCACHE[ \t]*$`)

// ciColdGoCache is a script less each ciColdGoCacheLine whose folder is not named for Go's build
// cache, and the folders those lines name. The rest is read as any script is, so a tar or a copy
// into GOCACHE in the same step still names it and is found; ciColdBuildFaults holds that no step
// of the job names the folders.
func ciColdGoCache(run string, names *regexp.Regexp) (string, []string) {
	var folders []string
	rest := ciColdGoCacheLine.ReplaceAllStringFunc(run, func(line string) string {
		m := ciColdGoCacheLine.FindStringSubmatch(line)
		if m[1] != "" && names.MatchString(m[1]) {
			return line
		}
		if m[1] != "" {
			folders = append(folders, m[1])
		}
		return ""
	})
	return rest, folders
}

// ciBuildCacheFlowFaults is what lets a build cache into the runs of test.yml past main's cold cache
// job and buildcache: an Actions cache that names it, an upload of it but the cache job's
// gocache-main and buildcache's gocache, a download of it in a workflow, a step but find, the pack
// and the unpack that runs with it or with main's copy (the cold build may point GOCACHE at a new
// folder, ciColdBuildFaults, which no step of its job fills), or a gh run download anywhere but find;
// and in the cache job, a pack of other than GOCACHE, or anything but a cache save and the one warm
// step (ciWarmStep, running ciWarmRun) between the cold tools step and the pack.
func ciBuildCacheFlowFaults(flows ciFlows) []string {
	const test = ".github/workflows/test.yml"
	type place struct{ file, job, step string }
	var (
		names   = regexp.MustCompile(`(?i)gocache|go-build`)
		keep    = place{test, "cache", "keep Go's build cache"}
		relay   = place{test, "buildcache", "relay"}
		find    = place{test, "buildcache", "find main's build cache"}
		pack    = place{test, "cache", "pack Go's build cache"}
		unpack  = place{ciToolsActionFile, ciToolsActionJob, "unpack Go's build cache"}
		running = []place{find, pack, unpack}
		cold    = place{ciColdFile, ciColdJob, ciColdStep}
	)
	coldRun, f := ciColdBuildFaults(flows, names)
	for _, file := range slices.Sorted(maps.Keys(flows)) {
		for _, job := range slices.Sorted(maps.Keys(flows[file])) {
			for _, st := range flows[file][job] {
				here := place{file, job, st.Name}
				where := fmt.Sprintf("%s: job %q: step %q", file, job, st.Name)
				switch {
				case strings.HasPrefix(st.Uses, "actions/cache"):
					if names.MatchString(st.With["path"]) || names.MatchString(st.With["key"]) {
						f = append(f, where+" puts Go's build cache in the Actions cache, which any job on main may write")
					}
				case strings.HasPrefix(st.Uses, "actions/upload-artifact@"):
					ok := (here == keep && st.With["name"] == "gocache-main") || (here == relay && st.With["name"] == "gocache")
					if !ok && (names.MatchString(st.With["name"]) || names.MatchString(st.With["path"])) {
						f = append(f, fmt.Sprintf("%s uploads %q from %q; only the cache job keeps gocache-main, and only buildcache relays it as gocache", where, st.With["name"], st.With["path"]))
					}
				case strings.HasPrefix(st.Uses, "actions/download-artifact@"):
					if file != ciToolsActionFile && (names.MatchString(st.With["name"]) || names.MatchString(st.With["path"])) {
						f = append(f, where+" downloads Go's build cache; only the tools action does, from this run's gocache")
					}
				}
				run := st.Run
				if here == cold {
					run = coldRun
				}
				if names.MatchString(run) && !slices.Contains(running, here) {
					f = append(f, where+" runs with Go's build cache or main's copy of it; only find, the cache job's pack and the action's unpack do")
				}
				if strings.Contains(st.Run, "gh run download") && here != find {
					f = append(f, where+" downloads another run's artifact; only buildcache's find does")
				}
			}
		}
	}
	steps := flows[test]["cache"]
	idx := func(name string) int {
		return slices.IndexFunc(steps, func(st ciFlowStep) bool { return st.Name == name })
	}
	tools, p, k := idx("tools"), idx(pack.step), idx(keep.step)
	if tools < 0 || p < tools || k != p+1 {
		return append(f, fmt.Sprintf("the cache job's tools step is %d, its pack %d and its upload %d; want the upload right after the pack, after the tools step", tools, p, k))
	}
	if steps[tools].With["restore"] != "false" {
		f = append(f, "the cache job's tools step restores; what it packs must be what main's tree built cold")
	}
	f = append(f, ciCacheBetweenFaults(steps[tools+1:p])...)
	if !strings.HasPrefix(steps[p].Run, `tar -C "$(go env GOCACHE)" -cf - . | zstd `) {
		f = append(f, fmt.Sprintf("the cache job's pack is %q, not a tar of GOCACHE", steps[p].Run))
	}
	return f
}

// ciCacheBetweenFaults is a fault for each step of the cache job between its cold tools step and its
// pack that is neither a cache save nor the warm step with its exact command.
func ciCacheBetweenFaults(between []ciFlowStep) []string {
	var f []string
	for _, st := range between {
		if st.Name == ciWarmStep && st.Uses == "" && strings.TrimSpace(st.Run) == ciWarmRun {
			continue
		}
		if !strings.HasPrefix(st.Uses, "actions/cache/save@") {
			f = append(f, fmt.Sprintf("the cache job runs %q between its cold tools step and the pack; what main keeps is what the tools step built and the warm step (%q running %q) left", st.Name, ciWarmStep, ciWarmRun))
		}
	}
	return f
}
