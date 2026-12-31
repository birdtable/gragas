package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// absentTree is a tree where the folder gone does not exist.
type absentTree struct {
	port.Tree
	gone string
}

func (a absentTree) Open(dir string) (model.Root, error) {
	if dir == a.gone {
		return "", &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
	}
	return a.Tree.Open(dir)
}

// noCommitRemote is a remote that fails the test on a commit or a tag.
type noCommitRemote struct {
	port.Remote
	t *testing.T
}

func (r noCommitRemote) Commit(context.Context, model.Root, []string, string) (string, error) {
	r.t.Error("the release made a commit")
	return "", errors.New("no commit")
}

func (r noCommitRemote) TagFolder(context.Context, model.Root, string, string, string) (model.FolderTag, error) {
	r.t.Error("the release made a tag")
	return model.FolderTag{}, errors.New("no tag")
}

// ownerESLint is the folder of the built ESLint check, inside --checkers.
const (
	releaseOut  = "/out"
	ownerESLint = builtCheckers + "/house-eslint"
)

// ownerWorld is the base fixture with its blocked entry set apart, an empty
// folder to write releases in, and the owner's inputs: a package file, the
// built code of one ESLint checker, and the Go analyzers' source, whose
// analyzer file holds analyzer.
func ownerWorld(t *testing.T, analyzer string) (*porttest.World, coreapi.ReleaseAsk) {
	t.Helper()
	return ownerWorldOf(t, analyzer, nil)
}

// ownerWorldOf is ownerWorld with the rulebook's files of change added.
func ownerWorldOf(t *testing.T, analyzer string, change map[string]string) (*porttest.World, coreapi.ReleaseAsk) {
	t.Helper()
	// the analyzers are given by --go-analyzers, which the row of their name asks for,
	// and the built check of the fixture by --checkers
	rows := map[string]string{"checkers.jsonl": `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}` + "\n",
		"checkers/go-analyzers/wrap_test.go": "package wrap\n",
		"checkers/house-eslint/no-x.test.js": "test\n",
		// the checkout's dist, which the files given below are held to
		"checkers/house-eslint/index.js":      "export default {}\n",
		"checkers/house-eslint/rules/no-x.js": "export const x = 1\n"}
	maps.Copy(rows, change)
	// each built check of the fixture has its row, in a changed table too
	for _, row := range []string{
		`{"name":"wrapcheck-plugin","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"testdata"}`,
		`{"name":"house-eslint","tool":"eslint","publisher":"alex","licence":"MIT","tests":"no-x.test.js"}`,
	} {
		if name, _, _ := strings.Cut(row, ","); !strings.Contains(rows["checkers.jsonl"], name) {
			rows["checkers.jsonl"] += row + "\n"
		}
	}
	w, root := releasableWorld(t, "repo", unblocked(t, rows), porttest.Repo{})
	w.Seed("/owner", map[string]string{"house.pkg": "house\n"})
	w.Seed(ownerESLint, map[string]string{"index.js": "export default {}\n", "rules/no-x.js": "export const x = 1\n"})
	w.Seed("/owner/analyzers", map[string]string{"go.mod": "module house/analyzers\n", "wrap/wrap.go": analyzer})
	w.Seed(builtCheckers+"/wrapcheck-plugin", map[string]string{"run.wasm": "built\n"})
	w.Seed(builtCheckers, map[string]string{"wrapcheck-plugin/run.wasm": "built\n",
		"house-eslint/index.js": "export default {}\n", "house-eslint/rules/no-x.js": "export const x = 1\n"})
	w.Seed(releaseOut, map[string]string{})
	w.Instant(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	ask := planAsk(t, root, coreapi.Releases{Contracts: w.Ports().Schema})
	ask.Inputs = coreapi.OwnerInputs{
		Package:     coreapi.OwnerFile{Dir: "/owner", Name: "house.pkg"},
		GoAnalyzers: "/owner/analyzers",
		CheckersDir: builtCheckers,
	}
	return w, ask
}

// plannedOf is the plan of ask, which must be a release to write.
func plannedOf(t *testing.T, w *porttest.World, ask coreapi.ReleaseAsk) coreapi.ReleasePlan {
	t.Helper()
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if got.Nothing || len(got.Refused) > 0 || got.Fingerprint == "" {
		t.Fatalf("plan = nothing %v, refused %v, fingerprint %q; want a release to write", got.Nothing, got.Refused, got.Fingerprint)
	}
	return got
}

// TestAPlanWritesNothing: the plan a dry run shows leaves the out folder as
// it was; only WriteRelease writes the release folder.
func TestAPlanWritesNothing(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	plan := plannedOf(t, w, ask)
	p := w.Ports()
	if _, err := p.Tree.Stat(model.Root(releaseOut), plan.Version); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after the plan alone, %s/%s: %v; want nothing written", releaseOut, plan.Version, err)
	}
}

// TestAReleaseIsWrittenAtItsVersionAndSumsToThePlannedFingerprint: a plan
// writes nothing; the apply writes the plan's files, and only them, to
// <out>/<version>/, the pairs as files and each owner input at its path; the
// folder sums to the fingerprint the plan stated, and holds no fingerprint
// file.
func TestAReleaseIsWrittenAtItsVersionAndSumsToThePlannedFingerprint(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	plan := plannedOf(t, w, ask)
	if _, ok := w.File(releaseOut, path.Join(plan.Version, format.RulebookFile)); ok {
		t.Fatal("the plan wrote the release folder; a plan writes nothing")
	}
	p := w.Ports()
	if err := coreapi.WriteRelease(t.Context(), p, releaseOut, plan); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	for _, f := range plan.Files {
		got, ok := w.File(releaseOut, path.Join(plan.Version, f.Path))
		if !ok || got != string(f.Data) {
			t.Errorf("%s/%s is written %v, %d bytes; want the plan's %d", plan.Version, f.Path, ok, len(got), len(f.Data))
		}
		if strings.Contains(path.Base(f.Path), "fingerprint") {
			t.Errorf("the release holds %s; the fingerprint is printed, never written", f.Path)
		}
	}
	want := map[string]string{
		"house.pkg":                           "house\n",
		"checkers/house-eslint/index.js":      "export default {}\n",
		"checkers/house-eslint/rules/no-x.js": "export const x = 1\n",
		"checkers/go-analyzers/go.mod":        "module house/analyzers\n",
		"checkers/go-analyzers/wrap/wrap.go":  "package wrap\n",
		format.RulebookFile:                   "",
		coreapi.FolderChangelog:               "",
		coreapi.FolderHealth:                  "",
		coreapi.FolderHealthResolved:          "",
		coreapi.FolderProof:                   "",
		release.PackageFile:                   "",
		release.AttributesFile:                release.Attributes,
		release.GoModFile:                     release.GoMod,
	}
	for at, body := range want {
		got, ok := w.File(releaseOut, path.Join(plan.Version, at))
		if !ok || (body != "" && got != body) {
			t.Errorf("%s/%s is %q, written %v; want it written as the owner's input", plan.Version, at, got, ok)
		}
	}
	pairs := 0
	for _, f := range plan.Files {
		if strings.HasPrefix(f.Path, "pairs/") {
			pairs++
		}
	}
	if pairs == 0 {
		t.Error("the release holds no pairs/ files")
	}
	if len(plan.Inputs) != 4 {
		t.Errorf("the plan states the inputs %+v; want the package file and three folders", plan.Inputs)
	}
	for _, in := range plan.Inputs {
		if in.Digest == "" || in.At == "" || in.From == "" {
			t.Errorf("the input %+v is stated without its digest or path", in)
		}
	}
	written, err := p.Tree.OpenIn(model.Root(releaseOut), plan.Version)
	if err != nil {
		t.Fatal(err)
	}
	if sum, err := p.Remote.Sum(t.Context(), written); err != nil || sum != plan.Fingerprint {
		t.Errorf("the folder written sums to %q, %v; want the plan's %q", sum, err, plan.Fingerprint)
	}
}

// TestAChangedOwnerInputChangesTheFingerprint: the same rulebook with one
// analyzer file changed is another folder, so another fingerprint; with
// the same inputs it is the same.
func TestAChangedOwnerInputChangesTheFingerprint(t *testing.T) {
	t.Parallel()
	wa, aska := ownerWorld(t, "package wrap\n")
	wb, askb := ownerWorld(t, "package wrap\n")
	wc, askc := ownerWorld(t, "package wrap // changed\n")
	a, b, c := plannedOf(t, wa, aska), plannedOf(t, wb, askb), plannedOf(t, wc, askc)
	if a.Fingerprint != b.Fingerprint || !sameFiles(a.Files, b.Files) {
		t.Errorf("two plans over the same inputs: %q and %q; want one fingerprint and the same bytes", a.Fingerprint, b.Fingerprint)
	}
	if a.Fingerprint == c.Fingerprint {
		t.Errorf("a changed analyzer left the fingerprint %q", a.Fingerprint)
	}
}

// TestAReleaseThatIsWrittenAlreadyIsRefused: a version folder is written
// once; the second apply of the plan is refused and changes nothing.
func TestAReleaseThatIsWrittenAlreadyIsRefused(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	plan := plannedOf(t, w, ask)
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plan); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plan)
	if r, ok := errors.AsType[*release.Refusal](err); !ok || !strings.Contains(r.Msg, "written already") {
		t.Errorf("a second write: %v; want it refused as written already", err)
	}
}

// TestAReleaseIsRefusedWhereItCannotBeWritten: no folder to write in, or a
// plan with nothing to write, is refused before a file is written.
func TestAReleaseIsRefusedWhereItCannotBeWritten(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	plan := plannedOf(t, w, ask)
	gone := w.Ports()
	gone.Tree = absentTree{gone.Tree, "/elsewhere"}
	err := coreapi.WriteRelease(t.Context(), gone, "/elsewhere", plan)
	if r, ok := errors.AsType[*release.Refusal](err); !ok || !strings.Contains(r.Msg, "does not exist") {
		t.Errorf("a write to a folder that does not exist: %v; want it refused", err)
	}
	empty := plan
	empty.Fingerprint = ""
	if _, ok := errors.AsType[*release.Refusal](coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, empty)); !ok {
		t.Error("a plan with no fingerprint was written")
	}
	if _, ok := w.File(releaseOut, path.Join(plan.Version, format.RulebookFile)); ok {
		t.Error("a refused write wrote the release")
	}
}

// TestAnOwnerInputNamedOutsideItsPlaceIsRefused: a checker or package name
// that is not one path segment, the analyzers' own name, a checker named
// twice, or a package.json, which the release writes itself, is refused before
// anything is read.
func TestAnOwnerInputNamedOutsideItsPlaceIsRefused(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*coreapi.OwnerInputs){
		"a path":            func(in *coreapi.OwnerInputs) { in.Checkers[0].Name = "../bundle" },
		"upper case":        func(in *coreapi.OwnerInputs) { in.Checkers[0].Name = "House" },
		"the analyzers'":    func(in *coreapi.OwnerInputs) { in.Checkers[0].Name = release.GoAnalyzers },
		"twice":             func(in *coreapi.OwnerInputs) { in.Checkers = append(in.Checkers, in.Checkers[0]) },
		"a package path":    func(in *coreapi.OwnerInputs) { in.Package.Name = "sub/house.pkg" },
		"a package of dots": func(in *coreapi.OwnerInputs) { in.Package.Name = ".." },
		"a package.json":    func(in *coreapi.OwnerInputs) { in.Package.Name = "Package.json" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorld(t, "package wrap\n")
			ask.Inputs.Checkers = []coreapi.OwnerFolder{{Name: "house-eslint", Dir: ownerESLint}}
			change(&ask.Inputs)
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if _, ok := errors.AsType[*release.Refusal](err); !ok {
				t.Errorf("PlanRelease = fingerprint %q, %v; want the input refused", got.Fingerprint, err)
			}
		})
	}
}

// TestACheckerCutInItsLoginIsNotShown: a --checker with an = in a login is cut
// there, and the refusal of its name repeats no piece of it; a plain name and
// a path are repeated. Planted failure: the name judged as an address by itself.
func TestACheckerCutInItsLoginIsNotShown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, dir, want string }{
		{"someone:made-up", "@host.example", "(not shown)"}, {"Made-up", "@host.example", "(not shown)"}, {"House", "./house", `"House"`},
		{"/none/house", "./house", `"/none/house"`}, {"made-up/r", "@host.example", "(not shown)"}, {"/made-up", "x@host.example/r", "(not shown)"},
		{"Made-up", "/@host.example", "(not shown)"},
	} {
		w, ask := ownerWorld(t, "package wrap\n")
		ask.Inputs.Checkers = []coreapi.OwnerFolder{{Name: c.name, Dir: c.dir}}
		_, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(strings.ToLower(err.Error()), "made-up") {
			t.Errorf("--checker %s=%s: %v, want a refusal that says %s", c.name, c.dir, err, c.want)
		}
	}
}

// TestALaterReleaseReadsItsVersionFromThePreviousFolder: the previous
// release is the folder the last apply wrote, its version read from its
// changelog.json, not from any history; with no change since, there is nothing
// to release. A folder that holds no rulebook.json is refused, and one whose
// changelog.json does not read ends the plan.
func TestALaterReleaseReadsItsVersionFromThePreviousFolder(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	first := plannedOf(t, w, ask)
	prev := map[string]string{}
	for _, f := range first.Files {
		prev[f.Path] = string(f.Data)
	}
	const other = "7.1.0"
	var doc map[string]any
	if err := json.Unmarshal([]byte(prev[coreapi.FolderChangelog]), &doc); err != nil {
		t.Fatal(err)
	}
	releases, ok := doc["releases"].([]any)
	if !ok || len(releases) != 1 {
		t.Fatalf("control: the first changelog lists %v; want one release", doc["releases"])
	}
	rel, ok := releases[0].(map[string]any)
	if !ok || rel["version"] != first.Version {
		t.Fatalf("control: the first changelog's release is %v; want its version %s", releases[0], first.Version)
	}
	rel["version"] = other
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	prev[coreapi.FolderChangelog] = string(data)
	w.Seed("/releases/last", prev)
	ask.Previous = "/releases/last"
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease after a release: %v", err)
	}
	if got.First || got.Previous != other || !got.Nothing {
		t.Errorf("plan = first %v, previous %q, nothing %v; want the previous %s read from its changelog and nothing to release", got.First, got.Previous, got.Nothing, other)
	}
	w.Seed("/releases/none", map[string]string{"notes.md": "x\n"})
	ask.Previous = "/releases/none"
	_, err = coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if r, ok := errors.AsType[*release.Refusal](err); !ok || !strings.Contains(r.Msg, "not a release folder") {
		t.Errorf("a previous folder with no rulebook.json: %v; want it refused", err)
	}
	prev[coreapi.FolderChangelog] = "{}"
	w.Seed("/releases/broken", prev)
	ask.Previous = "/releases/broken"
	_, err = coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err == nil || !strings.Contains(err.Error(), "read the previous release's "+coreapi.FolderChangelog) {
		t.Errorf("a previous folder whose changelog does not read: %v; want it refused naming it", err)
	}
}

// headOnly is a history that answers what HEAD holds and nothing else: any
// other call goes to the nil history inside, and panics.
type headOnly struct {
	port.History
	of port.History
}

func (h headOnly) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	return h.of.Files(ctx, root, rev)
}

func (h headOnly) Blob(ctx context.Context, root model.Root, rev, at string) ([]byte, error) {
	return h.of.Blob(ctx, root, rev, at)
}

// TestAReleaseReadsOnlyHeadOfGit: with a history that answers HEAD's files and
// nothing else, and a remote that fails the test on a commit or a tag, the
// release is planned and written, so it reads no log, makes no commit or tag
// and pushes nothing (the remote has no push): what the apply leaves is files.
func TestAReleaseReadsOnlyHeadOfGit(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	p := w.Ports()
	p.History = headOnly{of: p.History}
	p.Remote = noCommitRemote{Remote: p.Remote, t: t}
	plan, err := coreapi.PlanRelease(t.Context(), p, ask)
	if err != nil || plan.Fingerprint == "" {
		t.Fatalf("PlanRelease reading HEAD alone: fingerprint %q, %v", plan.Fingerprint, err)
	}
	if err := coreapi.WriteRelease(t.Context(), p, releaseOut, plan); err != nil {
		t.Fatalf("WriteRelease reading HEAD alone: %v", err)
	}
	if _, ok := w.File(releaseOut, path.Join(plan.Version, format.RulebookFile)); !ok {
		t.Error("the release was not written")
	}
}

// TestAReleaseIsRefusedWhereAPluginsInputIsOneNameWithAnotherFile: an input
// that is one name with a preset file of its plugin, or with another of its
// inputs, is refused, so no disk keeps one file where the release holds two.
func TestAReleaseIsRefusedWhereAPluginsInputIsOneNameWithAnotherFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		inputs []string
		other  string
	}{
		"the preset's path":          {[]string{"standin.conf"}, "standin.conf"},
		"the preset's, but for case": {[]string{"Standin.conf"}, "standin.conf"},
		"two inputs but for case":    {[]string{"settings.yml", "Settings.yml"}, "settings.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			for _, in := range c.inputs {
				files["presets/golangci-lint/"+in] = "linters: {}\n"
			}
			w, ask := inputWorld(t, files, c.inputs...)
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			r, ok := errors.AsType[*release.Refusal](err)
			named := fmt.Sprintf("golangci-lint names the input %s and the file %s", c.inputs[len(c.inputs)-1], c.other)
			if !ok || !strings.Contains(r.Msg, named) {
				t.Errorf("PlanRelease = fingerprint %q, %v; want it refused naming the tool and the paths", got.Fingerprint, err)
			}
		})
	}
}

// inputWorld is ownerWorld with the files of change, and a plugin of
// golangci-lint whose preset is built from inputs, settings.yml where none is
// given.
func inputWorld(t *testing.T, change map[string]string, inputs ...string) (*porttest.World, coreapi.ReleaseAsk) {
	t.Helper()
	w, ask := ownerWorldOf(t, "package wrap\n", change)
	if len(inputs) == 0 {
		inputs = []string{"settings.yml"}
	}
	p := porttest.NewStandinPlugin()
	p.Facts.Name, p.Facts.Tool, p.Facts.Extends = "golangci-lint", "golangci-lint", true
	buildsText(p, standinBuild(false, inputs...), "a\n")
	ref := model.PluginRef{Name: "golangci-lint", Version: "1.0.0"}
	w.PluginsOf().Install(string(ask.Root), ref, p)
	w.SeedBundles(string(ask.Root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle, Read: proveBundle}})
	return w, ask
}

// TestAReleaseFolderHoldsEachInputItsPluginsName: the folder written holds the
// input a preset plugin names, as the rulebook holds it, beside the preset.
// Risk: an importer's preset has nothing to be built from.
func TestAReleaseFolderHoldsEachInputItsPluginsName(t *testing.T) {
	t.Parallel()
	const at, input = "presets/golangci-lint/settings.yml", "linters:\n  enable: [errcheck]\n"
	w, ask := inputWorld(t, map[string]string{at: input})
	plan := plannedOf(t, w, ask)
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plan); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	if got, ok := w.File(releaseOut, path.Join(plan.Version, at)); !ok || got != input {
		t.Errorf("%s/%s is %q, written %v; want the rulebook's input", plan.Version, at, got, ok)
	}
}

// TestAReleaseIsRefusedWhereAPluginsInputIsMissing: a rulebook that lacks an
// input its plugin names is not released, and the refusal names the file.
func TestAReleaseIsRefusedWhereAPluginsInputIsMissing(t *testing.T) {
	t.Parallel()
	// the base fixture holds the input; an empty entry drops the file
	w, ask := inputWorld(t, map[string]string{"presets/golangci-lint/settings.yml": ""})
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if !errors.Is(err, coreapi.ErrSettingsInputMissing) || !strings.Contains(err.Error(), "presets/golangci-lint/settings.yml") {
		t.Errorf("PlanRelease = fingerprint %q, %v; want it refused naming the input", got.Fingerprint, err)
	}
}
