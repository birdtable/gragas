package coreapi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fixtureAssembled is the bundle of the base fixture rulebook seeded at dir,
// with the versions and the release of the contract's fixture bundle. The
// world's clock is never fixed, so a read of it fails the test: the release's
// date is the one the ask gives.
func fixtureAssembled(t *testing.T, dir string, released bool) (model.Bundle, port.Ports) {
	t.Helper()
	golden := fixtureBundleDoc(t)
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/proposals.schema.json", "v3/block.schema.json", "v3/translations.schema.json")
	p := w.Ports()
	root := w.Seed(dir, filesBelow(t, fixtureBase))
	b, err := coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
		Root:     root,
		Engine:   string(golden.Versions.Engine),
		Release:  model.BundleRelease{Version: string(golden.Release.Version), Date: string(golden.Release.Date)},
		Released: released,
	})
	if err != nil {
		t.Fatalf("AssembleBundle of the base fixture at %s: %v", dir, err)
	}
	return b, p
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

// TestDigestsTxtIsTheSameFromTwoFolders: the base fixture's checker code,
// assembled from two folders, is one digests.txt, byte for byte, with the
// artifact at the digest of its files and under its publisher, and names
// neither folder.
func TestDigestsTxtIsTheSameFromTwoFolders(t *testing.T) {
	t.Parallel()
	one, _ := fixtureAssembled(t, "one/repo", true)
	two, _ := fixtureAssembled(t, "two/deeper/repo", true)
	a, err := release.Digests(nil, one.Code)
	if err != nil {
		t.Fatal(err)
	}
	b, err := release.Digests(nil, two.Code)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Errorf("digests.txt from one/repo is\n%s\nfrom two/deeper/repo\n%s\nwant the same bytes", a, b)
	}
	if len(one.Code) != 1 || !bytes.Contains(a, []byte("checker "+one.Code[0].Digest+" wrapcheck-plugin alex\n")) || !release.IsDigest(one.Code[0].Digest) {
		t.Errorf("control: the fixture's checker code is %+v in\n%s\nwant wrapcheck-plugin by alex at the digest of its files", one.Code, a)
	}
	for _, dir := range []string{"one/repo", "two/deeper/repo", "deeper"} {
		if bytes.Contains(a, []byte(dir)) || bytes.Contains(b, []byte(dir)) {
			t.Errorf("digests.txt names the folder %q it was built from", dir)
		}
	}
}

// TestUnreviewedCheckerCodeIsRefusedByTheWriter: the base fixture requires a
// second reviewer of checker code and its history records no review, so the
// release is refused naming the artifact and the reason, and nothing else of
// its checker code, which has tests and a publisher the governance names.
// The refusal is the writer's, as a gap is, so the bundle still assembles, and
// the writer names it ahead of the gaps.
func TestUnreviewedCheckerCodeIsRefusedByTheWriter(t *testing.T) {
	t.Parallel()
	b, p := fixtureAssembled(t, "repo", true)
	if len(b.Refusals) != 1 || b.Refusals[0].Subject != "checker code wrapcheck-plugin" || !strings.Contains(b.Refusals[0].Why, "requires a second reviewer") {
		t.Fatalf("the fixture's refusals are %v; want the one of wrapcheck-plugin, unreviewed", b.Refusals)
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
	gaps := release.Gaps()
	if len(gaps) == 0 || !reflect.DeepEqual(b.Gaps, gaps) {
		t.Fatalf("the bundle's gaps are %v; want release.Gaps(), %d of them", b.Gaps, len(gaps))
	}
	var fields []string
	for _, g := range gaps {
		fields = append(fields, g.Field)
	}
	if want := contract.BundleUnwritten(); !slices.Equal(fields, want) {
		t.Fatalf("release.Gaps() are the fields %q; want the writer's own list, %q", fields, want)
	}
	b.Refusals = nil // the fixture's unreviewed checker code, which the writer names first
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

// bundleFields are the fields of docs/spec.md 16.9 by the contract's names:
// versions is the contract's versions and release, and the content hash is
// no field (it is computed over digests.txt).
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
// too, so the list only shrinks.
func knownDifferences() map[string]string { return map[string]string{} }

// TestTheAssembledBundleIsTheFixtureBundle: the base fixture rulebook,
// assembled, is the contract's fixture bundle in every field whose input is
// built, but the known differences; a gap's field is not compared.
func TestTheAssembledBundleIsTheFixtureBundle(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "repo", true)
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	known := knownDifferences()
	var got []string
	differ("", asJSON(t, doc), asJSON(t, fixtureBundleDoc(t)), func(at string) bool {
		return slices.ContainsFunc(b.Gaps, func(g model.BundleGap) bool {
			return at == g.Field || strings.HasPrefix(at, g.Field+".") || strings.HasPrefix(at, g.Field+"[")
		})
	}, &got)
	for _, at := range got {
		if _, ok := known[at]; !ok {
			t.Errorf("%s: the assembled bundle differs from the fixture bundle", at)
		}
	}
	for at := range known {
		if !slices.Contains(got, at) {
			t.Errorf("%s: listed as a known difference, and no longer differs", at)
		}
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
