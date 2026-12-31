package internal

import (
	"cmp"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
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
	// releaseAssets are the asset globs every caller of go-release gives: the archives and their SBOMs.
	releaseAssets = "*.tar.gz\n*.cdx.json"
	// goRelease is birdtable/ci's release workflow as release.yml calls it.
	goRelease = "birdtable/ci/.github/workflows/go-release.yml@main"
	// npmRelease is birdtable/ci's npm release workflow as release.yml calls it.
	npmRelease = "birdtable/ci/.github/workflows/npm-release.yml@main"
)

// releaseRights is the token of a job that calls go-release, whose jobs may hold no more: contents for its publish,
// actions for its verdict, and id-token and attestations, which are granted together or not at all.
func releaseRights() map[string]string {
	return map[string]string{"contents": "write", "actions": "read", "id-token": "write", "attestations": "write"}
}

// engineTargets are the engine rows every caller of go-release gives: the cgo build of each target of the
// release on a runner of its own system, but Windows, which is built on Linux; the Linux rows on the oldest
// images, so the glibc floor is 2.35.
const engineTargets = `[{"target": "linux_amd64", "os": "ubuntu-22.04", "cgo": true}, {"target": "linux_arm64", "os": "ubuntu-22.04-arm", "cgo": true}, {"target": "darwin_arm64", "os": "macos-latest", "cgo": true}, {"target": "windows_amd64", "os": "ubuntu-latest", "cgo": true}]`

// tagEngineTargets gives release.yml's rows: engineTargets, with the macOS and Windows rows built once on a tag
// and twice in a dry run.
func tagEngineTargets() string {
	return strings.NewReplacer(
		`"os": "macos-latest", "cgo": true}`, `"os": "macos-latest", "cgo": true, "rebuild": "dry-run"}`,
		`"os": "ubuntu-latest", "cgo": true}`, `"os": "ubuntu-latest", "cgo": true, "rebuild": "dry-run"}`,
	).Replace(engineTargets)
}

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
		Needs       jobNeeds          `json:"needs"`
		Secrets     json.RawMessage   `json:"secrets"`
		Permissions map[string]string `json:"permissions"`
		If          string            `json:"if"`
		Uses        string            `json:"uses"`
		With        ciTexts           `json:"with"`
		Steps       []ciStep          `json:"steps"`
	} `json:"jobs"`
}

// jobNeeds is a job's needs, which GitHub takes as one name or a list of them.
type jobNeeds []string

func (n *jobNeeds) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*n = jobNeeds{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(n))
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
func releaseWorkflowProblems(release string, parts []string) []string {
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
		out = append(out, "release.yml reads a secret: it publishes with GITHUB_TOKEN and npm's trusted publishing alone")
	}
	if got := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(got, []string{"npm", "release"}) {
		out = append(out, "release.yml's jobs are "+strings.Join(got, ", ")+", not npm and release alone")
	}
	out = append(out, releaseTokenProblems(w)...)
	out = append(out, releaseCallProblems(w)...)
	out = append(out, nightlyListProblems(w, parts)...)
	out = append(out, npmCallProblems(w)...)
	slices.Sort(out)
	return out
}

// releaseTokenProblems: the workflow's token reads contents alone; the release job's is releaseRights'; npm's
// reads contents and may ask for id-token. No other job of release.yml holds a right of its own.
func releaseTokenProblems(w releaseWorkflow) []string {
	var out []string
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "release.yml's token is not contents: read alone")
	}
	want := map[string]map[string]string{
		"release": releaseRights(),
		"npm":     {"contents": "read", "id-token": "write"},
	}
	for name, j := range w.Jobs {
		if (j.Permissions != nil || want[name] != nil) && !maps.Equal(j.Permissions, want[name]) {
			out = append(out, "release.yml's "+name+" job is given a token other than its own")
		}
	}
	return out
}

// releaseScript sets a runner up and runs one part of the release tier: its case names every part.
const releaseScript = "gate/ci-release.sh"

// releaseScriptParts are the parts releaseScript's case takes, in its order.
func releaseScriptParts(t *testing.T, script string) []string {
	t.Helper()
	_, arms, _ := strings.Cut(script, "\ncase \"$part\" in\n")
	arms, _, _ = strings.Cut(arms, "\nesac\n")
	var parts []string
	for line := range strings.SplitSeq(arms, "\n") {
		labels, _, ok := strings.Cut(strings.TrimSpace(line), ")")
		if !ok || strings.HasPrefix(labels, "*") {
			continue
		}
		for label := range strings.SplitSeq(labels, "|") {
			parts = append(parts, strings.TrimSpace(label))
		}
	}
	if len(parts) == 0 {
		t.Fatalf("%s: no part read from its case", releaseScript)
	}
	return parts
}

// nightlyAsked is release.yml's nightly-jobs, read.
type nightlyAsked struct {
	Workflow string   `json:"workflow"`
	Jobs     []string `json:"jobs"`
}

// nightlyListProblems: nightly-jobs names long-runs.yml and, each on Linux, the try in empty projects and one
// job for every part of the release tier, and no other.
func nightlyListProblems(w releaseWorkflow, parts []string) []string {
	var asked nightlyAsked
	if err := json.Unmarshal([]byte(w.Jobs["release"].With["nightly-jobs"]), &asked); err != nil || asked.Workflow != "long-runs.yml" {
		return []string{"release.yml's release job gives go-release nightly-jobs '" + w.Jobs["release"].With["nightly-jobs"] + "', not the jobs of long-runs.yml"}
	}
	want := []string{"nightly / extra-check ci-try-empty ubuntu-latest"}
	for _, part := range parts {
		want = append(want, "nightly / extra-check ci-release-"+part+" ubuntu-latest")
	}
	var out []string
	for _, name := range want {
		if !slices.Contains(asked.Jobs, name) {
			out = append(out, "release.yml's nightly-jobs does not ask for "+name)
		}
	}
	for _, name := range asked.Jobs {
		if !slices.Contains(want, name) {
			out = append(out, "release.yml's nightly-jobs asks for "+name+", which no part makes")
		}
	}
	return out
}

// nightlyNameProblems is what is wrong with the names release.yml asks for against long-runs.yml: each is the job
// go-nightly makes of one of the nightly's extra checks on one of its systems, ubuntu-latest where a row names none,
// under the caller job's id, which a name of the job's own would replace.
func nightlyNameProblems(t *testing.T, release, longRuns string) []string {
	t.Helper()
	var r releaseWorkflow
	ciDocInto(t, release, &r)
	var asked nightlyAsked
	if err := json.Unmarshal([]byte(r.Jobs["release"].With["nightly-jobs"]), &asked); err != nil || len(asked.Jobs) == 0 {
		t.Fatalf("release.yml's nightly-jobs names no job: %v", err)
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

// TestTheReleaseAsksForAJobTheNightlyHas: each job release.yml asks go-release for by its full name is one
// long-runs.yml makes. Planted: the try renamed or moved to another system, a part without its Linux row, and the
// caller job given a name of its own. Risk: a renamed job is found only when a tag is red.
func TestTheReleaseAsksForAJobTheNightlyHas(t *testing.T) {
	t.Parallel()
	release, workflow := read(t, releaseWorkflowFile), read(t, longRunsFile)
	for _, p := range nightlyNameProblems(t, release, workflow) {
		t.Error(p)
	}
	for name, plant := range map[string][2]string{
		"the check renamed":           {`{"task": "ci-try-empty",`, `{"task": "ci-try-projects",`},
		"the check on another system": {`{"task": "ci-try-empty",`, `{"task": "ci-try-empty", "systems": ["macos-latest"],`},
		"a part without its Linux row": {
			`"ci-release-root", "systems": ["ubuntu-latest", `, `"ci-release-root", "systems": [`,
		},
		"the caller job named": {"\n  nightly:\n", "\n  nightly:\n    name: The night\n"},
	} {
		if !strings.Contains(workflow, plant[0]) {
			t.Fatalf("%s: the plant finds no %q", name, plant[0])
		}
		if len(nightlyNameProblems(t, release, strings.Replace(workflow, plant[0], plant[1], 1))) == 0 {
			t.Errorf("%s: judged sound", name)
		}
	}
}

// nightlyDryRunProblems: a tag builds the macOS and Windows engines once and installs on Linux alone, which holds
// only while long-runs.yml's dry run, every night, builds both twice and installs on Linux and macOS. It is given
// attest as the tag's run is.
func nightlyDryRunProblems(longRuns string) []string {
	var w struct {
		On   map[string]json.RawMessage `json:"on"`
		Jobs map[string]struct {
			If   string  `json:"if"`
			Uses string  `json:"uses"`
			With ciTexts `json:"with"`
		} `json:"jobs"`
	}
	if err := decodeWorkflow(longRuns, &w); err != nil {
		return []string{"long-runs.yml: " + err.Error()}
	}
	var out []string
	j := w.Jobs["release-dry-run"]
	if w.On["schedule"] == nil || j.Uses != goRelease || j.If != "${{ !inputs.scan }}" || j.With["dry-run"] != "true" {
		out = append(out, "long-runs.yml does not run go-release's dry run every night")
	}
	want := ciTexts{
		"attest":          "true",
		"engine-targets":  engineTargets,
		"install":         `[{"os": "ubuntu-latest", "archive": "linux_amd64.tar.gz"}, {"os": "macos-latest", "archive": "darwin_arm64.tar.gz"}]`,
		"install-command": `DIR="$PWD/$DIST" bash ` + installLegScript,
		"install-digest":  `["ubuntu-latest", "macos-latest"]`,
	}
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if j.With[k] != want[k] {
			out = append(out, "long-runs.yml's dry run gives go-release "+k+" '"+j.With[k]+"', not '"+want[k]+"'")
		}
	}
	return out
}

// releaseCallProblems: the release job calls go-release at main, waiting for nothing,
// with the tag, attest on, the tree proof of test.yml's runs and the drains', the nightly's vuln job of
// long-runs.yml, the build of release-build.sh in its three parts, the archives and their SBOMs as assets, and
// install-leg.sh run on Linux over the tag's own archive. nightly-jobs is nightlyListProblems's.
func releaseCallProblems(w releaseWorkflow) []string {
	j, ok := w.Jobs["release"]
	if !ok || j.Uses != goRelease {
		return []string{"release.yml's release job does not call " + goRelease}
	}
	var out []string
	if len(j.Needs) > 0 || j.If != "" || len(j.Steps) > 0 {
		out = append(out, "release.yml's release job waits for a job, has an if or has steps: it is the call alone")
	}
	install := `[{"os": "ubuntu-latest", "archive": "linux_amd64.tar.gz"}]`
	want := ciTexts{
		"tag":              "${{ github.ref_name }}",
		"attest":           "true",
		"workflow-paths":   `[".github/workflows/test.yml"]`,
		"batch-branch":     "drain-*",
		"nightly-vuln":     "long-runs.yml",
		"nightly-jobs":     j.With["nightly-jobs"],
		"engine-targets":   tagEngineTargets(),
		"engine-command":   "bash " + releaseBuildScript + " engine",
		"prebuild-command": "bash " + releaseBuildScript + " prebuild",
		"build-command":    "bash " + releaseBuildScript + " build",
		"check-command":    "bash " + releaseBuildScript + " check",
		"assets":           releaseAssets,
		"install":          install,
		"install-command":  `DIR="$PWD/$DIST" bash ` + installLegScript,
		"install-digest":   `[]`,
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
	if !strings.Contains(engine, "\n      \"$out\" version\n") {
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
// install-leg.sh on Linux and macOS and holds the two legs to one approved digest. The workflow's token
// reads contents alone, and the call's is releaseRights'. The call gives no attest.
func installCallProblems(text string) []string {
	var w struct {
		Permissions map[string]string `json:"permissions"`
		On          map[string]struct {
			Inputs map[string]struct {
				Required bool   `json:"required"`
				Type     string `json:"type"`
			} `json:"inputs"`
		} `json:"on"`
		Jobs map[string]struct {
			If          string            `json:"if"`
			Uses        string            `json:"uses"`
			Permissions map[string]string `json:"permissions"`
			Steps       []json.RawMessage `json:"steps"`
			With        ciTexts           `json:"with"`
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
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "install-run.yml's token is not contents: read alone")
	}
	if !maps.Equal(call.Permissions, releaseRights()) {
		out = append(out, "install-run.yml's call is given a token other than its own")
	}
	if _, ok := call.With["attest"]; ok {
		out = append(out, "install-run.yml's call gives go-release attest: it signs nothing")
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

// npmCallProblems: the npm job is the call of npm-release at main alone, after release and behind no if,
// with the tag and the two parts of npm-release.sh, the archives' folder and the environment left at their
// defaults, and no secret handed over.
func npmCallProblems(w releaseWorkflow) []string {
	j, ok := w.Jobs["npm"]
	if !ok || j.Uses != npmRelease {
		return []string{"release.yml's npm job does not call " + npmRelease}
	}
	var out []string
	if !slices.Equal(j.Needs, jobNeeds{"release"}) || j.If != "" || len(j.Steps) > 0 {
		out = append(out, "release.yml's npm job does not wait for release alone, has an if or has steps: it is the call alone")
	}
	if j.Secrets != nil {
		out = append(out, "release.yml's npm job hands npm-release secrets")
	}
	want := ciTexts{
		"tag":             "${{ github.ref_name }}",
		"pack-command":    "bash " + npmReleaseScript + " pack",
		"publish-command": "bash " + npmReleaseScript + " publish",
	}
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if j.With[k] != want[k] {
			out = append(out, "release.yml's npm job gives npm-release "+k+" '"+j.With[k]+"', not '"+want[k]+"'")
		}
	}
	for _, k := range slices.Sorted(maps.Keys(j.With)) {
		if _, ok := want[k]; !ok {
			out = append(out, "release.yml's npm job gives npm-release "+k+", which it does not take from this file")
		}
	}
	return out
}

// engineRowsProblems: each call of go-release in the workflow file gives want as its engine
// rows, so the release, its dry run and the install run build the same targets on the same runners;
// a file with no call of go-release is a problem too, so the check never passes over nothing.
func engineRowsProblems(file, text, want string) []string {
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
		if got := j.With["engine-targets"]; got != want {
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

// testNightlyDryRun holds the dry run of long-runs.yml to nightlyDryRunProblems, and wants each failure plant
// makes there named.
func testNightlyDryRun(t *testing.T, plant func(text, from, to string) string) {
	t.Helper()
	longRuns := read(t, longRunsFile)
	for _, p := range nightlyDryRunProblems(longRuns) {
		t.Error(p)
	}
	_, dryRun, _ := strings.Cut(longRuns, "\n  release-dry-run:\n")
	inDryRun := func(from, to string) string {
		t.Helper()
		return strings.Replace(longRuns, dryRun, plant(dryRun, from, to), 1)
	}
	for claim, c := range map[string]struct {
		longRuns, says string
	}{
		"no schedule":                    {plant(longRuns, "  schedule:\n    - cron: '17 2 * * *'\n", ""), "dry run every night"},
		"the dry run off the schedule":   {inDryRun("if: ${{ !inputs.scan }}", "if: github.event_name == 'workflow_dispatch'"), "dry run every night"},
		"not a dry run":                  {inDryRun("dry-run: true", "dry-run: false"), "dry run every night"},
		"the nightly's macOS row gone":   {inDryRun("\n        {\"target\": \"darwin_arm64\", \"os\": \"macos-latest\", \"cgo\": true},", ""), "dry run gives go-release engine-targets"},
		"the nightly's Windows row once": {inDryRun("\"os\": \"ubuntu-latest\", \"cgo\": true", "\"os\": \"ubuntu-latest\", \"cgo\": true, \"rebuild\": \"dry-run\""), "dry run gives go-release engine-targets"},
		"the dry run without attest":     {inDryRun("      attest: true\n", ""), "dry run gives go-release attest ''"},
		"the dry run with attest off":    {inDryRun("      attest: true\n", "      attest: false\n"), "dry run gives go-release attest 'false'"},
		"no macOS install in the night":  {inDryRun(",\n        {\"os\": \"macos-latest\", \"archive\": \"darwin_arm64.tar.gz\"}]", "]"), "dry run gives go-release install '"},
		"the night's digests not held":   {inDryRun("      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n", ""), "dry run gives go-release install-digest"},
	} {
		if got := strings.Join(nightlyDryRunProblems(c.longRuns), "\n"); !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
}

// TestTheReleaseWorkflowProvesATagAndPublishesItLast: release.yml runs on a v* tag's push alone and
// runs no test, and test.yml runs on no tag, so go-release's verdict is the one verdict on a tag. Its
// job release calls go-release at main with attest on, as long-runs.yml's dry run does and install-run.yml does
// not, with the nightly's vuln job of
// long-runs.yml, release-build.sh's build, and install-leg.sh on Linux alone, the macOS and Windows engines
// built once. It asks the newest full night for the try in empty projects and every part of
// gate/ci-release.sh, each on Linux; and long-runs.yml's dry run builds every row twice and installs on macOS.
// Its token reads contents, and release's is releaseRights'; it reads no
// secret. Its other job, npm, waits for release and calls npm-release at main with the two parts of
// npm-release.sh, with a token that reads contents and may ask for id-token.
// release-build.sh builds for the Taskfile's systems, publishing nothing, with a cold cache in
// the rebuild, and checks then verifies. install-run.yml, dispatched by hand with a tag, is one
// call of go-release that never runs at the tag itself, with install-leg.sh on Linux and macOS and one
// digest for both; install-leg.sh installs the tag's own archive and writes the digest it approved.
// The file holds no third job.
// Planted failures, each named: a token that writes, a third job, id-token or attestations asked
// by the workflow, one of the two without the other on the release job or install-run's call, a right more on either,
// attestations on npm, npm without needs, behind an if, at another ref, with one more
// right, attest gone or off on the tag's run or the dry run, attest on the install run, another command, another environment or a secret, go-release called at another ref, the call behind an if, a build-command of its own, an install on macOS, a
// macOS or Windows engine built twice, an input of its own, the release reading no runs, the nightly's read
// dropped, a tenth part, a part not asked for or asked on macOS, a name no part makes, a digest of two runners,
// a nightly without its schedule, its dry run, a row, a second build, the macOS install or its digests, a secret read, a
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
	tier := read(t, releaseScript)
	parts := releaseScriptParts(t, tier)
	cross, err := systems()
	if err != nil {
		t.Fatal(err)
	}
	if p := releaseWorkflowProblems(release, parts); len(p) > 0 {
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
		"a token that writes":          {plant(release, "permissions:\n  contents: read\n\njobs:", "permissions:\n  contents: write\n\njobs:"), "token is not contents: read alone"},
		"a third job":                  {release + stepsJob, "not npm and release alone"},
		"the workflow asks id-token":   {plant(release, "permissions:\n  contents: read\n\njobs:", "permissions:\n  contents: read\n  id-token: write\n\njobs:"), "token is not contents: read alone"},
		"npm without needs":            {plant(release, "    needs: release\n", ""), "does not wait for release"},
		"npm behind an if":             {plant(release, "    needs: release\n", "    needs: release\n    if: always()\n"), "has an if"},
		"npm at another ref":           {plant(release, "npm-release.yml@main", "npm-release.yml@v1"), "does not call birdtable/ci"},
		"npm with one more right":      {plant(release, "      contents: read\n      id-token: write\n", "      contents: read\n      id-token: write\n      packages: write\n"), "npm job is given a token other than its own"},
		"npm asks attestations":        {plant(release, "      contents: read\n      id-token: write\n", "      contents: read\n      id-token: write\n      attestations: write\n"), "npm job is given a token other than its own"},
		"the workflow asks to attest":  {plant(release, "permissions:\n  contents: read\n\njobs:", "permissions:\n  contents: read\n  attestations: write\n\njobs:"), "token is not contents: read alone"},
		"npm with another command":     {plant(release, "npm-release.sh publish", "npm-release.sh pack"), "gives npm-release publish-command"},
		"npm with another environment": {release + "      environment: release\n", "gives npm-release environment, which"},
		"npm with a secret":            {release + "    secrets: inherit\n", "hands npm-release secrets"},
		"the release without id-token": {plant(release, "      id-token: write\n      attestations: write\n", "      attestations: write\n"), "release job is given a token other than its own"},
		"the release cannot attest":    {plant(release, "      attestations: write\n", ""), "release job is given a token other than its own"},
		"the release with one more":    {plant(release, "      attestations: write\n", "      attestations: write\n      packages: write\n"), "release job is given a token other than its own"},
		"go-release at another ref":    {plant(release, "go-release.yml@main", "go-release.yml@v1"), "does not call birdtable/ci"},
		"the call behind an if":        {plant(release, "  release:\n    uses:", "  release:\n    if: github.ref_type == 'tag'\n    uses:"), "has an if"},
		"a build of its own":           {plant(release, "build-command: bash .github/scripts/release-build.sh build", "build-command: go build ./..."), "gives go-release build-command"},
		"an install on macOS again":    {plant(release, "\"linux_amd64.tar.gz\"}]", "\"linux_amd64.tar.gz\"}, {\"os\": \"macos-latest\", \"archive\": \"darwin_arm64.tar.gz\"}]"), "gives go-release install '"},
		"macOS built twice on a tag":   {plant(release, "\"os\": \"macos-latest\", \"cgo\": true, \"rebuild\": \"dry-run\"", "\"os\": \"macos-latest\", \"cgo\": true"), "gives go-release engine-targets"},
		"Windows built twice on a tag": {plant(release, "\"os\": \"ubuntu-latest\", \"cgo\": true, \"rebuild\": \"dry-run\"", "\"os\": \"ubuntu-latest\", \"cgo\": true"), "gives go-release engine-targets"},
		"an input of its own":          {plant(release, "      assets: |-\n", "      os: '[\"windows-latest\"]'\n      assets: |-\n"), "gives go-release os, which"},
		"the release reads no actions": {plant(release, "      contents: write\n      actions: read\n", "      contents: write\n"), "release job is given a token other than its own"},
		"the nightly's read dropped":   {plant(release, "      nightly-vuln: long-runs.yml\n", ""), "gives go-release nightly-vuln ''"},
		"the nightly's jobs not named": {plant(release, "      nightly-jobs: >-\n", "      nightly-other: >-\n"), "gives go-release nightly-jobs ''"},
		"a part taken out":             {plant(release, "        \"nightly / extra-check ci-release-root ubuntu-latest\",\n", ""), "does not ask for nightly / extra-check ci-release-root ubuntu-latest"},
		"a name no part makes":         {plant(release, "ci-release-root ubuntu", "ci-release-roots ubuntu"), "ci-release-roots ubuntu-latest, which no part makes"},
		"a part asked on macOS":        {plant(release, "ci-release-root ubuntu-latest", "ci-release-root macos-latest"), "ci-release-root macos-latest, which no part makes"},
		"a digest of two runners":      {plant(release, "      install-digest: '[]'\n", "      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n"), "gives go-release install-digest"},
		"the release without attest":   {plant(release, "      attest: true\n", ""), "gives go-release attest ''"},
		"the release with attest off":  {plant(release, "      attest: true\n", "      attest: false\n"), "gives go-release attest 'false'"},
		"a secret read":                {plant(release, "tag: ${{ github.ref_name }}", "tag: ${{ secrets.RELEASE_TAG }}"), "reads a secret"},
	} {
		got := strings.Join(releaseWorkflowProblems(c.release, parts), "\n")
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
	const lastArm = "  secrets) target=release-secrets-part ;;\n"
	tenth := releaseScriptParts(t, plant(tier, lastArm, lastArm+"  tenth) target=release-tenth-part ;;\n"))
	const unasked = "does not ask for nightly / extra-check ci-release-tenth ubuntu-latest"
	if got := strings.Join(releaseWorkflowProblems(release, tenth), "\n"); !strings.Contains(got, unasked) {
		t.Errorf("a tenth part: want a problem saying %q, got:\n%s", unasked, got)
	}
	testNightlyDryRun(t, plant)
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
		"no id-token":           {plant(install, "      id-token: write\n", ""), "call is given a token other than its own"},
		"no attestations":       {plant(install, "      attestations: write\n", ""), "call is given a token other than its own"},
		"one right more":        {plant(install, "      attestations: write\n", "      attestations: write\n      packages: write\n"), "call is given a token other than its own"},
		"the workflow attests":  {plant(install, "permissions:\n  contents: read\n\njobs:", "permissions:\n  contents: read\n  attestations: write\n\njobs:"), "token is not contents: read alone"},
		"the install run signs": {plant(install, "      tag: ${{ inputs.tag }}\n", "      tag: ${{ inputs.tag }}\n      attest: true\n"), "gives go-release attest: it signs nothing"},
		"run on a push":         {plant(install, "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"), "is not dispatched by hand alone"},
		"go-release at a tag":   {plant(install, "go-release.yml@main", "go-release.yml@v1"), "not one call of go-release at main"},
		"run at the tag":        {plant(install, "    if: github.ref_type != 'tag'\n", ""), "may run at a tag's own ref"},
		"a leg of its own":      {plant(install, "bash "+installLegScript+"\n", "gragas check\n"), "lacks install-command"},
		"the digests not held":  {plant(install, "      install-digest: '[\"ubuntu-latest\", \"macos-latest\"]'\n", ""), "lacks install-digest"},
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
	rows := map[string]string{releaseWorkflowFile: tagEngineTargets(), installRunFile: engineTargets, longRunsFile: engineTargets}
	for file, text := range callers {
		if p := engineRowsProblems(file, text, rows[file]); len(p) > 0 {
			t.Errorf("%s", strings.Join(p, "\n"))
		}
		if p := assetsProblems(file, text); len(p) > 0 {
			t.Errorf("%s", strings.Join(p, "\n"))
		}
	}
	const darwinRow = "\n        {\"target\": \"darwin_arm64\", \"os\": \"macos-latest\", \"cgo\": true"
	for file, text := range callers {
		_, rest, _ := strings.Cut(plant(text, darwinRow, darwinRow), darwinRow)
		tail, _, _ := strings.Cut(rest, "\n")
		got := strings.Join(engineRowsProblems(file, plant(text, darwinRow+tail, ""), rows[file]), "\n")
		if !strings.Contains(got, file+": job ") || !strings.Contains(got, "not the release's rows") {
			t.Errorf("%s with a row dropped: want a problem saying its engine-targets are not the release's rows, got:\n%s", file, got)
		}
	}
}

// assetsProblems: each call of go-release in the workflow file gives releaseAssets as its assets, so
// the dry run and the install run stage what the release publishes.
func assetsProblems(file, text string) []string {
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
	for name, j := range w.Jobs {
		if strings.HasPrefix(j.Uses, "birdtable/ci/.github/workflows/go-release.yml@") && j.With["assets"] != releaseAssets {
			out = append(out, file+": job "+name+"'s assets are not the archives and their SBOMs")
		}
	}
	return out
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
		dir := testenv.TempDir(t)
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
// windows_amd64 on a linux_amd64 runner is built with MinGW and is not started: the file is read for the
// manifest. Every other target that is not the runner's is refused.
func TestTheReleaseEngineHoldsTheBinaryToTheCopyOfItsTag(t *testing.T) {
	t.Parallel()
	script := read(t, releaseBuildScript)
	bin := testenv.TempDir(t)
	for _, name := range []string{"ldd", "go", "true", "task", "binary"} {
		text := read(t, "internal/testdata/release-stubs/"+name)
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		copyVersion, says, leaves, changed, refused string
		target, arch, notEmbedded, unset            string
		built                                       bool
		builds                                      []string
	}{
		"the tag's copy, marked": {says: "marked", built: true},
		"a placeholder binary":   {says: "placeholder", refused: "does not say it holds a marked explorer", built: true},
		"a copy of another tag":  {copyVersion: "v1.2.2", says: "marked", refused: "the explorer's copy is not of v1.2.3"},
		"a file a step left":     {says: "marked", leaves: "left.txt", refused: "the tree is not its commit's before go build"},
		"a module changed":       {says: "marked", changed: "yes", refused: "a module has been modified"},
		"Windows on Linux": {target: "windows_amd64", built: true, builds: []string{
			"for windows/amd64 with CC=a-gcc CXX=a-g++ CGO_LDFLAGS=-Wl,--for-windows\n",
			"-extldflags '-static -Wl,--no-insert-timestamp'", "-o .tools/engine/windows_amd64/gragas.exe ./cmd/gragas",
		}},
		"Windows on Linux, the manifest not in the file": {target: "windows_amd64", notEmbedded: "yes", built: true,
			refused: "the binary of windows_amd64 does not hold the manifest of the explorer's copy of v1.2.3"},
		"Windows on Linux, no compiler":     {target: "windows_amd64", unset: "CC_FOR_TARGET", refused: "names no C compiler for windows_amd64"},
		"Windows on Linux, no C++ compiler": {target: "windows_amd64", unset: "CXX_FOR_TARGET", refused: "names no C++ compiler for windows_amd64"},
		"Windows on Linux, no linker flags": {target: "windows_amd64", unset: "CGO_LDFLAGS_FOR_TARGET", refused: "CGO_LDFLAGS_FOR_TARGET: is not set"},
		"Windows on Linux of arm64":         {target: "windows_amd64", arch: "arm64", refused: "runs on a runner of windows_amd64, not linux_arm64"},
		"Windows of arm64 on Linux":         {target: "windows_arm64", refused: "runs on a runner of windows_arm64, not linux_amd64"},
		"the Mac on Linux":                  {target: "darwin_arm64", refused: "runs on a runner of darwin_arm64, not linux_amd64"},
		"Linux of arm64 on amd64":           {target: "linux_arm64", refused: "runs on a runner of linux_arm64, not linux_amd64"},
	} {
		dir := testenv.TempDir(t)
		gitOut(t, dir, "init", "-q")
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/.tools/\n/internal/host/assets/explorer-copy/\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		gitOut(t, dir, "add", ".gitignore")
		gitOut(t, dir, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "-m", "one")
		// The script is given on stdin, so no argument of the command is a variable.
		cmd := exec.CommandContext(t.Context(), "bash", "-s", "engine")
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(script)
		env := append(configtest.Inherited(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"STUBS="+filepath.ToSlash(bin), "COPY_VERSION="+tc.copyVersion, "SAYS="+tc.says, "LEAVES="+tc.leaves, "CHANGED_MODULE="+tc.changed,
			"DRY_RUN=", "TAG=v1.2.3", "VERSION=v1.2.3", "TARGET="+cmp.Or(tc.target, "linux_amd64"), "HOST_ARCH="+tc.arch,
			"NOT_EMBEDDED="+tc.notEmbedded)
		for _, v := range []string{"CC_FOR_TARGET=a-gcc", "CXX_FOR_TARGET=a-g++", "CGO_LDFLAGS_FOR_TARGET=-Wl,--for-windows"} {
			if !strings.HasPrefix(v, tc.unset+"=") {
				env = append(env, v)
			}
		}
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if (err == nil) != (tc.refused == "") || !strings.Contains(string(out), tc.refused) {
			t.Errorf("%s: %v\n%s\nwant it to say %q", name, err, out, tc.refused)
		}
		if got := strings.Contains(string(out), "go builds the binary"); got != tc.built {
			t.Errorf("%s: the binary was built: %v, want %v\n%s", name, got, tc.built, out)
		}
		for _, want := range tc.builds {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s:\n%s\nwant it to say %q", name, out, want)
			}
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
	bin := testenv.TempDir(t)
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
		dir := testenv.TempDir(t)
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
