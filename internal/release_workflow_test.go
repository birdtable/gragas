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

// releaseTokenProblems: the workflow's token reads contents alone, the record job's and the proof job's
// the Actions runs too (a called workflow gets no more than the job that calls it holds), and the publish job's writes contents; no other job is given one of its own.
func releaseTokenProblems(w releaseWorkflow) []string {
	var out []string
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "release.yml's token is not contents: read alone")
	}
	for name, j := range w.Jobs {
		want := map[string]string(nil)
		switch name {
		case "record", "proof":
			want = map[string]string{"contents": "read", "actions": "read"}
		case "publish":
			want = map[string]string{"contents": "write"}
		}
		if (j.Permissions != nil || want != nil) && !maps.Equal(j.Permissions, want) {
			out = append(out, "release.yml's "+name+" job is given a token other than its own: only record and proof read the Actions runs, and only publish writes contents")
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

// releaseReadProblems: the record job waits for the proof job, which calls go-release-proof.yml, and
// reads its outputs (proved, proved-tree, proof-run, proof-source, proof-jobs, os-proof), never a job
// name and never gragas-dev; Windows and macOS are named for information alone; it reads the nightly's
// vuln job at the tag's module graph in one step, failing closed; and the compare job waits for it and
// both builds, then compares, checks and verifies.
func releaseReadProblems(w releaseWorkflow) []string {
	var out []string
	needs := w.Jobs["compare"].Needs
	if !slices.Contains(needs, "record") || !slices.Contains(needs, "build") {
		out = append(out, "release.yml's compare job does not wait for record and both builds")
	}
	if !slices.Equal(w.Jobs["record"].Needs, []string{"proof"}) {
		out = append(out, "release.yml's record job does not wait for the proof job alone")
	}
	record := runsOf(w, "record")
	for _, want := range []string{
		`[ "$PROVED" = true ] || fail`, "case \"$PROOF_SOURCE\" in", "for information alone and no condition of this tag",
		"bash .github/scripts/nightly-vuln.sh",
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

// releaseProofProblems: the record job reads the call's outputs and no job name, builds nothing, and
// reads no run of the tests itself: the proof is go-release-proof's alone.
func releaseProofProblems(w releaseWorkflow, record string) []string {
	var out []string
	for _, bad := range []string{"drain-", "gragas-dev", "go build", `select(.name == "test"`, `startswith("test (")`, `startswith("os (")`} {
		if strings.Contains(record, bad) {
			out = append(out, "release.yml's record job reads or runs "+bad+": the proof is the proof job's outputs alone")
		}
	}
	for _, st := range w.Jobs["record"].Steps {
		if strings.HasPrefix(st.Uses, "actions/checkout@") && st.With["persist-credentials"] != "false" {
			out = append(out, "release.yml's record job checks out the tree and keeps its credentials")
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
// record and both builds, then compares, checks and verifies in that order. The record job waits for the
// proof job, whose call of go-release-proof.yml is the caller's, and reads its outputs, and holds the
// nightly's module graph to the tag's. Last, the install job calls install-run.yml over a's archives
// once compare has held them, and install-run.yml, so called, builds nothing and installs the tag's
// own archive in a concurrency group that never cancels. Planted failures, each named: a token that
// writes, a snapshot build, a system dropped, compare made to skip the record, the record made to skip
// the proof, the vuln read taken out, gragas-dev run in place of the outputs, a red proof let pass, a
// test job read by name, the nightly's graph held by go.mod alone, test.yml run on a tag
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
		"a token that writes":            {plant(release, "permissions:\n  contents: read\n\nenv:", "permissions:\n  contents: write\n\nenv:"), "token is not contents: read alone"},
		"a snapshot build":               {plant(release, "--clean --skip=publish", "--clean --snapshot"), "goreleaser is not the tag's build"},
		"a system dropped":               {plant(release, ",freebsd/amd64\n", "\n"), "not the Taskfile's CROSS"},
		"compare skips record":           {plant(release, "needs: [record, build]", "needs: [build]"), "does not wait for record"},
		"a drain stands in":              {plant(release, `[ "$PROVED" = true ] || fail`, `[ "$PROVED" = true ] || gragas-dev proved --tree x || fail`), "reads or runs gragas-dev"},
		"a red proof passes":             {plant(release, `[ "$PROVED" = true ] || fail`, `[ -n "$PROVED" ] || fail`), `does not read [ "$PROVED" = true ] || fail`},
		"test jobs read by name":         {plant(release, "          set -euo pipefail\n          fail() { echo \"::error::$1\"; echo \"- red: $1\" >> \"$GITHUB_STEP_SUMMARY\"; exit 1; }\n          if ! [[", "          set -euo pipefail\n          gh api x --jq 'select(.name | startswith(\"test (\"))'\n          fail() { echo \"::error::$1\"; echo \"- red: $1\" >> \"$GITHUB_STEP_SUMMARY\"; exit 1; }\n          if ! [["), "reads or runs"},
		"proof drops actions":            {plant(release, "    permissions:\n      contents: read\n      actions: read\n    with:\n      workflow-paths", "    permissions:\n      contents: read\n    with:\n      workflow-paths"), "proof job is given a token other than its own"},
		"proof drops contents":           {plant(release, "    permissions:\n      contents: read\n      actions: read\n    with:\n      workflow-paths", "    permissions:\n      actions: read\n    with:\n      workflow-paths"), "proof job is given a token other than its own"},
		"record skips the proof":         {plant(release, "  record:\n    needs: [proof]\n", "  record:\n    needs: [build]\n"), "does not wait for the proof job alone"},
		"the read dropped":               {plant(release, "run: bash .github/scripts/nightly-vuln.sh", "run: echo read"), "does not read bash .github/scripts/nightly-vuln.sh"},
		"the checkout keeps credentials": {plant(release, "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n      - name: the nightly found", "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n      - name: the nightly found"), "keeps its credentials"},
		"no install":                     {plant(release, "uses: ./.github/workflows/install-run.yml", "uses: ./.github/workflows/test.yml"), "install job does not call install-run.yml"},
		"install before compare":         {plant(release, "    needs: [compare]\n", "    needs: [build]\n"), "does not wait for compare alone"},
		"a second build installed":       {plant(release, "      archives: dist-a\n", "      archives: ''\n"), "does not install the tag's own archives"},
		"publish skips install":          {plant(release, "    needs: [record, build, compare, install]\n", "    needs: [record, build, compare]\n"), "publish job does not wait for record, build, compare and install"},
		"publish skips a result":         {plant(release, " && needs.compare.result == 'success'", ""), "does not check that compare ended success"},
		"another job writes":             {plant(release, "    timeout-minutes: 15\n    steps:\n", "    timeout-minutes: 15\n    permissions:\n      contents: write\n    steps:\n"), "compare job is given a token other than its own"},
		"publish reads a secret":         {plant(release, "GH_TOKEN: ${{ github.token }}\n          REPO: ${{ github.repository }}\n          TAG: ${{ github.ref_name }}\n          DIR", "GH_TOKEN: ${{ secrets.RELEASE_TOKEN }}\n          REPO: ${{ github.repository }}\n          TAG: ${{ github.ref_name }}\n          DIR"), "reads a secret"},
		"publish builds":                 {plant(release, "          v=${TAG#v}\n          want=(checksums.txt)\n", "          go build ./...\n          v=${TAG#v}\n          want=(checksums.txt)\n"), "publish job runs go build"},
		"undraft before the check":       {plant(release, "          gh release create ", "          gh release edit \"$TAG\" --repo \"$REPO\" --draft=false\n          gh release create "), "undrafts the release before it checks"},
		"not created a draft":            {plant(release, "--repo \"$REPO\" --draft --verify-tag", "--repo \"$REPO\" --verify-tag"), "does not create the release a draft"},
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

// recordProofStep is the record job's first step, the read of the proof job's outputs.
func recordProofStep(t *testing.T, release string) string {
	t.Helper()
	var w releaseWorkflow
	if err := decodeWorkflow(release, &w); err != nil {
		t.Fatal(err)
	}
	steps := w.Jobs["record"].Steps
	if len(steps) == 0 || !strings.Contains(steps[0].Run, `"$PROVED"`) {
		t.Fatalf("the record job's first step does not read the proof job's outputs: %+v", steps)
	}
	return steps[0].Run
}

// recordProofRun runs the proof step as written, with the proof job's outputs planted in its
// environment, and returns whether it ended green and the summary and output it wrote.
func recordProofRun(t *testing.T, step string, env ...string) (bool, string) {
	t.Helper()
	summary := filepath.Join(t.TempDir(), "summary")
	// The script reaches bash on its stdin: the command line is constant.
	cmd := exec.CommandContext(t.Context(), "bash", "-s")
	cmd.Stdin = strings.NewReader(step)
	cmd.Env = append(configtest.Inherited(), append(env, "GITHUB_STEP_SUMMARY="+summary)...)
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

// TestTheRecordJobReadsTheProofJobsOutputs: the record job's first step, run as it is written, with
// the proof job's outputs planted. A tree proved by a batch, a push, a nightly or a merge queue is
// green, and its summary names the proving run and the nightly's Windows and macOS as they ended. A
// proved of anything but true, a tree or run missing or malformed, a source the tag does not take,
// no job listed, and a tag that is no version are each red. Windows and macOS red, absent or
// unanswered never turn it red. Planted: the verdict read as proved or empty, which lets a
// tree no run proved through; and the system read made a condition, which turns a green tag red.
func TestTheRecordJobReadsTheProofJobsOutputs(t *testing.T) {
	t.Parallel()
	if why := recordLegJQ(t); why != "" {
		t.Logf("the proof step is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	step := recordProofStep(t, read(t, releaseWorkflowFile))
	const tree = "0123456789abcdef0123456789abcdef01234567"
	const run = "https://github.com/owner/name/actions/runs/42"
	good := map[string]string{
		"PROVED": "true", "PROVED_TREE": tree, "PROOF_RUN": run, "PROOF_SOURCE": "batch",
		"PROOF_JOBS": `{"unit":"success"}`, "OS_PROOF": `{"windows-latest":"green","macos-latest":"green"}`, "TAG": "v1.2.3",
	}
	with := func(k, v string) []string {
		var env []string
		for key, val := range good {
			if key == k {
				val = v
			}
			env = append(env, key+"="+val)
		}
		return env
	}
	type proofCase struct {
		env   []string
		says  string
		green bool
	}
	cases := map[string]proofCase{
		"proved by a batch":           {with("TAG", "v1.2.3"), "was proved by the batch run " + run, true},
		"proved by a push":            {with("PROOF_SOURCE", "push"), "the push run", true},
		"proved by the nightly":       {with("PROOF_SOURCE", "nightly"), "the nightly run", true},
		"proved by a merge queue":     {with("PROOF_SOURCE", "merge_group"), "the merge_group run", true},
		"a prerelease tag":            {with("TAG", "v1.2.3-rc.1"), "was proved", true},
		"windows red":                 {with("OS_PROOF", `{"windows-latest":"red","macos-latest":"absent"}`), "windows-latest red, macos-latest absent", true},
		"os-proof answered nothing":   {with("OS_PROOF", ""), "os-proof gave no answer", true},
		"not proved":                  {with("PROVED", "false"), "proved is 'false'", false},
		"proved empty":                {with("PROVED", ""), "proved is ''", false},
		"proved yes":                  {with("PROVED", "yes"), "proved is 'yes'", false},
		"no tree":                     {with("PROVED_TREE", ""), "named no tree", false},
		"no proving run":              {with("PROOF_RUN", ""), "named no proving run", false},
		"a source the tag refuses":    {with("PROOF_SOURCE", "label"), "not one the tag takes", false},
		"no source":                   {with("PROOF_SOURCE", ""), "not one the tag takes", false},
		"no job listed":               {with("PROOF_JOBS", "{}"), "listed no job", false},
		"a branch where a tag stands": {with("TAG", "main"), "is not a release tag", false},
	}
	for name, c := range cases {
		green, said := recordProofRun(t, step, c.env...)
		if green != c.green || !strings.Contains(said, c.says) {
			t.Errorf("%s: green %v, want %v, and it should say %q; it said:\n%s", name, green, c.green, c.says, said)
		}
	}
	for plant, p := range map[string]struct {
		from, to, under string
	}{
		"proved or empty lets an unproved tree through": {`[ "$PROVED" = true ] || fail`, `[ "$PROVED" != false ] || fail`, "proved empty"},
		"a system made a condition":                     {`systems="unknown, os-proof gave no answer"`, `fail "os-proof gave no answer"`, "os-proof answered nothing"},
	} {
		planted := strings.Replace(step, p.from, p.to, 1)
		if planted == step {
			t.Fatalf("%s: the plant finds no %q", plant, p.from)
		}
		c := cases[p.under]
		green, said := recordProofRun(t, planted, c.env...)
		if green == c.green && strings.Contains(said, c.says) {
			t.Errorf("%s: %s still reads as the real step does; the test reads nothing:\n%s", plant, p.under, said)
		}
	}
}

const nightlyScript = ".github/scripts/nightly-vuln.sh"

// nightlyFixture is what the fake gh answers for one run of the nightly read: the runs each event
// lists, the run's own record and jobs, and the blob of each module file at the nightly's commit and
// at the tag's.
type nightlyFixture struct {
	schedule, dispatch string            // the runs list of the event, as gh's API gives it ("" is none)
	title, head        string            // the run's display_title and head_sha
	vuln               string            // the conclusion of the job named nightly / deps, "" for no such job
	blobs              map[string]string // "<file>@<ref>" to its blob sha; absent is a 404
}

const nightlyTag = "tagtagtagtagtagtagtagtagtagtagtagtagtag0"
const nightlyHead = "headheadheadheadheadheadheadheadheadhead"

// nightlyRun runs the nightly read as written against the fixture, at NOW, and returns whether it
// ended green and the summary and output it wrote.
func nightlyRun(t *testing.T, fx nightlyFixture, now string) (bool, string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runs := func(list string) string {
		if list == "" {
			return `{"workflow_runs":[]}`
		}
		return `{"workflow_runs":[` + list + `]}`
	}
	write("schedule.json", runs(fx.schedule))
	write("dispatch.json", runs(fx.dispatch))
	write("run.json", `{"head_sha":"`+fx.head+`","display_title":"`+fx.title+`"}`)
	jobs := `{"jobs":[]}`
	if fx.vuln != "" {
		jobs = `{"jobs":[{"name":"nightly / fuzz","conclusion":"success"},{"name":"nightly / deps","conclusion":"` + fx.vuln + `"}]}`
	}
	write("jobs.json", jobs)
	for k, v := range fx.blobs {
		write("blob-"+strings.NewReplacer("/", "_", "@", "-").Replace(k), `{"sha":"`+v+`"}`)
	}
	// The fake gh answers an API path from the fixture files and applies the --jq filter with jq, as gh does.
	gh, err := os.ReadFile(filepath.Join("testdata", "fake-gh.sh"))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), gh, 0o700); err != nil {
		t.Fatal(err)
	}
	summary := filepath.Join(dir, "summary")
	script, err := os.ReadFile(filepath.Join("..", nightlyScript))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", "-s")
	cmd.Stdin = strings.NewReader(string(script))
	cmd.Env = append(configtest.Inherited(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FIXTURES="+dir, "REPO=o/r", "SHA="+nightlyTag, "NIGHTLY=long-runs.yml", "NOW="+now, "GITHUB_STEP_SUMMARY="+summary)
	out, runErr := cmd.CombinedOutput()
	b, rerr := os.ReadFile(summary)
	if rerr != nil && !os.IsNotExist(rerr) {
		t.Fatal(rerr)
	}
	return runErr == nil, string(b) + string(out)
}

// TestTheNightlyReadJudgesEachRunItMightTake runs the nightly read as the record job runs it against a fake
// gh: a scheduled run and a dispatch with its title right are green; a title naming another commit than the
// run's head, a run older than two days, a vuln job that did not succeed or is absent, a module blob that
// differs and no run at all are red. Risk: a read that takes a scan of another commit or graph, or a stale or
// failed one, for the tag's.
func TestTheNightlyReadJudgesEachRunItMightTake(t *testing.T) {
	t.Parallel()
	if why := recordLegJQ(t); why != "" {
		t.Logf("the nightly read is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	const now = "1796900000" // 2026-12-10T10:53:20Z
	run := func(event, at string) string {
		return `{"id":7,"created_at":"` + at + `","event":"` + event + `"}`
	}
	same := map[string]string{}
	for _, f := range []string{"go.mod", "go.sum", "tools/go.mod", "tools/go.sum"} {
		same[f+"@"+nightlyHead] = "blob-" + f
		same[f+"@"+nightlyTag] = "blob-" + f
	}
	good := nightlyFixture{dispatch: run("workflow_dispatch", "2026-12-10T03:00:00Z"), head: nightlyHead,
		title: "long runs at " + nightlyHead, vuln: "success", blobs: same}
	with := func(edit func(*nightlyFixture)) nightlyFixture {
		fx := good
		fx.blobs = map[string]string{}
		maps.Copy(fx.blobs, good.blobs)
		edit(&fx)
		return fx
	}
	for name, c := range map[string]struct {
		fx    nightlyFixture
		green bool
		says  string
	}{
		"a dispatch with its title right": {good, true, "vuln: passed"},
		"a scheduled run, whatever its title": {with(func(f *nightlyFixture) {
			f.dispatch, f.schedule, f.title = "", run("schedule", "2026-12-10T03:00:00Z"), "scheduled"
		}), true, "vuln: passed"},
		"a title naming another commit": {with(func(f *nightlyFixture) { f.title = "long runs at someothercommit" }), false, "read another commit"},
		"an empty title":                {with(func(f *nightlyFixture) { f.title = "" }), false, "read another commit"},
		"a run over two days old": {with(func(f *nightlyFixture) {
			f.dispatch = run("workflow_dispatch", "2026-12-08T09:00:00Z")
		}), false, "more than two days ago"},
		"a vuln job that failed":                 {with(func(f *nightlyFixture) { f.vuln = "failure" }), false, "ended failure"},
		"a vuln job that was skipped":            {with(func(f *nightlyFixture) { f.vuln = "skipped" }), false, "ended skipped"},
		"no vuln job":                            {with(func(f *nightlyFixture) { f.vuln = "" }), false, "no job named nightly / deps"},
		"a go.sum that differs":                  {with(func(f *nightlyFixture) { f.blobs["go.sum@"+nightlyTag] = "another" }), false, "go.sum at the nightly's commit"},
		"a tools module file missing at the tag": {with(func(f *nightlyFixture) { delete(f.blobs, "tools/go.sum@"+nightlyTag) }), false, "tools/go.sum at the nightly's commit"},
		"no completed run":                       {with(func(f *nightlyFixture) { f.dispatch = "" }), false, "has completed"},
		"the newer of a schedule and a dispatch is a bad dispatch": {with(func(f *nightlyFixture) {
			f.schedule = run("schedule", "2026-12-09T03:00:00Z")
			f.title = "long runs at someothercommit"
		}), false, "read another commit"},
	} {
		green, said := nightlyRun(t, c.fx, now)
		if green != c.green || !strings.Contains(said, c.says) {
			t.Errorf("%s: green %v, want %v, saying %q:\n%s", name, green, c.green, c.says, said)
		}
	}
}

// TestTheLongRunsTitleNamesTheCommitItRead: the nightly read accepts a dispatched long-runs run only when
// its title is "long runs at <head_sha>", so long-runs.yml's run-name must carry the commit the jobs
// check out: a pull request's head, else the run's own sha (go-nightly has no sha input, so a dispatch runs the
// branch's head).
func TestTheLongRunsTitleNamesTheCommitItRead(t *testing.T) {
	t.Parallel()
	text := read(t, longRunsFile)
	const want = "run-name: long runs at ${{ github.event.pull_request.head.sha || github.sha }}"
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
