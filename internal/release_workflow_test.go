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
		If          string            `json:"if"`
		Uses        string            `json:"uses"`
		With        ciTexts           `json:"with"`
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
		out = append(out, "release.yml reads a secret: it publishes with GITHUB_TOKEN alone")
	}
	out = append(out, releaseTokenProblems(w)...)
	out = append(out, releasePublishProblems(w)...)
	out = append(out, releaseBuildProblems(w, cross)...)
	out = append(out, releaseReadProblems(w)...)
	out = append(out, releaseInstallProblems(w)...)
	slices.Sort(out)
	return out
}

const installRunFile = ".github/workflows/install-run.yml"

// releaseInstallProblems: the install job calls install-run.yml once compare has held a's archives,
// over those archives at the tagged commit, never a build of its own.
func releaseInstallProblems(w releaseWorkflow) []string {
	j, ok := w.Jobs["install"]
	if !ok || j.Uses != "./"+installRunFile {
		return []string{"release.yml's install job does not call install-run.yml"}
	}
	var out []string
	if !slices.Equal(j.Needs, []string{"compare"}) {
		out = append(out, "release.yml's install job does not wait for compare alone")
	}
	if !maps.Equal(j.With, map[string]string{"sha": "${{ github.sha }}", "tag": "${{ github.ref_name }}", "archives": "dist-a"}) {
		out = append(out, "release.yml's install job does not install the tag's own archives, dist-a, at its commit")
	}
	return out
}

// installCallProblems: install-run.yml is callable with a sha, a tag and the caller's archives; given
// archives it builds nothing and installs them, the tag's archive by the tag's version; and a tag's
// call is a concurrency group of its own that never cancels.
func installCallProblems(text string) []string {
	var w struct {
		On struct {
			WorkflowCall struct {
				Inputs map[string]struct {
					Required bool   `json:"required"`
					Type     string `json:"type"`
				} `json:"inputs"`
			} `json:"workflow_call"`
		} `json:"on"`
		Jobs map[string]struct {
			If string `json:"if"`
		} `json:"jobs"`
	}
	if err := decodeWorkflow(text, &w); err != nil {
		return []string{"install-run.yml: " + err.Error()}
	}
	var out []string
	in := w.On.WorkflowCall.Inputs
	if len(in) != 3 || !in["sha"].Required || in["tag"].Required || in["archives"].Required ||
		in["sha"].Type != "string" || in["tag"].Type != "string" || in["archives"].Type != "string" {
		out = append(out, "install-run.yml is not callable with a required sha and an optional tag and archives")
	}
	if w.Jobs["build"].If != "${{ !inputs.archives }}" {
		out = append(out, "install-run.yml builds even when the caller hands its archives")
	}
	for _, want := range []string{
		"name: ${{ inputs.archives || 'release' }}\n", "            version=${TAG#v}\n",
		`archive="gragas_${version}_${os}_${arch}.tar.gz"`, "  cancel-in-progress: ${{ !inputs.tag }}\n",
		"group: install-run-${{ inputs.tag && format('tag-{0}', inputs.tag) || inputs.sha || github.ref }}\n",
	} {
		if !strings.Contains(text, want) {
			out = append(out, "install-run.yml lacks "+strings.TrimSpace(want))
		}
	}
	return out
}

// releaseTokenProblems: the workflow's token reads contents alone, the record job's the
// Actions runs too, and the publish job's writes contents; no other job is given one of its own.
func releaseTokenProblems(w releaseWorkflow) []string {
	var out []string
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "release.yml's token is not contents: read alone")
	}
	for name, j := range w.Jobs {
		want := map[string]string(nil)
		switch name {
		case "record":
			want = map[string]string{"contents": "read", "actions": "read"}
		case "publish":
			want = map[string]string{"contents": "write"}
		}
		if (j.Permissions != nil || want != nil) && !maps.Equal(j.Permissions, want) {
			out = append(out, "release.yml's "+name+" job is given a token other than its own: only record reads the Actions runs, and only publish writes contents")
		}
	}
	return out
}

// releasePublishProblems: the publish job waits for every proving job and runs only when each ended
// success, by its own check of each result; it builds nothing, so it runs no build tool and sets up no
// toolchain; it takes the release artifact compare uploaded; it creates the release a draft, checks
// the draft's assets, and undrafts it after that check and once.
func releasePublishProblems(w releaseWorkflow) []string {
	j, ok := w.Jobs["publish"]
	if !ok {
		return []string{"release.yml has no publish job"}
	}
	var out []string
	proving := []string{"record", "build", "compare", "install"}
	got := slices.Sorted(slices.Values(j.Needs))
	if !slices.Equal(got, slices.Sorted(slices.Values(proving))) {
		out = append(out, "release.yml's publish job does not wait for record, build, compare and install")
	}
	if !strings.Contains(j.If, "success()") {
		out = append(out, "release.yml's publish job does not run on success() alone")
	}
	for _, p := range proving {
		if !strings.Contains(j.If, "needs."+p+".result == 'success'") {
			out = append(out, "release.yml's publish job does not check that "+p+" ended success")
		}
	}
	run := runsOf(w, "publish")
	for _, s := range j.Steps {
		if strings.HasPrefix(s.Uses, "actions/setup-") || strings.HasPrefix(s.Uses, "actions/checkout@") {
			out = append(out, "release.yml's publish job sets up or checks out something: it builds nothing")
		}
	}
	for _, b := range []string{"go build", "go run", "go tool", "goreleaser", "task "} {
		if strings.Contains(run, b) {
			out = append(out, "release.yml's publish job runs "+b+": it builds nothing")
		}
	}
	if !slices.ContainsFunc(j.Steps, func(s ciStep) bool {
		return s.Uses == "actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333" && s.With["name"] == "release"
	}) {
		out = append(out, "release.yml's publish job does not take the release artifact compare uploaded")
	}
	create, check, undraft := strings.Index(run, "gh release create"), strings.Index(run, "isDraft"), strings.Index(run, "--draft=false")
	createLine := ""
	if create >= 0 {
		createLine, _, _ = strings.Cut(run[create:], "\n")
	}
	switch {
	case create < 0 || !strings.Contains(createLine, " --draft "):
		out = append(out, "release.yml's publish job does not create the release a draft")
	case check < create:
		out = append(out, "release.yml's publish job does not check the draft's assets after it creates it")
	case undraft < check:
		out = append(out, "release.yml's publish job undrafts the release before it checks its assets, or never")
	case strings.Count(run, "--draft=false") != 1:
		out = append(out, "release.yml's publish job undrafts the release more than once")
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
// what main's run ran (Linux, the one system test.yml runs), and always, that Windows and macOS are the
// nightly's and how the last nightly's Windows and macOS jobs ended, for information alone; it reads the nightly's vuln job at the
// tag's module graph, failing closed; and the compare job waits for it and both builds, then compares, checks
// and verifies.
func releaseReadProblems(w releaseWorkflow) []string {
	var out []string
	needs := w.Jobs["compare"].Needs
	if !slices.Contains(needs, "record") || !slices.Contains(needs, "build") {
		out = append(out, "release.yml's compare job does not wait for record and both builds")
	}
	record := runsOf(w, "record")
	for _, want := range []string{
		`if ! out=$("$RUNNER_TEMP/gragas-dev" proved --on tag --repo "$REPO" --sha "$SHA"); then`,
		`select(.name == "test" or (.name | startswith("test (")))`, "Linux was proved by the drain's run",
		"Windows and macOS are the nightly's", "Linux was proved by this run", `select((.name | startswith("os (")) or .name == "race-macos")`,
		"for information alone and no condition of this tag",
		"for ev in schedule workflow_dispatch; do", "long-runs.yml/runs?event=$ev&branch=main&status=completed",
		"sort -k2 | tail -n 1", "-le 172800", `--jq .display_title`, `"long runs at $night"`, `[ "$a" = "$b" ]`, `--jq .head_sha`, "for f in go.mod go.sum tools/go.mod tools/go.sum; do",
		`select(.name == "vuln")`, "fails closed",
	} {
		if !strings.Contains(record, want) {
			out = append(out, "release.yml's record job does not read "+want)
		}
	}
	// The long-runs query accepts a schedule and a dispatch and nothing else: no other event name
	// (a pull request's labelled run above all) and no query without an event.
	if strings.Count(record, "long-runs.yml/runs?") != 1 {
		out = append(out, "release.yml's record job does not read long-runs.yml runs by one query")
	}
	for _, ev := range []string{"pull_request", "push", "repository_dispatch"} {
		if strings.Contains(record, "event="+ev) {
			out = append(out, "release.yml's record job reads long-runs.yml runs of event "+ev)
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

// TestTheReleaseWorkflowProvesATagAndPublishesItLast: release.yml runs on a v* tag's push alone and
// runs no test, and test.yml runs on no tag, so the record job is the one verdict on a tag; its
// token reads contents, the record job's the Actions runs too and the publish job's writes contents;
// it reads no secret; it builds twice with goreleaser for the Taskfile's systems, publishing
// nothing; the publish job waits for record, build, compare and install, checks each result,
// builds nothing and undrafts its release only after the draft's assets are checked; and compare waits for the
// record and both builds, then compares, checks and verifies in that order. The record job asks
// gragas-dev proved --on tag for the green run of main's push at the tagged commit, and holds the
// nightly's module graph to the tag's. Last, the install job calls install-run.yml over a's archives
// once compare has held them, and install-run.yml, so called, builds nothing and installs the tag's
// own archive in a concurrency group that never cancels. Planted failures, each named: a token that
// writes, a snapshot build, a system dropped, compare made to skip the record, the vuln read taken
// out, a drain's proof in place of the tag's, a red proof let pass, the summary silent on what main
// ran, the build handed the token, the nightly's graph held by go.mod alone, test.yml run on a tag
// again, no install, an install ahead of compare or of a second build, and install-run.yml not
// callable, building beside the caller's archives, naming the snapshot's archive, cancelling a tag's
// run or reading its own artifact in place of the caller's.
func TestTheReleaseWorkflowProvesATagAndPublishesItLast(t *testing.T) {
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
		"what main ran unsaid":      {plant(release, `select(.name == "test" or (.name | startswith("test (")))`, `select(.name == "verdict")`), `does not read select(.name == "test" or (.name | startswith("test (")))`},
		"the build holds the token": {plant(release, "      - name: build gragas-dev\n", "      - name: build gragas-dev\n        env:\n          GH_TOKEN: ${{ github.token }}\n"), "the build holds no token"},
		"the graph by go.mod alone": {plant(release, "for f in go.mod go.sum tools/go.mod tools/go.sum; do", "for f in go.mod; do"), "does not read for f in go.mod go.sum"},
		"no install":                {plant(release, "uses: ./.github/workflows/install-run.yml", "uses: ./.github/workflows/test.yml"), "install job does not call install-run.yml"},
		"install before compare":    {plant(release, "    needs: [compare]\n", "    needs: [build]\n"), "does not wait for compare alone"},
		"a second build installed":  {plant(release, "      archives: dist-a\n", "      archives: ''\n"), "does not install the tag's own archives"},
		"publish skips install":     {plant(release, "    needs: [record, build, compare, install]\n", "    needs: [record, build, compare]\n"), "publish job does not wait for record, build, compare and install"},
		"publish skips a result":    {plant(release, " && needs.compare.result == 'success'", ""), "does not check that compare ended success"},
		"another job writes":        {plant(release, "    timeout-minutes: 15\n    steps:\n", "    timeout-minutes: 15\n    permissions:\n      contents: write\n    steps:\n"), "compare job is given a token other than its own"},
		"publish reads a secret":    {plant(release, "GH_TOKEN: ${{ github.token }}\n          REPO: ${{ github.repository }}\n          TAG: ${{ github.ref_name }}\n          DIR", "GH_TOKEN: ${{ secrets.RELEASE_TOKEN }}\n          REPO: ${{ github.repository }}\n          TAG: ${{ github.ref_name }}\n          DIR"), "reads a secret"},
		"publish builds":            {plant(release, "          v=${TAG#v}\n          want=(checksums.txt)\n", "          go build ./...\n          v=${TAG#v}\n          want=(checksums.txt)\n"), "publish job runs go build"},
		"undraft before the check":  {plant(release, "          gh release create ", "          gh release edit \"$TAG\" --repo \"$REPO\" --draft=false\n          gh release create "), "undrafts the release before it checks"},
		"not created a draft":       {plant(release, "--repo \"$REPO\" --draft --verify-tag", "--repo \"$REPO\" --verify-tag"), "does not create the release a draft"},
	} {
		got := strings.Join(releaseWorkflowProblems(c.release, cross), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	install := read(t, installRunFile)
	if p := installCallProblems(install); len(p) > 0 {
		t.Errorf("install-run.yml:\n%s", strings.Join(p, "\n"))
	}
	for claim, c := range map[string]struct {
		install, says string
	}{
		"not callable":                 {plant(install, "  workflow_call:\n", "  workflow_run:\n"), "is not callable"},
		"a build beside archives":      {plant(install, "    if: ${{ !inputs.archives }}\n", ""), "builds even when the caller hands its archives"},
		"the snapshot on a tag":        {plant(install, `archive="gragas_${version}_${os}_${arch}.tar.gz"`, `archive="gragas_0.0.0-snapshot_${os}_${arch}.tar.gz"`), "lacks archive="},
		"a tag's install cancels":      {plant(install, "  cancel-in-progress: ${{ !inputs.tag }}\n", "  cancel-in-progress: true\n"), "lacks cancel-in-progress"},
		"the caller's archives unread": {plant(install, "name: ${{ inputs.archives || 'release' }}\n", "name: release\n"), "lacks name: ${{ inputs.archives"},
	} {
		got := strings.Join(installCallProblems(c.install), "\n")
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

// recordLegRead is the record job's read of what main's run ran, from the jobs listing to the line
// before the nightly's read.
func recordLegRead(t *testing.T, release string) string {
	t.Helper()
	var w releaseWorkflow
	if err := decodeWorkflow(release, &w); err != nil {
		t.Fatal(err)
	}
	record := runsOf(w, "record")
	i, j := strings.Index(record, "legs=$(gh api"), strings.Index(record, "cands=")
	if i < 0 || j < i {
		t.Fatalf("the record job has no read of main's test jobs ahead of the nightly's:\n%s", record)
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

// TestTheRecordJobSaysWhatMainsRunRan: the record job's read of main's test jobs, run as it is
// written, with GitHub's jobs listing planted. Main's push of a tree a drain proved lists its test
// job once, skipped (run 47360511113), and its verdict is green on the drain's proof: the summary says
// the drain proved Linux and that Windows and macOS were not proved for the tag. Every leg run and
// green, each sharded leg a job a shard, proved every system. A test job red or unfinished, legs run
// beside legs skipped, or no test job listed, contradicts a green verdict and is red. Planted: the read
// of the ubuntu leg alone by its prefix, which finds no job on a proved push; and a skipped test job
// counted as run, which claims every system for a push that ran none.
func TestTheRecordJobSaysWhatMainsRunRan(t *testing.T) {
	t.Parallel()
	if why := recordLegJQ(t); why != "" {
		t.Logf("the leg read is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	leg := recordLegRead(t, read(t, releaseWorkflowFile))
	const drain, unproved, every = "Linux was proved by the drain's run", "Windows and macOS are the nightly's", "Linux was proved by this run"
	others := []string{"decide=success", "baseline=success", "cache=success", "verdict=success"}
	jobs := func(more ...string) string { return recordLegJobs(t, append(slices.Clone(others), more...)...) }
	legs := []string{
		"test (ubuntu-latest, base)=success", "test (ubuntu-latest, crash)=success", "test (ubuntu-latest, internal-a)=success",
		"test (ubuntu-latest, internal-b)=success", "test (ubuntu-latest, journeys)=success", "test (ubuntu-latest, race)=success",
		"static=skipped", "landing=skipped",
	}
	with := func(name, end string) []string {
		out := slices.Clone(legs)
		for i, l := range out {
			if strings.HasPrefix(l, name+"=") {
				out[i] = name + "=" + end
			}
		}
		return out
	}
	type legCase struct {
		jobs  string
		says  []string
		green bool
	}
	cases := map[string]legCase{
		"a proved push, its test job skipped whole": {jobs("test=skipped", "static=skipped", "landing=skipped"), []string{drain, unproved}, true},
		"every leg run, every shard green":          {jobs(legs...), []string{every}, true},
		"a shard red":                               {jobs(with("test (ubuntu-latest, internal-b)", "failure")...), []string{"ended 'failure'"}, false},
		"a leg unfinished":                          {jobs(with("test (ubuntu-latest, race)", "")...), []string{"ended 'unfinished'"}, false},
		"legs run beside legs skipped":              {jobs(with("test (ubuntu-latest, crash)", "skipped")...), []string{"skipped 1, neither every leg"}, false},
		"no test job listed":                        {jobs("static=skipped", "landing=skipped"), []string{"lists no test job"}, false},
	}
	for name, c := range cases {
		green, said := recordLegRun(t, leg, c.jobs)
		if green != c.green {
			t.Errorf("%s: green %v, want %v; it said:\n%s", name, green, c.green, said)
		}
		for _, s := range c.says {
			if !strings.Contains(said, s) {
				t.Errorf("%s: it does not say %q; it said:\n%s", name, s, said)
			}
		}
		if c.green && strings.Contains(said, drain) == strings.Contains(said, every) {
			t.Errorf("%s: it says both or neither of the drain's proof and every system:\n%s", name, said)
		}
	}
	for plant, p := range map[string]struct {
		from, to, under string
	}{
		"the ubuntu leg alone, by its prefix": {`select(.name == "test" or (.name | startswith("test (")))`, `select(.name | startswith("test (ubuntu-latest"))`, "a proved push, its test job skipped whole"},
		"a skipped test job counted as run":   {`skipped) skipped=$((skipped + 1)) ;;`, `skipped) ran=$((ran + 1)) ;;`, "a proved push, its test job skipped whole"},
	} {
		planted := strings.Replace(leg, p.from, p.to, 1)
		if planted == leg {
			t.Fatalf("%s: the plant finds no %q", plant, p.from)
		}
		c := cases[p.under]
		green, said := recordLegRun(t, planted, c.jobs)
		same := green == c.green
		for _, s := range c.says {
			same = same && strings.Contains(said, s)
		}
		if same {
			t.Errorf("%s: %s still reads as the real read does; the test reads nothing:\n%s", plant, p.under, said)
		}
	}
}

// TestTheLongRunsTitleNamesTheCommitItRead: the record job accepts a dispatched long-runs run only when
// its title is "long runs at <head_sha>", so long-runs.yml's run-name must carry the commit the jobs
// check out: a dispatch's sha input first, a pull request's head, else the run's own sha.
func TestTheLongRunsTitleNamesTheCommitItRead(t *testing.T) {
	t.Parallel()
	text := read(t, longRunsFile)
	const want = "run-name: long runs at ${{ inputs.sha || github.event.pull_request.head.sha || github.sha }}"
	if !strings.Contains(text, want) {
		t.Errorf("%s lacks %q, so a dispatch at another commit could stand for a tag", longRunsFile, want)
	}
}

// A job's with is read as text, as a step's is: a caller of a shared workflow passes a boolean and
// a number (unit: false, fetch-depth: 0), which GitHub hands over as "false" and "0".
func TestAJobsWithReadsABooleanAndANumberAsText(t *testing.T) {
	t.Parallel()
	var w releaseWorkflow
	text := "jobs:\n  call:\n    uses: ./.github/workflows/x.yml\n    with:\n      unit: false\n      fetch-depth: 0\n      name: text\n"
	if err := decodeWorkflow(text, &w); err != nil {
		t.Fatalf("a job's with holding a boolean and a number does not decode: %v", err)
	}
	if got, want := w.Jobs["call"].With, (ciTexts{"unit": "false", "fetch-depth": "0", "name": "text"}); !maps.Equal(got, want) {
		t.Errorf("with read as %v, want %v", got, want)
	}
	bad := "jobs:\n  call:\n    with:\n      list: [a]\n"
	if err := decodeWorkflow(bad, &w); err == nil {
		t.Error("a job's with holding a list decodes, want it refused as not a scalar")
	}
}
