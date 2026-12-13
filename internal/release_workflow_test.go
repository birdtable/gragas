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

const (
	releaseWorkflowFile = ".github/workflows/release.yml"
	releaseBuildScript  = ".github/scripts/release-build.sh"
	installLegScript    = ".github/scripts/install-leg.sh"
	installRunFile      = ".github/workflows/install-run.yml"
	// goRelease is birdtable/ci's release workflow at the commit release.yml pins.
	goRelease = "birdtable/ci/.github/workflows/go-release.yml@65664bd4b22e7b209abd900cf3ddfd1c20b6430f"
)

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
		Steps       []ciStep          `json:"steps"`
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

// releaseWorkflowProblems is what is wrong with release.yml's text.
func releaseWorkflowProblems(release string) []string {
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
	if got := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(got, []string{"record", "release"}) {
		out = append(out, "release.yml's jobs are "+strings.Join(got, ", ")+", not record and release: every other job is go-release's")
	}
	out = append(out, releaseTokenProblems(w)...)
	out = append(out, releaseCallProblems(w)...)
	out = append(out, releaseReadProblems(w)...)
	slices.Sort(out)
	return out
}

// releaseTokenProblems: the workflow's token reads contents alone; the record job's reads the Actions
// runs too, and the release job's, which go-release's jobs take no more than, writes contents and
// reads the Actions runs.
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
		case "release":
			want = map[string]string{"contents": "write", "actions": "read"}
		}
		if (j.Permissions != nil || want != nil) && !maps.Equal(j.Permissions, want) {
			out = append(out, "release.yml's "+name+" job is given a token other than its own: only record and release read the Actions runs, and only release writes contents")
		}
	}
	return out
}

// releaseCallProblems: the release job calls go-release at the pinned commit once record is green,
// with the tag, the tree proof of test.yml's runs and the drains', the build of release-build.sh in
// its three parts, the archives alone as assets, and install-leg.sh run on Linux and macOS over the
// tag's own archives.
func releaseCallProblems(w releaseWorkflow) []string {
	j, ok := w.Jobs["release"]
	if !ok || j.Uses != goRelease {
		return []string{"release.yml's release job does not call " + goRelease}
	}
	var out []string
	if !slices.Equal(j.Needs, []string{"record"}) || j.If != "" {
		out = append(out, "release.yml's release job does not wait for record alone, with no if of its own")
	}
	install := `[{"os": "ubuntu-latest", "archive": "linux_amd64.tar.gz"}, {"os": "macos-latest", "archive": "darwin_arm64.tar.gz"}]`
	want := ciTexts{
		"tag":              "${{ github.ref_name }}",
		"workflow-paths":   `[".github/workflows/test.yml"]`,
		"batch-branch":     "drain-*",
		"prebuild-command": "bash " + releaseBuildScript + " prebuild",
		"build-command":    "bash " + releaseBuildScript + " build",
		"check-command":    "bash " + releaseBuildScript + " check",
		"assets":           "*.tar.gz",
		"install":          install,
		"install-command":  `DIR="$PWD/$DIST" bash ` + installLegScript,
	}
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if j.With[k] != want[k] {
			out = append(out, "release.yml's release job gives go-release "+k+" '"+j.With[k]+"', not '"+want[k]+"'")
		}
	}
	for _, k := range slices.Sorted(maps.Keys(j.With)) {
		if _, ok := want[k]; !ok {
			out = append(out, "release.yml's release job gives go-release "+k+", which it does not take from this file")
		}
	}
	return out
}

// releaseReadProblems: the record job waits for nothing, reads the nightly's vuln job at the tag's
// module graph in one step, failing closed, checks out the tree without keeping its credentials, and
// builds nothing and reads no run of the tests: the proof is go-release's verdict alone.
func releaseReadProblems(w releaseWorkflow) []string {
	var out []string
	j := w.Jobs["record"]
	if len(j.Needs) > 0 || j.If != "" {
		out = append(out, "release.yml's record job waits for a job or has an if: it is the first")
	}
	record := runsOf(w, "record")
	if !strings.Contains(record, "bash .github/scripts/nightly-vuln.sh") {
		out = append(out, "release.yml's record job does not read bash .github/scripts/nightly-vuln.sh")
	}
	for _, bad := range []string{"drain-", "gragas-dev", "go build", "goreleaser", `select(.name == "test"`, `startswith("test (")`} {
		if strings.Contains(record, bad) {
			out = append(out, "release.yml's record job reads or runs "+bad+": the proof is go-release's verdict")
		}
	}
	for _, st := range j.Steps {
		if strings.HasPrefix(st.Uses, "actions/checkout@") && st.With["persist-credentials"] != "false" {
			out = append(out, "release.yml's record job checks out the tree and keeps its credentials")
		}
	}
	return out
}

// releaseBuildProblems: release-build.sh's systems are the Taskfile's CROSS; its build is the tag's,
// with publishing skipped and the module proxy off, the rebuild's with a cold cache; and its check
// runs hatch release check, then gragas-release verify.
func releaseBuildProblems(script string, cross []string) []string {
	var out []string
	if !strings.Contains(script, "\nSYSTEMS="+strings.Join(cross, ",")+"\n") {
		out = append(out, "release-build.sh's SYSTEMS is not the Taskfile's CROSS, "+strings.Join(cross, ","))
	}
	_, build, _ := strings.Cut(script, "\n  build)\n")
	build, _, _ = strings.Cut(build, "\n    ;;\n")
	build += "\n" // the cut takes the newline that ends the case's last line
	if !strings.Contains(build, "GOPROXY=off GORELEASER_CURRENT_TAG=\"$TAG\" ./.tools/bin/goreleaser release --clean --skip=publish\n") || strings.Contains(build, "--snapshot") {
		out = append(out, "release-build.sh's goreleaser is not the tag's build with publishing skipped and the module proxy off")
	}
	if !strings.Contains(build, `if [ "${GITHUB_JOB:-}" = rebuild ]; then`+"\n      GOCACHE=\"$RUNNER_TEMP/cache-rebuild\"\n") {
		out = append(out, "release-build.sh's rebuild does not build with a cache of its own")
	}
	_, check, _ := strings.Cut(script, "\n  check)\n")
	check, _, _ = strings.Cut(check, "\n    ;;\n")
	last := -1
	for _, want := range []string{"hatch release check --dist dist --wrapped", "gragas-release verify -C . -dist dist -tag"} {
		i := strings.Index(check, want)
		if i < 0 || i < last {
			out = append(out, "release-build.sh's check lacks "+want+", or runs it before the step ahead of it")
		}
		last = max(last, i)
	}
	return out
}

// pinnedGoRelease: uses names birdtable/ci's go-release at a full commit sha.
func pinnedGoRelease(uses string) bool {
	sha, ok := strings.CutPrefix(uses, "birdtable/ci/.github/workflows/go-release.yml@")
	return ok && len(sha) == 40 && strings.Trim(sha, "0123456789abcdef") == ""
}

// installCallProblems: install-run.yml is dispatched by hand with a required tag, and is one call of
// go-release at a pinned commit, refused at a tag's own ref so its publish never runs, that runs
// install-leg.sh on Linux and macOS and holds the two legs to one approved digest.
func installCallProblems(text string) []string {
	var w struct {
		On map[string]struct {
			Inputs map[string]struct {
				Required bool   `json:"required"`
				Type     string `json:"type"`
			} `json:"inputs"`
		} `json:"on"`
		Jobs map[string]struct {
			If    string            `json:"if"`
			Uses  string            `json:"uses"`
			Steps []json.RawMessage `json:"steps"`
		} `json:"jobs"`
	}
	if err := decodeWorkflow(text, &w); err != nil {
		return []string{"install-run.yml: " + err.Error()}
	}
	var out []string
	in := w.On["workflow_dispatch"].Inputs
	if len(w.On) != 1 || len(in) != 1 || !in["tag"].Required || in["tag"].Type != "string" {
		out = append(out, "install-run.yml is not dispatched by hand alone, with a required tag")
	}
	call, ok := w.Jobs["install-run"]
	if len(w.Jobs) != 1 || !ok || len(call.Steps) > 0 || !pinnedGoRelease(call.Uses) {
		out = append(out, "install-run.yml is not one call of go-release at a pinned commit")
	}
	if call.If != "github.ref_type != 'tag'" {
		out = append(out, "install-run.yml may run at a tag's own ref, where go-release publishes")
	}
	for _, want := range []string{
		"      tag: ${{ inputs.tag }}\n",
		"      install-command: DIR=\"$PWD/$DIST\" bash " + installLegScript + "\n",
		"      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n",
	} {
		if !strings.Contains(text, want) {
			out = append(out, "install-run.yml lacks "+strings.TrimSpace(want))
		}
	}
	return out
}

// installLegProblems: install-leg.sh installs the tag's archive by the tag's version, and the
// snapshot's when no tag is given, held to its line of the checksum file, and refuses a runner of
// another system than the caller named.
func installLegProblems(leg string) []string {
	var out []string
	for _, want := range []string{
		"  version=${TAG#v}\n", `archive="gragas_${version}_${os}_${arch}.tar.gz"`, "version=0.0.0-snapshot\n",
		`if [ -n "$ARCHIVE" ] && [ "$ARCHIVE" != "${os}_${arch}.tar.gz" ]; then`,
		`if [ "$got" != "$want" ]; then`, `printf '%s\n' "$digest" > "$DIGEST_FILE"`,
	} {
		if !strings.Contains(leg, want) {
			out = append(out, "install-leg.sh lacks "+strings.TrimSpace(want))
		}
	}
	return out
}

// testTagProblems: test.yml runs on no tag, so go-release's verdict on test.yml's runs is the one
// verdict on a tag.
func testTagProblems(test string) []string {
	var w releaseWorkflow
	if err := decodeWorkflow(test, &w); err != nil {
		return []string{"test.yml: " + err.Error()}
	}
	var tp pushOn
	if err := json.Unmarshal(w.On["push"], &tp); err != nil || len(tp.Tags) > 0 || w.On["release"] != nil || w.On["create"] != nil {
		return []string{"test.yml runs on a tag: release.yml's go-release alone judges a tag"}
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
// runs no test, and test.yml runs on no tag, so go-release's verdict is the one verdict on a tag. It
// has two jobs: record, which reads the nightly's module graph against the tag's, and release, which
// calls go-release at the pinned commit once record is green, with release-build.sh's build and
// install-leg.sh on Linux and macOS. Its token reads contents, record's the Actions runs too, and
// release's writes contents; it reads no secret. release-build.sh builds for the Taskfile's systems,
// publishing nothing, with a cold cache in the rebuild, and checks then verifies. install-run.yml,
// dispatched by hand with a tag, is one pinned call of go-release that never runs at the tag itself,
// with install-leg.sh on Linux and macOS and one digest for both; install-leg.sh installs the tag's
// own archive and writes the digest it approved. Planted failures, each
// named: a token that writes, a job of steps beside the call, go-release unpinned, the release ahead
// of the record, a build-command of its own, no install on macOS, a snapshot build, a system dropped,
// a warm rebuild, verify ahead of the check, the vuln read taken out, gragas-dev run in the record,
// the record's checkout keeping its credentials, test.yml run on a tag again, install-run.yml run
// on a push, go-release unpinned there, run at the tag itself, its leg not install-leg.sh or its
// digests not held, and install-leg.sh naming the snapshot's archive on a tag or writing no digest.
func TestTheReleaseWorkflowProvesATagAndPublishesItLast(t *testing.T) {
	t.Parallel()
	release, script, test := read(t, releaseWorkflowFile), read(t, releaseBuildScript), read(t, testWorkflowFile)
	cross, err := systems()
	if err != nil {
		t.Fatal(err)
	}
	if p := releaseWorkflowProblems(release); len(p) > 0 {
		t.Errorf("release.yml:\n%s", strings.Join(p, "\n"))
	}
	if p := releaseBuildProblems(script, cross); len(p) > 0 {
		t.Errorf("release-build.sh:\n%s", strings.Join(p, "\n"))
	}
	if p := testTagProblems(test); len(p) > 0 {
		t.Errorf("test.yml:\n%s", strings.Join(p, "\n"))
	}
	const branches = "    branches: [main]\n"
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
	const stepsJob = "\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go build ./...\n"
	for claim, c := range map[string]struct {
		release, says string
	}{
		"a token that writes":            {plant(release, "permissions:\n  contents: read\n\ndefaults:", "permissions:\n  contents: write\n\ndefaults:"), "token is not contents: read alone"},
		"a job of steps beside the call": {release + stepsJob, "not record and release"},
		"go-release unpinned":            {plant(release, "go-release.yml@65664bd4b22e7b209abd900cf3ddfd1c20b6430f", "go-release.yml@main"), "does not call birdtable/ci"},
		"release ahead of the record":    {plant(release, "    needs: [record]\n", ""), "does not wait for record alone"},
		"a build of its own":             {plant(release, "build-command: bash .github/scripts/release-build.sh build", "build-command: go build ./..."), "gives go-release build-command"},
		"no install on macOS":            {plant(release, ",\n        {\"os\": \"macos-latest\", \"archive\": \"darwin_arm64.tar.gz\"}]", "]"), "gives go-release install"},
		"an input of its own":            {plant(release, "      assets: '*.tar.gz'\n", "      assets: '*.tar.gz'\n      os: '[\"windows-latest\"]'\n"), "gives go-release os, which"},
		"the release reads no actions":   {plant(release, "      contents: write\n      actions: read\n", "      contents: write\n"), "release job is given a token other than its own"},
		"the record writes":              {plant(release, "      contents: read\n      actions: read\n    steps:", "      contents: write\n      actions: read\n    steps:"), "record job is given a token other than its own"},
		"the read dropped":               {plant(release, "run: bash .github/scripts/nightly-vuln.sh", "run: echo read"), "does not read bash .github/scripts/nightly-vuln.sh"},
		"a drain stands in":              {plant(release, "run: bash .github/scripts/nightly-vuln.sh", "run: bash .github/scripts/nightly-vuln.sh && gragas-dev proved"), "reads or runs gragas-dev"},
		"the record waits":               {plant(release, "  record:\n    runs-on:", "  record:\n    needs: [release]\n    runs-on:"), "record job waits for a job"},
		"the checkout keeps credentials": {plant(release, "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n", "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n"), "keeps its credentials"},
		"a secret read":                  {plant(release, "GH_TOKEN: ${{ github.token }}", "GH_TOKEN: ${{ secrets.RELEASE_TOKEN }}"), "reads a secret"},
	} {
		got := strings.Join(releaseWorkflowProblems(c.release), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	for claim, c := range map[string]struct {
		script, says string
	}{
		"a snapshot build":      {plant(script, "--clean --skip=publish", "--clean --snapshot"), "goreleaser is not the tag's build"},
		"the proxy on":          {plant(script, "GOPROXY=off GORELEASER", "GORELEASER"), "goreleaser is not the tag's build"},
		"a system dropped":      {plant(script, ",freebsd/amd64\n", "\n"), "not the Taskfile's CROSS"},
		"a warm rebuild":        {plant(script, `      GOCACHE="$RUNNER_TEMP/cache-rebuild"`, `      GOCACHE="$(go env GOCACHE)"`), "does not build with a cache of its own"},
		"verify ahead of check": {plant(script, "    go tool -modfile=tools/go.mod hatch release check", "    go run -trimpath ./cmd/gragas-release verify -C . -dist dist -tag x\n    go tool -modfile=tools/go.mod hatch release check"), "runs it before the step ahead of it"},
		"no verify":             {plant(script, "gragas-release verify -C . -dist dist -tag", "gragas-release sources -C ."), "lacks gragas-release verify"},
	} {
		got := strings.Join(releaseBuildProblems(c.script, cross), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	install, leg := read(t, installRunFile), read(t, installLegScript)
	if p := installCallProblems(install); len(p) > 0 {
		t.Errorf("install-run.yml:\n%s", strings.Join(p, "\n"))
	}
	if p := installLegProblems(leg); len(p) > 0 {
		t.Errorf("install-leg.sh:\n%s", strings.Join(p, "\n"))
	}
	for claim, c := range map[string]struct {
		install, says string
	}{
		"run on a push":        {plant(install, "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"), "is not dispatched by hand alone"},
		"go-release unpinned":  {plant(install, "go-release.yml@", "go-release.yml@main #"), "not one call of go-release at a pinned commit"},
		"run at the tag":       {plant(install, "    if: github.ref_type != 'tag'\n", ""), "may run at a tag's own ref"},
		"a leg of its own":     {plant(install, "bash "+installLegScript+"\n", "gragas check\n"), "lacks install-command"},
		"the digests not held": {plant(install, "      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n", ""), "lacks install-digest"},
	} {
		got := strings.Join(installCallProblems(c.install), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	for claim, c := range map[string]struct {
		leg, says string
	}{
		"the snapshot on a tag": {plant(leg, `archive="gragas_${version}_${os}_${arch}.tar.gz"`, `archive="gragas_0.0.0-snapshot_${os}_${arch}.tar.gz"`), "lacks archive="},
		"any runner taken":      {plant(leg, `if [ -n "$ARCHIVE" ] && [ "$ARCHIVE" != "${os}_${arch}.tar.gz" ]; then`, `if false; then`), "lacks if [ -n \"$ARCHIVE\" ]"},
		"the sum unchecked":     {plant(leg, `if [ "$got" != "$want" ]; then`, `if false; then`), "lacks if [ \"$got\" != \"$want\" ]"},
		"the digest unwritten":  {plant(leg, `printf '%s\n' "$digest" > "$DIGEST_FILE"`, `true`), "lacks printf"},
	} {
		got := strings.Join(installLegProblems(c.leg), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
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
// check out: the run's own sha, which a schedule or a dispatch sets (go-nightly has no sha input, so a dispatch runs the
// branch's head).
func TestTheLongRunsTitleNamesTheCommitItRead(t *testing.T) {
	t.Parallel()
	text := read(t, longRunsFile)
	const want = "run-name: long runs at ${{ github.sha }}"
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
