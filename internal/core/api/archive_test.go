package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	archiveMap = "rulemap/fixture-parent.json"
	mapOne     = `{"left":"go.errors.1","arrived":"std.errors.1","mark":"same","reason":"the same rule"}`
	mapTwo     = `{"left":"go.errors.2","mark":"none","reason":"the successor has none"}`
)

// mapOf is a rule map toward the stand-in with rows.
func mapOf(rows ...string) string {
	return `{"format":3,"toward":"fixture-parent","rows":[` + strings.Join(rows, ",") + "]}\n"
}

// archiveWorld is the overlay house with two active rules and the files of
// extra beside it. Its parent, the stand-in, is the successor it can name: the
// parent's source holds the release and the releases cache holds none.
func archiveWorld(t *testing.T, extra map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	tag, _ := parentRelease(standIn(t))
	w, root := completedHolding(t, tag, extra, func(b *model.Book) {
		two := b.Rules[0]
		two.ID, two.Statement = "go.errors.2", "Name the call that failed."
		b.Rules = append(b.Rules, two)
		for i := range b.Rules {
			b.Rules[i].Status = model.Active
		}
	})
	w.SeedSchemas("v3/rulemap.schema.json")
	return w, root
}

func archive(t *testing.T, w *porttest.World, a model.ChangeAsk, successor string) (*coreapi.Change, *model.Refusal) {
	t.Helper()
	c, ref, err := coreapi.Archive(t.Context(), w.Ports(), releaseAsk(w), a, model.ArchiveRulebook{Successor: successor})
	if err != nil {
		t.Fatalf("Archive = %v", err)
	}
	return c, ref
}

// planArchive is the change that archives house in favour of the stand-in.
func planArchive(t *testing.T, w *porttest.World, a model.ChangeAsk) *coreapi.Change {
	t.Helper()
	c, ref := archive(t, w, a, "fixture-parent")
	if ref != nil {
		t.Fatalf("Archive refused: %v", ref.Observed())
	}
	return c
}

// archived is a world whose rulebook house was archived by an apply.
func archived(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w, root := archiveWorld(t, map[string]string{archiveMap: mapOf(mapOne, mapTwo)})
	c := planArchive(t, w, changeAsk(root, "gragas archive"))
	c.Confirm("house")
	if out := c.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q nothing=%v (%v)", out.Word, out.Nothing, out.Cause)
	}
	return w, root
}

// TestAnArchiveWritesTheListAndOneHistoryLine: a dry run plans the archive and
// says what comes after it, and writes nothing; an apply that names no
// rulebook, or another, is refused and writes nothing; one that names this
// rulebook writes the archive, keeps the withdrawals and adds one history
// line. Planted failure: the spec's Name dropped.
func TestAnArchiveWritesTheListAndOneHistoryLine(t *testing.T) {
	t.Parallel()
	const held = `{"format":1,"withdrawn":[{"release":"0.9.0","reason":"a rule that refuses good code","date":"2026-11-01"}]}`
	w, root := archiveWorld(t, map[string]string{archiveMap: mapOf(mapOne, mapTwo), "withdrawn.json": held})
	c := planArchive(t, w, changeAsk(root, "gragas archive"))
	shown, ok := c.Preview(t.Context())
	if !ok || len(shown.Plan.Sections) != 4 || !strings.Contains(shown.Plan.Sections[0].Lines[0], "archived on 2026-11-08 with the successor fixture-parent") {
		t.Fatalf("preview ok=%v plan=%+v", ok, shown.Plan)
	}
	if next := shown.Plan.Sections[3].Lines; len(next) != 2 || !strings.Contains(next[0], "gragas release with --releases, and with --previous, the folder of the last release") || !strings.Contains(next[1], "push withdrawn.json") {
		t.Errorf("what comes next = %q; want the release, then the push of the list", next)
	}
	for _, name := range []string{"", "fixture-parent"} {
		c.Confirm(name)
		if out := c.Apply(t.Context(), ""); out.Word != model.Refused {
			t.Fatalf("an apply confirmed with %q ended %q; want refused", name, out.Word)
		}
		if read(t, w, root, "withdrawn.json") != held || read(t, w, root, "history.jsonl") != "" {
			t.Fatalf("an apply confirmed with %q wrote", name)
		}
	}
	c.Confirm("house")
	if out := c.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q nothing=%v (%v)", out.Word, out.Nothing, out.Cause)
	}
	if what, next := c.Closing(); !strings.HasPrefix(what, "rulebook house is archived, with the successor fixture-parent; release it with --releases, and with --previous, the folder of the last release, ") || next != "gragas release --help" {
		t.Errorf("closing = %q, next %q; want the archive, then the release", what, next)
	}
	list := read(t, w, root, "withdrawn.json")
	got, err := release.ParseWithdrawn([]byte(list))
	if err != nil || got.Archived == nil || *got.Archived != (release.Archived{Successor: "fixture-parent", Date: "2026-11-08"}) || len(got.Entries) != 1 {
		t.Errorf("withdrawn.json = %+v, %v; want the archive and the withdrawal kept:\n%s", got, err, list)
	}
	hist := read(t, w, root, "history.jsonl")
	if strings.Count(hist, "\n") != 1 || !strings.Contains(hist, `"kind":"archive"`) || !strings.Contains(hist, `"entity":"rulebook:house"`) {
		t.Errorf("history:\n%s", hist)
	}
}

// TestAnArchivedOverlayKeepsItsKindAndItsParentsRules: an archive leaves
// rulebook.json as it was, since its kind also says whether a parent is read.
// Planted failure: a kind of archived written into it.
func TestAnArchivedOverlayKeepsItsKindAndItsParentsRules(t *testing.T) {
	t.Parallel()
	before, broot := archiveWorld(t, map[string]string{archiveMap: mapOf(mapOne, mapTwo)})
	w, root := archived(t)
	if got, want := read(t, w, root, "rulebook.json"), read(t, before, broot, "rulebook.json"); got != want {
		t.Errorf("the archive changed rulebook.json:\n%s\nwant\n%s", got, want)
	}
	r, err := coreapi.ResolveChain(t.Context(), w.Ports(), root, coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema})
	if err != nil || strings.Join(r.Resolved.Layers, ",") != "fixture-parent,house" {
		t.Errorf("an archived overlay resolves to %v, %v; want its parent's rules and its own", r.Resolved.Layers, err)
	}
}

// TestTheSameArchiveAgainHasNothingToDoAndAnotherSuccessorIsRefused: planted
// failure: the archived list planned again, or the recorded successor not
// compared.
func TestTheSameArchiveAgainHasNothingToDoAndAnotherSuccessorIsRefused(t *testing.T) {
	t.Parallel()
	w, root := archived(t)
	list, hist := read(t, w, root, "withdrawn.json"), read(t, w, root, "history.jsonl")
	a := changeAsk(root, "gragas archive")
	again := planArchive(t, w, runTwo(a))
	again.Confirm("house")
	if out := again.Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("the same archive again ended %q nothing=%v (%v); want done, nothing to do", out.Word, out.Nothing, out.Cause)
	}
	if _, ref := archive(t, w, runTwo(a), "other-rules"); ref == nil || ref.Word() != model.Refused || !strings.Contains(ref.Observed(), "the successor fixture-parent, and an archive is never taken back") {
		t.Errorf("another successor: refusal = %+v; want it refused, naming the one recorded", ref)
	}
	if read(t, w, root, "withdrawn.json") != list || read(t, w, root, "history.jsonl") != hist {
		t.Error("a second run wrote")
	}
}

// TestAnArchiveIsRefusedWhereItsMapDoesNotCarryEachActiveRule: each reason an
// archive is refused for is said by name, with the file and the rules, and
// nothing is written. Planted failure: any one check of mapHolds taken out.
func TestAnArchiveIsRefusedWhereItsMapDoesNotCarryEachActiveRule(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		successor string
		files     map[string]string
		word      model.Word
		says      []string
	}{
		"no successor": {" ", nil, model.Usage, []string{"names the rulebook that takes this one's place"}},
		"itself":       {"house", nil, model.Refused, []string{"not its own successor"}},
		"no map":       {"fixture-parent", nil, model.Refused, []string{archiveMap + " is not there"}},
		"a rule missing": {"fixture-parent", map[string]string{archiveMap: mapOf(mapOne)}, model.Refused,
			[]string{archiveMap + " has no row", "go.errors.2"}},
		"no rows": {"fixture-parent", map[string]string{archiveMap: mapOf()}, model.Refused,
			[]string{archiveMap + " has no row", "go.errors.1; go.errors.2"}},
		"to a retired rule": {"fixture-parent", map[string]string{archiveMap: mapOf(strings.Replace(mapOne, "std.errors.1", "std.errors.5", 1), mapTwo)}, model.Refused,
			[]string{archiveMap + " leads nowhere", "go.errors.1", "std.errors.5"}},
		"to no rule": {"fixture-parent", map[string]string{archiveMap: mapOf(strings.Replace(mapOne, "std.errors.1", "std.errors.99", 1), mapTwo)}, model.Refused,
			[]string{archiveMap + " leads nowhere", "std.errors.99"}},
		"none with an arrival": {"fixture-parent", map[string]string{archiveMap: mapOf(mapOne, strings.Replace(mapTwo, `"mark"`, `"arrived":"std.errors.2","mark"`, 1))}, model.Refused,
			[]string{"is faulty", "go.errors.2 is marked none"}},
		"a map under another name": {"fixture-parent", map[string]string{"rulemap/other-rules.json": mapOf(mapOne, mapTwo)}, model.Refused,
			[]string{"is faulty", "rulemap/other-rules.json"}},
		"not pinned": {"other-rules", map[string]string{"rulemap/other-rules.json": strings.Replace(mapOf(mapOne, mapTwo), "fixture-parent", "other-rules", 1)}, model.Refused,
			[]string{"other-rules", "pins no parent or import of that name"}},
		"a list at the old name": {"fixture-parent", map[string]string{archiveMap: mapOf(mapOne, mapTwo), "withdrawn.yaml": "format: 1\nwithdrawn: []\n"}, model.Refused,
			[]string{"withdrawn.yaml is not read"}},
		"a broken list": {"fixture-parent", map[string]string{archiveMap: mapOf(mapOne, mapTwo), "withdrawn.json": `{"format":1,"withdrawn":{}}`}, model.Refused,
			[]string{"withdrawn.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := archiveWorld(t, maps.Clone(c.files))
			_, ref := archive(t, w, changeAsk(root, "gragas archive"), c.successor)
			if ref == nil || ref.Word() != c.word || ref.Hint() == "" {
				t.Fatalf("Archive refusal = %+v; want %q with a hint", ref, c.word)
			}
			for _, want := range c.says {
				if !strings.Contains(ref.Observed(), want) {
					t.Errorf("the refusal says %q; want %q in it", ref.Observed(), want)
				}
			}
			if read(t, w, root, "withdrawn.json") != c.files["withdrawn.json"] || read(t, w, root, "history.jsonl") != "" {
				t.Error("a refused archive wrote")
			}
		})
	}
}

// TestAnArchiveWhoseSuccessorIsNotCachedIsNotReady: a run that fetches nothing
// ends not ready with the line that fetches the successor, and an archive is
// not planned over a map nobody could hold to it. Planted failure: the
// successor's error dropped in mapHolds.
func TestAnArchiveWhoseSuccessorIsNotCachedIsNotReady(t *testing.T) {
	t.Parallel()
	w, root := archiveWorld(t, map[string]string{archiveMap: mapOf(mapOne, mapTwo)})
	rs := releaseAsk(w)
	rs.Fetch, rs.Again = false, "gragas archive fixture-parent --apply"
	_, ref, err := coreapi.Archive(t.Context(), w.Ports(), rs, changeAsk(root, "gragas archive"), model.ArchiveRulebook{Successor: "fixture-parent"})
	if ref != nil || !errors.Is(err, coreapi.ErrNotReady) || coreapi.NextOf(err, "") != rs.Again {
		t.Errorf("Archive = %+v, %v, next %q; want not ready with %q", ref, err, coreapi.NextOf(err, ""), rs.Again)
	}
	if cachedParent(t, w) {
		t.Error("a run that fetches nothing filled the releases cache")
	}
}

// TestAnArchiveHidesAListedName: the rulebook's name, the successor's and a
// rule's are masked in the plan, in a refusal and its hint, and in what the
// run ends on. Risk and planted failure: as for a waiver's.
func TestAnArchiveHidesAListedName(t *testing.T) {
	t.Parallel()
	under := func(t *testing.T, list, text string) (*coreapi.Change, *model.Refusal) {
		t.Helper()
		w, root := archiveWorld(t, map[string]string{archiveMap: text})
		a := changeAsk(root, "gragas archive")
		if list != "" {
			w.SeedOutside("/names", list)
			a.NamesFile = "/names"
		}
		return archive(t, w, a, "fixture-parent")
	}
	of := func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		c, ref := under(t, list, mapOf(mapOne, mapTwo))
		if ref != nil {
			t.Fatalf("Archive refused: %v", ref.Observed())
		}
		return c
	}
	for word, want := range map[string]map[string][]string{
		"house": {"what changes": {"rulebook <name>: active, then archived on 2026-11-08 with the successor fixture-parent"}},
		"fixture parent": {
			"what changes":       {"rulebook house: active, then archived on 2026-11-08 with the successor <name>"},
			"where its rules go": {"rulemap/<name>: each active rule has a row, 2 in all"},
		},
	} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()
			plansUnder(t, of, word, want)
			c := of(t, hashOf(word))
			c.Confirm("house")
			if out := c.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the apply ended %q (%v)", out.Word, out.Cause)
			}
			if what, _ := c.Closing(); !strings.Contains(what, "<name>") || strings.Contains(what, strings.ReplaceAll(word, " ", "-")) {
				t.Errorf("closing = %q; want the name hidden", what)
			}
		})
	}
}

// TestARefusedArchiveHidesAListedName: the successor's name is masked in each
// refusal that says it and in its hint, and a line to type that would hold it
// is the command's help instead. Risk and planted failure: as for a waiver's.
func TestARefusedArchiveHidesAListedName(t *testing.T) {
	t.Parallel()
	under := func(t *testing.T, files map[string]string, successor string, fetch bool) (*model.Refusal, error) {
		t.Helper()
		w, root := archiveWorld(t, files)
		a := changeAsk(root, "gragas archive")
		a.NamesFile = "/names"
		w.SeedOutside("/names", hashOf(strings.ReplaceAll(successor, "-", " ")))
		rs := releaseAsk(w)
		rs.Fetch, rs.Again = fetch, "gragas archive "+successor+" --apply"
		_, ref, err := coreapi.Archive(t.Context(), w.Ports(), rs, a, model.ArchiveRulebook{Successor: successor})
		return ref, err
	}
	for name, c := range map[string]struct {
		successor string
		files     map[string]string
	}{
		"no map":         {"fixture-parent", nil},
		"a rule missing": {"fixture-parent", map[string]string{archiveMap: mapOf(mapOne)}},
		"a retired rule": {"fixture-parent", map[string]string{archiveMap: mapOf(strings.Replace(mapOne, "std.errors.1", "std.errors.5", 1), mapTwo)}},
		"not pinned":     {"other-rules", map[string]string{"rulemap/other-rules.json": strings.Replace(mapOf(mapOne, mapTwo), "fixture-parent", "other-rules", 1)}},
	} {
		ref, err := under(t, c.files, c.successor, true)
		if err != nil || ref == nil || !strings.Contains(ref.Observed(), "<name>") || strings.Contains(ref.Observed()+ref.Hint(), c.successor) {
			t.Errorf("%s: refusal = %+v, %v; want the successor hidden in it and in its hint", name, ref, err)
		}
	}
	_, err := under(t, map[string]string{archiveMap: mapOf(mapOne, mapTwo)}, "fixture-parent", false)
	if err == nil || strings.Contains(err.Error(), "fixture-parent") || coreapi.NextOf(err, "") != "gragas archive --help" {
		t.Errorf("not cached: %v, next %q; want the successor hidden, and the help to run", err, coreapi.NextOf(err, ""))
	}
}
