package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentReleases is the releases a rulebook command reads its parent by,
// over the world's releases cache.
func parentReleases(w *porttest.World) coreapi.Releases {
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
}

// TestFetchParentPlansWithoutFetchingThenFetchesTheParentResolveReads: in a
// rulebook whose parent the releases cache does not hold, the plan names the
// pin and fetches nothing, and resolve ends not ready naming the fetch; the
// fetch places the release, after which resolve reads two layers and a second
// fetch, or the plan, finds it held. Risk: a plan that fetches, a fetch by a
// second path that resolve does not read, or a line to type that fetches
// nothing.
func TestFetchParentPlansWithoutFetchingThenFetchesTheParentResolveReads(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	plan, err := coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || plan.State != model.FetchMissing || !plan.Parent || plan.Rulebook != "fixture-parent" || plan.Version != "0.9.0" || plan.ContentHash != standInHash(t) {
		t.Fatalf("plan = %+v, %v; want the parent pin, missing", plan, err)
	}
	if !strings.HasSuffix(plan.Pin, "rulebook.yaml") {
		t.Errorf("the plan names %q as the pin, want the rulebook's rulebook.yaml", plan.Pin)
	}
	if cachedParent(t, w) {
		t.Fatal("the plan fetched the parent")
	}
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	_, err = coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if got := coreapi.NextOf(err, ""); got != coreapi.FetchParentLine {
		t.Errorf("resolve before the fetch: next %q (err %v), want %q", got, err, coreapi.FetchParentLine)
	}

	got, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || got.State != model.FetchPlaced || !cachedParent(t, w) {
		t.Fatalf("fetch = %+v, %v; want the parent placed in the cache", got, err)
	}
	r, err := coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if err != nil || strings.Join(r.Resolved.Layers, ",") != "fixture-parent,house" {
		t.Fatalf("resolve after the fetch: %v, %v; want the parent then the overlay", r.Resolved.Layers, err)
	}
	again, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || again.State != model.FetchHeld {
		t.Errorf("a second fetch = %+v, %v; want held", again, err)
	}
	plan, err = coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || plan.State != model.FetchHeld {
		t.Errorf("the plan once fetched = %+v, %v; want held", plan, err)
	}
}

// TestFetchParentRefusesAReleaseAtAnotherHashAndKeepsNothing: a parent
// whose release does not hold to the pin's content hash is refused, the hint
// naming the pin's field and the line to run once it is mended, and the cache
// keeps nothing; the plan, which reads the cache alone, finds it missing.
// Risk: a release kept at another hash than the pin's.
func TestFetchParentRefusesAReleaseAtAnotherHashAndKeepsNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t) + "\n")
	w, root := completedWith(t, tag)
	plan, err := coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || plan.State != model.FetchMissing {
		t.Errorf("plan = %+v, %v; want missing", plan, err)
	}
	_, err = coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	ref, ok := coreapi.AsRefusal(err)
	if !ok || ref.Word() != model.Refused || !strings.Contains(ref.Hint(), "extends.content_hash") || !strings.Contains(ref.Hint(), coreapi.FetchParentLine) {
		t.Fatalf("fetch of a release at another hash: %v; want a refusal naming the pin", err)
	}
	if cachedParent(t, w) {
		t.Error("a refused release was kept")
	}
}

// TestFetchParentOfARulebookWithNoParentHasNothingToFetch: a rulebook that
// extends none is FetchNone, with and without --apply. Risk: a fetch that
// ends not ready in a rulebook with nothing to fetch.
func TestFetchParentOfARulebookWithNoParentHasNothingToFetch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("book", map[string]string{
		"rulebook.yaml": bookIdentity, "structure.yaml": ruleStructure,
		"language/go/rules/errors.yaml": bookRules, "language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	w.Seed(releasesCache, nil)
	for name, op := range map[string]func(context.Context, *porttest.World, model.Root) (model.Fetch, error){
		"plan": func(ctx context.Context, w *porttest.World, r model.Root) (model.Fetch, error) {
			return coreapi.FetchParentPlan(ctx, w.Ports(), r, parentReleases(w), coreapi.FetchAsk{})
		},
		"apply": func(ctx context.Context, w *porttest.World, r model.Root) (model.Fetch, error) {
			return coreapi.FetchParent(ctx, w.Ports(), r, parentReleases(w), coreapi.FetchAsk{})
		},
	} {
		if got, err := op(ctx, w, root); err != nil || got.State != model.FetchNone || got.Rulebook != "" {
			t.Errorf("%s: %+v, %v; want nothing to fetch", name, got, err)
		}
	}
}

// TestValidatesNoticeOfAParentNotFetchedNamesTheFetch: validate, which reads
// the releases cache alone, notes a parent the cache does not hold with
// gragas fetch --apply as its fix; with no git, which no fetch mends, the
// notice names no fix. Risk: a notice that leaves the person to find the
// command that fetches, or one that names a fetch that cannot run.
func TestValidatesNoticeOfAParentNotFetchedNamesTheFetch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	noGit, groot := completed(t)
	noGit.RemoteMissing()
	for name, tc := range map[string]struct {
		w    *porttest.World
		root model.Root
		fix  bool
	}{"an empty cache": {w, root, true}, "no git": {noGit, groot, false}} {
		v, err := coreapi.ValidateReleased(ctx, tc.w.Ports(), tc.root, "", parentReleases(tc.w))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := parentNotices(v)
		if len(got) != 1 || strings.HasSuffix(got[0], "(fix: "+coreapi.FetchParentLine+")") != tc.fix {
			t.Errorf("%s: notices = %q, want one naming the fix %v", name, got, tc.fix)
		}
	}
}

// TestFetchParentRefusesAPinWithNoContentHashPlanAndApplyAlike: a rulebook
// whose extends has no content_hash, with nothing in the releases cache, is
// refused by the plan as by --apply, in the same words, naming the pin's
// field and the line to run once it is mended, and nothing is fetched. The
// identity schema allows such a pin, so validate, which needs no release,
// gives the plain notice of a parent not fetched, naming no fetch, while
// resolve, which needs the parent, names the refusal, not gragas fetch
// --apply. Once the cache holds the release, validate refuses the empty hash,
// as main does. Risk: a plan, a notice or a not-ready line that names a
// fetch --apply refuses, or validate other than main for such a pin.
func TestFetchParentRefusesAPinWithNoContentHashPlanAndApplyAlike(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, _ := completed(t)
	noHash := strings.Replace(overlayIdentity("HASH"), "  content_hash: HASH\n", "", 1)
	root := w.Seed("book", map[string]string{
		"rulebook.yaml": noHash, "structure.yaml": ruleStructure,
		"language/go/rules/errors.yaml": bookRules, "language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	_, planErr := coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	_, applyErr := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	for name, err := range map[string]error{"plan": planErr, "apply": applyErr} {
		ref, ok := coreapi.AsRefusal(err)
		if !ok || ref.Word() != model.Refused || !strings.Contains(ref.Observed(), "hash-empty") ||
			!strings.Contains(ref.Hint(), "extends.content_hash") || !strings.Contains(ref.Hint(), coreapi.FetchParentLine) {
			t.Errorf("%s of a pin with no content hash: %v; want refused (hash-empty), naming the pin", name, err)
		}
	}
	if planErr != nil && applyErr != nil && planErr.Error() != applyErr.Error() {
		t.Errorf("the plan says %q, the apply %q; want the same words", planErr, applyErr)
	}
	if cachedParent(t, w) {
		t.Error("a pin with no content hash was fetched")
	}
	v, err := coreapi.ValidateReleased(ctx, w.Ports(), root, "", parentReleases(w))
	if err != nil {
		t.Fatal(err)
	}
	if n := parentNotices(v); len(parentRefusals(v)) != 0 || len(n) != 1 || !strings.Contains(n[0], plainNotice) ||
		strings.Contains(n[0], coreapi.FetchParentLine) {
		t.Errorf("validate: findings %+v, notices %q; want the plain notice, naming no fetch", v.Findings, n)
	}
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	_, err = coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if !coreapi.RefusedRelease(err) || !strings.Contains(err.Error(), "refused (hash-empty)") || coreapi.NextOf(err, "") == coreapi.FetchParentLine {
		t.Errorf("resolve: %v, next %q; want the refusal named, not %s", err, coreapi.NextOf(err, ""), coreapi.FetchParentLine)
	}
	// The cache holds the release, fetched for a pin with its hash: validate
	// gives main's finding, the empty hash refused, and no notice.
	if _, err := release.Fetch(ctx, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, release.Want{Source: parentSource, Version: "0.9.0", ContentHash: standInHash(t)}, nil); err != nil {
		t.Fatal(err)
	}
	v, err = coreapi.ValidateReleased(ctx, w.Ports(), root, "", parentReleases(w))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentRefusals(v); len(got) != 1 || !strings.Contains(got[0].Msg, "refused (hash-empty)") ||
		!strings.Contains(got[0].Fix, "extends.content_hash") || len(parentNotices(v)) != 0 {
		t.Errorf("validate with the release held: findings %+v, notices %q; want one finding naming the empty hash and the field", v.Findings, parentNotices(v))
	}
}

// parentList is the withdrawn list a parent's source holds at its tip.
const parentList = "format: 1\nwithdrawn:\n  - release: 0.8.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"

// TestFetchParentKeepsTheParentsWithdrawnListAndTheDayItWasReadLive: the
// parent's list is read at the tip of its source and kept in the rulebook's
// state file with the day, the rows the file holds stay, and a file that
// already says it keeps its bytes. A list not read live does not make the day
// the last fetch, a list that drops a kept withdrawal is refused with the
// file left, an ask with no state file writes none, and a newer file is left.
// Risk: a day stamped by a fetch that read no list, so a withdrawal is hidden
// for the age of the setting; or a file rewritten by every fetch.
func TestFetchParentKeepsTheParentsWithdrawnListAndTheDayItWasReadLive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t))
	day := func(d string) coreapi.FetchAsk {
		return coreapi.FetchAsk{State: stateFile, Today: func() string { return d }, WithdrawnDays: 7}
	}
	fetch := func(w *porttest.World, root model.Root, ask coreapi.FetchAsk) (model.Fetch, error) {
		return coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), ask)
	}
	rows := "format: 1\ntools:\n  - name: golangci-lint\n    version: 2.1.6\n    tested: true\n"

	w, root := completedHolding(t, tag, map[string]string{stateFile: jsonLine(rows)})
	w.CommitTip(parentSource, "withdrawn.yaml", parentList)
	got, err := fetch(w, root, day("2026-12-09"))
	now, _ := w.File(root, stateFile)
	if err != nil || got.State != model.FetchPlaced || got.Withdrawn == nil || got.Withdrawn.Commit == "" || got.Withdrawn.Cached {
		t.Fatalf("placed: %+v, %v; want the list read live", got, err)
	}
	for _, want := range []string{"2026-12-09", "0.8.0", "golangci-lint"} {
		if !strings.Contains(now, want) {
			t.Errorf("file %q lacks %q; want the day and the list kept, the rows left", now, want)
		}
	}
	got, err = fetch(w, root, day("2026-12-09"))
	if again, _ := w.File(root, stateFile); err != nil || got.State != model.FetchHeld || again != now {
		t.Errorf("a second run the same day: %+v, %v, file %q; want it held and %q kept", got, err, again, now)
	}

	w.Unreachable(parentSource)
	got, err = fetch(w, root, day("2026-12-12"))
	if later, _ := w.File(root, stateFile); err != nil || got.Withdrawn == nil || !got.Withdrawn.Cached || later != now {
		t.Errorf("the source out of reach: %+v, %v, file %q; want a cached read and %q kept", got, err, later, now)
	}

	w, root = completedHolding(t, tag, nil)
	w.CommitTip(parentSource, "withdrawn.yaml", parentList)
	if _, err := fetch(w, root, day("2026-12-09")); err != nil {
		t.Fatal(err)
	}
	kept, _ := w.File(root, stateFile)
	w.CommitTip(parentSource, "withdrawn.yaml", "format: 1\nwithdrawn: []\n")
	_, err = fetch(w, root, day("2026-12-10"))
	if r, ok := coreapi.AsRefusal(err); !ok || r.Word() != model.Refused || !strings.Contains(r.Observed(), "no longer withdraws 0.8.0") {
		t.Errorf("a list that drops a withdrawal: %v; want refused", err)
	}
	if now, _ := w.File(root, stateFile); now != kept {
		t.Errorf("a refused list wrote %q over %q", now, kept)
	}

	w, root = completedWith(t, tag)
	w.CommitTip(parentSource, "withdrawn.yaml", parentList)
	if got, err := fetch(w, root, coreapi.FetchAsk{Today: day("2026-12-09").Today}); err != nil || got.State != model.FetchPlaced || got.Withdrawn != nil {
		t.Errorf("no state file: %+v, %v; want the parent placed and no list read", got, err)
	}
	if now, ok := w.File(root, stateFile); ok {
		t.Errorf("no state file: wrote %q", now)
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: jsonLine("format: 99\n")})
	w.CommitTip(parentSource, "withdrawn.yaml", parentList)
	if _, err := fetch(w, root, day("2026-12-09")); err == nil {
		t.Error("a newer file: no error; want it not ready")
	}
	if now, _ := w.File(root, stateFile); now != jsonLine("format: 99\n") {
		t.Errorf("a newer file was written over: %q", now)
	}
}

// TestAParentsListAndAProjectsListShareOneStateFileWithoutSpeakingForEachOther:
// in a folder that is a rulebook and a project the one state file holds a list
// for each source. A parent fetch keeps the project's list as it was and adds
// its own; the project's list is not the parent's, so a parent not yet read
// reads live whatever day the project's list says. A format 1 file, with one
// list and one day for nobody, reads as none and is written again as format 2.
// Risk: the project's recent list standing in for the parent's, so a withdrawal
// of the parent is hidden for the age of the setting.
func TestAParentsListAndAProjectsListShareOneStateFileWithoutSpeakingForEachOther(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t))
	ask := coreapi.FetchAsk{State: stateFile, Today: func() string { return "2026-12-09" }, WithdrawnDays: 7}
	other := jsonLine("format: 2\nwithdrawn:\n  - source: elsewhere\n    read: \"2026-12-08\"\n    releases:\n      - 1.0.1\n")

	w, root := completedHolding(t, tag, map[string]string{stateFile: other})
	w.CommitTip(parentSource, "withdrawn.yaml", parentList)
	if got, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), ask); err != nil || got.Withdrawn == nil || got.Withdrawn.Cached || got.Withdrawn.Commit == "" {
		t.Fatalf("a project's list read yesterday: %+v, %v; want the parent's list read live", got, err)
	}
	now, _ := w.File(root, stateFile)
	held, err := project.ParseState(stateFile, []byte(now))
	if err != nil || !slices.Equal(held.Releases(parentSource), []string{"0.8.0"}) || !slices.Equal(held.Releases("elsewhere"), []string{"1.0.1"}) ||
		held.For("elsewhere").LastFetch != "2026-12-08" || held.For(parentSource).LastFetch != "2026-12-09" {
		t.Errorf("the state file = %q (%v); want each source's list and its own day", now, err)
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: jsonLine("format: 1\nwithdrawn:\n  - {source: old, read: \"2026-12-08\"}\n")})
	w.CommitTip(parentSource, "withdrawn.yaml", parentList)
	if _, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), ask); err != nil {
		t.Fatal(err)
	}
	now, _ = w.File(root, stateFile)
	if !strings.Contains(now, `"format":2`) || strings.Contains(now, `"old"`) || !strings.Contains(now, parentSource) {
		t.Errorf("a format 1 file is %q; want it written again as format 2 with the parent's list", now)
	}
}

// TestTheFetchPlanOfAChangedCopySaysNoPartOfAListedName: the plan that finds
// the cached parent is not the release the pin holds names its source with a
// listed name hidden before it is cut, and shows no word of it under a list that
// cannot be read.
// Risk: a listed name is shown in part.
func TestTheFetchPlanOfAChangedCopySaysNoPartOfAListedName(t *testing.T) {
	t.Parallel()
	source := strings.Repeat("x", 72) + " zorb quux"
	tag, _ := parentRelease(standIn(t))
	hide := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	unread := func(string) string { return "(not shown: the names list cannot be read)" }
	for _, c := range []struct {
		say   func(string) string
		holds string
	}{{hide, "<name>"}, {nil, "zorb..."}, {unread, "(not shown: the names list cannot be read)"}} {
		w, root := completed(t)
		w.SeedRelease(source, parentTag, tag)
		// fetched and held under the pin's hash, which then changes
		pinTo := func(hash string) {
			identity := strings.Replace(overlayIdentity(hash), "  version: 0.9.0\n", "  version: 0.9.0\n  source: "+source+"\n", 1)
			w.Seed("book", map[string]string{"rulebook.yaml": identity})
		}
		pinTo(standInHash(t))
		if _, err := coreapi.FetchParent(t.Context(), w.Ports(), root, parentReleases(w), coreapi.FetchAsk{}); err != nil {
			t.Fatal(err)
		}
		pinTo(porttest.TreeSum(map[string]string{"other": "tree"}))
		rs := parentReleases(w)
		rs.Say = c.say
		plan, err := coreapi.FetchParentPlan(t.Context(), w.Ports(), root, rs, coreapi.FetchAsk{})
		if err != nil || plan.State != model.FetchChanged || !strings.Contains(plan.Why, c.holds) || c.say != nil && strings.Contains(plan.Why, "zorb") {
			t.Errorf("want %q in %+v, %v", c.holds, plan, err)
		}
	}
}
