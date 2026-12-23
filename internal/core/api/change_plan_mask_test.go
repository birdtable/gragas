package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// planOf is the plan of c, each section of which has a shown form of as many
// lines under the same title.
func planOf(t *testing.T, c *coreapi.Change) model.Plan {
	t.Helper()
	out, _ := c.Preview(t.Context())
	if len(out.Plan.Sections) == 0 {
		t.Fatalf("the preview ended %q (%v) with %d sections", out.Word, out.Cause, len(out.Plan.Sections))
	}
	for i, s := range out.Plan.Sections {
		if s.Shown == nil {
			t.Errorf("the section %q has no shown form", s.Title)
			out.Plan.Sections[i].Shown = &model.Section{Title: s.Title, Lines: s.Lines}
			continue
		}
		if s.Shown.Title != s.Title || len(s.Shown.Lines) != len(s.Lines) {
			t.Errorf("%q with %d lines is shown as %q with %d", s.Title, len(s.Lines), s.Shown.Title, len(s.Shown.Lines))
		}
	}
	return out.Plan
}

// plansUnder holds the plan of makes with no list, with one that holds word and
// with one that holds another to the plan made with none: the same digest and
// the same true lines. Under the list no line shown holds word and the sections
// of want are shown as it says; elsewhere each is shown as it is.
func plansUnder(t *testing.T, of func(t *testing.T, list string) *coreapi.Change, word string, want map[string][]string) {
	t.Helper()
	bare := planOf(t, of(t, ""))
	names, err := format.ParseNames([]byte(hashOf(word)))
	if err != nil {
		t.Fatal(err)
	}
	for name, list := range map[string]string{"no list": "", "a list": hashOf(word), "another list": otherHash()} {
		p := planOf(t, of(t, list))
		if p.Digest != bare.Digest || len(p.Sections) != len(bare.Sections) {
			t.Fatalf("%s: the plan is another one: %s and %s", name, p.Digest, bare.Digest)
		}
		said := map[string][]string{}
		for i, s := range p.Sections {
			said[s.Title] = s.Shown.Lines
			if s.Title != bare.Sections[i].Title || !slices.Equal(s.Lines, bare.Sections[i].Lines) {
				t.Errorf("%s: the plan holds %q, want %q", name, s.Lines, bare.Sections[i].Lines)
			}
			if list != hashOf(word) && !slices.Equal(s.Shown.Lines, s.Lines) {
				t.Errorf("%s: %q is shown as %q", name, s.Lines, s.Shown.Lines)
			}
			if list == hashOf(word) && slices.ContainsFunc(s.Shown.Lines, func(l string) bool { return names.Find(l) != "" }) {
				t.Errorf("%q says the name:\n%s", s.Title, strings.Join(s.Shown.Lines, "\n"))
			}
		}
		for title, lines := range want {
			if list == hashOf(word) && !slices.Equal(said[title], lines) {
				t.Errorf("%q says\n%s\nwant\n%s", title, strings.Join(said[title], "\n"), strings.Join(lines, "\n"))
			}
		}
	}
}

// endsWith applies c, to the release it names, and holds what it then says.
func endsWith(t *testing.T, c *coreapi.Change, confirm, want string) {
	t.Helper()
	if confirm != "" {
		c.Confirm(confirm)
	}
	if out := c.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the apply ended %q (%v)", out.Word, out.Cause)
	}
	if what, next := c.Closing(); what != want || next != "" {
		t.Errorf("closing = %q, next %q; want %q", what, next, want)
	}
}

// ledgerIn is a project at a release of the stand-in, run under list, with a
// plugin of the tool the waived rule binds, and what its ledgers are asked with.
func ledgerIn(t *testing.T, list string, files coreapi.ProjectNames) (port.Ports, coreapi.LedgerAsk) {
	t.Helper()
	u, sum := parted(t)
	u.ask = func(a *coreapi.ProjectAsk) { a.Files = files }
	u = underList(u, list)
	w := upWorld(t, u)
	servedBy(w, upRepo, "standin", "1.0.0", "standin").Facts.Waive = &plugin.Waive{Comment: "// off {entry} {waiver}"}
	fetchedInto(t, w, sum)
	return w.Ports(), coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)}
}

// ledgerFiles are the names of a project's files, its ledgers in the folder in.
func ledgerFiles(in string) coreapi.ProjectNames {
	return coreapi.ProjectNames{Lock: upLock, State: upState, Waivers: ".gragas/" + in + "/w.json", Baselines: ".gragas/" + in + "/b.json"}
}

// waiveUnder is the waiver of a rule of the stand-in under list, its file in a
// folder of the made-up name.
func waiveUnder(t *testing.T, list string) *coreapi.Change {
	t.Helper()
	p, la := ledgerIn(t, list, ledgerFiles(madeUpName))
	c, r, err := coreapi.Waive(t.Context(), p, model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1"}, la,
		model.WaiveRule{Rule: "std.errors.2", Path: "internal/legacy/a.go", Reason: "Old code.", Kind: model.WaiverKinds()[0], Owner: "team-a", Expiry: "2027-01-01", Ticket: "OPS-7"})
	if err != nil || r != nil {
		t.Fatalf("refused %v, err %v; want the change", r, err)
	}
	return c
}

// TestAWaiversPlanHidesAListedName: each word a waiver's plan takes from the
// request, the release or the project is masked where a screen says it, a path
// part by part, and the words around it stand.
//
// Risk: a plan says a listed name, or a list changes what a yes is given to.
// Planted: the shown lines made with no mask, each word in turn left out of it,
// and a path masked whole.
func TestAWaiversPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	kind := string(model.WaiverKinds()[0])
	for word, want := range map[string]map[string][]string{
		"legacy":    {"what changes": {"waiver w-1: std.errors.2 waived for internal/<name>/a.go", "kind " + kind + ", owner team-a, expires 2027-01-01", "ticket OPS-7", "created by gragas test on 2026-11-22"}},
		"w 1":       {"what changes": {"waiver <name>: std.errors.2 waived for internal/legacy/a.go", "kind " + kind + ", owner team-a, expires 2027-01-01", "ticket OPS-7", "created by gragas test on 2026-11-22"}},
		"errors":    {"what changes": {"waiver w-1: <name> waived for internal/legacy/a.go", "kind " + kind + ", owner team-a, expires 2027-01-01", "ticket OPS-7", "created by gragas test on 2026-11-22"}},
		"team a":    {"what changes": {"waiver w-1: std.errors.2 waived for internal/legacy/a.go", "kind " + kind + ", owner <name>, expires 2027-01-01", "ticket OPS-7", "created by gragas test on 2026-11-22"}},
		"ops 7":     {"what changes": {"waiver w-1: std.errors.2 waived for internal/legacy/a.go", "kind " + kind + ", owner team-a, expires 2027-01-01", "ticket <name>", "created by gragas test on 2026-11-22"}},
		theWordTest: {"what changes": {"waiver w-1: std.errors.2 waived for internal/legacy/a.go", "kind " + kind + ", owner team-a, expires 2027-01-01", "ticket OPS-7", "created by <name> on 2026-11-22"}},
		"code":      {"reason": {"<name>"}},
		madeUpName:  {"what is written where": {".gragas/<name>/w.json: made, with one waiver"}},
	} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()
			plansUnder(t, waiveUnder, word, want)
		})
	}
}

// TestTheSuppressionOfAWaiverHidesAListedName: the comment a waiver's plan
// gives to paste is not given where it holds a listed name, and the line says
// to write it by hand; a tool, a key and an id are masked before they are
// escaped. Which lines there are is told from the true words.
//
// Risk: a comment to paste with the mask in it, or a name behind an escape.
// Planted: the comment given with the mask in it, each word escaped and then
// masked, and two lines that read the same once masked made one.
func TestTheSuppressionOfAWaiverHidesAListedName(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	commented := wiringPlugin("lint-a", nil)
	commented.Facts.Waive = &plugin.Waive{Comment: "// off {entry} -- {waiver}"}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint-a", Version: "1.0.0"}, commented)
	g := project.Waived{Waiver: model.Waiver{ID: "w-3", Rule: "go.errors.1"}, Bindings: []model.Binding{
		{Tool: "lint-a", Key: "plain"},
		{Tool: "lint-a", Key: "x\u202e" + madeUpName},
		{Tool: "absent", Key: "y\u202e" + madeUpName},
		{Tool: "absent", Key: "z\u202e" + madeUpName},
		{Tool: "b \u202e" + madeUpName, Key: "plain"},
	}}
	names, err := format.ParseNames([]byte(madeUpHash()))
	if err != nil {
		t.Fatal(err)
	}
	ids, err := format.ParseNames([]byte(hashOf("w 3")))
	if err != nil {
		t.Fatal(err)
	}
	const by = " by hand, citing w-3, so a reader finds the waiver"
	const hidden = " by hand, citing <name>, so a reader finds the waiver"
	for name, c := range map[string]struct {
		say  func(string) string
		want []string
	}{
		"as it is": {func(s string) string { return s }, []string{
			"lint-a: // off plain -- w-3",
			`lint-a: // off x\u202e` + madeUpName + " -- w-3",
			`absent: write its own suppression of y\u202e` + madeUpName + by + " (no plugin on this host for absent)",
			`absent: write its own suppression of z\u202e` + madeUpName + by + " (no plugin on this host for absent)",
			`b \u202e` + madeUpName + ": write its own suppression of plain" + by + ` (no plugin on this host for b \u202e` + madeUpName + ")",
		}},
		"under a list": {names.Mask, []string{
			"lint-a: // off plain -- w-3",
			"lint-a: write its own suppression of <name>" + by + " (the tool's comment holds a name on the names list and is not given)",
			"absent: write its own suppression of <name>" + by + " (no plugin on this host for absent)",
			"absent: write its own suppression of <name>" + by + " (no plugin on this host for absent)",
			"<name>: write its own suppression of plain" + by + " (no plugin on this host for <name>)",
		}},
		"under a list with the waiver's id": {ids.Mask, []string{
			"lint-a: write its own suppression of plain" + hidden + " (the tool's comment holds a name on the names list and is not given)",
			`lint-a: write its own suppression of x\u202e` + madeUpName + hidden + " (the tool's comment holds a name on the names list and is not given)",
			`absent: write its own suppression of y\u202e` + madeUpName + hidden + " (no plugin on this host for absent)",
			`absent: write its own suppression of z\u202e` + madeUpName + hidden + " (no plugin on this host for absent)",
			`b \u202e` + madeUpName + ": write its own suppression of plain" + hidden + ` (no plugin on this host for b \u202e` + madeUpName + ")",
		}},
	} {
		got, err := coreapi.SuppressionSaid(t.Context(), w.Ports().Plugins, root, g, c.say)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s:\n%s\nwant\n%s\n(%v)", name, strings.Join(got, "\n"), strings.Join(c.want, "\n"), err)
		}
	}
	g.Bindings = nil
	for word, want := range map[string]string{
		"go errors 1": "<name> binds no tool entry, so there is no suppression to write; cite w-3 where the exception is",
		"w 3":         "go.errors.1 binds no tool entry, so there is no suppression to write; cite <name> where the exception is",
	} {
		names, err := format.ParseNames([]byte(hashOf(word)))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := coreapi.SuppressionSaid(t.Context(), w.Ports().Plugins, root, g, names.Mask); err != nil || !slices.Equal(got, []string{want}) {
			t.Errorf("under a list with %q: %q, %v; want %q", word, got, err, want)
		}
	}
}

// TestALedgersRunEndsWithNoListedName: what a waiver or a baseline says once it
// is recorded names the record and the rule as the list lets them be named.
// Risk: the last line says the name the plan hid. Planted: the closing words
// made with no mask, each word in turn.
func TestALedgersRunEndsWithNoListedName(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{
		"elsewhere": "waiver w-1 is recorded for std.errors.2",
		"w 1":       "waiver <name> is recorded for std.errors.2",
		"errors":    "waiver w-1 is recorded for <name>",
	} {
		endsWith(t, waiveUnder(t, hashOf(word)), "", want)
	}
	for word, want := range map[string][2]string{
		"elsewhere": {"baseline old-code is recorded at 3 for std.errors.2", "baseline old-code is closed at zero for std.errors.2"},
		"old code":  {"baseline <name> is recorded at 3 for std.errors.2", "baseline <name> is closed at zero for std.errors.2"},
		"errors":    {"baseline old-code is recorded at 3 for <name>", "baseline old-code is closed at zero for <name>"},
	} {
		p, la := ledgerIn(t, hashOf(word), ledgerFiles("in"))
		endsWith(t, countIn(t, p, la, 1, firstCount()), "", want[0])
		endsWith(t, countIn(t, p, la, 2, laterCount()), "", want[1])
	}
}

// firstCount is a baseline of a rule of the stand-in, and laterCount what
// changes every field of it that may change.
func firstCount() model.CountBaseline {
	return model.CountBaseline{ID: "old-code", Rule: "std.errors.2", Tool: "lint-a", Count: 3, Counted: true, Owner: "team-a", ZeroBy: "2027-01-01"}
}

func laterCount() model.CountBaseline {
	return model.CountBaseline{ID: "old-code", Count: 0, Counted: true, Owner: "crew-b", ZeroBy: "2026-12-31"}
}

// countIn is the change that records count in the project la names.
func countIn(t *testing.T, p port.Ports, la coreapi.LedgerAsk, run int, count model.CountBaseline) *coreapi.Change {
	t.Helper()
	c, r, err := coreapi.Baseline(t.Context(), p, model.ChangeAsk{Command: "gragas baseline", Applies: "gragas baseline --apply", Who: testWho, Run: fmt.Sprintf("run-%d", run)}, la, count)
	if err != nil || r != nil {
		t.Fatalf("refused %v, err %v; want the change", r, err)
	}
	return c
}

// TestABaselinesPlanHidesAListedName: as for a waiver's, of a baseline recorded
// and of one changed. Risk and planted failure: as there.
func TestABaselinesPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	first := func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		p, la := ledgerIn(t, list, ledgerFiles(madeUpName))
		return countIn(t, p, la, 1, firstCount())
	}
	later := func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		p, la := ledgerIn(t, list, ledgerFiles(madeUpName))
		if out := countIn(t, p, la, 1, firstCount()).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the first count ended %q (%v)", out.Word, out.Cause)
		}
		return countIn(t, p, la, 2, laterCount())
	}
	const open, closed = "state open: the count may only shrink", "state closed at zero: the record stays"
	const counted, was, by = "last counted by gragas test on 2026-11-22", "count 3 -> 0", "zero by 2027-01-01 -> 2026-12-31"
	for name, c := range map[string]struct {
		of   func(t *testing.T, list string) *coreapi.Change
		word string
		want map[string][]string
	}{
		"first, its id":     {first, "old code", map[string][]string{"what changes": {"baseline <name>: std.errors.2 counted for lint-a at 3", "owner team-a, zero by 2027-01-01", open, counted}}},
		"first, its rule":   {first, "errors", map[string][]string{"what changes": {"baseline old-code: <name> counted for lint-a at 3", "owner team-a, zero by 2027-01-01", open, counted}}},
		"first, its tool":   {first, "lint a", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for <name> at 3", "owner team-a, zero by 2027-01-01", open, counted}}},
		"first, its owner":  {first, "team a", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for lint-a at 3", "owner <name>, zero by 2027-01-01", open, counted}}},
		"first, who counts": {first, "test", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for lint-a at 3", "owner team-a, zero by 2027-01-01", open, "last counted by <name> on 2026-11-22"}}},
		"first, its file":   {first, madeUpName, map[string][]string{"what is written where": {".gragas/<name>/b.json: made, with one baseline"}}},
		"later, its id": {later, "old code", map[string][]string{
			"what changes":          {"baseline <name>: std.errors.2 counted for lint-a", was, "owner team-a -> crew-b", by, closed, counted},
			"what is written where": {".gragas/" + madeUpName + "/b.json: baseline <name> changed"}}},
		"later, its rule":   {later, "errors", map[string][]string{"what changes": {"baseline old-code: <name> counted for lint-a", was, "owner team-a -> crew-b", by, closed, counted}}},
		"later, its tool":   {later, "lint a", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for <name>", was, "owner team-a -> crew-b", by, closed, counted}}},
		"later, its owner":  {later, "team a", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for lint-a", was, "owner <name> -> crew-b", by, closed, counted}}},
		"later, its next":   {later, "crew b", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for lint-a", was, "owner team-a -> <name>", by, closed, counted}}},
		"later, its file":   {later, madeUpName, map[string][]string{"what is written where": {".gragas/<name>/b.json: baseline old-code changed"}}},
		"later, who counts": {later, "test", map[string][]string{"what changes": {"baseline old-code: std.errors.2 counted for lint-a", was, "owner team-a -> crew-b", by, closed, "last counted by <name> on 2026-11-22"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			plansUnder(t, c.of, c.word, c.want)
		})
	}
}

// TestAWithdrawalHidesAListedName: the release, the reason and the history's
// path are masked in a withdrawal's plan, and the release in what the run ends
// on. Risk and planted failure: as for a waiver's.
func TestAWithdrawalHidesAListedName(t *testing.T) {
	t.Parallel()
	of := func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		w, root := withdrawWorld(t, "")
		a := changeAsk(root, "gragas withdraw")
		if list != "" {
			w.SeedOutside("/names", list)
			a.NamesFile = "/names"
		}
		c, ref := withdraw(t, w, a, withdrawReq("1.0.0"))
		if ref != nil {
			t.Fatalf("Withdraw refused: %v", ref.Observed())
		}
		return c
	}
	for word, want := range map[string]map[string][]string{
		"1 0 0":   {"what changes": {"release <name>: published, then withdrawn on 2026-11-08"}},
		"refuses": {"reason": {"<name>"}},
		"book":    {"what is written where": {"withdrawn.yaml: one entry added", "<name>/history.jsonl: appends one entry (withdraw)"}},
	} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()
			plansUnder(t, of, word, want)
		})
	}
	endsWith(t, of(t, otherHash()), "1.0.0", "release 1.0.0 is withdrawn")
	endsWith(t, of(t, hashOf("1 0 0")), "1.0.0", "release <name> is withdrawn")
}

// theWordTest is the listed word of the row that hides who counted.
const theWordTest = "test"
