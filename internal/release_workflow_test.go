package internal

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/ordered"
)

const (
	releaseWorkflowFile = ".github/workflows/release.yml"
	releaseBuildScript  = ".github/scripts/release-build.sh"
	installLegScript    = ".github/scripts/install-leg.sh"
	npmReleaseScript    = ".github/scripts/npm-release.sh"
	installRunFile      = ".github/workflows/install-run.yml"
	// goRelease is birdtable/ci's release workflow as release.yml calls it.
	goRelease = "birdtable/ci/.github/workflows/go-release.yml@main"
)

// engineTargets are the engine rows every caller of go-release gives: the cgo build of each target of the
// release on a runner of its own system, the Linux rows on the oldest images, so the glibc floor is 2.35.
const engineTargets = `[{"target": "linux_amd64", "os": "ubuntu-22.04", "cgo": true}, {"target": "linux_arm64", "os": "ubuntu-22.04-arm", "cgo": true}, {"target": "darwin_arm64", "os": "macos-latest", "cgo": true}, {"target": "windows_amd64", "os": "windows-latest", "cgo": true}]`

// engineCopyScript is the gobinary-less tool .goreleaser.yaml names in place of go.
const engineCopyScript = ".github/scripts/engine-copy.sh"

// engineCopyProblems: engine-copy.sh takes only the arguments goreleaser gives it, and places a binary only
// when it is there and is a cgo build of the system it is placed for.
func engineCopyProblems(script string) []string {
	var out []string
	for _, c := range []struct{ want, why string }{
		{`[ "${1:-}" = build ] || die`, "does not refuse a first argument that is not build"},
		{`*) die "unexpected argument '$1'" ;;`, "does not refuse an argument it does not expect"},
		{`[ "$main" = ./cmd/gragas ] || die`, "does not refuse a program other than ./cmd/gragas"},
		{`[ -f "$src" ] || die`, "does not refuse a binary that is not there"},
		{`for want in "GOOS=$goos" "GOARCH=$goarch" "CGO_ENABLED=1"; do`, "does not hold the binary to its GOOS, GOARCH and CGO_ENABLED=1"},
		{`go version -m "$src"`, "does not read the binary's build settings with go version -m"},
		{`|| die "$src is not built with $want"`, "does not refuse a binary built for another target"},
		{"\ncp \"$src\" \"$out\"\n", "does not place the binary at the -o path"},
	} {
		if !strings.Contains(script, c.want) {
			out = append(out, "engine-copy.sh "+c.why)
		}
	}
	if strings.Contains(script, "go build") {
		out = append(out, "engine-copy.sh builds: it only places the engine's binary")
	}
	return out
}

// releaseWorkflow is the parts of .github/workflows/release.yml the test reads.
type releaseWorkflow struct {
	On          map[string]json.RawMessage `json:"on"`
	Permissions map[string]string          `json:"permissions"`
	Env         map[string]string          `json:"env"`
	Jobs        map[string]struct {
		Needs       []string          `json:"needs"`
		RunsOn      string            `json:"runs-on"`
		Environment string            `json:"environment"`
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
	if got := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(got, []string{"npm", "pack", "release"}) {
		out = append(out, "release.yml's jobs are "+strings.Join(got, ", ")+", not npm, pack and release: every other job is go-release's")
	}
	out = append(out, releaseTokenProblems(w)...)
	out = append(out, releaseCallProblems(w)...)
	out = append(out, releaseNpmProblems(release, w)...)
	slices.Sort(out)
	return out
}

// releaseTokenProblems: the workflow's token reads contents alone; the release job's, which go-release's
// jobs take no more than, writes contents and reads the Actions runs; pack reads contents; and npm alone
// is given id-token.
func releaseTokenProblems(w releaseWorkflow) []string {
	var out []string
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "release.yml's token is not contents: read alone")
	}
	want := map[string]map[string]string{
		"release": {"contents": "write", "actions": "read"},
		"pack":    {"contents": "read"},
		"npm":     {"contents": "read", "id-token": "write"},
	}
	for name, j := range w.Jobs {
		if (j.Permissions != nil || want[name] != nil) && !maps.Equal(j.Permissions, want[name]) {
			out = append(out, "release.yml's "+name+" job is given a token other than its own")
		}
	}
	return out
}

// releaseNpmProblems: pack waits for the release and npm for pack, each on GitHub's own runner, npm in
// the environment npm and pack in none, and npm only at a tag without a prerelease. Each job is these
// steps and no other, the actions pinned by commit (TestEveryCallerPinsWhatItRuns holds that), and
// holds no other key.
func releaseNpmProblems(release string, w releaseWorkflow) []string {
	var keys struct {
		Jobs map[string]map[string]json.RawMessage `json:"jobs"`
	}
	if err := decodeWorkflow(release, &keys); err != nil {
		return []string{"release.yml: " + err.Error()}
	}
	checkout := ciStep{Uses: "actions/checkout", With: ciTexts{"persist-credentials": "false"}}
	archives := ciTexts{"name": "npm-archives", "path": "${{ runner.temp }}/npm-archives"}
	upload := maps.Clone(archives)
	upload["if-no-files-found"] = "error"
	var out []string
	for _, job := range []struct {
		name, needs, environment string
		when                     string
		keys                     []string
		steps                    []ciStep
	}{
		{"pack", "release", "", "", []string{"needs", "permissions", "runs-on", "steps"}, []ciStep{
			checkout,
			{Uses: "actions/setup-go", With: ciTexts{"go-version-file": "go.mod", "cache": "false"}},
			{Run: "bash " + npmReleaseScript + " pack"},
			{Uses: "actions/upload-artifact", With: upload},
		}},
		{"npm", "pack", "npm", "${{ !contains(github.ref_name, '-') }}", []string{"environment", "if", "needs", "permissions", "runs-on", "steps"}, []ciStep{
			checkout,
			{Uses: "actions/download-artifact", With: archives},
			{Run: "bash " + npmReleaseScript + " publish"},
		}},
	} {
		j := w.Jobs[job.name]
		say := func(what string) { out = append(out, "release.yml's "+job.name+" job "+what) }
		if !slices.Equal(j.Needs, []string{job.needs}) {
			say("does not wait for " + job.needs + " alone")
		}
		if j.RunsOn != "ubuntu-latest" {
			say("is not on GitHub's ubuntu-latest")
		}
		if j.Environment != job.environment {
			say("runs in the environment '" + j.Environment + "', not '" + job.environment + "'")
		}
		if j.If != job.when {
			say("runs if '" + j.If + "', not '" + job.when + "'")
		}
		if got := slices.Sorted(maps.Keys(keys.Jobs[job.name])); !slices.Equal(got, job.keys) {
			say("holds " + strings.Join(got, ", ") + ", not " + strings.Join(job.keys, ", "))
		}
		same := slices.EqualFunc(j.Steps, job.steps, func(got, want ciStep) bool {
			action, _, _ := strings.Cut(got.Uses, "@")
			return action == want.Uses && got.Run == want.Run && got.If == "" && len(got.Env) == 0 && maps.Equal(got.With, want.With)
		})
		if !same {
			say("has steps other than its own")
		}
	}
	return out
}

// nightlyJobsInput is what release.yml asks go-release to find passed in the nightly's run of the tag's commit.
const nightlyJobsInput = `{"workflow": "long-runs.yml", "jobs": ["nightly / extra-check ci-try-empty ubuntu-latest"]}`

// nightlyNameProblems is what is wrong with the names of nightlyJobsInput against long-runs.yml: each is the job
// go-nightly makes of one of the nightly's extra checks on one of its systems, ubuntu-latest where a row names none,
// under the caller job's id, which a name of the job's own would replace.
func nightlyNameProblems(t *testing.T, longRuns string) []string {
	t.Helper()
	var asked struct{ Jobs []string }
	if err := json.Unmarshal([]byte(nightlyJobsInput), &asked); err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			Name, Uses string
		} `json:"jobs"`
	}
	ciDocInto(t, longRuns, &w)
	var given []string
	if j := w.Jobs["nightly"]; j.Name == "" && strings.HasPrefix(j.Uses, "birdtable/ci/.github/workflows/go-nightly.yml@") {
		for _, e := range nightlyEntries(t, longRuns) {
			systems := e.Systems
			if len(systems) == 0 {
				systems = []string{"ubuntu-latest"}
			}
			for _, system := range systems {
				given = append(given, "nightly / extra-check "+e.Task+" "+system)
			}
		}
	}
	var out []string
	for _, name := range asked.Jobs {
		if !slices.Contains(given, name) {
			out = append(out, "long-runs.yml gives no job "+name+", which release.yml asks for")
		}
	}
	return out
}

// TestTheReleaseAsksForAJobTheNightlyHas: the job release.yml asks go-release for by its full name is one
// long-runs.yml makes. Planted: the check renamed or moved to another system, and the caller job
// given a name of its own. Risk: a renamed job is found only when a tag is red.
func TestTheReleaseAsksForAJobTheNightlyHas(t *testing.T) {
	t.Parallel()
	workflow := read(t, longRunsFile)
	for _, p := range nightlyNameProblems(t, workflow) {
		t.Error(p)
	}
	for name, plant := range map[string][2]string{
		"the check renamed":           {`{"task": "ci-try-empty",`, `{"task": "ci-try-projects",`},
		"the check on another system": {`{"task": "ci-try-empty",`, `{"task": "ci-try-empty", "systems": ["macos-latest"],`},
		"the caller job named":        {"\n  nightly:\n", "\n  nightly:\n    name: The night\n"},
	} {
		if !strings.Contains(workflow, plant[0]) {
			t.Fatalf("%s: the plant finds no %q", name, plant[0])
		}
		if len(nightlyNameProblems(t, strings.Replace(workflow, plant[0], plant[1], 1))) == 0 {
			t.Errorf("%s: judged sound", name)
		}
	}
}

// releaseCallProblems: the release job calls go-release at main, waiting for nothing,
// with the tag, the tree proof of test.yml's runs and the drains', the nightly's vuln job of
// long-runs.yml, the build of release-build.sh in its three parts, the archives alone as assets, and
// install-leg.sh run on Linux and macOS over the tag's own archives, the two held to one digest.
func releaseCallProblems(w releaseWorkflow) []string {
	j, ok := w.Jobs["release"]
	if !ok || j.Uses != goRelease {
		return []string{"release.yml's release job does not call " + goRelease}
	}
	var out []string
	if len(j.Needs) > 0 || j.If != "" || len(j.Steps) > 0 {
		out = append(out, "release.yml's release job waits for a job, has an if or has steps: it is the call alone")
	}
	install := `[{"os": "ubuntu-latest", "archive": "linux_amd64.tar.gz"}, {"os": "macos-latest", "archive": "darwin_arm64.tar.gz"}]`
	want := ciTexts{
		"tag":              "${{ github.ref_name }}",
		"workflow-paths":   `[".github/workflows/test.yml"]`,
		"batch-branch":     "drain-*",
		"nightly-vuln":     "long-runs.yml",
		"nightly-jobs":     nightlyJobsInput,
		"engine-targets":   engineTargets,
		"engine-command":   "bash " + releaseBuildScript + " engine",
		"prebuild-command": "bash " + releaseBuildScript + " prebuild",
		"build-command":    "bash " + releaseBuildScript + " build",
		"check-command":    "bash " + releaseBuildScript + " check",
		"assets":           "*.tar.gz",
		"install":          install,
		"install-command":  `DIR="$PWD/$DIST" bash ` + installLegScript,
		"install-digest":   `["ubuntu-latest", "macos-latest"]`,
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
	if !strings.Contains(build, "GOPROXY=off GORELEASER_CURRENT_TAG=\"$TAG\" ./.tools/bin/goreleaser release --clean --skip=publish\n") || strings.Count(build, "--snapshot") != 1 || !strings.Contains(build, "if [ -n \"${DRY_RUN:-}\" ]; then\n      GOPROXY=off ./.tools/bin/goreleaser release --snapshot --clean --skip=publish\n    else\n      GOPROXY=off GORELEASER_CURRENT_TAG") {
		out = append(out, "release-build.sh's goreleaser is not the tag's build with publishing skipped and the module proxy off")
	}
	if !strings.Contains(build, `if [ "${GITHUB_JOB:-}" = rebuild ]; then`+"\n      GOCACHE=\"$RUNNER_TEMP/cache-rebuild\"\n") {
		out = append(out, "release-build.sh's rebuild does not build with a cache of its own")
	}
	_, engine, _ := strings.Cut(script, "\n  engine)\n")
	engine, _, _ = strings.Cut(engine, "\n  prebuild)\n")
	if !strings.Contains(engine, "\n    \"$out\" version\n") {
		out = append(out, "release-build.sh's engine lacks \"$out\" version: the binary it built is not started")
	}
	_, check, _ := strings.Cut(script, "\n  check)\n")
	check, _, _ = strings.Cut(check, "\n    ;;\n")
	last := -1
	for _, want := range []string{"hatch release check --dist dist --wrapped", "gragas-release verify -C . -dist dist -tag", `-systems "$SYSTEMS" -engine .tools/engine -record`} {
		i := strings.Index(check, want)
		if i < 0 || i < last {
			out = append(out, "release-build.sh's check lacks "+want+", or runs it before the step ahead of it")
		}
		last = max(last, i)
	}
	return out
}

// installCallProblems: install-run.yml is dispatched by hand with a required tag, and is one call of
// go-release at main, refused at a tag's own ref so its publish never runs, that runs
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
	if len(w.Jobs) != 1 || !ok || len(call.Steps) > 0 || call.Uses != goRelease {
		out = append(out, "install-run.yml is not one call of go-release at main")
	}
	if call.If != "github.ref_type != 'tag'" {
		out = append(out, "install-run.yml may run at a tag's own ref, where go-release publishes")
	}
	for _, want := range []string{
		"      tag: ${{ inputs.tag }}\n",
		"      engine-command: bash " + releaseBuildScript + " engine\n",
		"      install-command: DIR=\"$PWD/$DIST\" bash " + installLegScript + "\n",
		"      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n",
	} {
		if !strings.Contains(text, want) {
			out = append(out, "install-run.yml lacks "+strings.TrimSpace(want))
		}
	}
	return out
}

// engineRowsProblems: each call of go-release in the workflow file gives engineTargets as its engine
// rows, so the release, its dry run and the install run build the same targets on the same runners;
// a file with no call of go-release is a problem too, so the check never passes over nothing.
func engineRowsProblems(file, text string) []string {
	var w struct {
		Jobs map[string]struct {
			Uses string  `json:"uses"`
			With ciTexts `json:"with"`
		} `json:"jobs"`
	}
	if err := decodeWorkflow(text, &w); err != nil {
		return []string{file + ": " + err.Error()}
	}
	var out []string
	calls := 0
	for name, j := range w.Jobs {
		if !strings.HasPrefix(j.Uses, "birdtable/ci/.github/workflows/go-release.yml@") {
			continue
		}
		calls++
		if got := j.With["engine-targets"]; got != engineTargets {
			out = append(out, file+": job "+name+" gives engine-targets "+strconv.Quote(got)+", not the release's rows")
		}
	}
	if calls == 0 {
		out = append(out, file+" has no call of go-release")
	}
	slices.Sort(out)
	return out
}

// installLegProblems: install-leg.sh installs the tag's archive by the tag's version, and the
// snapshot's when no tag is given, held to its line of the checksum file, and refuses a runner of
// another system than the caller named. It approves the release's plugin once its bytes are the
// pinned bundle's, and pins the project to the release once the plugin is approved.
func installLegProblems(leg string) []string {
	var out []string
	for _, want := range []string{
		"  version=${TAG#v}\n", `archive="gragas_${version}_${os}_${arch}.tar.gz"`, "version=${VERSION:-0.0.0-snapshot}",
		`if [ -n "$ARCHIVE" ] && [ "$ARCHIVE" != "${os}_${arch}.tar.gz" ]; then`,
		`if [ "$got" != "$want" ]; then`, `printf '%s\n' "$digest" > "$DIGEST_FILE"`,
		// The tool installed is the one the bundle's manifest of contract 3 names.
		`done < <(jq -r '.wiring.install[]?' "$bundle/plugin.json" | tr -d '\r')`,
		// The bundle is the pinned version's folder, and a tree without it is refused by name.
		`source="plugins/golangci-lint/$plugin_version"`,
		`[ -d "$source" ] || fail`, `[ -f "$source/plugin.json" ] || fail`,
		// check judges the project against a release the leg makes, ends green, and then ends on
		// a finding with govet switched off.
		// The first init, of a plugin nobody approved, ends 4.
		`[ "$c" -eq 4 ] || fail`,
		// The release's plugin is approved only once the tag's two files are the pinned bundle's,
		// under the digest init named, and it is the one approved plugin of the pinned project.
		`for f in plugin.json plugin.wasm; do`,
		"cat-file blob \"refs/tags/v1.0.0:$shipped/$f\" | cmp - \"$bundle/$f\" ||\n    fail ",
		"[ \"$closing\" = \"--digest $rows_digest --apply\" ] ||\n  fail ",
		`gragas "${from[@]}" --digest "$rows_digest" --apply`,
		`[ "$rows" -ne 1 ] || [ "$approved" -ne 1 ]`,
		`gragas release tag "$work/releases/1.0.0" --apply`, `[ "$code" -eq 0 ] || bad`, `[ "$off" -eq 1 ] || bad`,
		`grep -q 'go\.general\.1 (golangci-lint govet)' <<<"$screen" || bad`,
		// The release's preset holds the rule, the project holds the placed file, and a
		// failed judgement ends the leg.
		`grep -qw govet "$preset" || fail`, `[ "$held" -eq 1 ] || bad`, `[ "$red" -eq 0 ] || exit 1`,
		// The project is committed and its base ref named, or CI finds no merge base.
		`git commit -q -m 'the project'`, `export GRAGAS_BASE_REF=main`,
	} {
		if !strings.Contains(leg, want) {
			out = append(out, "install-leg.sh lacks "+strings.TrimSpace(want))
		}
	}
	compare := strings.Index(leg, `| cmp - "$bundle/$f" ||`)
	approval := strings.Index(leg, "\ngragas \"${from[@]}\" --digest \"$rows_digest\" --apply\n")
	pinned := strings.Index(leg, "\ngragas \"${pin_to_book[@]}\"\n")
	if compare < 0 || approval < compare || pinned < approval {
		out = append(out, "install-leg.sh does not compare the plugin, then approve it, then pin the project")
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

// TestTheReleaseWorkflowProvesATagAndPublishesItLast: release.yml runs on a v* tag's push alone and
// runs no test, and test.yml runs on no tag, so go-release's verdict is the one verdict on a tag. Its
// one job, release, calls go-release at main with the nightly's vuln job of
// long-runs.yml, release-build.sh's build, and install-leg.sh on Linux and macOS held to one digest.
// Its token reads contents, and release's writes contents and reads the Actions runs; it reads no
// secret. release-build.sh builds for the Taskfile's systems, publishing nothing, with a cold cache in
// the rebuild, and checks then verifies. install-run.yml, dispatched by hand with a tag, is one
// call of go-release that never runs at the tag itself, with install-leg.sh on Linux and macOS and one
// digest for both; install-leg.sh installs the tag's own archive and writes the digest it approved.
// pack and npm are this file's own two jobs, held to releaseNpmProblems.
// Planted failures, each named: a token that writes, a job of steps beside the call, a token, an
// environment, a need, a runner, a condition, a key or a step of pack or npm other than its own, go-release
// called at another ref, the call behind an if, a build-command of its own, no install on macOS, an input of its
// own, the release reading no runs, the nightly's read dropped, the digests not held, a secret read, a
// snapshot build, the proxy on, a system dropped, a warm rebuild, verify ahead of the check, no
// verify, test.yml run on a tag again, install-run.yml run on a push, go-release at a tag there, run
// at the tag itself, its leg not install-leg.sh or its digests not held, and install-leg.sh naming the
// snapshot's archive on a tag, taking any runner, leaving its sum unchecked or writing no digest, or
// naming a version of its own or not looking for the pinned folder or its manifest, tagging no release,
// taking another end of the first init than 4, leaving the release's bytes unheld, taking another
// digest, approving ahead of the compare, taking a check that is not green, or letting govet
// switched off pass.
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
	const npmToken = "      contents: read\n      id-token: write\n"
	const stepsJob = "\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go build ./...\n"
	for claim, c := range map[string]struct {
		release, says string
	}{
		"a token that writes":            {plant(release, "permissions:\n  contents: read\n\njobs:", "permissions:\n  contents: write\n\njobs:"), "token is not contents: read alone"},
		"a job of steps beside the call": {release + stepsJob, "not npm, pack and release"},
		"the release given id-token":     {plant(release, "      actions: read\n", "      actions: read\n      id-token: write\n"), "release job is given a token other than its own"},
		"pack given id-token":            {plant(release, "      contents: read\n    steps:", npmToken+"    steps:"), "pack job is given a token other than its own"},
		"npm writing contents":           {plant(release, npmToken, "      contents: write\n      id-token: write\n"), "npm job is given a token other than its own"},
		"npm outside its environment":    {plant(release, "    environment: npm\n", ""), "runs in the environment '', not 'npm'"},
		"npm not after pack":             {plant(release, "needs: [pack]", "needs: [release]"), "does not wait for pack alone"},
		"npm at a release candidate":     {plant(release, "    if: ${{ !contains(github.ref_name, '-') }}\n", ""), "npm job runs if ''"},
		"npm run after a failure":        {plant(release, "    if: ${{ !contains(github.ref_name, '-') }}\n", "    if: always()\n"), "npm job runs if 'always()'"},
		"npm on another runner":          {plant(release, "    runs-on: ubuntu-latest\n    environment: npm", "    runs-on: self-hosted\n    environment: npm"), "npm job is not on GitHub's ubuntu-latest"},
		"a variable for the whole job":   {plant(release, "    environment: npm\n", "    environment: npm\n    env:\n      NODE_OPTIONS: --require=x\n"), "npm job holds env, environment"},
		"a build beside the publish":     {release + "      - run: go build ./...\n", "npm job has steps other than its own"},
		"a variable for the publish":     {release + "        env:\n          NODE_OPTIONS: --require=x\n", "npm job has steps other than its own"},
		"another download":               {plant(release, "actions/download-artifact@", "someone/download-artifact@"), "npm job has steps other than its own"},
		"the credential left in git":     {plant(release, "          persist-credentials: false\n", "          persist-credentials: true\n"), "pack job has steps other than its own"},
		"go-release at another ref":      {plant(release, "go-release.yml@main", "go-release.yml@v1"), "does not call birdtable/ci"},
		"the call behind an if":          {plant(release, "  release:\n    uses:", "  release:\n    if: github.ref_type == 'tag'\n    uses:"), "has an if"},
		"a build of its own":             {plant(release, "build-command: bash .github/scripts/release-build.sh build", "build-command: go build ./..."), "gives go-release build-command"},
		"no install on macOS":            {plant(release, ",\n        {\"os\": \"macos-latest\", \"archive\": \"darwin_arm64.tar.gz\"}]", "]"), "gives go-release install"},
		"an input of its own":            {plant(release, "      assets: '*.tar.gz'\n", "      assets: '*.tar.gz'\n      os: '[\"windows-latest\"]'\n"), "gives go-release os, which"},
		"the release reads no actions":   {plant(release, "      contents: write\n      actions: read\n", "      contents: write\n"), "release job is given a token other than its own"},
		"the nightly's read dropped":     {plant(release, "      nightly-vuln: long-runs.yml\n", ""), "gives go-release nightly-vuln ''"},
		"the nightly's jobs not named":   {plant(release, "      nightly-jobs: '"+nightlyJobsInput+"'\n", ""), "gives go-release nightly-jobs ''"},
		"the digests not held":           {plant(release, "      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n", ""), "gives go-release install-digest ''"},
		"a secret read":                  {plant(release, "tag: ${{ github.ref_name }}", "tag: ${{ secrets.RELEASE_TAG }}"), "reads a secret"},
	} {
		got := strings.Join(releaseWorkflowProblems(c.release), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	for claim, c := range map[string]struct {
		script, says string
	}{
		"a snapshot build":         {plant(script, "--clean --skip=publish", "--clean --snapshot"), "goreleaser is not the tag's build"},
		"the proxy on":             {plant(script, "GOPROXY=off GORELEASER", "GORELEASER"), "goreleaser is not the tag's build"},
		"a system dropped":         {plant(script, ",windows/amd64\n", "\n"), "not the Taskfile's CROSS"},
		"a warm rebuild":           {plant(script, `      GOCACHE="$RUNNER_TEMP/cache-rebuild"`, `      GOCACHE="$(go env GOCACHE)"`), "does not build with a cache of its own"},
		"verify ahead of check":    {plant(script, "    go tool -modfile=tools/go.mod hatch release check", "    go run -trimpath ./cmd/gragas-release verify -C . -dist dist -tag x\n    go tool -modfile=tools/go.mod hatch release check"), "runs it before the step ahead of it"},
		"the engine never started": {plant(script, "    \"$out\" version\n", ""), "lacks \"$out\" version"},
		"no engine held":           {plant(script, " -engine .tools/engine", ""), "lacks -systems \"$SYSTEMS\" -engine .tools/engine"},
		"no verify":                {plant(script, "gragas-release verify -C . -dist dist -tag", "gragas-release sources -C ."), "lacks gragas-release verify"},
	} {
		got := strings.Join(releaseBuildProblems(c.script, cross), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	copyScript := read(t, engineCopyScript)
	if p := engineCopyProblems(copyScript); len(p) > 0 {
		t.Errorf("engine-copy.sh:\n%s", strings.Join(p, "\n"))
	}
	for claim, c := range map[string]struct{ from, to, says string }{
		"a first argument not build":     {`[ "${1:-}" = build ] || die`, `true`, "first argument that is not build"},
		"an argument it does not expect": {`*) die "unexpected argument '$1'" ;;`, `*) shift ;;`, "an argument it does not expect"},
		"another program":                {`[ "$main" = ./cmd/gragas ] || die`, `true`, "other than ./cmd/gragas"},
		"a binary that is not there":     {`[ -f "$src" ] || die`, `true`, "binary that is not there"},
		"a binary of another system":     {`for want in "GOOS=$goos" "GOARCH=$goarch" "CGO_ENABLED=1"; do`, `for want in "GOOS=$goos"; do`, "GOOS, GOARCH and CGO_ENABLED=1"},
		"a binary not built with cgo":    {`|| die "$src is not built with $want"`, `|| true`, "binary built for another target"},
		"a build in place of the copy":   {"\ncp \"$src\" \"$out\"\n", "\ngo build -o \"$out\" ./cmd/gragas\n", "does not place the binary"},
	} {
		if !strings.Contains(copyScript, c.from) {
			t.Fatalf("the plant finds no %q in engine-copy.sh", c.from)
		}
		got := strings.Join(engineCopyProblems(strings.Replace(copyScript, c.from, c.to, 1)), "\n")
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
		"go-release at a tag":  {plant(install, "go-release.yml@main", "go-release.yml@v1"), "not one call of go-release at main"},
		"run at the tag":       {plant(install, "    if: github.ref_type != 'tag'\n", ""), "may run at a tag's own ref"},
		"a leg of its own":     {plant(install, "bash "+installLegScript+"\n", "gragas check\n"), "lacks install-command"},
		"the digests not held": {plant(install, "      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n", ""), "lacks install-digest"},
	} {
		got := strings.Join(installCallProblems(c.install), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	const approval = "gragas \"${from[@]}\" --digest \"$rows_digest\" --apply\n"
	const loop = "for f in plugin.json plugin.wasm; do\n"
	const order = "does not compare the plugin, then approve it"
	for claim, c := range map[string]struct {
		leg, says string
	}{
		"the snapshot on a tag":            {plant(leg, `archive="gragas_${version}_${os}_${arch}.tar.gz"`, `archive="gragas_0.0.0-snapshot_${os}_${arch}.tar.gz"`), "lacks archive="},
		"any runner taken":                 {plant(leg, `if [ -n "$ARCHIVE" ] && [ "$ARCHIVE" != "${os}_${arch}.tar.gz" ]; then`, `if false; then`), "lacks if [ -n \"$ARCHIVE\" ]"},
		"the sum unchecked":                {plant(leg, `if [ "$got" != "$want" ]; then`, `if false; then`), "lacks if [ \"$got\" != \"$want\" ]"},
		"the digest unwritten":             {plant(leg, `printf '%s\n' "$digest" > "$DIGEST_FILE"`, `true`), "lacks printf"},
		"the install line of another file": {plant(leg, `"$bundle/plugin.json"`, `"$bundle/plugin.yaml"`), "lacks done < <(jq"},
		"a version written in the script":  {plant(leg, `source="plugins/golangci-lint/$plugin_version"`, `source="plugins/golangci-lint/3.0.0"`), "lacks source="},
		"a folder not looked for":          {plant(leg, `[ -d "$source" ] || fail`, `true`), "lacks [ -d"},
		"a manifest not looked for":        {plant(leg, `[ -f "$source/plugin.json" ] || fail`, `true`), "lacks [ -f"},
		"no release tagged":                {plant(leg, `gragas release tag "$work/releases/1.0.0" --apply`, `true`), "lacks gragas release tag"},
		"another end than 4 taken":         {plant(leg, `[ "$c" -eq 4 ] || fail`, `true`), "lacks [ \"$c\""},
		"the release's bytes unheld":       {plant(leg, `| cmp - "$bundle/$f" ||`, `| cat ||`), "lacks cat-file blob"},
		"another digest taken":             {plant(leg, `[ "$closing" = "--digest $rows_digest --apply" ] ||`, `true ||`), "lacks [ \"$closing\""},
		"approval ahead of the compare":    {plant(plant(leg, "\n"+approval, "\n"), loop, approval+loop), order},
		"a check that need not be green":   {plant(leg, `[ "$code" -eq 0 ] || bad`, `true`), "lacks [ \"$code\""},
		"a finding of no named rule":       {plant(leg, `grep -q 'go\.general\.1 (golangci-lint govet)' <<<"$screen" || bad`, `true`), "lacks grep -q"},
		"govet off passes":                 {plant(leg, `[ "$off" -eq 1 ] || bad`, `true`), "lacks [ \"$off\""},
		"a preset without the rule":        {plant(leg, `grep -qw govet "$preset" || fail`, `true`), "lacks grep -qw"},
		"no placed file looked for":        {plant(leg, `[ "$held" -eq 1 ] || bad`, `true`), "lacks [ \"$held\""},
		"a red judgement that passes":      {plant(leg, `[ "$red" -eq 0 ] || exit 1`, `true`), "lacks [ \"$red\""},
		"a project not committed":          {plant(leg, `git commit -q -m 'the project'`, `true`), "lacks git commit"},
		"no base ref named":                {plant(leg, `export GRAGAS_BASE_REF=main`, `true`), "lacks export GRAGAS_BASE_REF"},
	} {
		got := strings.Join(installLegProblems(c.leg), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	callers := map[string]string{releaseWorkflowFile: release, installRunFile: install, longRunsFile: read(t, longRunsFile)}
	for file, text := range callers {
		if p := engineRowsProblems(file, text); len(p) > 0 {
			t.Errorf("%s", strings.Join(p, "\n"))
		}
	}
	const darwinRow = "\n        {\"target\": \"darwin_arm64\", \"os\": \"macos-latest\", \"cgo\": true},"
	for file, text := range callers {
		got := strings.Join(engineRowsProblems(file, plant(text, darwinRow, "")), "\n")
		if !strings.Contains(got, file+": job ") || !strings.Contains(got, "not the release's rows") {
			t.Errorf("%s with a row dropped: want a problem saying its engine-targets are not the release's rows, got:\n%s", file, got)
		}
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

// TestTheReleaseBuildReadsTheVersionGoReleaseGives runs release-build.sh with VERSION in each form go-release
// gives it: the tag itself, v and all, and a dry run's 0.0.0-dry.<sha7>. A target no runner is ends engine at
// its target check, which names the version the binary would carry. go-release's container is given no TAG, so
// engine passes without one; prebuild, build and check read VERSION and TAG by the same lines and ask for both.
// Any other form, a test tag, and a TAG that is not VERSION, is refused by name.
func TestTheReleaseBuildReadsTheVersionGoReleaseGives(t *testing.T) {
	t.Parallel()
	// The script is read here, so Go's test cache keys on it.
	if script := read(t, releaseBuildScript); !strings.Contains(script, " -X main.version=$TAG ") {
		t.Error("release-build.sh does not give the engine's binary the tag as its version")
	}
	const passed = ": the engine of none runs on a runner of none"
	for name, tc := range map[string]struct {
		part, dry, tag, version, says string
	}{
		"a tag":                       {"engine", "", "v1.2.3", "v1.2.3", "release-build.sh: v1.2.3" + passed},
		"a tag, in the container":     {"engine", "", "", "v1.2.3", "release-build.sh: v1.2.3" + passed},
		"a candidate":                 {"engine", "", "v1.2.3-rc.1", "v1.2.3-rc.1", "release-build.sh: v1.2.3-rc.1" + passed},
		"a dry run":                   {"engine", "1", "", "0.0.0-dry.0a1b2c3", "release-build.sh: v0.0.0-dry.0a1b2c3" + passed},
		"another tag":                 {"engine", "", "v9.9.9", "v1.2.3", "TAG is v9.9.9 and VERSION is v1.2.3"},
		"a test tag":                  {"engine", "", "v1.2.3-ci-test", "v1.2.3", "v1.2.3-ci-test is a test tag, and gragas builds none"},
		"a test tag with a number":    {"prebuild", "", "v1.2.3-ci-test.2", "v1.2.3", "v1.2.3-ci-test.2 is a test tag, and gragas builds none"},
		"a tag's version with no v":   {"engine", "", "v1.2.3", "1.2.3", "a tag's VERSION is 1.2.3, not vX.Y.Z"},
		"a tag's version with two":    {"engine", "", "", "vv1.2.3", "a tag's VERSION is vv1.2.3, not vX.Y.Z"},
		"a dry version on a tag":      {"engine", "", "", "0.0.0-dry.0a1b2c3", "a tag's VERSION is 0.0.0-dry.0a1b2c3, not vX.Y.Z"},
		"a tag's version, dry":        {"engine", "1", "", "v1.2.3", "a dry run's VERSION is v1.2.3, not 0.0.0-dry.<sha7>"},
		"no version":                  {"engine", "", "v1.2.3", "", "VERSION is not set"},
		"prebuild, no tag":            {"prebuild", "", "", "v1.2.3", "TAG names no tag"},
		"prebuild, another tag":       {"prebuild", "", "v9.9.9", "v1.2.3", "TAG is v9.9.9 and VERSION is v1.2.3"},
		"prebuild, version with no v": {"prebuild", "", "v1.2.3", "1.2.3", "a tag's VERSION is 1.2.3, not vX.Y.Z"},
	} {
		// Each part is a literal, so no argument of the command is a variable.
		cmd := exec.CommandContext(t.Context(), "bash", releaseBuildScript, "engine")
		if tc.part == "prebuild" {
			cmd = exec.CommandContext(t.Context(), "bash", releaseBuildScript, "prebuild")
		}
		cmd.Dir = ".."
		cmd.Env = append(configtest.Inherited(), "DRY_RUN="+tc.dry, "TAG="+tc.tag, "VERSION="+tc.version, "TARGET=none")
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.says) {
			t.Errorf("%s: %v\n%s\nwant it to say %q", name, err, out, tc.says)
		}
	}
}

// TestTheReleaseBuildHoldsTheTreeToItsCommit runs release-build.sh's build in a new repository. goreleaser
// refuses a tag's tree that holds a file its commit does not, and never reads a snapshot's, so the script asks
// for both: with a file added, a tag and a dry run are refused and the file is named; with none, each comes
// as far as goreleaser, which the repository does not hold.
func TestTheReleaseBuildHoldsTheTreeToItsCommit(t *testing.T) {
	t.Parallel()
	script := read(t, releaseBuildScript)
	for name, tc := range map[string]struct {
		dry, tag, version, added, says string
	}{
		"a tag, a file added":     {"", "v1.2.3", "v1.2.3", "left.txt", "the tree is not its commit's before the build:\n?? left.txt"},
		"a dry run, a file added": {"1", "", "0.0.0-dry.0a1b2c3", "left.txt", "the tree is not its commit's before the build:\n?? left.txt"},
		"a tag":                   {"", "v1.2.3", "v1.2.3", "", ".tools/bin/goreleaser"},
		"a dry run":               {"1", "", "0.0.0-dry.0a1b2c3", "", ".tools/bin/goreleaser"},
	} {
		dir := t.TempDir()
		gitOut(t, dir, "init", "-q")
		if tc.added != "" {
			if err := os.WriteFile(filepath.Join(dir, tc.added), []byte("left\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// The script is given on stdin, so no argument of the command is a variable.
		cmd := exec.CommandContext(t.Context(), "bash", "-s", "build")
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(script)
		cmd.Env = append(configtest.Inherited(), "DRY_RUN="+tc.dry, "TAG="+tc.tag, "VERSION="+tc.version)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.says) {
			t.Errorf("%s: %v\n%s\nwant it to say %q", name, err, out, tc.says)
		}
	}
}

// TestTheReleaseEngineHoldsTheBinaryToTheCopyOfItsTag runs release-build.sh's engine part over stand-ins:
// a go that writes each program it is asked to build, a task whose explorer-copy writes a manifest, and a
// binary that says what the case gives. The copy of the tag and a marked binary pass. A copy of another
// version is refused before the binary is built, and a binary that says placeholder is refused after.
func TestTheReleaseEngineHoldsTheBinaryToTheCopyOfItsTag(t *testing.T) {
	t.Parallel()
	script := read(t, releaseBuildScript)
	bin := t.TempDir()
	for _, name := range []string{"ldd", "go", "true", "task", "binary"} {
		text := read(t, "internal/testdata/release-stubs/"+name)
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		copyVersion, says, leaves, changed, refused string
		built                                       bool
	}{
		"the tag's copy, marked": {says: "marked", built: true},
		"a placeholder binary":   {says: "placeholder", refused: "does not say it holds a marked explorer", built: true},
		"a copy of another tag":  {copyVersion: "v1.2.2", says: "marked", refused: "the explorer's copy is not of v1.2.3"},
		"a file a step left":     {says: "marked", leaves: "left.txt", refused: "the tree is not its commit's before go build"},
		"a module changed":       {says: "marked", changed: "yes", refused: "a module has been modified"},
	} {
		dir := t.TempDir()
		gitOut(t, dir, "init", "-q")
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/.tools/\n/internal/host/assets/explorer-copy/\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		gitOut(t, dir, "add", ".gitignore")
		gitOut(t, dir, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "-m", "one")
		// The script is given on stdin, so no argument of the command is a variable.
		cmd := exec.CommandContext(t.Context(), "bash", "-s", "engine")
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(script)
		cmd.Env = append(configtest.Inherited(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"STUBS="+filepath.ToSlash(bin), "COPY_VERSION="+tc.copyVersion, "SAYS="+tc.says, "LEAVES="+tc.leaves, "CHANGED_MODULE="+tc.changed,
			"DRY_RUN=", "TAG=v1.2.3", "VERSION=v1.2.3", "TARGET=linux_amd64")
		out, err := cmd.CombinedOutput()
		if (err == nil) != (tc.refused == "") || !strings.Contains(string(out), tc.refused) {
			t.Errorf("%s: %v\n%s\nwant it to say %q", name, err, out, tc.refused)
		}
		if got := strings.Contains(string(out), "go builds the binary"); got != tc.built {
			t.Errorf("%s: the binary was built: %v, want %v\n%s", name, got, tc.built, out)
		}
	}
}

// darwinUUIDLines are the lines of the build script that give the darwin link a UUID of its own: the
// value, over the tag, the full commit and the target, the flag that carries it, and the linker
// flags that hold the flag.
func darwinUUIDLines() []string {
	return []string{
		`id=$(printf '%s' "$TAG $(git rev-parse HEAD) $here" | shasum -a 256)`,
		`uuid="-B 0x${id:0:32}"`,
		`-ldflags "-buildid= $uuid `,
	}
}

// darwinUUIDProblems: the script holds each of darwinUUIDLines. With no -B and an empty -buildid, the UUID
// is Apple's linker's, which differs between two builds of one commit, so go-release's check refuses the
// tag.
func darwinUUIDProblems(script string) []string {
	var out []string
	for _, line := range darwinUUIDLines() {
		if !strings.Contains(script, line) {
			out = append(out, "release-build.sh gives the darwin link no UUID of its own: it lacks "+line)
		}
	}
	return out
}

// TestTheDarwinLinkHasAUUIDOfItsOwn holds release-build.sh to darwinUUIDProblems. Plants: each line gone.
func TestTheDarwinLinkHasAUUIDOfItsOwn(t *testing.T) {
	t.Parallel()
	script := read(t, releaseBuildScript)
	if p := darwinUUIDProblems(script); len(p) > 0 {
		t.Error(strings.Join(p, "\n"))
	}
	for _, line := range darwinUUIDLines() {
		if len(darwinUUIDProblems(strings.Replace(script, line, "", 1))) == 0 {
			t.Errorf("the script without %q: judged sound", line)
		}
	}
}

// noUUIDProblems: no script of ours and no linker input given to go-release holds -no_uuid. macOS starts
// no binary without an LC_UUID.
func noUUIDProblems(scripts map[string]string, calls map[string]string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(scripts)) {
		if strings.Contains(scripts[name], "-no_uuid") {
			out = append(out, name+" holds -no_uuid")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(calls)) {
		var w releaseWorkflow
		if err := decodeWorkflow(calls[name], &w); err != nil {
			return append(out, name+" does not parse: "+err.Error())
		}
		for _, job := range slices.Sorted(maps.Keys(w.Jobs)) {
			for _, input := range []string{"cgo-ldflags", "cgo-ldflags-darwin"} {
				if strings.Contains(w.Jobs[job].With[input], "-no_uuid") {
					out = append(out, name+" gives go-release "+input+" with -no_uuid")
				}
			}
		}
	}
	return out
}

// TestNoLinkOfOursDropsTheUUID holds the scripts under .github/scripts and the two calls of go-release to
// noUUIDProblems. Plants: the flag in a script, and in an input.
func TestNoLinkOfOursDropsTheUUID(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join(root, ".github", "scripts"))
	if err != nil {
		t.Fatal(err)
	}
	scripts, calls := map[string]string{}, map[string]string{}
	for _, e := range entries {
		scripts[e.Name()] = read(t, ".github/scripts/"+e.Name())
	}
	for _, f := range []string{releaseWorkflowFile, installRunFile} {
		calls[f] = read(t, f)
	}
	if p := noUUIDProblems(scripts, calls); len(p) > 0 {
		t.Error(strings.Join(p, "\n"))
	}
	planted := maps.Clone(scripts)
	planted["release-build.sh"] += "ext=-Wl,-no_uuid\n"
	if len(noUUIDProblems(planted, calls)) == 0 {
		t.Error("the flag in a script: judged sound")
	}
	input := maps.Clone(calls)
	input[releaseWorkflowFile] = strings.Replace(input[releaseWorkflowFile], "\n    with:\n", "\n    with:\n      cgo-ldflags-darwin: -Wl,-no_uuid\n", 1)
	if len(noUUIDProblems(scripts, input)) == 0 {
		t.Error("the flag in an input: judged sound")
	}
}

// TestTheReleasesNpmToolsAreThePinnedOnes runs npm-release.sh's tools part with a curl that writes
// stand-ins, over pins of its own: an archive that is not the one pinned is refused, node's by
// tools.yaml's sha256 and npm's by the lockfile's sha512, and so is a system or a digest with no pin.
// Nothing is fetched.
func TestTheReleasesNpmToolsAreThePinnedOnes(t *testing.T) {
	t.Parallel()
	script := read(t, npmReleaseScript)
	bin := t.TempDir()
	stub := read(t, "internal/testdata/release-stubs/curl")
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	sound := digest.Hex([]byte("stand-in"))
	for name, tc := range map[string]struct{ system, node, integrity, says string }{
		"another node":       {"linux/amd64", strings.Repeat("0", 64), "AAAA", "the node archive is not the one tools.yaml pins"},
		"another npm":        {"linux/amd64", sound, "AAAA", "the npm 9.9.9 archive is not the one"},
		"no digest of npm":   {"linux/amd64", sound, "", "holds no digest of npm 9.9.9"},
		"no node for system": {"plan9/amd64", sound, "AAAA", "pins no node for plan9/amd64"},
	} {
		dir := t.TempDir()
		lock := "packages:\n\n  npm@9.9.9:\n    resolution: {integrity: sha512-" + tc.integrity + "}\n"
		if tc.integrity == "" {
			lock = "packages:\n"
		}
		for file, text := range map[string]string{
			"tools.yaml":                 "tools:\n  - id: node\n    platforms:\n      linux/amd64:\n        url: https://nodejs.invalid/node.tar.gz\n        archive: " + tc.node + "\n",
			"tools/.node/package.json":   "{\n  \"devDependencies\": {\n    \"npm\": \"9.9.9\",\n    \"x\": \"1.0.0\"\n  }\n}\n",
			"tools/.node/pnpm-lock.yaml": lock,
		} {
			path := filepath.Join(dir, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// The script and its arguments are given on stdin; the system is a literal of the table.
		cmd := exec.CommandContext(t.Context(), "bash", "-s")
		cmd.Dir, cmd.Stdin = dir, strings.NewReader("set -- tools out "+tc.system+"\n"+script)
		cmd.Env = append(configtest.Inherited(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.says) {
			t.Errorf("%s: %v\n%s\nwant it to say %q", name, err, out, tc.says)
		}
	}
}
