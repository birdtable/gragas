package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// nextRelease assembles the base fixture as a release after previous, whose
// bytes are the last bundle, at version, with the files of change in place of
// the base fixture's.
func nextRelease(t *testing.T, previous []byte, version string, change map[string]string) (model.Bundle, error) {
	t.Helper()
	golden := fixtureBundleDoc(t)
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/proposals.schema.json", "v3/block.schema.json", "v3/translations.schema.json", "v3/checker.schema.json",
		"v3/rulemap.schema.json", "v1/document-grid.schema.json", "v1/document-bundle.schema.json")
	assets := map[string]string{"release/actions.json": actionsTable(t)}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[contract.SchemaDir+"/v1/"+name] = body
	}
	w.SeedAssets(assets)
	p := w.Ports()
	files := filesBelow(t, fixtureBase)
	files[proof.Path] = fixtureGrid(t, golden)
	maps.Copy(files, change)
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{})
	return coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
		Root:      root,
		Engine:    string(golden.Versions.Engine),
		Release:   model.BundleRelease{Version: version, Date: string(golden.Release.Date)},
		Released:  true,
		Contracts: p.Schema,
		Derive:    true,
		Previous:  previous,
		Toward:    fixtureToward(golden),
	})
}

// TestTheBumpAndChangelogAreDerivedFromTheLastBundle: the fixture, written as
// release 1.2.0 and read back as the last bundle, makes the same book a patch,
// 1.2.1, which is not refused. The same book at 1.2.0 or 1.3.0 is refused: its
// version is not the bump's. A last bundle that does not read ends the
// assembly. Control: the first release, with no last bundle, is a major bump.
func TestTheBumpAndChangelogAreDerivedFromTheLastBundle(t *testing.T) {
	t.Parallel()
	first, err := nextRelease(t, nil, "1.2.0", nil)
	if err != nil || !first.Derived || first.Bump != "major" || len(first.Changelog.Entries) == 0 {
		t.Fatalf("control: the first release is derived %v, bump %q, %d entries, note %q, error %v; want a major bump and an added entry for each rule", first.Derived, first.Bump, len(first.Changelog.Entries), first.Changelog.Note, err)
	}
	for _, c := range []struct {
		name, version string
	}{{"the same version", "1.2.0"}, {"a minor no change makes", "1.3.0"}} {
		prev := docBytes(t, first)
		b, err := nextRelease(t, prev, c.version, nil)
		if err != nil || !b.Derived {
			t.Fatalf("%s: assembled %v, derived %v; want it assembled and derived", c.name, err, b.Derived)
		}
		if !hasRefusal(b, "release "+c.version, "which is") {
			t.Errorf("%s: refusals %v; want release %s refused as no bump of the last", c.name, b.Refusals, c.version)
		}
	}
	patch, err := nextRelease(t, docBytes(t, first), "1.2.1", nil)
	if err != nil || len(patch.Refusals) != 0 {
		t.Errorf("control: the patch an unchanged book makes: refusals %v, error %v; want none", patch.Refusals, err)
	}
	if _, err := nextRelease(t, []byte(`{"contract":"nope"}`), "1.2.1", nil); err == nil || !strings.Contains(err.Error(), "read the last release's bundle") {
		t.Errorf("an unreadable last bundle: %v; want it refused naming the last release's bundle", err)
	}
}

func hasRefusal(b model.Bundle, subject, why string) bool {
	for _, r := range b.Refusals {
		if r.Subject == subject && strings.Contains(r.Why, why) {
			return true
		}
	}
	return false
}

// TestTheWriterJudgesCheckerCodeItself: a bundle handed in with no refusal
// and a checker record that claims a review the history does not hold is
// refused by the writer, naming the artifact; the same bundle with its record
// as assembled is written. Planted failure: a writer that takes the bundle's
// own refusals as the whole of them.
func TestTheWriterJudgesCheckerCodeItself(t *testing.T) {
	t.Parallel()
	b, p := fixtureAssembled(t, "repo", true)
	if len(b.Refusals) != 0 {
		t.Fatalf("control: the fixture's refusals are %v; want none", b.Refusals)
	}
	if _, err := coreapi.EncodeBundle(p, b, p.Schema); err != nil {
		t.Fatalf("control: the fixture as assembled is not written: %v", err)
	}
	forged := b
	forged.Code = append([]model.CheckerRecord(nil), b.Code...)
	forged.Code[0].ReviewedBy = []string{"alex", "box"}
	out, err := coreapi.EncodeBundle(p, forged, p.Schema)
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok || out != nil || !strings.Contains(r.Why, "checker code wrapcheck-plugin: its record says tests or reviewers") {
		t.Errorf("EncodeBundle of a forged review: %d bytes, %v; want it refused naming wrapcheck-plugin", len(out), err)
	}
}

// TestTheAssembledBundleStatesTheDecisionTheEngineListsAsMissing: the bundle
// written from the base fixture, with its bump, changelog and rule maps, gives
// a reader the same missing-decision set as the engine's listing.
func TestTheAssembledBundleStatesTheDecisionTheEngineListsAsMissing(t *testing.T) {
	t.Parallel()
	b, p := fixtureAssembled(t, "repo", true)
	data, err := coreapi.EncodeBundle(p, b, p.Schema)
	if err != nil {
		t.Fatalf("the base fixture's bundle is not written: %v", err)
	}
	doc, err := contract.ReadBundle(data, contract.Schemas{Check: p.Schema, Files: p.Assets})
	if err != nil {
		t.Fatalf("the written bundle does not read back: %v", err)
	}
	engine, bundle := engineMissingDecision(t), bundleMissingDecision(doc)
	if len(engine) == 0 || !equalStrings(engine, bundle) {
		t.Errorf("missing decision: the engine lists %v, the written bundle gives %v; want the same, and not none", engine, bundle)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTheBundleWrittenFromTheBaseFixtureIsTheGolden: the base fixture, written
// as a first release, is the committed golden byte for byte, and the golden
// reads back under the contract's schema. The golden is the engine's own
// bundle of the fixture, bump, changelog and rule map included.
func TestTheBundleWrittenFromTheBaseFixtureIsTheGolden(t *testing.T) {
	t.Parallel()
	b, p := fixtureAssembled(t, "repo", true)
	data, err := coreapi.EncodeBundle(p, b, p.Schema)
	if err != nil {
		t.Fatalf("the base fixture's bundle is not written: %v", err)
	}
	if _, err := contract.ReadBundle(data, contract.Schemas{Check: p.Schema, Files: p.Assets}); err != nil {
		t.Fatalf("the written bundle fails its contract: %v", err)
	}
	configtest.Golden(t, "bundle-fixture-base.golden", data)
}
