package internal

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/ordered"
)

const releaseWorkflowFile = ".github/workflows/release.yml"

// releaseWorkflow is the parts of .github/workflows/release.yml the test reads.
type releaseWorkflow struct {
	On          map[string]json.RawMessage `json:"on"`
	Permissions map[string]string          `json:"permissions"`
	Env         map[string]string          `json:"env"`
	Jobs        map[string]struct {
		Needs       []string          `json:"needs"`
		Permissions map[string]string `json:"permissions"`
		Strategy    struct {
			Matrix struct {
				Build []string `json:"build"`
			} `json:"matrix"`
		} `json:"strategy"`
		Steps []ciStep `json:"steps"`
	} `json:"jobs"`
}

// pushOn is the push trigger of a workflow.
type pushOn struct {
	Branches []string `json:"branches"`
	Tags     []string `json:"tags"`
}

// decodeWorkflow reads a workflow's text as GitHub does (ParseTextKeys, so on is a key) into v.
func decodeWorkflow(text string, v any) error {
	doc, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(ordered.JSON(doc, 0)), v)
}

// releaseWorkflowProblems is what is wrong with release.yml's text, for the systems of the
// Taskfile's CROSS.
func releaseWorkflowProblems(release string, cross []string) []string {
	var out []string
	var w releaseWorkflow
	if err := decodeWorkflow(release, &w); err != nil {
		return []string{"release.yml: " + err.Error()}
	}
	var rp pushOn
	if err := json.Unmarshal(w.On["push"], &rp); err != nil || len(w.On) != 1 || !slices.Equal(rp.Tags, []string{"v*"}) || len(rp.Branches) > 0 {
		out = append(out, "release.yml runs on something other than the push of a v* tag")
	}
	if strings.Contains(release, "secrets.") {
		out = append(out, "release.yml reads a secret: it publishes nothing")
	}
	out = append(out, releaseTokenProblems(w)...)
	out = append(out, releaseBuildProblems(w, cross)...)
	out = append(out, releaseReadProblems(w)...)
	slices.Sort(out)
	return out
}

// releaseTokenProblems: the workflow's token reads contents alone, and the record job's the
// Actions runs too; no other job is given one of its own.
func releaseTokenProblems(w releaseWorkflow) []string {
	var out []string
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "release.yml's token is not contents: read alone")
	}
	for name, j := range w.Jobs {
		want := map[string]string(nil)
		if name == "record" {
			want = map[string]string{"contents": "read", "actions": "read"}
		}
		if (j.Permissions != nil || want != nil) && !maps.Equal(j.Permissions, want) {
			out = append(out, "release.yml's "+name+" job is given a token other than its own: only record reads the Actions runs")
		}
	}
	return out
}

// releaseBuildProblems: two builds, a and b, of the tag for the Taskfile's systems, each with
// publishing skipped and the module proxy off.
func releaseBuildProblems(w releaseWorkflow, cross []string) []string {
	var out []string
	if w.Env["SYSTEMS"] != strings.Join(cross, ",") {
		out = append(out, "release.yml's SYSTEMS is "+w.Env["SYSTEMS"]+", not the Taskfile's CROSS")
	}
	if !slices.Equal(w.Jobs["build"].Strategy.Matrix.Build, []string{"a", "b"}) {
		out = append(out, "release.yml does not build twice, a and b")
	}
	built := false
	for _, s := range w.Jobs["build"].Steps {
		if strings.Contains(s.Run, "goreleaser release") {
			built = strings.Contains(s.Run, "goreleaser release --clean --skip=publish") && !strings.Contains(s.Run, "--snapshot") && s.Env["GOPROXY"] == "off"
		}
	}
	if !built {
		out = append(out, "release.yml's goreleaser is not the tag's build with publishing skipped and the module proxy off")
	}
	return out
}

// releaseReadProblems: the record job asks gragas-dev proved --on tag for main's push verdict at the
// tagged commit, with no drain run standing in, from a gragas-dev built in a step that holds no token; it says
// whether main's run left Linux to a drain; it reads the nightly's vuln job at the tag's module graph,
// failing closed; and the compare job waits for it and both builds, then compares, checks and verifies.
func releaseReadProblems(w releaseWorkflow) []string {
	var out []string
	needs := w.Jobs["compare"].Needs
	if !slices.Contains(needs, "record") || !slices.Contains(needs, "build") {
		out = append(out, "release.yml's compare job does not wait for record and both builds")
	}
	record := runsOf(w, "record")
	for _, want := range []string{
		`if ! out=$("$RUNNER_TEMP/gragas-dev" proved --on tag --repo "$REPO" --sha "$SHA"); then`,
		`select(.name | startswith("test (ubuntu-latest"))`, "Linux was proved by the drain's run",
		"long-runs.yml/runs?event=schedule&branch=main", `--jq .head_sha`, "for f in go.mod go.sum tools/go.mod tools/go.sum; do",
		`select(.name == "vuln")`, "fails closed",
	} {
		if !strings.Contains(record, want) {
			out = append(out, "release.yml's record job does not read "+want)
		}
	}
	out = append(out, releaseProofProblems(w, record)...)
	compare, last := runsOf(w, "compare"), -1
	for _, want := range []string{"gragas-release compare ", "hatch release check --dist dist --wrapped", "gragas-release verify -C . -dist dist -tag"} {
		i := strings.Index(compare, want)
		if i < 0 || i < last {
			out = append(out, "release.yml's compare job lacks "+want+", or runs it before the step ahead of it")
		}
		last = max(last, i)
	}
	return out
}

// releaseProofProblems: the record job reads no drain's run, and builds gragas-dev in a step that
// holds no token.
func releaseProofProblems(w releaseWorkflow, record string) []string {
	var out []string
	if strings.Contains(record, "drain-") || strings.Contains(record, "--on push --repo") {
		out = append(out, "release.yml's record job reads a drain's run: main's push alone proves a tag")
	}
	for _, st := range w.Jobs["record"].Steps {
		if strings.Contains(st.Run, "go build") && len(st.Env) > 0 {
			out = append(out, "release.yml's record job builds gragas-dev in a step with an environment: the build holds no token")
		}
	}
	return out
}

// testTagProblems: test.yml runs on no tag, so release.yml's record job is the one verdict on a tag.
func testTagProblems(test string) []string {
	var w releaseWorkflow
	if err := decodeWorkflow(test, &w); err != nil {
		return []string{"test.yml: " + err.Error()}
	}
	var tp pushOn
	if err := json.Unmarshal(w.On["push"], &tp); err != nil || len(tp.Tags) > 0 || w.On["release"] != nil || w.On["create"] != nil {
		return []string{"test.yml runs on a tag: release.yml's record job alone judges a tag"}
	}
	return nil
}

// runsOf is the scripts of a job's steps, in order, one after another.
func runsOf(w releaseWorkflow, job string) string {
	var b strings.Builder
	for _, s := range w.Jobs[job].Steps {
		b.WriteString(s.Run + "\n")
	}
	return b.String()
}

// TestTheReleaseWorkflowProvesATagAndPublishesNothing: release.yml runs on a v* tag's push alone and
// runs no test, and test.yml runs on no tag, so the record job is the one verdict on a tag; its
// token reads contents, and the record job's the Actions runs too; it reads no secret; it builds
// twice with goreleaser for the Taskfile's systems, publishing nothing; and compare waits for the
// record and both builds, then compares, checks and verifies in that order. The record job asks
// gragas-dev proved --on tag for the green run of main's push at the tagged commit, and holds the
// nightly's module graph to the tag's. Planted failures, each named: a token that writes, a snapshot
// build, a system dropped, compare made to skip the record, the vuln read taken out, a drain's proof
// in place of the tag's, a red proof let pass, the summary silent on who proved Linux, the build
// handed the token, the nightly's graph held by go.mod alone, and test.yml run on a tag again.
func TestTheReleaseWorkflowProvesATagAndPublishesNothing(t *testing.T) {
	t.Parallel()
	release, test := read(t, releaseWorkflowFile), read(t, testWorkflowFile)
	cross, err := systems()
	if err != nil {
		t.Fatal(err)
	}
	if p := releaseWorkflowProblems(release, cross); len(p) > 0 {
		t.Errorf("release.yml:\n%s", strings.Join(p, "\n"))
	}
	if p := testTagProblems(test); len(p) > 0 {
		t.Errorf("test.yml:\n%s", strings.Join(p, "\n"))
	}
	const branches = "    branches: [main, 'red/**']\n"
	if !strings.Contains(test, branches) {
		t.Fatalf("the plant finds no %q in test.yml", branches)
	}
	if got := strings.Join(testTagProblems(strings.Replace(test, branches, branches+"    tags: ['v*']\n", 1)), "\n"); !strings.Contains(got, "test.yml runs on a tag") {
		t.Errorf("test.yml run on a tag again: want a problem saying so, got:\n%s", got)
	}
	plant := func(text, from, to string) string {
		t.Helper()
		if !strings.Contains(text, from) {
			t.Fatalf("the plant finds no %q", from)
		}
		return strings.Replace(text, from, to, 1)
	}
	for claim, c := range map[string]struct {
		release, says string
	}{
		"a token that writes":       {plant(release, "permissions:\n  contents: read\n\nenv:", "permissions:\n  contents: write\n\nenv:"), "token is not contents: read alone"},
		"a snapshot build":          {plant(release, "--clean --skip=publish", "--clean --snapshot"), "goreleaser is not the tag's build"},
		"a system dropped":          {plant(release, ",freebsd/amd64\n", "\n"), "not the Taskfile's CROSS"},
		"compare skips record":      {plant(release, "needs: [record, build]", "needs: [build]"), "does not wait for record"},
		"no vuln read":              {plant(release, `select(.name == "vuln")`, `select(.name == "fuzz")`), `does not read select(.name == "vuln")`},
		"a drain stands in":         {plant(release, `proved --on tag --repo "$REPO" --sha "$SHA"`, `proved --on push --repo "$REPO" --tree "$SHA"`), "reads a drain's run"},
		"a red proof passes":        {plant(release, `if ! out=$("$RUNNER_TEMP/gragas-dev"`, `if out=$("$RUNNER_TEMP/gragas-dev"`), "does not read if ! out="},
		"Linux's prover unsaid":     {plant(release, `select(.name | startswith("test (ubuntu-latest"))`, `select(.name == "verdict")`), `does not read select(.name | startswith("test (ubuntu-latest"))`},
		"the build holds the token": {plant(release, "      - name: build gragas-dev\n", "      - name: build gragas-dev\n        env:\n          GH_TOKEN: ${{ github.token }}\n"), "the build holds no token"},
		"the graph by go.mod alone": {plant(release, "for f in go.mod go.sum tools/go.mod tools/go.sum; do", "for f in go.mod; do"), "does not read for f in go.mod go.sum"},
	} {
		got := strings.Join(releaseWorkflowProblems(c.release, cross), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
}

// recordLegJob is a job of main's run as GitHub's jobs listing gives it; a nil conclusion is a job
// not yet finished.
type recordLegJob struct {
	Name       string  `json:"name"`
	Conclusion *string `json:"conclusion"`
}

// recordLegJobs is the jobs listing of a run with the jobs named, each name=conclusion, and an empty
// conclusion is null.
func recordLegJobs(t *testing.T, jobs ...string) string {
	t.Helper()
	var list []recordLegJob
	for _, j := range jobs {
		name, end, _ := strings.Cut(j, "=")
		job := recordLegJob{Name: name}
		if end != "" {
			job.Conclusion = &end
		}
		list = append(list, job)
	}
	b, err := json.Marshal(map[string]any{"jobs": list})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// recordLegRead is the record job's read of main's ubuntu leg, from the jobs listing to the line
// before the nightly's read.
func recordLegRead(t *testing.T, release string) string {
	t.Helper()
	var w releaseWorkflow
	if err := decodeWorkflow(release, &w); err != nil {
		t.Fatal(err)
	}
	record := runsOf(w, "record")
	i, j := strings.Index(record, "linux=$(gh api"), strings.Index(record, "last=$(gh api")
	if i < 0 || j < i {
		t.Fatalf("the record job has no read of main's ubuntu leg ahead of the nightly's:\n%s", record)
	}
	return record[i:j]
}

// recordLegRun runs the leg read, with gh shadowed by a function that passes the planted jobs
// listing through jq with the read's own filter, and returns whether it ended green and the summary
// it wrote.
func recordLegRun(t *testing.T, read, jobs string) (bool, string) {
	t.Helper()
	summary := filepath.Join(t.TempDir(), "summary")
	script := "set -euo pipefail\n" +
		"fail() { echo \"red: $1\" >> \"$GITHUB_STEP_SUMMARY\"; exit 1; }\n" +
		"gh() { local q=; while [ $# -gt 0 ]; do if [ \"$1\" = --jq ]; then q=$2; fi; shift; done; printf '%s' \"$JOBS\" | jq -r \"$q\" | tr -d '\\r'; }\n" +
		"REPO=owner/name run=7 SHA=0123abc\n" + read
	// The script reaches bash on its stdin: the command line is constant.
	cmd := exec.CommandContext(t.Context(), "bash", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(configtest.Inherited(), "JOBS="+jobs, "GITHUB_STEP_SUMMARY="+summary)
	out, err := cmd.CombinedOutput()
	b, rerr := os.ReadFile(summary)
	if rerr != nil && !os.IsNotExist(rerr) {
		t.Fatal(rerr)
	}
	return err == nil, string(b) + string(out)
}

// recordLegJQ is "" when bash runs a script that calls jq, or why not.
func recordLegJQ(t *testing.T) string {
	t.Helper()
	if why := ciBashRunsScripts(t); why != "" {
		return why
	}
	cmd := exec.CommandContext(t.Context(), "bash", "-s")
	cmd.Stdin = strings.NewReader("jq -n 1 | tr -d '\\r'")
	cmd.Env = configtest.Inherited()
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		return "bash found no jq to run"
	}
	return ""
}

// TestTheRecordJobReadsMainsUbuntuLegByItsPrefix: the record job's read of main's ubuntu leg, run as
// it is written, with GitHub's jobs listing planted. A run with no ubuntu job, the shape of main's
// run when decide found a drain proved the tree, says the drain proved Linux; an ubuntu leg of one
// job or split into shards, every job green, proved every system; a shard red, a job unfinished or
// skipped is red. Planted: the leg read by its exact name, which reads a sharded leg as absent; and an
// absent leg read as red, the read this replaced.
func TestTheRecordJobReadsMainsUbuntuLegByItsPrefix(t *testing.T) {
	t.Parallel()
	if why := recordLegJQ(t); why != "" {
		t.Logf("the leg read is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	leg := recordLegRead(t, read(t, releaseWorkflowFile))
	const drain, every = "Linux was proved by the drain's run", "proved every system"
	others := []string{"decide=success", "test (windows-latest)=success", "test (macos-latest)=success", "test (macos-26-intel)=", "verdict=success"}
	jobs := func(more ...string) string { return recordLegJobs(t, append(slices.Clone(others), more...)...) }
	type legCase struct {
		jobs, says string
		green      bool
	}
	cases := map[string]legCase{
		"no ubuntu job, a drain proved the tree": {jobs(), drain, true},
		"one ubuntu job, green":                  {jobs("test (ubuntu-latest)=success"), every, true},
		"a sharded leg, every shard green":       {jobs("test (ubuntu-latest, 1)=success", "test (ubuntu-latest, 2)=success"), every, true},
		"a sharded leg, a shard red":             {jobs("test (ubuntu-latest, 1)=success", "test (ubuntu-latest, 2)=failure"), "ended 'failure'", false},
		"an ubuntu job unfinished":               {jobs("test (ubuntu-latest)="), "ended 'unfinished'", false},
		"an ubuntu job skipped":                  {jobs("test (ubuntu-latest)=skipped"), "ended 'skipped'", false},
	}
	for name, c := range cases {
		green, said := recordLegRun(t, leg, c.jobs)
		if green != c.green || !strings.Contains(said, c.says) {
			t.Errorf("%s: green %v, want %v, saying %q; it said:\n%s", name, green, c.green, c.says, said)
		}
	}
	for plant, p := range map[string]struct {
		from, to, under string
	}{
		"the leg read by its exact name": {`select(.name | startswith("test (ubuntu-latest"))`, `select(.name == "test (ubuntu-latest)")`, "a sharded leg, a shard red"},
		"an absent leg read as red":      {`if [ -z "$linux" ]; then`, `if [ "$linux" = skipped ]; then`, "no ubuntu job, a drain proved the tree"},
	} {
		planted := strings.Replace(leg, p.from, p.to, 1)
		if planted == leg {
			t.Fatalf("%s: the plant finds no %q", plant, p.from)
		}
		c := cases[p.under]
		if green, said := recordLegRun(t, planted, c.jobs); green == c.green && strings.Contains(said, c.says) {
			t.Errorf("%s: %s still reads as the real read does; the test reads nothing:\n%s", plant, p.under, said)
		}
	}
}
