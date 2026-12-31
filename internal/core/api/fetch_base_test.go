package coreapi_test

import (
	"context"
	"errors"
	"github.com/birdtable/gragas/internal/core/project"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentReleases is the releases a rulebook command reads its base by, over
// the world's releases cache.
func parentReleases(w *porttest.World) coreapi.Releases {
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
}

// explainsBase fetches the base of the rulebook at root, which explain reads
// and does not fetch, and is what explain is asked with there.
func explainsBase(t *testing.T, w *porttest.World, root model.Root) coreapi.ExplainAsk {
	t.Helper()
	if _, err := coreapi.FetchBase(t.Context(), w.Ports(), root, parentReleases(w), coreapi.FetchAsk{}); err != nil {
		t.Fatal(err)
	}
	return coreapi.ExplainAsk{Contracts: w.Ports().Schema, Releases: parentReleases(w)}
}

// TestFetchBasePlansWithoutFetchingThenFetches: in a rulebook whose base the
// releases cache does not hold, the plan names the pin and fetches nothing; the
// fetch places the release; and a second fetch, or the plan, finds it held.
// Risk: a plan that fetches, or a rulebook on a base that cannot fill its cache.
func TestFetchBasePlansWithoutFetchingThenFetches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	plan, err := coreapi.FetchBasePlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || plan.State != model.FetchMissing || !plan.Base || plan.Rulebook != "fixture-parent" || plan.Version != "0.9.0" || plan.ContentHash != standInHash(t) {
		t.Fatalf("plan = %+v, %v; want the base's pin, missing", plan, err)
	}
	if !strings.HasSuffix(plan.Pin, format.RulebookFile) {
		t.Errorf("the plan names %q as the pin, want the rulebook's %s", plan.Pin, format.RulebookFile)
	}
	if cachedParent(t, w) {
		t.Fatal("the plan fetched the base")
	}
	got, err := coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || got.State != model.FetchPlaced || !cachedParent(t, w) {
		t.Fatalf("fetch = %+v, %v; want the base placed in the cache", got, err)
	}
	again, err := coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || again.State != model.FetchHeld {
		t.Errorf("a second fetch = %+v, %v; want held", again, err)
	}
	plan, err = coreapi.FetchBasePlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || plan.State != model.FetchHeld {
		t.Errorf("the plan once fetched = %+v, %v; want held", plan, err)
	}
}

// TestFetchBaseRefusesAReleaseAtAnotherHashAndKeepsNothing: a base whose
// release does not hold to the pin's fingerprint is refused, the hint naming the
// pin's field and the line to run once it is mended, and the cache keeps
// nothing. Risk: a release kept at another hash than the pin's.
func TestFetchBaseRefusesAReleaseAtAnotherHashAndKeepsNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t) + "\n")
	w, root := completedWith(t, tag)
	_, err := coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	ref, ok := coreapi.AsRefusal(err)
	if !ok || ref.Word() != model.Refused || !strings.Contains(ref.Hint(), "base.fingerprint") || !strings.Contains(ref.Hint(), coreapi.FetchBaseLine) {
		t.Fatalf("fetch of a release at another hash: %v; want a refusal naming the pin", err)
	}
	if cachedParent(t, w) {
		t.Error("a refused release was kept")
	}
}

// TestFetchBaseOfARulebookWithNoBaseHasNothingToFetch: a rulebook built on none
// is FetchNone, with and without --apply. Risk: a fetch that ends not ready in
// a rulebook with nothing to fetch.
func TestFetchBaseOfARulebookWithNoBaseHasNothingToFetch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	w.ReadTables(coreapi.LoadQueries())
	book := statedBook()
	book.Structure = twoConcerns()
	root := w.Seed("book", porttest.BookFiles(book))
	w.Seed(releasesCache, nil)
	for name, op := range map[string]func() (model.Fetch, error){
		"plan": func() (model.Fetch, error) {
			return coreapi.FetchBasePlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
		},
		"apply": func() (model.Fetch, error) {
			return coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
		},
	} {
		if got, err := op(); err != nil || got.State != model.FetchNone || got.Rulebook != "" {
			t.Errorf("%s: %+v, %v; want nothing to fetch", name, got, err)
		}
	}
}

// TestFetchBaseWithNoFingerprintIsRefusedSayingTheOneTheReleaseHas: a pin with
// no fingerprint is refused by the plan, which fetches nothing, and by the
// fetch, which says the fingerprint the release's tag states so that a person
// can write it in. Risk: a release taken at whatever hash it has.
func TestFetchBaseWithNoFingerprintIsRefusedSayingTheOneTheReleaseHas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, _ := completed(t)
	files, _ := parentRelease(standIn(t))
	has := w.SeedAnnotatedRelease(parentSource, parentTag, parentSource, files)
	root := w.Seed("book", overlayFiles(""))
	_, err := coreapi.FetchBasePlan(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	ref, ok := coreapi.AsRefusal(err)
	if !ok || ref.Word() != model.Refused || !strings.Contains(ref.Observed(), "hash-empty") ||
		!strings.Contains(ref.Hint(), "base.fingerprint") || !strings.Contains(ref.Hint(), coreapi.FetchBaseLine) {
		t.Errorf("the plan of a pin with no fingerprint: %v; want refused (hash-empty), naming the pin", err)
	}
	if cachedParent(t, w) {
		t.Error("the plan of a pin with no fingerprint fetched it")
	}
	_, err = coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err == nil || !strings.Contains(err.Error(), "base.fingerprint is empty") || !strings.Contains(err.Error(), has) {
		t.Errorf("fetch with no fingerprint: %v; want it refused saying %s", err, has)
	}
}

// parentList is the withdrawn list a parent's source holds at its tip.
const parentList = "format: 1\nwithdrawn:\n  - release: 0.8.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"

// TestFetchBaseKeepsTheParentsWithdrawnListAndTheDayItWasReadLive: the
// parent's list is read at the tip of its source and kept in the rulebook's
// state file with the day, the rows the file holds stay, and a file that
// already says it keeps its bytes. A list not read live does not make the day
// the last fetch, a list that drops a kept withdrawal is refused with the
// file left, an ask with no state file writes none, and a newer file is left.
// Risk: a day stamped by a fetch that read no list, so a withdrawal is hidden
// for the age of the setting; or a file rewritten by every fetch.
func TestFetchBaseKeepsTheParentsWithdrawnListAndTheDayItWasReadLive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t))
	day := func(d string) coreapi.FetchAsk {
		return coreapi.FetchAsk{State: stateFile, Today: func() string { return d }, WithdrawnDays: 7}
	}
	fetch := func(w *porttest.World, root model.Root, ask coreapi.FetchAsk) (model.Fetch, error) {
		return coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), ask)
	}
	rows := "format: 2\ntools:\n  - name: golangci-lint\n    version: 2.1.6\n    tested: true\n"

	w, root := completedHolding(t, tag, map[string]string{stateFile: jsonLine(rows)})
	w.CommitTip(parentSource, "withdrawn.json", jsonLine(parentList))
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
	w.CommitTip(parentSource, "withdrawn.json", jsonLine(parentList))
	if _, err := fetch(w, root, day("2026-12-09")); err != nil {
		t.Fatal(err)
	}
	kept, _ := w.File(root, stateFile)
	w.CommitTip(parentSource, "withdrawn.json", jsonLine("format: 1\nwithdrawn: []\n"))
	_, err = fetch(w, root, day("2026-12-10"))
	if r, ok := coreapi.AsRefusal(err); !ok || r.Word() != model.Refused || !strings.Contains(r.Observed(), "no longer withdraws 0.8.0") {
		t.Errorf("a list that drops a withdrawal: %v; want refused", err)
	}
	if now, _ := w.File(root, stateFile); now != kept {
		t.Errorf("a refused list wrote %q over %q", now, kept)
	}

	w, root = completedWith(t, tag)
	w.CommitTip(parentSource, "withdrawn.json", jsonLine(parentList))
	if got, err := fetch(w, root, coreapi.FetchAsk{Today: day("2026-12-09").Today}); err != nil || got.State != model.FetchPlaced || got.Withdrawn != nil {
		t.Errorf("no state file: %+v, %v; want the parent placed and no list read", got, err)
	}
	if now, ok := w.File(root, stateFile); ok {
		t.Errorf("no state file: wrote %q", now)
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: jsonLine("format: 99\n")})
	w.CommitTip(parentSource, "withdrawn.json", jsonLine(parentList))
	if _, err := fetch(w, root, day("2026-12-09")); err == nil {
		t.Error("a newer file: no error; want it not ready")
	}
	if now, _ := w.File(root, stateFile); now != jsonLine("format: 99\n") {
		t.Errorf("a newer file was written over: %q", now)
	}
}

// TestABasesListAndAProjectsListShareOneStateFileWithoutSpeakingForEachOther:
// in a folder that is a rulebook and a project the one state file holds a list
// for each source. A parent fetch keeps the project's list as it was and adds
// its own; the project's list is not the parent's, so a parent not yet read
// reads live whatever day the project's list says. A format 1 file, with one
// list and one day for nobody, is refused and is written again as format 2.
// Risk: the project's recent list standing in for the parent's, so a withdrawal
// of the parent is hidden for the age of the setting.
func TestABasesListAndAProjectsListShareOneStateFileWithoutSpeakingForEachOther(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t))
	ask := coreapi.FetchAsk{State: stateFile, Today: func() string { return "2026-12-09" }, WithdrawnDays: 7}
	other := jsonLine("format: 2\nwithdrawn:\n  - source: elsewhere\n    read: \"2026-12-08\"\n    releases:\n      - 1.0.1\n")

	w, root := completedHolding(t, tag, map[string]string{stateFile: other})
	w.CommitTip(parentSource, "withdrawn.json", jsonLine(parentList))
	if got, err := coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), ask); err != nil || got.Withdrawn == nil || got.Withdrawn.Cached || got.Withdrawn.Commit == "" {
		t.Fatalf("a project's list read yesterday: %+v, %v; want the parent's list read live", got, err)
	}
	now, _ := w.File(root, stateFile)
	held, err := project.ParseState(stateFile, []byte(now))
	if err != nil || !slices.Equal(held.Releases(parentSource), []string{"0.8.0"}) || !slices.Equal(held.Releases("elsewhere"), []string{"1.0.1"}) ||
		held.For("elsewhere").LastFetch != "2026-12-08" || held.For(parentSource).LastFetch != "2026-12-09" {
		t.Errorf("the state file = %q (%v); want each source's list and its own day", now, err)
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: jsonLine("format: 1\nwithdrawn:\n  - {source: old, read: \"2026-12-08\"}\n")})
	w.CommitTip(parentSource, "withdrawn.json", jsonLine(parentList))
	if _, err := coreapi.FetchBase(ctx, w.Ports(), root, parentReleases(w), ask); err != nil {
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
			named := overlayFiles(hash, func(b *model.Book) { b.Identity.Base.Source = source })
			w.Seed("book", map[string]string{"rulebook.json": named["rulebook.json"]})
		}
		pinTo(standInHash(t))
		if _, err := coreapi.FetchBase(t.Context(), w.Ports(), root, parentReleases(w), coreapi.FetchAsk{}); err != nil {
			t.Fatal(err)
		}
		pinTo(porttest.TreeSum(map[string]string{"other": "tree"}))
		rs := parentReleases(w)
		rs.Say = c.say
		plan, err := coreapi.FetchBasePlan(t.Context(), w.Ports(), root, rs, coreapi.FetchAsk{})
		if err != nil || plan.State != model.FetchChanged || !strings.Contains(plan.Why, c.holds) || c.say != nil && strings.Contains(plan.Why, "zorb") {
			t.Errorf("want %q in %+v, %v", c.holds, plan, err)
		}
	}
}

// allSaid is every word a run says of err: its text, its reason, and what it
// saw and tells to type when it is a refusal.
func allSaid(err error) string {
	if err == nil {
		return ""
	}
	said := err.Error() + "\n" + coreapi.Reason(err)
	if ref, ok := coreapi.AsRefusal(err); ok {
		said += "\n" + ref.Observed() + "\n" + strings.Join(ref.Steps(), "\n")
	}
	return said
}

// TestARefusedBaseFetchHidesAListedName: a rulebook's fetch, planned or
// applied, says no name of the list in a refusal, and with a list that cannot
// be read it ends not ready before it fetches anything. Risk: the parent
// pin's word, or the withdrawn list's, reaches the screen.
func TestARefusedBaseFetchHidesAListedName(t *testing.T) {
	t.Parallel()
	const another, broken = "another hash", "a list that cannot be read"
	for where, seeded := range map[string]struct{ bundle, names string }{
		another:                 {standIn(t) + "\n", "fixture-parent\n"},
		"a machine with no git": {standIn(t), "fixture-parent\n"},
		"a withdrawn list":      {standIn(t), madeUpName + "\n"},
		broken:                  {standIn(t), "re:(\n"},
	} {
		tag, _ := parentRelease(seeded.bundle)
		w, root := completedWith(t, tag)
		w.SeedOutside("/names", seeded.names)
		w.CommitTip(parentSource, "withdrawn.json", jsonLine("format: 1\n"+madeUpName+": 1\n"))
		if where == "a machine with no git" {
			w.RemoteMissing()
		}
		ask := coreapi.FetchAsk{NamesFile: "/names", State: stateFile}
		got, err := coreapi.FetchBase(t.Context(), w.Ports(), root, parentReleases(w), ask)
		name := strings.TrimSpace(seeded.names)
		if err == nil || (where != broken && strings.Contains(allSaid(err), name)) {
			t.Errorf("%s: %+v, %q", where, got.Withdrawn, allSaid(err))
		}
		if where != broken {
			continue
		}
		_, planned := coreapi.FetchBasePlan(t.Context(), w.Ports(), root, parentReleases(w), ask)
		for _, e := range []error{err, planned} {
			if !errors.Is(e, coreapi.ErrNotReady) || cachedParent(t, w) {
				t.Errorf("%s: %v, want not ready and nothing fetched", where, e)
			}
		}
	}
}

// TestARefusedWithdrawnListHidesAListedName: the project's fetch and init
// refuse a withdrawn list without saying a listed name of it. Risk: the
// list's own word reaches the screen.
func TestARefusedWithdrawnListHidesAListedName(t *testing.T) {
	t.Parallel()
	list := "format: 1\n" + madeUpName + ": 1\n"
	w := pinnedWorld(t, list)
	w.SeedOutside("/names", madeUpName+"\n")
	ask := coreapi.FetchAsk{State: stateFile, NamesFile: "/names"}
	_, err := coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, ask)
	if ref, ok := coreapi.AsRefusal(err); !ok || strings.Contains(allSaid(err), madeUpName) {
		t.Errorf("fetch: %+v, %q", ref, allSaid(err))
	}
	iw, root, f := projectInitWorld(t, followed(t))
	iw.CommitTip(bookFrom, "withdrawn.json", jsonLine(list))
	iw.SeedOutside("/names", madeUpName+"\n")
	f.NamesFile = "/names"
	out := newProjectInit(t, iw, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || strings.Contains(out.Refusal.Observed(), madeUpName) {
		t.Errorf("init: %s, %+v", out.Word, out.Refusal)
	}
}

// TestAWithdrawnListNotReadHidesAListedName: the note that the list was not
// checked says the pin's source, masked. Risk: a source out of reach puts its
// name on the screen.
func TestAWithdrawnListNotReadHidesAListedName(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, listOf100)
	w.Unreachable(bookFrom)
	w.SeedOutside("/names", "example\n")
	got, err := coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, coreapi.FetchAsk{State: stateFile, NamesFile: "/names"})
	if err != nil || got.Withdrawn == nil || got.Withdrawn.NotChecked == "" || strings.Contains(got.Withdrawn.NotChecked, "example") {
		t.Errorf("fetch = %+v, %v", got.Withdrawn, err)
	}
}

// TestAParentRefusalHidesALoginInItsReason: a parent's refusal is read for
// its reason from under any wrapper, so its own words hide the login. Risk: a
// parent's source with a login reaches the screen by that way.
func TestAParentRefusalHidesALoginInItsReason(t *testing.T) {
	t.Parallel()
	w, _ := completed(t)
	cause := errors.New("git@host: denied")
	err := coreapi.FetchSaid(w.Ports().Owned, "", &coreapi.ParentError{Msg: "parent not fetched: git@host: denied", Err: cause})
	if got := allSaid(err); strings.Contains(got, "git@host") || !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("said %q", got)
	}
}
