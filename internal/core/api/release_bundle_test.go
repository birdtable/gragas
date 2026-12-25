package coreapi_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fixtureAssembled is the bundle of the base fixture rulebook seeded at dir,
// with the versions and the release of the contract's fixture bundle, in a
// repository with no tag. The world's clock is never fixed, so a read of it
// fails the test: the release's date is the one the ask gives.
func fixtureAssembled(t *testing.T, dir string, released bool) (model.Bundle, port.Ports) {
	t.Helper()
	return fixtureAssembledIn(t, dir, released, nil, porttest.Repo{})
}

// fixtureAssembledIn is fixtureAssembled with the files of change in place of
// the base fixture's, and the repository's history repo.
func fixtureAssembledIn(t *testing.T, dir string, released bool, change map[string]string, repo porttest.Repo) (model.Bundle, port.Ports) {
	t.Helper()
	golden := fixtureFacts(t)
	p, root := fixtureWorldIn(t, dir, change, repo)
	b, err := coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
		Root:      root,
		Engine:    string(golden.Versions.Engine),
		Release:   model.BundleRelease{Version: string(golden.Release.Version), Date: string(golden.Release.Date), Note: string(golden.Release.ReleaseNote)},
		Released:  released,
		Contracts: p.Schema,
		Derive:    true,
		Toward:    fixtureToward(golden),
	})
	if err != nil {
		t.Fatalf("AssembleBundle of the base fixture at %s: %v", dir, err)
	}
	return b, p
}

// actionsTable is the engine's closed table of consumer actions, as its
// embedded folder holds it.
func actionsTable(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../host/assets/release/actions.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// fixtureToward is the rulebook the base fixture's map is toward, as far as
// the map reads it: its name and a live rule for each row's arrival, which
// is what the contract's fixture bundle says of it.
func fixtureToward(golden releaseFacts) []model.Book {
	var out []model.Book
	for _, m := range golden.RuleMap {
		book := model.Book{Identity: model.RulebookIdentity{Name: string(m.Rulebook)}}
		for _, r := range m.Rows {
			if r.Arrived != nil {
				book.Rules = append(book.Rules, model.Rule{ID: model.RuleID(*r.Arrived), Status: model.Active})
			}
		}
		out = append(out, book)
	}
	return out
}

// fixtureWorldIn is the world of the base fixture rulebook seeded at dir, with
// the files of change in place of its own (a file changed to "" is dropped)
// and the repository's history repo.
func fixtureWorldIn(t *testing.T, dir string, change map[string]string, repo porttest.Repo) (port.Ports, model.Root) {
	t.Helper()
	w, root := fixtureWorldOf(t, dir, change, repo)
	return w.Ports(), root
}

// fixtureFiles are the files of the base fixture rulebook with the files of
// change in place of its own, a file changed to "" dropped.
func fixtureFiles(t *testing.T, change map[string]string) map[string]string {
	t.Helper()
	files := filesBelow(t, fixtureBase)
	files[proof.Path] = fixtureGrid(t, fixtureFacts(t))
	maps.Copy(files, change)
	for path, body := range change {
		if body == "" {
			delete(files, path)
		}
	}
	return files
}

// fixtureWorldOf is fixtureWorldIn with the world itself. Where repo has a
// HEAD, the files it holds are the tracked ones.
func fixtureWorldOf(t *testing.T, dir string, change map[string]string, repo porttest.Repo) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/block.schema.json", "v3/checker.schema.json",
		"v3/rulemap.schema.json", "v3/document-grid.schema.json",
		"v3/document-changelog.schema.json")
	w.SeedAssets(fixtureAssets(t))
	files := fixtureFiles(t, change)
	root := w.Seed(dir, files)
	w.SeedRepo(root, repo)
	if head, ok := repo.Heads["HEAD"]; ok {
		w.Track(root, slices.Sorted(maps.Keys(head.Files))...)
	}
	return w, root
}

// fixtureAssets are the files a release reads beside the rulebook: the
// contract's schemas and the actions table.
func fixtureAssets(t *testing.T) map[string]string {
	t.Helper()
	assets := map[string]string{}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", name)] = body
	}
	assets["release/actions.json"] = actionsTable(t)
	return assets
}

// fixtureGrid is the proof grid file of the base fixture: the cells and the
// tested set of the contract's fixture bundle, in the grid's own document, so
// the proof-pass-rate has a value and no health number is left without one.
func fixtureGrid(t *testing.T, golden releaseFacts) string {
	t.Helper()
	ts := golden.TestedSet
	out, err := contract.Encode(contract.Grid, mc.GridDocument{Contract: golden.Contract, Cells: golden.ProofGrid, TestedSet: &ts})
	if err != nil {
		t.Fatalf("encode the fixture's proof grid: %v", err)
	}
	return string(out)
}

// docBytes is b's assembled fields as bytes.
func docBytes(t *testing.T, b model.Bundle) []byte {
	t.Helper()
	out, err := json.Marshal(b)
	if err != nil || len(out) == 0 {
		t.Fatalf("encode the assembled bundle: %d bytes, %v", len(out), err)
	}
	return out
}

// TestABundleIsTheSameFromTwoFolders: one tree assembled from two folders is
// one bundle, byte for byte, and names neither folder. Control: the same tree
// with another release date is other bytes, so the comparison sees a change.
func TestABundleIsTheSameFromTwoFolders(t *testing.T) {
	t.Parallel()
	one, _ := fixtureAssembled(t, "one/repo", true)
	two, _ := fixtureAssembled(t, "two/deeper/repo", true)
	a, b := docBytes(t, one), docBytes(t, two)
	if !bytes.Equal(a, b) {
		t.Errorf("the bundle from one/repo is %d bytes, from two/deeper/repo %d; want the same bytes", len(a), len(b))
	}
	for _, dir := range []string{"one/repo", "two/deeper/repo", "deeper"} {
		if bytes.Contains(a, []byte(dir)) || bytes.Contains(b, []byte(dir)) {
			t.Errorf("the bundle names the folder %q it was built from", dir)
		}
	}
	other := two
	other.Release.Date = "2001-01-01"
	if bytes.Equal(a, docBytes(t, other)) {
		t.Error("control: another release date wrote the same bytes, so the comparison cannot see a change")
	}
}

// TestTheBundleHoldsCheckerCodeAtTheDigestOfItsFolder: the base fixture's
// checker code, assembled from two folders, is one record, under its
// publisher, at the digest of its folder's files.
func TestTheBundleHoldsCheckerCodeAtTheDigestOfItsFolder(t *testing.T) {
	t.Parallel()
	one, _ := fixtureAssembled(t, "one/repo", true)
	two, _ := fixtureAssembled(t, "two/deeper/repo", true)
	if !reflect.DeepEqual(one.Code, two.Code) {
		t.Errorf("the checker code from one/repo is %+v, from two/deeper/repo %+v; want the same", one.Code, two.Code)
	}
	const folder = "checkers/wrapcheck-plugin/"
	var code []model.File
	for p, s := range filesBelow(t, fixtureBase) {
		if rest, ok := strings.CutPrefix(p, folder); ok {
			code = append(code, model.File{Path: rest, Data: []byte(s)})
		}
	}
	d, err := release.CodeDigest(code)
	if err != nil {
		t.Fatal(err)
	}
	if len(one.Code) != 1 || one.Code[0].Name != "wrapcheck-plugin" || one.Code[0].Publisher != "alex" || one.Code[0].Digest != d || !release.IsDigest(d) {
		t.Errorf("control: the fixture's checker code is %+v; want wrapcheck-plugin by alex at %s, the digest of its %d files", one.Code, d, len(code))
	}
}

// TestUnreviewedCheckerCodeIsRefused: the base fixture requires a
// second reviewer of checker code, and its history reviews wrapcheck-plugin at
// the digest of its files, so the release refuses nothing of its checker code.
// Add a file to the artifact and the review is of other code: the release is
// refused naming the artifact and the reason. The assembly carries the
// refusal, so the release still assembles.
func TestUnreviewedCheckerCodeIsRefused(t *testing.T) {
	t.Parallel()
	clean, _ := fixtureAssembled(t, "repo", true)
	if len(clean.Refusals) != 0 || len(clean.Code) != 1 || !slices.Equal(clean.Code[0].ReviewedBy, []string{"sam"}) {
		t.Fatalf("control: the fixture's refusals are %v and its checker code %+v; want none, and wrapcheck-plugin reviewed by sam", clean.Refusals, clean.Code)
	}
	more := map[string]string{"checkers/wrapcheck-plugin/wrap.go": "package wrap\n"}
	b, _ := fixtureAssembledIn(t, "repo", true, more, porttest.Repo{})
	if len(b.Refusals) != 1 || b.Refusals[0].Subject != "checker code wrapcheck-plugin" || !strings.Contains(b.Refusals[0].Why, "requires a second reviewer") {
		t.Fatalf("the grown artifact's refusals are %v; want the one of wrapcheck-plugin, unreviewed", b.Refusals)
	}
}

// TestAnUnreleasedBundleSaysSo: a working build is written released false, a
// release true, and nothing else of the two differs.
func TestAnUnreleasedBundleSaysSo(t *testing.T) {
	t.Parallel()
	working, _ := fixtureAssembled(t, "repo", false)
	released, _ := fixtureAssembled(t, "repo", true)
	if working.Released || !released.Released {
		t.Fatalf("released: the working build holds %v, the release %v; want false and true", working.Released, released.Released)
	}
	working.Released = true
	if !bytes.Equal(docBytes(t, working), docBytes(t, released)) {
		t.Error("the working build differs from the release in more than released")
	}
}

// shippedAssembled is the base fixture's bundle with shipped as the versions
// the previous release's bundle lists for each rule shipped on trial.
func shippedAssembled(t *testing.T, shipped map[model.RuleID][]string, change ...map[string]string) model.Bundle {
	t.Helper()
	golden := fixtureFacts(t)
	over := map[string]string{}
	for _, c := range change {
		maps.Copy(over, c)
	}
	p, root := fixtureWorldIn(t, "repo", over, porttest.Repo{})
	b, err := coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
		Root:      root,
		Engine:    string(golden.Versions.Engine),
		Release:   model.BundleRelease{Version: string(golden.Release.Version), Date: string(golden.Release.Date), Note: string(golden.Release.ReleaseNote)},
		Released:  true,
		Contracts: p.Schema,
		Derive:    true,
		Toward:    fixtureToward(golden),
		Shipped:   shipped,
	})
	if err != nil {
		t.Fatalf("AssembleBundle of the base fixture: %v", err)
	}
	return b
}

// TestARuleOnTrialListsTheReleasesThatShippedItSo: go.errors.3 is on trial
// in the base fixture's history, and the previous release's bundle lists it
// shipped on trial in 1.1.0; this release, 1.2.0, lists 1.1.0 then itself,
// and itself once though the previous list names it. base.errors.2, whose
// history holds no entry that left it on trial, lists none. No git is read:
// the earlier releases are the previous bundle's. Control: with no previous
// list, only this release.
func TestARuleOnTrialListsTheReleasesThatShippedItSo(t *testing.T) {
	t.Parallel()
	b := shippedAssembled(t, map[model.RuleID][]string{"go.errors.3": {"1.1.0"}})
	if got, want := b.TrialShipped["go.errors.3"], []string{"1.1.0", "1.2.0"}; !slices.Equal(got, want) {
		t.Errorf("go.errors.3 shipped on trial in %q; want %q", got, want)
	}
	if got, ok := b.TrialShipped["base.errors.2"]; ok {
		t.Errorf("base.errors.2, not on trial, lists %q", got)
	}
	once := shippedAssembled(t, map[model.RuleID][]string{"go.errors.3": {"1.1.0", "1.2.0"}})
	if got, want := once.TrialShipped["go.errors.3"], []string{"1.1.0", "1.2.0"}; !slices.Equal(got, want) {
		t.Errorf("with this release listed already, go.errors.3 shipped on trial in %q; want %q", got, want)
	}
	alone, _ := fixtureAssembled(t, "repo", true)
	if got, want := alone.TrialShipped["go.errors.3"], []string{"1.2.0"}; !slices.Equal(got, want) {
		t.Errorf("control: with no previous list go.errors.3 shipped on trial in %q; want %q", got, want)
	}
}

// TestARenumberedRuleOnTrialKeepsItsCount: the releases the previous bundle
// lists under an id the rule had before are counted with its own, each once
// and in release order. Risk: a project told a rule's trial has just begun.
func TestARenumberedRuleOnTrialKeepsItsCount(t *testing.T) {
	t.Parallel()
	const file, id = "language/go/rules/errors.yaml", "  - id: go.errors.3\n"
	rules := filesBelow(t, fixtureBase)[file]
	if !strings.Contains(rules, id) {
		t.Fatalf("%s no longer holds go.errors.3", file)
	}
	b := shippedAssembled(t, map[model.RuleID][]string{"go.errs.3": {"1.0.0", "1.1.0"}, "go.errors.3": {"1.1.0"}},
		map[string]string{file: strings.Replace(rules, id, id+"    aliases: [go.errs.3]\n", 1)})
	if got, want := b.TrialShipped["go.errors.3"], []string{"1.0.0", "1.1.0", "1.2.0"}; !slices.Equal(got, want) {
		t.Errorf("go.errors.3 shipped on trial in %q; want %q", got, want)
	}
}

// TestAReleaseListsEachPresetAPluginWrites: a book whose tool lint-a a plugin
// serves bundles the one preset file the plugin writes, at the path and the
// bytes gragas preset writes it, with the entries the plugin was given, and
// lists it among the release's assets by the same digest; the plugin is
// closed as often as it is opened. Control: the test world of the base
// fixture, with no plugin, has no preset (TestTheAssembledBundleIsTheFixtureBundle).
func TestAReleaseListsEachPresetAPluginWrites(t *testing.T) {
	t.Parallel()
	w, root, pl := presetPluginWorld(t, false)
	w.SeedAssets(map[string]string{"release/actions.json": actionsTable(t)})
	given := -1
	answer := pl.OnBuild
	pl.OnBuild = func(r plugin.BuildRequest) (plugin.BuildResponse, error) {
		given = len(r.Packages[0].Entries)
		return answer(r)
	}
	ctx := t.Context()
	b, err := coreapi.AssembleBundle(ctx, w.Ports(), coreapi.BundleAsk{
		Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-06"}, Released: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if opened, closed := pl.Opened(); opened == 0 || opened != closed {
		t.Errorf("the plugin was opened %d and closed %d times, want each plugin closed", opened, closed)
	}
	c, ref, err := coreapi.Preset(ctx, w.Ports(), changeAsk(root, "gragas preset"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	d := digest.Prefixed([]byte(read(t, w, root, pluginPresetFile)))
	want := []model.BundlePreset{{Tool: "lint-a", Path: pluginPresetFile, Digest: d, Entries: given}}
	if given <= 0 || !reflect.DeepEqual(b.Presets, want) {
		t.Fatalf("the bundle's presets are %+v; want %+v, the file gragas preset writes and the %d entries the plugin was given", b.Presets, want, given)
	}
}
