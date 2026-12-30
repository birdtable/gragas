package coreapi_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// lastRule is the rule of planned120 whose standing both releases share.
const lastRule = "std.errors.6"

// bookChange changes the book of the release version, whose rules are by id.
type bookChange func(version string, book map[string]any, rules map[string]map[string]any)

// rulesByID are the rules of book by id, each as the book holds it.
func rulesByID(book map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, rule := range book["rules"].([]any) {
		out[rule.(map[string]any)["id"].(string)] = rule.(map[string]any)
	}
	return out
}

// twoKinds gives the book the kinds library and service.
func twoKinds(book map[string]any) {
	book["structure"].(map[string]any)["kinds"] = []any{map[string]any{"slug": "library", "name": "Library"}, map[string]any{"slug": "service", "name": "Service"}}
}

// tagged is pin with tag declared beside its part.
func tagged(pin, tag string) string {
	return strings.Replace(pin, `"part:std"`, `"part:std", "`+tag+`"`, 1)
}

// pinChanges are p's changes that are of no rule, as entity, field, before and after.
func pinChanges(p model.Plan) []string {
	var out []string
	for _, c := range p.Delta.Changes {
		if !strings.HasPrefix(c.Entity, "rule:") {
			out = append(out, c.Entity+" "+c.Field+": "+c.Before+" -> "+c.After)
		}
	}
	return out
}

// TestAPlanOfAnEditNamesTheRulesATagMoves: a tag of the pin that is no part
// moves which rules apply. A rule that ceases to apply is under Loosen, one that
// begins to under Tighten, and the pin's member is named, with no placed file
// that differs. Where a package's manifest can't be read with the committed pin,
// the pin's tags alone answer, and the plan says so.
//
// Risk: a must rule stops applying and the plan says nothing would change.
// Planted: the rules in force not asked, and asked with one pin for both sides.
func TestAPlanOfAnEditNamesTheRulesATagMoves(t *testing.T) {
	t.Parallel()
	bare := stdPin("1.0.0", "")
	library, service := tagged(bare, "kind:library"), tagged(bare, "kind:service")
	scoped := func(_ string, book map[string]any, rules map[string]map[string]any) {
		twoKinds(book)
		rules["std.errors.4"]["scope"] = map[string]any{"kinds": []any{"library"}}
		rules[lastRule]["scope"] = map[string]any{"kinds": []any{"service"}}
	}
	check := func(name string, u upProject, compared ...string) {
		t.Helper()
		_, out := shownPlan(t, upWorld(t, u), u, "")
		got, _ := under(out.Plan)
		if out.Nothing || len(got["Compared"]) != 1+len(compared) {
			t.Fatalf("%s: the plan says nothing would change: %t, and compared %q", name, out.Nothing, got["Compared"])
		}
		for i, says := range compared {
			if !strings.Contains(got["Compared"][1+i], says) {
				t.Errorf("%s: compared %q, want %q in it", name, got["Compared"], says)
			}
		}
		for title, want := range map[string]string{
			"The pin":     "tags: kind:service put in, kind:library taken away",
			"Loosen (1)":  "std.errors.4 (must, active): no longer applies here",
			"Tighten (1)": lastRule + " (should, active): now applies here",
		} {
			if have := strings.Join(got[title], "\n"); have != want {
				t.Errorf("%s: %s says %q, want %q", name, title, have, want)
			}
		}
		if want := []string{"rule:std.errors.4 applies: yes -> no", "rule:" + lastRule + " applies: no -> yes"}; !slices.Equal(ruleChanges(out.Plan), want) {
			t.Errorf("%s: the document's changes are %q, want %q", name, ruleChanges(out.Plan), want)
		}
		if want := []string{"pin tags: part:std, kind:library -> part:std, kind:service"}; !slices.Equal(pinChanges(out.Plan), want) {
			t.Errorf("%s: the pin's changes are %q, want %q", name, pinChanges(out.Plan), want)
		}
	}
	check("a pin alone", planned120(t, library, service, scoped))

	const manifest = ".gragas/manifest.json"
	packaged := planned120(t, library, service, scoped)
	packaged.files["cmd/"+manifest] = `{"format":1,"kinds":["service"],"parts":["std"]}` + "\n"
	packaged.ask = func(ask *coreapi.ProjectAsk) { ask.Files.Manifest = manifest }
	check("a manifest the committed pin does not hold", packaged, "by the pin's tags alone")
}

// TestAPlanHidesAListedNameOfThePin: a listed name in a tag, a publisher or a
// manifest that can't be read is hidden in the shown sections. Risk: a plan
// prints a customer's name. Planted: the pin's words as they are.
func TestAPlanHidesAListedNameOfThePin(t *testing.T) {
	t.Parallel()
	const manifest = ".gragas/manifest.json"
	bare := stdPin("1.0.0", "")
	now := strings.Replace(tagged(bare, "kind:service"), `"version": "1.0.0"`, `"version": "1.0.0", "publishers": ["service"]`, 1)
	u := planned120(t, bare, now, func(_ string, book map[string]any, _ map[string]map[string]any) { twoKinds(book) })
	u.files["cmd/"+manifest] = `{"format":1,"kinds":["service"],"parts":["std"]}` + "\n"
	u.ask = func(ask *coreapi.ProjectAsk) { ask.Files.Manifest = manifest }
	u = underList(u, hashOf("service"))
	_, out := shownPlan(t, upWorld(t, u), u, "")
	var shown []string
	for _, s := range out.Plan.Sections[:2] {
		shown = append(shown, s.Shown.Lines...)
	}
	all := strings.Join(shown, "\n")
	if len(shown) != 4 || strings.Contains(all, "service") || !strings.Contains(all, "tags: kind:<name> put in\npublishers: <name> put in") {
		t.Errorf("the plan shows\n%s", all)
	}
	if len(out.Plan.Sections[1].Lines) != 2 || out.Plan.Sections[1].Lines[1] != "publishers: service put in" {
		t.Errorf("the plan holds %q", out.Plan.Sections[1].Lines)
	}
}

// TestAPlanOfAnEditNamesThePinsMembers: a publisher or a place put in, taken
// away or given another value is named, though no rule and no file differs.
//
// Risk: a pin lets another publisher's checker code run and the plan says
// nothing would change. Planted: the members not compared.
func TestAPlanOfAnEditNamesThePinsMembers(t *testing.T) {
	t.Parallel()
	bare := stdPin("1.0.0", "")
	with := func(member string) string {
		return strings.Replace(bare, `"version": "1.0.0"`, `"version": "1.0.0", `+member, 1)
	}
	birch, both := with(`"publishers": ["birch"]`), with(`"publishers": ["alder", "birch"]`)
	views, other := with(`"places": {"views": ["a/**"]}`), with(`"places": {"views": ["b/**"]}`)
	for _, c := range []struct{ name, was, now, line, change string }{
		{"a first publisher", bare, birch, "publishers: birch put in", "pin publishers:  -> birch"},
		{"one more publisher", birch, both, "publishers: alder put in", "pin publishers: birch -> alder, birch"},
		{"a publisher taken away", both, birch, "publishers: alder taken away", "pin publishers: alder, birch -> birch"},
		{"a place put in", bare, views, "places: views put in", "pin places: not set -> views set"},
		{"a place with another value", views, other, "places: views has another value", "pin places: views set -> views set to another value"},
		{"a place taken away", views, bare, "places: views taken away", "pin places: views set -> not set"},
	} {
		u := planned120(t, c.was, c.now, func(_ string, book map[string]any, _ map[string]map[string]any) {
			book["vocabulary"] = map[string]any{"places": []any{map[string]any{"id": "views", "shape": "paths", "line": "where the views lie", "example": `["a/**"]`}}}
		})
		_, out := shownPlan(t, upWorld(t, u), u, "")
		got, _ := under(out.Plan)
		if out.Nothing || !slices.Equal(got["The pin"], []string{c.line}) || !slices.Equal(pinChanges(out.Plan), []string{c.change}) {
			t.Errorf("%s: nothing would change: %t, the pin says %q, want %q, and the document %q, want %q", c.name, out.Nothing, got["The pin"], c.line, pinChanges(out.Plan), c.change)
		}
		if len(ruleChanges(out.Plan)) > 0 {
			t.Errorf("%s: the rules %q move", c.name, ruleChanges(out.Plan))
		}
	}
}

// TestAPlanSaysAnotherSourceAndNoAddress: a pin whose source alone differs gets
// a line of its own, in an edit and in a move, and neither address is shown or
// held by the plan's document.
//
// Risk: the releases are fetched from elsewhere and the plan says nothing would
// change, or it prints the login in the address. Planted: the source not
// compared, and the address as the value.
func TestAPlanSaysAnotherSourceAndNoAddress(t *testing.T) {
	t.Parallel()
	const from = "ssh://rowan@new.example/book.git"
	was := strings.Replace(stdPin("1.0.0", ""), upFrom, "ssh://hazel@old.example/book.git", 1)
	now := strings.Replace(stdPin("1.0.0", ""), upFrom, from, 1)
	for _, to := range []string{"", "1.2.0"} {
		u := planned120(t, was, now, func(string, map[string]any, map[string]map[string]any) {})
		w := upWorld(t, u)
		for _, v := range u.lists {
			w.SeedAnnotatedRelease(from, "v"+v, "fixture-parent", u.release(t, v))
		}
		w.CommitTip(from, "withdrawn.json", jsonLine(noneOut))
		fetchedFrom(t, w, from, porttest.TreeSum(u.release(t, "1.0.0")))
		_, out := shownPlan(t, w, u, to)
		got, _ := under(out.Plan)
		if out.Nothing || !slices.Equal(got["The pin"], []string{"source: another one, its address not shown"}) {
			t.Errorf("to %q: nothing would change: %t, the pin says %q", to, out.Nothing, got["The pin"])
		}
		if !slices.Contains(pinChanges(out.Plan), "pin source: set -> set to another value") {
			t.Errorf("to %q: the document says %q", to, pinChanges(out.Plan))
		}
		held, err := json.Marshal(out.Plan)
		if err != nil {
			t.Fatal(err)
		}
		all := string(held) + fmt.Sprintf("%+v", out)
		for _, part := range []string{"hazel", "old.example", "rowan", "new.example"} {
			if strings.Contains(all, part) {
				t.Errorf("to %q: the plan holds %q", to, part)
			}
		}
	}
}

// TestAPlanOfAnotherRulebook: an edit of the pin's rulebook gets no plan while the
// lock holds a release of the one before, and names both, a listed one hidden,
// where the lock holds the new one. Risk: the rules of one rulebook are told as
// the change of another, or the pin's rulebook differs and no line says so.
// Planted: the rulebook not compared.
func TestAPlanOfAnotherRulebook(t *testing.T) {
	t.Parallel()
	was := stdPin("1.0.0", "")
	u := planned120(t, was, strings.Replace(was, "fixture-parent", "elsewhere", 1), func(string, map[string]any, map[string]map[string]any) {})
	w := upWorld(t, u)
	ch, r, err := projectPlanOf(t, w.Ports(), w, u, "")
	if ch != nil || r != nil || err == nil || !strings.Contains(err.Error(), "the pin names the rulebook elsewhere, and the lock holds a release of fixture-parent") {
		t.Errorf("the plan is %v, refused %v, %v", ch, r, err)
	}

	u = planned120(t, strings.Replace(was, "fixture-parent", "elsewhere", 1), was, func(string, map[string]any, map[string]map[string]any) {})
	u = underList(u, hashOf("elsewhere"))
	_, out := shownPlan(t, upWorld(t, u), u, "")
	if out.Nothing || !slices.Equal(pinChanges(out.Plan), []string{"pin rulebook: elsewhere -> fixture-parent"}) {
		t.Errorf("nothing would change: %t, the document says %q", out.Nothing, pinChanges(out.Plan))
	}
	at := slices.IndexFunc(out.Plan.Sections, func(s model.Section) bool { return s.Title == "The pin" })
	if at < 0 || out.Plan.Sections[at].Shown == nil || !slices.Equal(out.Plan.Sections[at].Shown.Lines, []string{"rulebook: fixture-parent put in, <name> taken away"}) {
		t.Errorf("the plan shows %+v", out.Plan.Sections)
	}
}

// TestAPlanOfAReleaseNamesHowARuleIsHeld: a rule the new release has at the same
// strength is named where its scope, an exemption, or any member of a binding
// but the remedy differs. Which way is stricter is not ranked, except that a
// rule the change takes out of this project is loosened.
//
// Risk: a release moves a must rule from a tool to a reader, or exempts the
// project from it, and the plan has no row. Planted: the scope not read, and a
// setting dropped where value, options and severity stay.
func TestAPlanOfAReleaseNamesHowARuleIsHeld(t *testing.T) {
	t.Parallel()
	const changed = "gragas doesn't know which way is stricter\n" + lastRule + " (must, active): "
	exempt := func(by string, of any) func(map[string]any, map[string]any) {
		return func(rule, _ map[string]any) {
			rule["exemptions"] = []any{map[string]any{by: []any{of}, "reason": "It is held elsewhere."}}
		}
	}
	bound := func(member string, v any) func(map[string]any, map[string]any) {
		return func(_, b map[string]any) { b[member] = v }
	}
	for _, c := range []struct {
		name  string
		now   func(rule, binding map[string]any)
		title string
		want  string
		row   string
	}{
		{"an exemption of files", exempt("paths", "docs/**"), "Changed (2)", "where it applies has changed", "scope: everywhere -> everywhere, except paths docs/**"},
		{"an exemption of this kind", exempt("kinds", "library"), "Loosen (2)", "no longer applies here; where it applies has changed", "scope: everywhere -> everywhere, except kinds library"},
		{"an exemption of another kind", exempt("kinds", "service"), "Changed (2)", "where it applies has changed", "scope: everywhere -> everywhere, except kinds service"},
		{"another rung", bound("rung", 6), "Changed (2)", "golangci-lint sixth: true warning (rung 1), now true warning (rung 6)", "setting: golangci-lint sixth: true warning (rung 1) -> golangci-lint sixth: true warning (rung 6)"},
		{"another run point", bound("run_point", "land"), "Changed (2)", "golangci-lint sixth: true warning (run point commit), now true warning (run point land)", ""},
		{"another key", bound("key", "seventh"), "Changed (2)", "golangci-lint seventh: true warning (key sixth), now true warning (key seventh)", ""},
		{"what fills it", bound("fills", "views"), "Changed (2)", `golangci-lint sixth: true warning (no fills), now true warning (fills "views")`, ""},
		{"a part it misses", bound("misses", "a call by reflection"), "Changed (2)", "golangci-lint sixth: true warning (no misses), now true warning (misses part of the rule)", "setting: golangci-lint sixth: true warning (no misses) -> golangci-lint sixth: true warning (misses part of the rule)"},
		{"a part it no longer misses", func(_, b map[string]any) { delete(b, "misses") }, "Changed (2)", "golangci-lint sixth: true warning (misses part of the rule), now true warning (no misses)", ""},
		{"another part it misses", bound("misses", "a call by reflection"), "Changed (2)", "golangci-lint sixth: true warning (misses part of the rule), now true warning (misses another part)", ""},
		{"another remedy", bound("remedy", "golangci-lint run --fix"), "Changed (1)", "", ""},
	} {
		pin := tagged(stdPin("1.0.0", ""), "kind:library")
		u := planned120(t, pin, pin, func(version string, book map[string]any, rules map[string]map[string]any) {
			twoKinds(book)
			rule := rules[lastRule]
			binding := map[string]any{"tool": "golangci-lint", "target": "go", "key": "sixth", "value": true, "severity": "warning", "rung": 1, "run_point": "commit"}
			rule["strength"], rule["bindings"] = "must", []any{binding}
			if c.name == "a part it no longer misses" || c.name == "another part it misses" {
				binding["misses"] = "a generated file"
			}
			if version == "1.2.0" {
				c.now(rule, binding)
			}
		})
		_, out := shownPlan(t, upWorld(t, u), u, "1.2.0")
		got, titles := under(out.Plan)
		lines, ok := got[c.title]
		if !ok {
			t.Errorf("%s: no %s in %q", c.name, c.title, titles)
			continue
		}
		want := lastRule + " (must, active): " + c.want
		if has := slices.Contains(lines, want); has != (c.want != "") {
			t.Errorf("%s: %s says\n%s\nwant\n%s", c.name, c.title, strings.Join(lines, "\n"), strings.TrimPrefix(changed, "\n")+c.want)
		}
		rules := slices.DeleteFunc(ruleChanges(out.Plan), func(s string) bool { return !strings.HasPrefix(s, "rule:"+lastRule+" ") })
		if (len(rules) > 0) != (c.want != "") || c.row != "" && !slices.Contains(rules, "rule:"+lastRule+" "+c.row) {
			t.Errorf("%s: the document says %q, want %q", c.name, rules, c.row)
		}
	}
}

// TestAPlanOfAMovedProjectHoldsNoHeadings: where another run moves the project
// after the plan is asked for, the plan is empty: the headings of the reading
// before are gone from it. Risk: a plan names changes that are made already.
// Planted: the headings of the last reading kept.
func TestAPlanOfAMovedProjectHoldsNoHeadings(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	u := planned120(t, pin, pin)
	w := upWorld(t, u)
	ch, r, err := projectPlanOf(t, w.Ports(), w, u, "1.2.0")
	if r != nil || err != nil {
		t.Fatal(r, err)
	}
	moved := heldAt(t, u, "1.2.0")
	moved[pinFile], moved[".git"] = stdPin("1.2.0", ""), "gitdir: elsewhere\n"
	w.Seed(upRepo, moved)
	out, _ := ch.Preview(t.Context())
	if !out.Nothing || len(out.Plan.Sections) > 0 || len(out.Plan.Delta.Changes) > 0 {
		t.Errorf("the plan of a project that is moved already is %+v", out)
	}
}
