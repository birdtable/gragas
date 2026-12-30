package coreapi_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentCheck is the check the parent of these tests releases, carriedFile its
// one file, and fromParent what the row of an overlay that takes it says more.
const (
	parentCheck = "no-panics"
	carriedFile = "the parent's build\n"
	fromParent  = `,"from":"fixture-parent","tests":"run.test"`
)

// fixtureImportPin is the content hash the base fixture pins its import at.
const fixtureImportPin = "t2:b77b6a5859c584ff1f1acf5fc4f59e3d19d9a213e8bcf5a944a130fb0b3fa6c2"

// carriedRow is the row of the check parentCheck by publisher, with more behind its
// licence.
func carriedRow(publisher, more string) string {
	return `{"name":"` + parentCheck + `","tool":"golangci-lint","publisher":"` + publisher + `","licence":"MIT"` + more + "}\n"
}

// carriedDigest is the digest the parent's release lists for the check.
func carriedDigest(t *testing.T) string {
	t.Helper()
	at := "checkers/" + parentCheck + "/run.wasm"
	entries := []release.Entry{{Path: at, Digest: strings.TrimPrefix(digest.Prefixed([]byte(carriedFile)), digest.Prefix)}}
	d, err := release.FolderDigest(parentCheck, entries)
	if err != nil || d == "" {
		t.Fatalf("the digest of %s is %q: %v", at, d, err)
	}
	return d
}

// carryingWorld is ownerWorld of the base fixture over a parent whose release
// holds the check parentCheck, by parent-org, and whose own table takes it from
// there by row, tested here and published by one its governance names; its
// files, as --checkers hands them, are built.
func carryingWorld(t *testing.T, row, built string) (*porttest.World, coreapi.ReleaseAsk) {
	t.Helper()
	files, _ := parentRelease(bookText(t, fixtureParentBook(t)))
	files[release.CheckerTable] = carriedRow("parent-org", `,"digest":"`+carriedDigest(t)+`"`)
	files["checkers/"+parentCheck+"/run.wasm"] = carriedFile
	const owners = `"owners": [`
	id := filesBelow(t, fixtureBase)[format.RulebookFile]
	if !strings.Contains(id, owners) {
		t.Fatal("the base fixture names no owners")
	}
	id = strings.Replace(id, owners, owners+`{"owner_id": "parent-org", "checker_publishers": true}, `, 1)
	// a check taken from the parent is looked for with the imports read as well
	other := fixtureParentBook(t)
	other.Identity.Name, other.Identity.Version = "fixture-other", "0.3.0"
	imported, hash := parentRelease(bookText(t, other))
	if !strings.Contains(id, fixtureImportPin) {
		t.Fatal("the base fixture pins its import at another hash")
	}
	w, ask := ownerWorldOf(t, "package wrap\n", pinnedTo(t, map[string]string{
		release.CheckerTable:                    `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}` + "\n" + row,
		"checkers/go-analyzers/wrap_test.go":    "package wrap\n",
		"checkers/house-eslint/no-x.test.js":    "test\n",
		"checkers/" + parentCheck + "/run.test": "test\n",
		format.RulebookFile:                     strings.Replace(id, fixtureImportPin, hash, 1),
	}, porttest.TreeSum(files)))
	w.SeedRelease(fixtureParent, parentTag, files)
	w.SeedRelease("https://example.org/fixture-other.git", "v0.3.0", imported)
	w.Seed(builtCheckers+"/"+parentCheck, map[string]string{"run.wasm": built})
	w.Seed(builtCheckers, map[string]string{"wrapcheck-plugin/run.wasm": "built\n", parentCheck + "/run.wasm": built,
		"house-eslint/index.js": "export default {}\n", "house-eslint/rules/no-x.js": "export const x = 1\n"})
	return w, ask
}

// TestAnOverlaysReleaseHoldsItsChainAndTwoHealthSets (S23, S54) keeps what the
// release of an overlay says of its parent as a golden a person reads: each
// entry with the layer it is from, the two sets of health numbers, each a file
// of its own, and the parent's check, listed by reference under the parent's
// publisher and digest. The golden is written by -update, never by hand.
func TestAnOverlaysReleaseHoldsItsChainAndTwoHealthSets(t *testing.T) {
	t.Parallel()
	w, ask := carryingWorld(t, carriedRow("parent-org", fromParent), carriedFile)
	plan := plannedOf(t, w, ask)
	var out strings.Builder
	fmt.Fprintf(&out, "release %s over its parent\nlayers %s\n", plan.Version, strings.Join(plan.Bundle.Resolved.Layers, ", "))
	for _, e := range plan.Bundle.Resolved.Entries {
		fmt.Fprintf(&out, "entry %s %s: %s, %s by %s", e.Binding.Tool, e.Binding.Key, e.Rule, e.How, e.Layer)
		if e.Decision != "" {
			fmt.Fprintf(&out, ", %s", e.Decision)
		}
		out.WriteString("\n")
	}
	for _, c := range plan.Changelog.Code {
		fmt.Fprintf(&out, "check %s by %s, by reference %t, %s\n", c.Name, c.Publisher, c.ByReference, c.Digest)
	}
	fmt.Fprintf(&out, "%s\n%s", release.CheckerTable, plannedFile(t, plan, release.CheckerTable))
	for _, at := range []string{coreapi.FolderHealth, coreapi.FolderHealthResolved} {
		fmt.Fprintf(&out, "%s\n%s", at, plannedFile(t, plan, at))
	}
	configtest.Golden(t, "release-over-parent.golden", []byte(out.String()))

	at := slices.IndexFunc(plan.Changelog.Code, func(c model.ListedChecker) bool { return c.Name == parentCheck })
	want := model.ListedChecker{Name: parentCheck, Publisher: "parent-org", Tool: "golangci-lint", Licence: "MIT",
		Digest: carriedDigest(t), TestsPresent: true, ByReference: true}
	if at < 0 || plan.Changelog.Code[at] != want {
		t.Errorf("the release lists %+v; want the parent's check as %+v", plan.Changelog.Code, want)
	}
	if got := plannedFile(t, plan, "checkers/"+parentCheck+"/run.wasm"); got != carriedFile {
		t.Errorf("the release holds the parent's check as %q, want its bytes %q", got, carriedFile)
	}
}

// plannedFile is the file of plan at the path at.
func plannedFile(t *testing.T, plan coreapi.ReleasePlan, at string) string {
	t.Helper()
	i := slices.IndexFunc(plan.Files, func(f model.File) bool { return f.Path == at })
	if i < 0 {
		t.Fatalf("the release holds no %s", at)
	}
	return string(plan.Files[i].Data)
}

// TestACheckTheParentDidNotReleaseSoIsRefused (S23): an overlay's release holds
// a check of its parent only as the parent released it. Risk: files of the
// overlay's own are released under the parent's name.
func TestACheckTheParentDidNotReleaseSoIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ row, built, says string }{
		"one byte changed":  {carriedRow("parent-org", fromParent), "The parent's build\n", "are not the ones fixture-parent released"},
		"another publisher": {carriedRow("alex", fromParent), carriedFile, "whose release lists no such check"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := carryingWorld(t, c.row, c.built)
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if _, refused, _ := coreapi.RefusalOf(err); !refused || !strings.Contains(err.Error(), c.says) || got.Fingerprint != "" {
				t.Errorf("PlanRelease: %v, fingerprint %q; want a refusal that says %q", err, got.Fingerprint, c.says)
			}
		})
	}
}

// TestAReleaseOverAParentThatIsNotReadIsNotReady (S54): nothing is planned over
// a parent this machine cannot read whole. Risk: a release says its chain is the
// overlay alone, and holds a check of the parent that nobody compared.
func TestAReleaseOverAParentThatIsNotReadIsNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		world func(t *testing.T) (*porttest.World, coreapi.ReleaseAsk)
		says  string
		next  string
	}{
		"never fetched, and a run that fetches nothing": {func(t *testing.T) (*porttest.World, coreapi.ReleaseAsk) {
			t.Helper()
			w, ask := carryingWorld(t, carriedRow("parent-org", fromParent), carriedFile)
			ask.Releases.Cache, ask.Releases.Fetch, ask.Releases.Again = releasesCache, false, "gragas release --apply"
			return w, ask
		}, "the parent fixture-parent 0.9.0 is not in the releases cache", coreapi.FetchParentLine},
		"a parent that has a parent": {func(t *testing.T) (*porttest.World, coreapi.ReleaseAsk) {
			t.Helper()
			return overBook(t, grandparent(t))
		}, "a chain past two layers is not resolved yet", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := c.world(t)
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), c.says) || got.Fingerprint != "" {
				t.Fatalf("PlanRelease: %v, fingerprint %q; want not ready, saying %q", err, got.Fingerprint, c.says)
			}
			if next := coreapi.NextOf(err, ""); next != c.next {
				t.Errorf("the next line is %q, want %q", next, c.next)
			}
		})
	}
}

// TestAReleaseOverAParentOfOtherFilesIsRefused (S54): a parent whose files are not
// the ones the pin's content hash holds refuses the release, with what to mend, as
// the same pin does where a rule map leads to it. Risk: its owner is told to fetch
// it again, which mends nothing.
func TestAReleaseOverAParentOfOtherFilesIsRefused(t *testing.T) {
	t.Parallel()
	w, ask := carryingWorld(t, carriedRow("parent-org", fromParent), carriedFile)
	files, _ := parentRelease(standIn(t))
	w.SeedRelease(fixtureParent, parentTag, files)
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	why, refused, _ := coreapi.RefusalOf(err)
	if !refused || got.Fingerprint != "" {
		t.Fatalf("PlanRelease: %v, fingerprint %q; want a refusal", err, got.Fingerprint)
	}
	const mend = "hold rulebook.json: extends.content_hash to the content hash the parent's maintainer gives for fixture-parent 0.9.0"
	if !strings.Contains(why.Observed(), "fixture-parent 0.9.0") || !slices.Equal(why.Steps(), []string{mend}) {
		t.Errorf("refused as %q, with the way out %q; want the parent named, and %q", why.Observed(), why.Steps(), mend)
	}
}

// overBook is ownerWorld of the base fixture over a parent whose release holds
// the book written in book.
func overBook(t *testing.T, book string) (*porttest.World, coreapi.ReleaseAsk) {
	t.Helper()
	return overRelease(t, book, nil)
}

// overRelease is overBook with each file of more, by its path, in the parent's
// release too, one with no text left out.
func overRelease(t *testing.T, book string, more map[string]string) (*porttest.World, coreapi.ReleaseAsk) {
	t.Helper()
	files, _ := parentRelease(book)
	for at, body := range more {
		if body != "" {
			files[at] = body
		}
	}
	rows := map[string]string{release.CheckerTable: `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}` + "\n"}
	w, ask := ownerWorldOf(t, "package wrap\n", pinnedTo(t, rows, porttest.TreeSum(files)))
	w.SeedRelease(fixtureParent, parentTag, files)
	return w, ask
}

// TestAnOverlayThatConflictsWithItsParentIsRefused (S29): an entry the overlay
// and its parent set differently, with no tightening that says which holds,
// refuses the release, though neither layer has a conflict alone. Risk: a
// project gets a preset with an entry neither rule means.
func TestAnOverlayThatConflictsWithItsParentIsRefused(t *testing.T) {
	t.Parallel()
	w, ask := overBook(t, standIn(t))
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(got.Refused) != 1 || !strings.Contains(got.Refused[0].Why, "wrapcheck is set differently by std.errors.1 at source and go.errors.1 at config") {
		t.Errorf("refused %+v; want the one entry the two layers set differently", got.Refused)
	}
	if got.Files != nil || got.Fingerprint != "" {
		t.Errorf("a refused release has %d files and the fingerprint %q", len(got.Files), got.Fingerprint)
	}
}

// lastRelease are the files of the release ask plans in w, by path, as the
// folder of the last release holds them.
func lastRelease(t *testing.T, w *porttest.World, ask coreapi.ReleaseAsk) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, f := range plannedOf(t, w, ask).Files {
		out[f.Path] = string(f.Data)
	}
	return out
}

// TestAMovedParentIsAStepOfTheRelease (S64): an overlay that differs from its last
// release only in the release of its parent it pins, which holds the same check,
// is released: a patch that names the move, in the plan and in the note. With the
// pin where it was there is nothing to release.
//
// Risk: the owner of an overlay whose parent withdrew a release can't release it
// over another. Planted: the overlay's own rules, presets and files alone compared.
func TestAMovedParentIsAStepOfTheRelease(t *testing.T) {
	t.Parallel()
	w, ask := carryingWorld(t, carriedRow("parent-org", fromParent), carriedFile)
	last := lastRelease(t, w, ask)
	id := last[format.RulebookFile]
	from, to := strings.Index(id, `"extends"`), strings.Index(id, `"imports"`)
	if from < 0 || to < from {
		t.Fatalf("control: the release pins no parent before its imports: %s", id)
	}
	_, rest, _ := strings.Cut(id[from:to], `"content_hash": "`)
	hash, _, _ := strings.Cut(rest, `"`)
	for name, c := range map[string]struct{ now, was, line string }{
		"the same pin":         {"", "", ""},
		"another version":      {`"0.9.0"`, `"0.8.0"`, "the parent fixture-parent 0.8.0 to 0.9.0"},
		"another source":       {fixtureParent, "https://example.com/elsewhere.git", "the parent fixture-parent 0.9.0 is from another source"},
		"another content hash": {hash, fixtureImportPin, "the parent fixture-parent 0.9.0 has another content hash"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if c.now != "" && strings.Count(id[from:to], c.now) != 1 {
				t.Fatalf("control: the pin %s does not hold %q once", id[from:to], c.now)
			}
			w, ask := carryingWorld(t, carriedRow("parent-org", fromParent), carriedFile)
			before := maps.Clone(last)
			before[format.RulebookFile] = id[:from] + strings.Replace(id[from:to], c.now, c.was, 1) + id[to:]
			w.Seed("/releases/last", before)
			ask.Previous = "/releases/last"
			if c.line == "" {
				if got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask); err != nil || !got.Nothing {
					t.Errorf("PlanRelease: nothing %v, version %q, told %q, %v; want nothing to release", got.Nothing, got.Version, got.Told, err)
				}
				return
			}
			got := plannedOf(t, w, ask)
			if got.Level != "patch" || got.Version == got.Previous || !slices.Contains(got.Told, c.line) || !strings.Contains(got.Changelog.Note, c.line) {
				t.Errorf("a %q bump from %s to %s, told %q, note %q; want a patch that says %q", got.Level, got.Previous, got.Version, got.Told, got.Changelog.Note, c.line)
			}
		})
	}
}

// TestAMovedParentThatConflictsIsRefused (S29, S64): the overlay as it was last
// released, over another release of its parent that sets one of its entries
// differently, is refused.
//
// Risk: its owner reads that there is nothing to release, and not that the two
// conflict. Planted: the pin not compared, so the plan ends before its refusals.
func TestAMovedParentThatConflictsIsRefused(t *testing.T) {
	t.Parallel()
	w, ask := overBook(t, bookText(t, fixtureParentBook(t)))
	last := lastRelease(t, w, ask)
	w, ask = overBook(t, standIn(t))
	w.Seed("/releases/last", last)
	ask.Previous = "/releases/last"
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if got.Nothing || len(got.Refused) != 1 || !strings.Contains(got.Refused[0].Why, "wrapcheck is set differently by std.errors.1") || got.Fingerprint != "" {
		t.Errorf("nothing %v, refused %+v, fingerprint %q; want the one entry the two layers set differently", got.Nothing, got.Refused, got.Fingerprint)
	}
}

// TestAChainThatDoesNotResolveIsRefused (S54): a rule id that both layers define
// has no one meaning in the chain. Risk: the release says a layer for an entry
// that two of them claim.
func TestAChainThatDoesNotResolveIsRefused(t *testing.T) {
	t.Parallel()
	book := fixtureParentBook(t)
	twice := book.Rules[1]
	twice.ID = "go.errors.1"
	book.Rules = append(slices.Clone(book.Rules), twice)
	w, ask := overBook(t, bookText(t, book))
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if !slices.ContainsFunc(got.Refused, func(r model.BundleRefusal) bool {
		return r.Subject == "the resolved chain" && strings.Contains(r.Why, "go.errors.1")
	}) || got.Files != nil || got.Fingerprint != "" {
		t.Errorf("refused %+v, %d files, fingerprint %q; want the chain refused over go.errors.1", got.Refused, len(got.Files), got.Fingerprint)
	}
}

// TestARulebookWithNoParentHasOneHealthSet: only an overlay's release holds the
// second set, so no reader takes one for the other.
func TestARulebookWithNoParentHasOneHealthSet(t *testing.T) {
	t.Parallel()
	id := filesBelow(t, fixtureBase)[format.RulebookFile]
	from, to := strings.Index(id, `  "extends": [`), strings.Index(id, `  "imports": [`)
	const rules, tightens = "language/go/rules/errors.jsonl", `,"tightens":"std.errors.1"`
	bound := filesBelow(t, fixtureBase)[rules]
	if from < 0 || to < from || !strings.Contains(bound, tightens) {
		t.Fatal("the base fixture is no longer the overlay whose parent this takes away")
	}
	w, ask := ownerWorldOf(t, "package wrap\n", map[string]string{
		format.RulebookFile:  strings.Replace(id[:from]+id[to:], `"kind": "overlay"`, `"kind": "base"`, 1),
		rules:                strings.Replace(bound, tightens, "", 1),
		release.CheckerTable: `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}` + "\n",
	})
	plan := plannedOf(t, w, ask)
	if slices.ContainsFunc(plan.Files, func(f model.File) bool { return f.Path == coreapi.FolderHealthResolved }) || len(plan.Bundle.Resolved.Layers) != 0 {
		t.Errorf("a rulebook with no parent is released with a second health set, over the layers %v", plan.Bundle.Resolved.Layers)
	}
}

// TestTheResolvedPassRateCountsTheParentsProofInForce (S54): the pass rate of the
// chain is over the overlay's own cells and those of the parent whose binding
// still ships, and has no value where the parent's release doesn't say that its
// grid is whole. The overlay's own cells are three that pass and one that fails.
func TestTheResolvedPassRateCountsTheParentsProofInForce(t *testing.T) {
	t.Parallel()
	book := fixtureParentBook(t)
	cell := func(id model.RuleID, result model.Truth) model.Cell {
		at := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == id })
		b := book.Rules[at].Bindings[0]
		return model.Cell{Binding: proof.BindingText(b.Ref(id)), ToolVersion: "2.0.0", Result: result, Rung: int(b.Rung), Level: model.RunFixture, Adapter: "1.0.0"}
	}
	fails, replaced := cell("std.errors.4", model.TruthFail), cell("std.errors.1", model.TruthFail)
	whole, stale := parentHealth(t, ""), parentHealth(t, model.HealthStaleProof)
	for name, c := range map[string]struct {
		cells  []model.Cell
		health string
		rate   float64
		reason string
	}{
		"a binding in force fails":           {[]model.Cell{fails}, whole, 0.6, ""},
		"only the one the overlay tightened": {[]model.Cell{replaced}, whole, 0.75, ""},
		"both":                               {[]model.Cell{fails, replaced}, whole, 0.6, ""},
		"a grid with a cell left out":        {[]model.Cell{fails}, stale, 0, model.HealthStaleProof},
		"a release that lists no health":     {[]model.Cell{fails}, "", 0, model.HealthStaleProof},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			grid, err := contract.EncodeGrid(model.ProofGrid{Cells: c.cells})
			if err != nil {
				t.Fatal(err)
			}
			w, ask := overRelease(t, bookText(t, book), map[string]string{coreapi.FolderProof: string(grid), coreapi.FolderHealth: c.health})
			plan := plannedOf(t, w, ask)
			for _, n := range plan.Bundle.HealthResolved {
				if n.Name != model.HealthProofPassRate {
					continue
				}
				if n.Reason != c.reason || (n.Value == nil) != (c.reason != "") || n.Value != nil && *n.Value != c.rate {
					t.Errorf("the chain's pass rate is %+v; want %v, or the reason %q", n, c.rate, c.reason)
				}
				return
			}
			t.Error("the resolved set has no pass rate")
		})
	}
}

// TestAParentsHealthThatIsNotReadIsNotReady: a health.json that is no set of a
// release's own numbers says nothing of the parent's proof, and nothing is
// planned over it.
func TestAParentsHealthThatIsNotReadIsNotReady(t *testing.T) {
	t.Parallel()
	grid, err := contract.EncodeGrid(model.ProofGrid{})
	if err != nil {
		t.Fatal(err)
	}
	w, ask := overRelease(t, bookText(t, fixtureParentBook(t)), map[string]string{coreapi.FolderProof: string(grid), coreapi.FolderHealth: "{}\n"})
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), coreapi.FolderHealth) || got.Fingerprint != "" {
		t.Errorf("PlanRelease: %v, fingerprint %q; want not ready, naming %s", err, got.Fingerprint, coreapi.FolderHealth)
	}
}

// parentHealth is a health.json whose pass rate is absent for reason, or 1.
func parentHealth(t *testing.T, reason string) string {
	t.Helper()
	var numbers []model.BundleNumber
	for _, name := range model.HealthNames() {
		one := 1.0
		n := model.BundleNumber{Name: name, Value: &one}
		if name == model.HealthProofPassRate && reason != "" {
			n = model.BundleNumber{Name: name, Reason: reason}
		}
		numbers = append(numbers, n)
	}
	out, err := contract.EncodeHealth(numbers)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
