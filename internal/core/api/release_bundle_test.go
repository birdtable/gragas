package coreapi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strconv"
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
	golden := fixtureBundleDoc(t)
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
func fixtureToward(golden mc.BundleDocument) []model.Book {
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
	files[proof.Path] = fixtureGrid(t, fixtureBundleDoc(t))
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
		"v3/rulemap.schema.json", "v3/document-grid.schema.json", "v3/document-bundle.schema.json",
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
func fixtureGrid(t *testing.T, golden mc.BundleDocument) string {
	t.Helper()
	ts := golden.TestedSet
	out, err := contract.Encode(contract.Grid, mc.GridDocument{Contract: golden.Contract, Cells: golden.ProofGrid, TestedSet: &ts})
	if err != nil {
		t.Fatalf("encode the fixture's proof grid: %v", err)
	}
	return string(out)
}

// docBytes is the canonical bytes of b's assembled fields.
func docBytes(t *testing.T, b model.Bundle) []byte {
	t.Helper()
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatalf("BundleDoc: %v", err)
	}
	out, err := contract.Encode(contract.Bundle, doc)
	if err != nil || len(out) == 0 {
		t.Fatalf("Encode the bundle: %d bytes, %v", len(out), err)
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

// TestUnreviewedCheckerCodeIsRefusedByTheWriter: the base fixture requires a
// second reviewer of checker code, and its history reviews wrapcheck-plugin at
// the digest of its files, so the release refuses nothing of its checker code.
// Add a file to the artifact and the review is of other code: the release is
// refused naming the artifact and the reason. The refusal is the
// writer's, as a gap is, so the bundle still assembles, and the writer names
// it ahead of the gaps.
func TestUnreviewedCheckerCodeIsRefusedByTheWriter(t *testing.T) {
	t.Parallel()
	clean, _ := fixtureAssembled(t, "repo", true)
	if len(clean.Refusals) != 0 || len(clean.Code) != 1 || !slices.Equal(clean.Code[0].ReviewedBy, []string{"sam"}) {
		t.Fatalf("control: the fixture's refusals are %v and its checker code %+v; want none, and wrapcheck-plugin reviewed by sam", clean.Refusals, clean.Code)
	}
	more := map[string]string{"checkers/wrapcheck-plugin/wrap.go": "package wrap\n"}
	b, p := fixtureAssembledIn(t, "repo", true, more, porttest.Repo{})
	if len(b.Refusals) != 1 || b.Refusals[0].Subject != "checker code wrapcheck-plugin" || !strings.Contains(b.Refusals[0].Why, "requires a second reviewer") {
		t.Fatalf("the grown artifact's refusals are %v; want the one of wrapcheck-plugin, unreviewed", b.Refusals)
	}
	out, err := coreapi.EncodeBundle(p, b, p.Schema)
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || out != nil || !strings.Contains(r.Why, "checker code wrapcheck-plugin: the governance requires a second reviewer") {
		t.Fatalf("EncodeBundle of unreviewed checker code: %d bytes, %v; want it refused naming the artifact and why", len(out), err)
	}
}

// TestAnUnreleasedBundleSaysSo: a working build is written released false, a
// release true, and nothing else of the two differs.
func TestAnUnreleasedBundleSaysSo(t *testing.T) {
	t.Parallel()
	working, _ := fixtureAssembled(t, "repo", false)
	released, _ := fixtureAssembled(t, "repo", true)
	w, err := contract.BundleDoc(working)
	if err != nil {
		t.Fatal(err)
	}
	r, err := contract.BundleDoc(released)
	if err != nil {
		t.Fatal(err)
	}
	if w.Released || !r.Released {
		t.Fatalf("released: the working build wrote %v, the release %v; want false and true", w.Released, r.Released)
	}
	working.Released = true
	if !bytes.Equal(docBytes(t, working), docBytes(t, released)) {
		t.Error("the working build differs from the release in more than released")
	}
}

// TestABundleWithAGapIsRefusedNamingEach: the writer refuses a bundle while a
// field's input is not built, naming every such field, and writes no bytes.
func TestABundleWithAGapIsRefusedNamingEach(t *testing.T) {
	t.Parallel()
	b, p := fixtureAssembled(t, "repo", true)
	if len(b.Gaps) != 0 || !b.Derived || len(contract.BundleUnwritten()) != 0 {
		t.Fatalf("the assembled bundle has gaps %v, derived %v, and the writer lists %q unwritten; want none, derived, none", b.Gaps, b.Derived, contract.BundleUnwritten())
	}
	// the bundle assembled with no derivation names the three fields, and the
	// writer refuses it naming each
	gaps := release.Underived()
	b.Gaps, b.Derived = gaps, false
	out, err := coreapi.EncodeBundle(p, b, p.Schema)
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || out != nil {
		t.Fatalf("EncodeBundle with %d gaps: %d bytes, %v; want a refusal and no bytes", len(gaps), len(out), err)
	}
	for _, g := range gaps {
		if !strings.Contains(r.Why, g.Field+" (") {
			t.Errorf("the refusal %q does not name the gap %s", r.Why, g.Field)
		}
	}
}

// shippedAssembled is the base fixture's bundle with shipped as the versions
// the previous release's bundle lists for each rule shipped on trial.
func shippedAssembled(t *testing.T, shipped map[model.RuleID][]string, change ...map[string]string) model.Bundle {
	t.Helper()
	golden := fixtureBundleDoc(t)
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
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	written := "(no rule go.errors.3)"
	for _, r := range doc.Rules {
		if r.ID == "go.errors.3" {
			written = fmt.Sprint(r.TrialShipped)
		}
	}
	if written != "[1.1.0 1.2.0]" {
		t.Errorf("the bundle writes go.errors.3's trial_shipped as %s; want [1.1.0 1.2.0]", written)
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
	answer := pl.OnPreset
	pl.OnPreset = func(r plugin.PresetRequest) (plugin.PresetResponse, error) {
		given = len(r.Entries)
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
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Presets) != 1 || string(doc.Presets[0].Tool) != "lint-a" || string(doc.Presets[0].Name) != "lint-a" ||
		string(doc.Presets[0].Release) != "1.0.0" || string(doc.Presets[0].Digest) != d || doc.Presets[0].Entries != given {
		t.Errorf("the bundle writes presets %+v; want lint-a's at release 1.0.0 and %s", doc.Presets, d)
	}
	if len(doc.Release.Assets) != 1 || string(doc.Release.Assets[0].Path) != pluginPresetFile || string(doc.Release.Assets[0].Digest) != d {
		t.Errorf("the release's assets are %+v; want %s at %s", doc.Release.Assets, pluginPresetFile, d)
	}
}

// bundleFields are the fields of docs/spec.md 16.9 by the contract's names:
// versions is the contract's versions and release, and the content hash is
// no field (it is the fingerprint of the release's tree).
func bundleFields() []string {
	return []string{
		"versions", "release", "identity", "structure", "terms", "rules", "released", "bindings",
		"adapters_used", "presets", "checker_code", "proof_grid", "coverage", "conflicts",
		"decisions", "sources", "history", "changelog", "tested_set", "health", "rule_map",
		"rendering_manifest",
	}
}

// asJSON is v as a reader of its JSON holds it.
func asJSON(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// writtenFields are the fields of doc by their JSON names, each with whether
// it is written: a list or a pointer that is not nil, an empty list among
// them, which a JSON encoding with omitempty would leave out; any other field
// always.
func writtenFields(doc any) map[string]bool {
	out := map[string]bool{}
	v := reflect.ValueOf(doc)
	for i := range v.NumField() {
		name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		f := v.Field(i)
		switch f.Kind() {
		case reflect.Slice, reflect.Pointer, reflect.Map, reflect.Interface:
			out[name] = !f.IsNil()
		default:
			out[name] = true
		}
	}
	return out
}

// TestEveryFieldOfTheBundleIsWrittenOrAGap: each field of 16.9 is in the
// assembled document, or the bundle names it as a gap with why. Control: a
// field the bundle leaves nil is read as not written.
func TestEveryFieldOfTheBundleIsWrittenOrAGap(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "repo", true)
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	written := writtenFields(doc)
	blank := doc
	blank.Bindings = nil
	if writtenFields(blank)["bindings"] || !written["bindings"] {
		t.Fatal("control: nil bindings read as written, or the fixture's as not")
	}
	for _, f := range bundleFields() {
		ok := written[f]
		gap := slices.IndexFunc(b.Gaps, func(g model.BundleGap) bool { return g.Field == f })
		switch {
		case !ok && gap < 0:
			t.Errorf("%s: not written and not a gap", f)
		case gap >= 0 && b.Gaps[gap].Why == "":
			t.Errorf("%s: a gap with no why", f)
		}
	}
}

// knownDifferences are the paths where the assembled base fixture differs from
// the contract's fixture bundle, which was written by hand before the
// assembler, each with why. A path listed here that no longer differs is red
// too, so the list only shrinks. The fixture bundle stays as written while the
// explorer's views read it; each path here is one the assembler writes as the
// book and 16.9 say.
func knownDifferences() map[string]string {
	const (
		noJoin = "the fixture bundle names a binding in words (rule, tool, entry) and the grid keys it by its rule and " +
			"a digest, so no cell joins a binding: no proof summary, and a rule the fixture bundle shows proved is " +
			"planned and unproven"
		cellLevel = "a cell the grid file holds with no run level reads back as the fixture's own level"
		healthNum = "the attention size counts one more than the fixture bundle's, as a rule it shows proved is unproven here"
		noPlugin  = "the test's world serves no plugin, so no tool used an adapter"
		pairText  = "16.9 writes a pair by its number and target, its texts staying in the release tree; the contract " +
			"allows the texts absent, and the fixture bundle carries them for the explorer's rule view"
		gateWords   = "the bundle carries the gate's finding as the gate words it; the fixture bundle's was worded by hand"
		noAuthoring = "the engine reads no exclusions or translations since the YAML authoring family went; the fixture " +
			"bundle keeps them for the explorer's views"
		apart     = "the base fixture and the fixture bundle were written apart, and the base fixture's book differs here"
		codeBytes = "the fixture bundle's checker code digest was written by hand; the assembled one is the digest of " +
			"the base fixture's checkers/wrapcheck-plugin files, which its history reviews"
		secondOwner = "the base fixture has a second owner who reviews its checker code, since a release counts a review only " +
			"by an owner who is not the publisher; the fixture bundle names the publisher"
		noRender = "the engine renders nothing a release ships before export, so the manifest lists none; the fixture " +
			"bundle's was written by hand for the explorer"
	)
	out := map[string]string{
		"checker_code[0].reviewed_by[0]": secondOwner,
		"identity.owners[1]":             secondOwner,

		"rules[6].standing":  noJoin,
		"rules[6].marks[1]":  noJoin,
		"rules[12].standing": noJoin,
		"rules[12].marks":    noJoin,

		"health.numbers[5].value":         healthNum,
		"release.health.numbers[5].value": healthNum,

		"adapters_used":  noPlugin,
		"presets":        noPlugin,
		"release.assets": noPlugin,

		"rendering_manifest": noRender,

		// the base fixture's proposed rule leaves a place for a project to
		// fill, and the fixture bundle's holds none
		"bindings[12].options": apart,

		"rules[6].pairs[0].bad":  pairText,
		"rules[6].pairs[0].good": pairText,

		"conflicts[0].entity":   gateWords,
		"conflicts[0].fix":      gateWords,
		"conflicts[0].location": gateWords,
		"conflicts[0].message":  gateWords,

		// the base fixture's history goes on past the fixture bundle's: entry
		// 14 records its command, entry 15 undoes it, and entry 16 reviews
		// its checker code at the digest of its files
		"history[13].command": apart,
		"history[14]":         apart,
		"history[15]":         apart,
		// a base rulebook names no successor, and the identity format has no
		// field for one yet
		"identity.successor":    apart,
		"rules[1].owner":        apart,
		"rules[6].cons[0]":      apart,
		"rules[6].pros[0]":      apart,
		"rules[6].pros[1]":      apart,
		"exclusions":            noAuthoring,
		"rules[6].translations": noAuthoring,
		"terms[0].translations": noAuthoring,
		"terms[1].translations": noAuthoring,
		// a term the base fixture holds for the stale-word finding
		"terms[2]": apart,

		"checker_code[0].digest":         codeBytes,
		"release.checker_code[0].digest": codeBytes,
	}
	for i := range 19 {
		// the off binding at 12 is no proved entry: it asks nothing of code
		if i != 12 {
			out[fmt.Sprintf("bindings[%d].proof", i)] = noJoin
		}
	}
	// the cells of the grid file that were read back: the ones with no run
	// level in the fixture bundle
	for _, i := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 14, 15, 16} {
		out[fmt.Sprintf("proof_grid[%d].run_level", i)] = cellLevel
	}
	return out
}

// gapFields are the fields b names as gaps.
func gapFields(b model.Bundle) []string {
	var out []string
	for _, g := range b.Gaps {
		out = append(out, g.Field)
	}
	return out
}

// fieldOf is a path differ writes as the field it is of, its list indexes
// dropped: rules[8].trial_shipped is rules.trial_shipped, as a gap names it.
func fieldOf(at string) string {
	var b strings.Builder
	for at != "" {
		i := strings.IndexByte(at, '[')
		if i < 0 {
			b.WriteString(at)
			break
		}
		b.WriteString(at[:i])
		end := strings.IndexByte(at[i:], ']')
		if end < 0 {
			b.WriteString(at[i:])
			break
		}
		at = at[i+end+1:]
	}
	return b.String()
}

// TestTheAssembledBundleIsTheFixtureBundle: the base fixture rulebook,
// assembled, is the contract's fixture bundle in every field whose input is
// built, but the known differences. The three fields derived from the last
// release are not compared: the fixture bundle's changelog tells three
// releases and its map was written by hand, while the assembled ones are of
// a first release, held by the golden of TestTheBundleWrittenFromTheBaseFixtureIsTheGolden.
func TestTheAssembledBundleIsTheFixtureBundle(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "repo", true)
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	known := knownDifferences()
	var got []string
	assembled, fixture := asJSON(t, doc), asJSON(t, fixtureBundleDoc(t))
	differ("", assembled, fixture, func(at string) bool {
		f := fieldOf(at)
		derived := []string{"release.bump", "changelog", "rule_map"}
		return slices.ContainsFunc(append(derived, gapFields(b)...), func(g string) bool {
			return f == g || strings.HasPrefix(f, g+".")
		})
	}, &got)
	for _, at := range got {
		if _, ok := known[at]; !ok {
			t.Errorf("%s: the assembled bundle differs from the fixture bundle: assembled %s, fixture %s",
				at, shown(valueAt(assembled, at)), shown(valueAt(fixture, at)))
		}
	}
	for at := range known {
		if !slices.Contains(got, at) {
			t.Errorf("%s: listed as a known difference, and no longer differs", at)
		}
	}
}

// TestTheBundlesRulesToBindingsAreTheFixtureBundles: the base fixture's rules
// with a binding, as the bundle lists them, are the contract fixture bundle's
// list byte for byte, and they are the rules health's rules-held counts.
func TestTheBundlesRulesToBindingsAreTheFixtureBundles(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "repo", true)
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	got := asJSON(t, doc)["coverage"].(map[string]any)["rules_to_bindings"]
	want := asJSON(t, fixtureBundleDoc(t))["coverage"].(map[string]any)["rules_to_bindings"]
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rules_to_bindings = %v, want the fixture bundle's %v", got, want)
	}
	var live []model.Rule
	for _, r := range b.Book.Rules {
		if model.LiveRule(r) {
			live = append(live, r)
		}
	}
	if n, listed := len(b.Coverage.BoundRules(live)), len(want.([]any)); n != listed {
		t.Errorf("the live rules with a binding are %d, the bundle lists %d", n, listed)
	}
}

// TestTheBundleDifferSeesADifference: control for the comparison above, a
// changed term definition and a dropped rule are each a difference at their
// path, and a gap's field is not compared.
func TestTheBundleDifferSeesADifference(t *testing.T) {
	t.Parallel()
	a := map[string]any{"terms": []any{map[string]any{"definition": "x"}}, "rules": []any{1.0, 2.0}, "health": 1.0}
	b := map[string]any{"terms": []any{map[string]any{"definition": "y"}}, "rules": []any{1.0}, "health": 2.0}
	var got []string
	differ("", a, b, func(at string) bool { return at == "health" }, &got)
	want := []string{"rules[1]", "terms[0].definition"}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("differences %v; want %v", got, want)
	}
	// The values a difference shows are read at its path, from each side.
	for _, c := range []struct {
		doc  any
		at   string
		want string
	}{{a, "terms[0].definition", `"x"`}, {b, "terms[0].definition", `"y"`}, {a, "rules[1]", "2"}, {b, "rules[1]", "(none)"}, {a, "terms[0].none", "null"}} {
		if s := shown(valueAt(c.doc, c.at)); s != c.want {
			t.Errorf("the value shown at %s is %s; want %s", c.at, s, c.want)
		}
	}
	// A path inside a list is of the field a gap names without the index.
	for at, want := range map[string]string{
		"rules[8].trial_shipped": "rules.trial_shipped", "presets[0]": "presets", "rules[1].pairs[0].good": "rules.pairs.good",
		"release.health": "release.health",
	} {
		if got := fieldOf(at); got != want {
			t.Errorf("fieldOf(%s) is %s; want %s", at, got, want)
		}
	}
}

// differ adds to out each path where a and b differ, a JSON value each, but
// the paths skip says not to compare.
func differ(at string, a, b any, skip func(string) bool, out *[]string) {
	if skip(at) {
		return
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, at)
			return
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		for _, k := range slices.Sorted(maps.Keys(keys)) {
			differ(strings.TrimPrefix(at+"."+k, "."), x[k], y[k], skip, out)
		}
	case []any:
		y, ok := b.([]any)
		if !ok {
			*out = append(*out, at)
			return
		}
		for i := range max(len(x), len(y)) {
			var xi, yi any = missing{}, missing{}
			if i < len(x) {
				xi = x[i]
			}
			if i < len(y) {
				yi = y[i]
			}
			differ(fmt.Sprintf("%s[%d]", at, i), xi, yi, skip, out)
		}
	default:
		if !reflect.DeepEqual(a, b) {
			*out = append(*out, at)
		}
	}
}

// missing is the side of a list that is shorter than the other.
type missing struct{}

// valueAt is the JSON value at a path differ writes, such as rules[3].pairs:
// missing where a list is shorter or a step is not there.
func valueAt(v any, at string) any {
	for at != "" {
		switch at[0] {
		case '.':
			at = at[1:]
		case '[':
			end := strings.IndexByte(at, ']')
			l, ok := v.([]any)
			if end < 0 || !ok {
				return missing{}
			}
			i, err := strconv.Atoi(at[1:end])
			if err != nil || i < 0 || i >= len(l) {
				return missing{}
			}
			v, at = l[i], at[end+1:]
		default:
			end := strings.IndexAny(at, ".[")
			if end < 0 {
				end = len(at)
			}
			m, ok := v.(map[string]any)
			if !ok {
				return missing{}
			}
			v, at = m[at[:end]], at[end:]
		}
	}
	return v
}

// shownLimit is how much of a value a difference shows.
const shownLimit = 300

// shown is v as compact JSON, cut at shownLimit bytes, for a difference's line.
func shown(v any) string {
	if _, ok := v.(missing); ok {
		return "(none)"
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	if len(data) > shownLimit {
		return string(data[:shownLimit]) + "..."
	}
	return string(data)
}
