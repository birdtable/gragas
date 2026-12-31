package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	planCommit = "1111111111111111111111111111111111111111"
	otherPart  = "other.names.1"
)

// planned120 is a project at 1.0.0 with a pin that takes the part std, whose
// source lists 1.2.0, where one rule is new, one is gone, one is stricter, one
// is looser, one has another setting, one keeps its standing, and one is new in
// a part the pin does not take. The pin's file at HEAD is committed, none for
// "", and the one in the folder is now. Each of changes changes both releases.
func planned120(t *testing.T, committed, now string, changes ...bookChange) upProject {
	t.Helper()
	u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{pinFile: now}}
	u.ships = func(files map[string]string) {
		var r map[string]any
		if err := json.Unmarshal([]byte(files[format.RulebookFile]), &r); err != nil {
			t.Fatal(err)
		}
		book := r["book"].(map[string]any)
		rules := book["rules"].([]any)
		same := maps.Clone(rules[1].(map[string]any))
		same["id"] = "std.errors.6"
		rules = append(rules, same)
		if r["version"] == "1.2.0" {
			added, other := maps.Clone(same), maps.Clone(same)
			added["id"], other["id"] = "std.errors.7", otherPart
			rules[1].(map[string]any)["strength"] = "must"
			rules[3].(map[string]any)["strength"] = "should"
			rules[0].(map[string]any)["bindings"].([]any)[0].(map[string]any)["severity"] = "error"
			rules = append(slices.Delete(rules, 2, 3), added, other)
		}
		book["rules"] = rules
		book["structure"] = map[string]any{"format": 0, "layers": []any{map[string]any{"name": "Base", "order": 1, "slug": "bases", "parts": []any{
			map[string]any{"concerns": []any{}, "layer": "bases", "name": "Std", "order": 1, "slug": "std"},
			map[string]any{"concerns": []any{}, "layer": "bases", "name": "Other", "order": 2, "slug": "other"},
		}}}}
		for _, change := range changes {
			change(r["version"].(string), book, rulesByID(book))
		}
		files[format.RulebookFile] = jsonLine(mustJSON(t, r))
	}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		fetchedInto(t, w, porttest.TreeSum(u.release(t, "1.0.0")))
		head := map[string]string{"README.md": "a project\n"}
		if committed != "" {
			head[pinFile] = committed
		}
		w.SeedRepo(model.Root(upRepo), porttest.Repo{Index: u.files,
			Heads: map[string]porttest.Rev{"HEAD": {Commit: planCommit, Files: head}},
			Bases: map[[2]string]string{{"HEAD", "HEAD"}: planCommit},
		})
	}
	return u
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// stdPin is the pin of release version that takes the part std, with skips.
func stdPin(version, skips string) string {
	pin := strings.Replace(upPin(version), "part:base", "part:std", 1)
	if skips == "" {
		return pin
	}
	return strings.TrimSuffix(pin, "\n}\n") + ",\n  \"skip\": [" + skips + "]\n}\n"
}

// projectPlanOf is what gragas plan makes of u's project in w, given the release to.
func projectPlanOf(t *testing.T, p port.Ports, w *porttest.World, u upProject, to string) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	return coreapi.ProjectPlan(t.Context(), p, model.ChangeAsk{Command: "gragas plan", Applies: "gragas plan", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Version: to, Project: u.asked(w)})
}

// shownPlan is the plan u's project gets, given to, and its change. It writes
// nothing of the project, byte for byte.
func shownPlan(t *testing.T, w *porttest.World, u upProject, to string) (*coreapi.Change, coreapi.Outcome) {
	t.Helper()
	before := filesOf(t, w, model.Root(upRepo))
	pin, _ := w.File(upRepo, pinFile)
	lock, _ := w.File(upRepo, upLock)
	ch, r, err := projectPlanOf(t, w.Ports(), w, u, to)
	if r != nil || err != nil {
		t.Fatalf("the plan ends on %v, %v", r, err)
	}
	out, _ := ch.Preview(t.Context())
	if out.Word != "" && out.Word != model.Done {
		t.Fatalf("the plan is not made: %+v", out)
	}
	if after := filesOf(t, w, model.Root(upRepo)); !slices.Equal(before, after) {
		t.Errorf("the project holds %q after a plan, want %q", after, before)
	}
	pinNow, _ := w.File(upRepo, pinFile)
	lockNow, _ := w.File(upRepo, upLock)
	if pinNow != pin || lockNow != lock {
		t.Error("a plan wrote the pin or the lock")
	}
	return ch, out
}

// under is the sections of p by title, and their titles in order.
func under(p model.Plan) (map[string][]string, []string) {
	by, titles := map[string][]string{}, []string{}
	for _, s := range p.Sections {
		by[s.Title] = s.Lines
		titles = append(titles, s.Title)
	}
	return by, titles
}

// ruleChanges are p's changes of a rule, as field, before and after.
func ruleChanges(p model.Plan) []string {
	var out []string
	for _, c := range p.Delta.Changes {
		if strings.HasPrefix(c.Entity, "rule:") {
			out = append(out, c.Entity+" "+c.Field+": "+c.Before+" -> "+c.After)
		}
	}
	return out
}

// TestAPlanOfAReleaseNamesEachRuleThatDiffers: the plan of a move puts each rule
// that differs under one heading, counts the new rule of a part not taken, says
// what is compared, names the release, holds what upgrade plans after it, and
// writes nothing.
//
// Risk: a person agrees to a release without seeing the rule it loosens.
// Planted: the headings left out, the parts of the pin not read, and the move
// planned with the release the lock holds.
func TestAPlanOfAReleaseNamesEachRuleThatDiffers(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	u := planned120(t, pin, pin)
	w := upWorld(t, u)
	ch, out := shownPlan(t, w, u, "1.2.0")
	got, titles := under(out.Plan)
	want := map[string]string{
		"Compared":    "release 1.0.0 with release 1.2.0, by the pin committed at HEAD before, and the pin's file as it is after",
		"Add (1)":     "std.errors.7 (should, active): new",
		"Drop (1)":    "std.errors.3 (should, active): gone",
		"Tighten (1)": "std.errors.2 (must, active): should, now must",
		"Loosen (1)":  "std.errors.4 (should, active): must, now should",
		"Changed (1)": "gragas doesn't know which way is stricter\nstd.errors.1 (must, active): golangci-lint wrapcheck: true warning, now true error",
		"Not taken":   "1 new rule in subjects the pin does not take",
	}
	for title, lines := range want {
		if have := strings.Join(got[title], "\n"); have != lines {
			t.Errorf("%s says\n%s\nwant\n%s", title, have, lines)
		}
	}
	if order := []string{"Compared", "Add (1)", "Drop (1)", "Tighten (1)", "Loosen (1)", "Changed (1)", "Not taken"}; len(titles) <= len(order) || !slices.Equal(titles[:len(order)], order) {
		t.Errorf("the plan's sections are %q, want %q and then upgrade's", titles, order)
	}
	wantRules := []string{
		"rule:std.errors.1 setting: golangci-lint wrapcheck: true warning -> golangci-lint wrapcheck: true error",
		"rule:std.errors.2 strength: should -> must",
		"rule:std.errors.3 taken: yes -> ",
		"rule:std.errors.4 strength: must -> should",
		"rule:std.errors.7 taken:  -> yes",
	}
	if rules := ruleChanges(out.Plan); !slices.Equal(rules, wantRules) {
		t.Errorf("the document's changes are\n%s\nwant\n%s", strings.Join(rules, "\n"), strings.Join(wantRules, "\n"))
	}
	if ch.MovesTo() != "1.2.0" {
		t.Errorf("the plan moves to %q", ch.MovesTo())
	}
	up, r, err := upgradeIn(t, w, planGiven(u, "1.2.0"))
	if r != nil || err != nil {
		t.Fatal(r, err)
	}
	built, _ := up.Preview(t.Context())
	if !slices.EqualFunc(out.Plan.Files, built.Plan.Files, func(a, b model.Target) bool { return a.Path == b.Path && string(a.Data) == string(b.Data) }) {
		t.Errorf("the plan would write %+v, and upgrade %+v", out.Plan.Files, built.Plan.Files)
	}
}

// planGiven is u with the release given on the command.
func planGiven(u upProject, version string) upProject {
	u.given = version
	return u
}

// TestAPlanOfAnEditComparesWithTheCommittedPin: with no release given, the pin's
// file is held against the pin at HEAD on the lock's release: a skip put in is
// under Loosen and one taken away under Tighten, a skip that stands is named
// only for a rule under a heading, a part given up drops its rules, and a pin
// that is as it was committed changes nothing and says what was compared.
//
// Risk: a skip is put in and the plan says nothing would change. Planted: the
// committed pin read from the folder, and the two sides swapped.
func TestAPlanOfAnEditComparesWithTheCommittedPin(t *testing.T) {
	t.Parallel()
	const (
		web  = `{"rule": "std.errors.2", "in": ["apps/web"],"reason":"r"}`
		all  = `{"rule": "std.errors.2","reason":"r"}`
		four = `{"rule": "std.errors.4", "in": ["docs"],"reason":"r"}`
	)
	bare := stdPin("1.0.0", "")
	for _, c := range []struct {
		name, was, now string
		want           map[string]string
	}{
		{"put in", bare, stdPin("1.0.0", all), map[string]string{"Loosen (1)": "std.errors.2 (should, active): now left out; skip for the whole project put in for good"}},
		{"taken away", stdPin("1.0.0", web), bare, map[string]string{"Tighten (1)": "std.errors.2 (should, active): skip in apps/web taken away"}},
		{"beside one that stands", stdPin("1.0.0", web+","+four), stdPin("1.0.0", `{"rule": "std.errors.2", "in": ["apps/web", "docs"],"reason":"r"},`+four), map[string]string{
			"Loosen (1)":                "std.errors.2 (should, active): skip in docs put in for good",
			"Your decisions it touches": "skip of std.errors.2 in apps/web, for good: the rule is loosened"}},
		{"a part given up", bare, strings.Replace(bare, "part:std", "part:other", 1), map[string]string{"Add (0)": "", "Drop (5)": "std.errors.1 (must, active): not taken\nstd.errors.2 (should, active): not taken\nstd.errors.3 (should, active): not taken\nstd.errors.4 (must, active): not taken\nstd.errors.6 (should, active): not taken"}},
	} {
		u := planned120(t, c.was, c.now)
		ch, out := shownPlan(t, upWorld(t, u), u, "")
		got, _ := under(out.Plan)
		c.want["Compared"] = "the pin's file as it is, with the pin committed at HEAD, on release 1.0.0"
		for title, lines := range c.want {
			have, ok := got[title]
			if !ok || strings.Join(have, "\n") != lines {
				t.Errorf("%s: %s says\n%s\nwant\n%s\nof %q", c.name, title, strings.Join(have, "\n"), lines, got)
			}
		}
		if ch.MovesTo() != "" {
			t.Errorf("%s: an edit moves to %q", c.name, ch.MovesTo())
		}
	}
	for _, to := range []string{"", "1.0.0"} {
		u := planned120(t, bare, bare)
		ch, out := shownPlan(t, upWorld(t, u), u, to)
		const nothing = "nothing would change. Compared: the pin's file as it is, with the pin committed at HEAD, on release 1.0.0"
		if !out.Nothing || ch.Unchanged() != nothing {
			t.Errorf("a pin as it was committed, given %q, ends on %+v and says %q", to, out, ch.Unchanged())
		}
	}
}

// TestAPlanThatCannotCompareIsNotReady: with no pin at HEAD an edit is not
// ready and never reads as no change; a move is planned from the pin's file and
// says so; a release older than the lock's is refused as upgrade refuses it;
// and with its source out of reach a move is not ready.
//
// Risk: a plan that read nothing says that nothing would change. Planted: a
// failed read of HEAD taken as the pin's file, and the older release planned.
func TestAPlanThatCannotCompareIsNotReady(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	uncommitted := planned120(t, "", pin)
	ch, r, err := projectPlanOf(t, upWorld(t, uncommitted).Ports(), upWorld(t, uncommitted), uncommitted, "")
	if ch != nil || err != nil || r == nil || r.Word() != model.NotReady || !strings.HasPrefix(r.Observed(), "there is no committed pin to compare with") {
		t.Errorf("a pin that is not committed ends on %v, %v, %v", ch, r, err)
	}
	_, out := shownPlan(t, upWorld(t, uncommitted), uncommitted, "1.2.0")
	got, _ := under(out.Plan)
	if want := "release 1.0.0 with release 1.2.0, by the pin's file as it is, since there is no committed pin to compare with"; strings.Join(got["Compared"], "\n") != want || len(got["Tighten (1)"]) != 1 {
		t.Errorf("a move with no committed pin says %q", got)
	}

	ahead := planned120(t, pin, pin)
	ahead.lists, ahead.lock = []string{"0.9.0", "1.0.0", "1.2.0"}, "1.0.0"
	w := upWorld(t, ahead)
	ch, r, err = projectPlanOf(t, w.Ports(), w, ahead, "0.9.0")
	_, upR, upErr := upgradeIn(t, w, planGiven(ahead, "0.9.0"))
	if ch != nil || err != nil || upErr != nil || r == nil || upR == nil || r.Word() != model.Refused || r.Observed() != upR.Observed() {
		t.Errorf("an older release ends on %v, %v, and upgrade on %v, %v", r, err, upR, upErr)
	}

	offline := planned120(t, pin, pin)
	w = upWorld(t, offline)
	w.Unreachable(upFrom)
	ch, r, err = projectPlanOf(t, w.Ports(), w, offline, "1.2.0")
	if notReady := r != nil && r.Word() == model.NotReady || errors.Is(err, coreapi.ErrNotReady); ch != nil || !notReady {
		t.Errorf("with its source out of reach the plan ends on %v, %v, %v", ch, r, err)
	}
}

// TestAPlanHidesAListedName: a listed name in a skip's folder is hidden in the
// shown sections, and the plan's own hold the true words. Risk: a plan prints a
// customer's name. Planted: the headings made with no mask.
func TestAPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	u := underList(planned120(t, stdPin("1.0.0", ""), stdPin("1.0.0", `{"rule": "std.errors.2", "in": ["apps/web"],"reason":"r"}`)), hashOf("web"))
	_, out := shownPlan(t, upWorld(t, u), u, "")
	for _, s := range out.Plan.Sections {
		if s.Title != "Loosen (1)" {
			continue
		}
		if s.Lines[0] != "std.errors.2 (should, active): skip in apps/web put in for good" || s.Shown.Lines[0] != "std.errors.2 (should, active): skip in apps/<name> put in for good" {
			t.Errorf("the skip is held as %q and shown as %q", s.Lines, s.Shown.Lines)
		}
		return
	}
	t.Errorf("no skip is put in: %+v", out.Plan.Sections)
}

// TestAPlanTitlesANestedProjectsRules: a nested project a move takes along has
// headings of its own, titled with its folder, and its changes name it. Risk:
// two projects' rules under one heading, so nobody can tell whose rule is
// loosened. Planted: the folder left out of the titles.
func TestAPlanTitlesANestedProjectsRules(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	u := planned120(t, "", pin)
	held := heldAt(t, u, "1.0.0")
	held[pinFile] = pin
	u = u.nesting(map[string]map[string]string{nestWeb: held})
	_, out := shownPlan(t, upWorld(t, u), u, "1.2.0")
	got, _ := under(out.Plan)
	if len(got["Loosen (1)"]) != 1 || len(got[nestWeb+": Loosen (1)"]) != 1 {
		t.Errorf("the sections are %q", got)
	}
	if rules := ruleChanges(out.Plan); !slices.Contains(rules, "rule:std.errors.4 in "+nestWeb+" strength: must -> should") || !slices.Contains(rules, "rule:std.errors.4 strength: must -> should") {
		t.Errorf("the changes are %q", rules)
	}
}

// TestAPlanNamesTheOwnLineOfARuleItMoves: an own line that is weaker than a
// rule the edit loosens is named among the decisions it touches, by its file and
// line, and the files of the plan are the ones preset would write.
//
// Risk: a rule is loosened over a line that nobody is told of. Planted: the
// lines the plugin compared not kept.
func TestAPlanNamesTheOwnLineOfARuleItMoves(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn()}
	pin := strings.TrimSuffix(upPin("1.0.0"), "\n}\n") + ",\n  \"skip\": [{\"rule\": \"base.errors.9\", \"in\": [\"docs\"],\"reason\":\"r\"}]\n}\n"
	u.files = map[string]string{upLock: presetHolds(t, u, ""), pinFile: pin, ownAt: ownThree}
	w, root, _, change := presetIn(t, u)
	comparingBound(w, root)
	w.SeedRepo(root, porttest.Repo{
		Heads: map[string]porttest.Rev{"HEAD": {Commit: planCommit, Files: map[string]string{pinFile: upPin("1.0.0")}}},
		Bases: map[[2]string]string{{"HEAD", "HEAD"}: planCommit},
	})
	_, out := shownPlan(t, w, u, "")
	got, _ := under(out.Plan)
	if want := []string{"your own line " + ownAt + ":1 on base.errors.9: the rule is loosened, and it is weaker than the release"}; !slices.Equal(got["Your decisions it touches"], want) {
		t.Errorf("the plan touches %q, want %q\n%q", got["Your decisions it touches"], want, got)
	}
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	built, _ := ch.Preview(t.Context())
	if len(built.Plan.Files) == 0 || !slices.EqualFunc(out.Plan.Files, built.Plan.Files, func(a, b model.Target) bool { return a.Path == b.Path && string(a.Data) == string(b.Data) }) {
		t.Errorf("the plan would write %+v, and preset %+v", out.Plan.Files, built.Plan.Files)
	}
}

// TestAPlanSaysWhatALineOfTakeOrOfASubjectChanges: a rule a new take leaves
// out, or a line of a subject skips, is in the plan, with the line of take.
// Risk: a change drops rules by take or by subject and the plan shows none.
func TestAPlanSaysWhatALineOfTakeOrOfASubjectChanges(t *testing.T) {
	t.Parallel()
	bare := stdPin("1.0.0", "")
	subject := func(_ string, _ map[string]any, byID map[string]map[string]any) {
		byID["std.errors.2"]["tags"] = []any{map[string]any{"tag": "subject.errors", "dimension": "subject"}}
	}
	for _, c := range []struct {
		name, now string
		want      map[string]string
		web       string
	}{
		{"a take put in", strings.Replace(bare, `"source"`, `"take": [{"rule": "std.errors.1"}], "source"`, 1),
			map[string]string{"The pin": "take: rule std.errors.1 put in",
				"Drop (4)": "std.errors.2 (should, active): not taken\nstd.errors.3 (should, active): not taken\nstd.errors.4 (must, active): not taken\nstd.errors.6 (should, active): not taken"}, ""},
		{name: "a take that a package adds to", now: strings.Replace(bare, `"source"`, `"take": [{"rule": "std.errors.1"}], "source"`, 1),
			web:  `{"format": 1, "take": [{"rule": "std.errors.2"}]}` + "\n",
			want: map[string]string{"Drop (3)": "std.errors.3 (should, active): not taken\nstd.errors.4 (must, active): not taken\nstd.errors.6 (should, active): not taken"}},
		{name: "a skip that a package lifts", now: stdPin("1.0.0", `{"rule": "std.errors.2","reason":"r"}`),
			web:  `{"format": 1, "skip": [{"rule": "std.errors.2", "lift": true, "reason": "r"}]}` + "\n",
			want: map[string]string{"Loosen (1)": "std.errors.2 (should, active): skip for the whole project put in for good"}},
		{"a subject skipped", stdPin("1.0.0", `{"subject": "errors","reason":"r"}`),
			map[string]string{"Loosen (1)": "std.errors.2 (should, active): now left out; skip for the whole project put in for good"}, ""},
	} {
		if !strings.Contains(c.now, "errors") {
			t.Fatalf("%s: the pin was not written: %s", c.name, c.now)
		}
		u := planned120(t, bare, c.now, subject)
		if c.web != "" {
			u.files["web/.gragas/pin.json"], u.files["web/a.go"] = c.web, "package web\n"
			u.files["web/"+upManifest] = jsonLine("format: 1\nparts: [std]\n")
			u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest = upManifest }
		}
		_, out := shownPlan(t, upWorld(t, u), u, "")
		got, _ := under(out.Plan)
		for title, lines := range c.want {
			if strings.Join(got[title], "\n") != lines {
				t.Errorf("%s: %s says\n%s\nwant\n%s\nof %q", c.name, title, strings.Join(got[title], "\n"), lines, got)
			}
		}
	}
}
