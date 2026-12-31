package coreapi_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// unmapped is left without its rule map.
func unmapped(left map[string]string) map[string]string {
	out := maps.Clone(left)
	delete(out, "rulemap/globex.json")
	return out
}

// swRule changes the rule id of the rulebook in files.
func swRule(t *testing.T, files map[string]string, id string, change func(rule map[string]any)) {
	t.Helper()
	var book map[string]any
	if err := json.Unmarshal([]byte(files[format.RulebookFile]), &book); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range book["book"].(map[string]any)["rules"].([]any) {
		if rule := r.(map[string]any); rule["id"] == id {
			change(rule)
			found = true
		}
	}
	data, err := json.Marshal(book)
	if err != nil || !found {
		t.Fatalf("no rule %s to change: %v", id, err)
	}
	files[format.RulebookFile] = string(data)
}

// TestASwitchRefusesANumberTheTargetGivesAnotherRule: both rulebooks have a
// rule of one number with different content, and a line of the project names
// it. The switch is refused by that line; with a pair it goes through, the line
// written under the pair's rule.
// Planted failure: the line kept, so it leaves out a rule nobody chose.
func TestASwitchRefusesANumberTheTargetGivesAnotherRule(t *testing.T) {
	t.Parallel()
	s := swOneNumber(t)
	s.target = func(files map[string]string) {
		swRule(t, files, "std.errors.1", func(r map[string]any) { r["statement"] = "Ask something else." })
	}
	w := s.world(t)
	before := swFiles(w)
	ch, r, err := s.over(t, w.Ports(), w)
	if err != nil || r == nil || ch != nil {
		t.Fatalf("got %s, %v; want the switch refused", said(r), err)
	}
	for _, want := range []string{"the skip on line", "names std.errors.1, which is another rule in globex", "--same"} {
		if !strings.Contains(said(r), want) {
			t.Errorf("refused with %q, want it to say %q", said(r), want)
		}
	}
	if after := swFiles(w); !maps.Equal(after, before) {
		t.Errorf("the refused switch wrote: %+v", after)
	}

	s.ask = func(a *coreapi.SwitchAsk) { a.Same = []model.PinPair{{Old: "std.errors.1", New: "std.errors.20"}} }
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("with a pair the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	pin := swFiles(w)[pinFile]
	if !strings.Contains(pin, `"rule": "std.errors.20"`) || strings.Contains(pin, `"std.errors.1"`) {
		t.Errorf("the pin does not hold the skip under std.errors.20 alone:\n%s", pin)
	}
}

// swTables is the release in files as tables, which keep the base a rule was
// born in, with std.errors.1 born in one named base.
func swTables(t *testing.T, files map[string]string) {
	t.Helper()
	var release struct{ Book model.Book }
	if err := json.Unmarshal([]byte(files[format.RulebookFile]), &release); err != nil {
		t.Fatal(err)
	}
	book := release.Book
	book.Identity.Governance, book.Identity.Licences = statedBook().Identity.Governance, statedBook().Identity.Licences
	on := model.Base{Name: "base", Version: "1.0.0", Source: "acme/base", Fingerprint: model.Digest("t2:" + strings.Repeat("0", 64))}
	book.Identity.Base, book.Identity.Bases = &on, []model.Base{on}
	i := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == "std.errors.1" })
	if i < 0 {
		t.Fatal("the release holds no std.errors.1")
	}
	book.Rules[i].From = "base"
	delete(files, format.RulebookFile)
	maps.Copy(files, porttest.BookFiles(book))
}

// swOneNumber is a project that skips std.errors.1, a rule both rulebooks have
// from one base, and whose rulebooks publish no map.
func swOneNumber(t *testing.T) swProject {
	t.Helper()
	s := swProject{unmapped: true}
	left := s.left(t)
	s.files = map[string]string{pinFile: skippedPin("1.0.0", skipLine("std.errors.1", "internal/legacy")),
		upLock: upLockOf("1.0.0", porttest.TreeSum(left), left), baselinesFile: swBaselines(t, "std.errors.2")}
	return s
}

// TestASwitchKeepsARuleBothRulebooksHaveFromOneBase: the same number and
// content from one base is the same rule, and needs no pair.
// Planted failure: a line refused that means what it meant before.
func TestASwitchKeepsARuleBothRulebooksHaveFromOneBase(t *testing.T) {
	t.Parallel()
	s := swOneNumber(t)
	s.ships = func(files map[string]string) { swTables(t, files) }
	s.plant = func(w *porttest.World) {
		seedsBookQueries(w)
		w.ReadTables(coreapi.LoadQueries())
	}
	left := s.left(t)
	s.files[upLock] = upLockOf("1.0.0", porttest.TreeSum(left), left)
	w := s.world(t)
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	if pin := swFiles(w)[pinFile]; !strings.Contains(pin, `"rule": "std.errors.1"`) || strings.Contains(pin, `"same"`) {
		t.Errorf("the pin does not keep the skip with no pair:\n%s", pin)
	}
}

// TestASwitchKeepsSkipsOwnRulesAndFindings: a project with skips, a rule of its
// own and recorded findings moves to another rulebook. What a pair takes is not
// lost, the lines stay as written and count, and what has no pair is listed by
// name.
// Risk: a decision that holds for nothing after the yes, with nobody told.
func TestASwitchKeepsSkipsOwnRulesAndFindings(t *testing.T) {
	t.Parallel()
	files := ownFiles(t, "std.errors.2")
	pin := skippedPin("1.0.0", skipLine("std.errors.2", "internal/legacy"), skipLine("std.errors.3", "internal/legacy"))
	pin = strings.Replace(pin, `"format": 1,`, `"format": 1, "name": "acme", "own": "own",`, 1)
	// the project takes the part its rulebook's rules are of, so they hold
	files[pinFile] = strings.Replace(pin, `"part:base"`, `"part:base", "part:std"`, 1)
	s := swProject{files: files, ships: func(release map[string]string) {
		const one = `"name": "Base", "order": 1, "slug": "base"}`
		release[format.RulebookFile] = strings.Replace(release[format.RulebookFile], one,
			one+`, {"concerns": [], "layer": "bases", "name": "Standard", "order": 2, "slug": "std"}, `+
				`{"concerns": [], "layer": "bases", "name": "Web", "order": 3, "slug": "web"}`, 1)
	}, target: func(files map[string]string) {
		// the arrival of std.errors.1 is of a part the project does not take
		swRule(t, files, "std.errors.1", func(rule map[string]any) { rule["scope"] = map[string]any{"parts": []string{"web"}} })
	}, plant: func(w *porttest.World) {
		seedsBookQueries(w)
		w.ReadTables(coreapi.LoadQueries())
	}}
	left := s.left(t)
	files[upLock] = upLockOf("1.0.0", porttest.TreeSum(left), left)
	w := s.world(t)
	ch := s.change(t, w)
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", out.Refusal)
	}
	const lost = "lost: std.errors.3, which no rule of globex 2.0.0 takes"
	if got := titledLines(out.Plan, project.SwitchChecks); !slices.Contains(got, lost) ||
		slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "lost: std.errors.2,") }) {
		t.Errorf("the checks are %q, want %q and std.errors.2 not lost", got, lost)
	}
	const outside = "lost: std.errors.1, as std.errors.1 does not apply"
	if got := titledLines(out.Plan, project.SwitchChecks); !slices.Contains(got, outside) {
		t.Errorf("the checks are %q, want %q", got, outside)
	}
	unpaired := titledLines(out.Plan, project.SwitchNoRule)
	for _, want := range []string{"the skip on line", "an old finding recorded in"} {
		if !slices.ContainsFunc(unpaired, func(l string) bool { return strings.HasPrefix(l, want) && strings.Contains(l, "std.errors.3") }) {
			t.Errorf("the decisions with no new rule %q lack %q of std.errors.3", unpaired, want)
		}
	}
	if slices.ContainsFunc(unpaired, func(l string) bool { return strings.Contains(l, "std.errors.2,") }) {
		t.Errorf("a paired rule is listed: %q", unpaired)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s)", done, said(done.Refusal))
	}
	got := swFiles(w)
	for _, want := range []string{`"rule": "std.errors.2"`, `"new": "std.errors.20"`} {
		if !strings.Contains(got[pinFile], want) {
			t.Errorf("the pin lacks %s:\n%s", want, got[pinFile])
		}
	}
	if want := swBaselines(t, "std.errors.1", "std.errors.2"); got[baselinesFile] != want {
		t.Errorf("the record is\n%s\nwant\n%s", got[baselinesFile], want)
	}
}

// TestASwitchTakesOutThePairsNoRuleBearsOut: a pair of the pin whose rule the
// target does not take goes, and with the last one the member goes too.
// Risk: a pair that every later command refuses by name.
func TestASwitchTakesOutThePairsNoRuleBearsOut(t *testing.T) {
	t.Parallel()
	left := unmapped(swProject{}.left(t))
	pin := strings.Replace(upPin("1.0.0"), `"format": 1,`, `"format": 1, "same": [{"old": "app.errors.1", "new": "std.errors.3"}],`, 1)
	s := swProject{unmapped: true, files: map[string]string{pinFile: pin,
		upLock: upLockOf("1.0.0", porttest.TreeSum(left), left), baselinesFile: swBaselines(t, "std.errors.2")}}
	w := s.world(t)
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	if got := swFiles(w)[pinFile]; strings.Contains(got, `"same"`) {
		t.Errorf("the pin still holds same:\n%s", got)
	}
}

// TestASwitchMovesFindingsWhereNumbersCross: the two rules swap their numbers,
// by --same, and each recorded finding is written under its rule's new number.
// A finding with no pair, under a number the target gives another rule, is
// refused.
// Planted failure: a finding judged by the number it was just written under.
func TestASwitchMovesFindingsWhereNumbersCross(t *testing.T) {
	t.Parallel()
	s := swProject{unmapped: true, target: func(files map[string]string) {
		// the target numbers them 2 and 1
		swapped := strings.ReplaceAll(files[format.RulebookFile], `"std.errors.1"`, `"std.errors.2"`)
		files[format.RulebookFile] = strings.ReplaceAll(swapped, `"std.errors.20"`, `"std.errors.1"`)
	}, ask: func(a *coreapi.SwitchAsk) {
		a.Same = []model.PinPair{{Old: "std.errors.1", New: "std.errors.2"}, {Old: "std.errors.2", New: "std.errors.1"}}
	}}
	w := s.world(t)
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	got := swFiles(w)[baselinesFile]
	for _, want := range []string{`"std.errors.2"`, `"std.errors.1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the record lacks %s:\n%s", want, got)
		}
	}
	// with one pair alone, the finding under std.errors.2 stays as it is written
	s.ask = func(a *coreapi.SwitchAsk) { a.Same = []model.PinPair{{Old: "std.errors.1", New: "std.errors.2"}} }
	half := s.world(t)
	_, no, err := s.over(t, half.Ports(), half)
	const want = "an old finding recorded in .gragas/baseline.jsonl names std.errors.2, which is another rule in globex"
	if err != nil || no == nil || !strings.Contains(said(no), want) {
		t.Errorf("got %s (%v), want %q refused", said(no), err, want)
	}
}

// TestASwitchReadsAPackagesLines: a package takes a rule the project does not,
// and no rule arrives for it: the check is lost.
// Planted failure: the two sides read by the project's pin alone.
func TestASwitchReadsAPackagesLines(t *testing.T) {
	t.Parallel()
	pin := strings.Replace(upPin("1.0.0"), `"version": "1.0.0"`, `"version": "1.0.0", "take": [{"rule": "std.errors.1"}, {"rule": "std.errors.2"}]`, 1)
	pin = strings.Replace(pin, `"part:base"`, `"part:base", "part:std"`, 1)
	s := swProject{files: map[string]string{
		pinFile:                     pin,
		"pkg/.gragas/pin.json":      `{"format": 1, "take": [{"rule": "std.errors.3"}]}` + "\n",
		"pkg/.gragas/manifest.json": jsonLine("format: 1\nparts: [std]\n"),
		baselinesFile:               swBaselines(t, "std.errors.1"),
	}, ships: func(release map[string]string) {
		// the release has the part its rules are of
		const one = `"name": "Base", "order": 1, "slug": "base"}`
		release[format.RulebookFile] = strings.Replace(release[format.RulebookFile], one,
			one+`, {"concerns": [], "layer": "bases", "name": "Standard", "order": 2, "slug": "std"}`, 1)
	}, ask: func(a *coreapi.SwitchAsk) {
		a.Project.Files.Manifest, a.Project.OpenHistory = ".gragas/manifest.json", nil
	}}
	left := s.left(t)
	s.files[upLock] = upLockOf("1.0.0", porttest.TreeSum(left), left)
	out, ok := s.change(t, s.world(t)).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", out.Refusal)
	}
	const want = "lost: std.errors.3, which no rule of globex 2.0.0 takes"
	if got := titledLines(out.Plan, project.SwitchChecks); !slices.Contains(got, want) {
		t.Errorf("the checks are %q, want %q", got, want)
	}
}
