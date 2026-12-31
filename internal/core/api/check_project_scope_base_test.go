package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	scopePinFile, scopeManifest = ".gragas/pin.json", "pkg/.gragas/manifest.json"
	scopeUnread                 = "whether the project's tags or a package's parts got fewer since the merge base was not checked: "
)

// scopePin is a pin of the parts, with the lines of skip.
func scopePin(parts, skip string) string {
	if skip != "" {
		skip = `"skip":[` + skip + `],`
	}
	return `{"format":1,"rulebooks":[{"name":"example","source":"book"}],` + skip + `"tags":[` + parts + `]}` + "\n"
}

// scopeCase is a project whose files changed from was to now since the merge
// base. A file that is "" is not there.
type scopeCase struct {
	was, now map[string]string
	links    map[string]string
	noBase   bool
	noRef    bool // no base ref is named, and a baselines file is there
	noGit    bool
	rules    []model.Rule // rules of the release besides
	book     []model.Rule // where set, the book's, over one with program kinds
}

func (c scopeCase) checked(t *testing.T) model.ProjectCheck {
	t.Helper()
	const both = `"part:go","part:ts"`
	index := map[string]string{"Taskfile.yml": taskfileGated, "pkg/a.go": "package pkg\n", scopePinFile: scopePin(both, "")}
	base := maps.Clone(index)
	maps.Copy(index, c.now)
	maps.Copy(base, c.was)
	gone := func(_, v string) bool { return v == "" }
	maps.DeleteFunc(index, gone)
	maps.DeleteFunc(base, gone)
	style := rule("ts.style.1", "active", "task", "gate")
	should := changed(rule("ts.style.2", "active", "task", "gate"), func(r *model.Rule) { r.Strength = model.Should })
	w, l := kindsProject(t, append(goRules(rule("go.errors.1", "active", "task", "gate"), style, should), c.rules...), index)
	if c.book != nil {
		w, l = kindsProject(t, goRules(c.book...), index)
	}
	pin, err := project.ParsePin(w.Ports().FileNames, scopePinFile, []byte(index[scopePinFile]))
	if err != nil {
		t.Fatal(err)
	}
	l.Pin = pin
	a := packages()
	if !c.noGit {
		repo := porttest.Repo{Index: index, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}}
		if !c.noBase {
			repo.Bases[[2]string{"origin/main", "HEAD"}] = "c0"
			repo.Heads = map[string]porttest.Rev{"base": {Commit: "c0", Files: base, Links: c.links}}
		}
		w.SeedRepo(w.root, repo)
		a.BaseRef = "origin/main"
		a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	}
	if c.noRef {
		a.BaseRef = ""
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestATagThatWentWithNoBaseRefNamedIsSaidNotCompared: a row on another
// comparison that was not made says nothing of the tags, so it does not stand
// for the line that says nothing was compared.
// Risk: a project loses a tag and no line says that its
// tags were not compared.
func TestATagThatWentWithNoBaseRefNamedIsSaidNotCompared(t *testing.T) {
	t.Parallel()
	got := messages(scopeCase{noRef: true, now: map[string]string{scopePinFile: scopePin(`"part:go"`, "")}}.checked(t))
	for _, want := range []string{"what judged a must rule at the merge base was not compared: "} {
		if n := len(slices.DeleteFunc(slices.Clone(got), func(m string) bool { return !strings.HasPrefix(m, want) })); n != 1 {
			t.Errorf("%d rows start %q, want one: %q", n, want, got)
		}
	}
}

// lost are the findings of a scope that got narrower.
func lost(p model.ProjectCheck) []model.GateFinding {
	return slices.DeleteFunc(slices.Clone(p.Findings), func(f model.GateFinding) bool { return !strings.Contains(f.Msg, "out of play") })
}

// TestAScopeThatGotNarrowerSinceTheMergeBaseIsAFinding: a pin's tag or a
// package's part that is gone since the merge base, and took must rules with
// it, is one finding for the pin and one for each package, until a line of skip
// answers for the tag.
// Risk: a change takes a part out of the pin and the check goes green.
func TestAScopeThatGotNarrowerSinceTheMergeBaseIsAFinding(t *testing.T) {
	t.Parallel()
	const goOnly, both = `"part:go"`, `"part:go","part:ts"`
	const line, inPkg = `{"tag":"part:ts","reason":"No TypeScript is left."}`, `{"tag":"part:ts","in":["pkg"],"reason":"No TypeScript is left."}`
	narrow, wide := jsonLine("format: 1\nparts: [go]\n"), jsonLine("format: 1\nparts: [go, ts]\n")
	for name, c := range map[string]struct {
		scopeCase
		in    []string // the entities of the findings
		notes string   // a row that starts so, "" for no row of the comparison
	}{
		"nothing changed":                      {},
		"the pin":                              {scopeCase{now: map[string]string{scopePinFile: scopePin(goOnly, "")}}, []string{scopePinFile}, ""},
		"the pin, with the line":               {scopeCase{now: map[string]string{scopePinFile: scopePin(goOnly, line)}}, nil, ""},
		"the pin, line for the folder":         {scopeCase{now: map[string]string{scopePinFile: scopePin(goOnly, inPkg)}}, []string{scopePinFile}, ""},
		"the pin, its rule left out by its id": {scopeCase{now: map[string]string{scopePinFile: scopePin(goOnly, `{"rule":"ts.style.1","reason":"Not here."}`)}}, nil, ""},
		"a tag no must rule has": {scopeCase{was: map[string]string{scopePinFile: scopePin(both+`,"part:gone"`, "")}},
			nil, ""},
		"a tag added": {scopeCase{was: map[string]string{scopePinFile: scopePin(goOnly, "")}}, nil, ""},
		"no pin at the base": {scopeCase{was: map[string]string{scopePinFile: ""},
			now: map[string]string{scopePinFile: scopePin(goOnly, "")}}, nil, ""},
		"the pin, a package left as it was": {scopeCase{was: map[string]string{scopeManifest: narrow},
			now: map[string]string{scopeManifest: narrow, scopePinFile: scopePin(goOnly, "")}}, []string{scopePinFile}, ""},
		"a manifest narrowed": {scopeCase{was: map[string]string{scopeManifest: wide}, now: map[string]string{scopeManifest: narrow}},
			[]string{"pkg"}, ""},
		"a manifest added to a folder that was there": {scopeCase{now: map[string]string{scopeManifest: narrow}}, []string{"pkg"}, ""},
		"a manifest, with its line": {scopeCase{now: map[string]string{scopeManifest: narrow, scopePinFile: scopePin(both, inPkg)}},
			nil, ""},
		"a manifest, with a line of another folder": {scopeCase{now: map[string]string{scopeManifest: narrow, "other/a.go": "package other\n",
			"other/.gragas/manifest.json": narrow, scopePinFile: scopePin(both, strings.ReplaceAll(inPkg, "pkg", "other"))},
			was: map[string]string{"other/a.go": "package other\n"}}, []string{"pkg"}, ""},
		"a manifest that stays": {scopeCase{was: map[string]string{scopeManifest: narrow}, now: map[string]string{scopeManifest: narrow}}, nil, ""},
		"a manifest taken out":  {scopeCase{was: map[string]string{scopeManifest: narrow}}, nil, ""},
		"a new package": {scopeCase{was: map[string]string{"pkg/a.go": ""}, now: map[string]string{scopeManifest: narrow}},
			nil, "pkg: a package whose folder is new since the merge base: its manifest leaves out part:ts, so 1 must rule "},
		"the pin and a package": {scopeCase{was: map[string]string{scopeManifest: wide},
			now: map[string]string{scopeManifest: narrow, scopePinFile: scopePin(goOnly, "")}}, []string{scopePinFile}, ""},
		"the pin a link at the base": {scopeCase{was: map[string]string{scopePinFile: ""}, links: map[string]string{scopePinFile: "../pin.json"},
			now: map[string]string{scopePinFile: scopePin(goOnly, "")}}, nil, scopeUnread},
		"the pin refused at the base": {scopeCase{was: map[string]string{scopePinFile: "nope\n"},
			now: map[string]string{scopePinFile: scopePin(goOnly, "")}}, nil, scopeUnread},
		"a manifest refused at the base": {scopeCase{was: map[string]string{scopeManifest: "nope\n"}, now: map[string]string{scopeManifest: narrow}},
			nil, scopeUnread},
		"no merge base": {scopeCase{noBase: true, now: map[string]string{scopePinFile: scopePin(goOnly, "")}},
			nil, "whether a file set or a check of the project's was taken out, or its tags or a package's parts got fewer, since the merge base was not checked: "},
		"no git": {scopeCase{noGit: true, now: map[string]string{scopePinFile: scopePin(goOnly, "")}}, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.checked(t)
			var in []string
			for _, f := range lost(got) {
				in = append(in, f.Entity)
				if !strings.Contains(f.Msg, "part:ts") || !strings.Contains(f.Msg, "1 must rule ") || !strings.Contains(f.Fix, `{"tag": "part:ts"`) {
					t.Errorf("finding = %+v, want the tag, the count and the line to write", f)
				}
			}
			if !slices.Equal(in, c.in) {
				t.Errorf("findings of %q, want %q: %+v", in, c.in, got.Findings)
			}
			var rows []string
			for _, m := range messages(got) {
				if strings.Contains(m, "got fewer") || strings.Contains(m, "folder is new since") {
					rows = append(rows, m)
				}
			}
			if c.notes == "" && len(rows) != 0 || c.notes != "" && (len(rows) != 1 || !strings.HasPrefix(rows[0], c.notes)) {
				t.Errorf("rows = %q, want one that starts %q", rows, c.notes)
			}
		})
	}
}

// TestAKindTakenOutThatLetsAnExemptionHoldIsAFinding: with fewer kinds an
// exemption can begin to hold, and a must rule it lifts is out of play.
func TestAKindTakenOutThatLetsAnExemptionHoldIsAFinding(t *testing.T) {
	t.Parallel()
	r := rule("go.errors.4", "active", "task", "gate")
	r.Exemptions = []model.Exemption{{Kinds: []string{"service"}, Reason: "It only answers."}}
	got := scopeCase{
		book: []model.Rule{r},
		was:  map[string]string{scopePinFile: scopePin(`"part:go","kind:cli","kind:service"`, "")},
		now:  map[string]string{scopePinFile: scopePin(`"part:go","kind:service"`, "")},
	}.checked(t)
	if f := lost(got); len(f) != 1 || !strings.Contains(f[0].Msg, "kind:cli") || !strings.Contains(f[0].Msg, "1 must rule ") {
		t.Errorf("findings = %+v, want one that names kind:cli and counts the rule", got.Findings)
	}
}

// TestASkipOfATagSaysWhatItLeavesOut: a line of a tag still in play is
// refused, one past its until is a finding and answers for nothing, and one
// that answers is listed.
// Risk: a line stays after its tag came back, or a loss outlives its line.
func TestASkipOfATagSaysWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	const goOnly, both, orphaned, expired = `"part:go"`, `"part:go","part:ts"`, model.GateOrphanedWaiver, model.GateExpiredWaiver
	for name, c := range map[string]struct {
		parts, line string
		kind        model.GateKind
		lost        int
		listed      bool
	}{
		"out":                     {goOnly, `{"tag":"part:ts","reason":"None left."}`, "", 0, true},
		"out, for now":            {goOnly, `{"tag":"part:ts","reason":"None left.","owner":"core","until":"2026-11-22"}`, "", 0, true},
		"still in play":           {both, `{"tag":"part:ts","reason":"None left."}`, orphaned, 0, false},
		"still in play in pkg":    {both, `{"tag":"part:ts","in":["pkg"],"reason":"None left."}`, orphaned, 0, false},
		"past its until":          {goOnly, `{"tag":"part:ts","reason":"None left.","owner":"core","until":"2026-11-21"}`, expired, 1, false},
		"a folder that is no one": {goOnly, `{"tag":"part:ts","in":["nope"],"reason":"None left."}`, orphaned, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := scopeCase{now: map[string]string{scopePinFile: scopePin(c.parts, c.line)}}.checked(t)
			var kinds []model.GateKind
			for _, f := range got.Findings {
				if f.Entity == "skip of part:ts" {
					kinds = append(kinds, f.Kind)
				}
			}
			if c.kind == "" && len(kinds) != 0 || c.kind != "" && !slices.Equal(kinds, []model.GateKind{c.kind}) {
				t.Errorf("findings of the line = %v, want %q", kinds, c.kind)
			}
			if n := len(lost(got)); n != c.lost {
				t.Errorf("%d findings of the scope, want %d", n, c.lost)
			}
			if said := slices.ContainsFunc(got.Exempt, func(m string) bool { return strings.HasPrefix(m, "skip of part:ts") }); said != c.listed {
				t.Errorf("exempt = %q, want the line listed: %v", got.Exempt, c.listed)
			}
		})
	}
}

// TestATagAddedThatLiftsMustRulesIsALine: a kind added since the merge base
// whose exemptions lift must rules is one line, for the pin or for the package
// that took it, with its name and their number; it is no finding, asks for no
// line of skip and changes nothing of how the check ends.
// Risk: a project adds a kind, must rules go quiet and nobody is told.
func TestATagAddedThatLiftsMustRulesIsALine(t *testing.T) {
	t.Parallel()
	const cli, two = `"part:go","part:ts","kind:cli"`, `"part:go","part:ts","kind:cli","kind:library"`
	pin := func(tags string) map[string]string { return map[string]string{scopePinFile: scopePin(tags, "")} }
	with := func(files map[string]string, kinds string) map[string]string {
		files[scopeManifest] = jsonLine("format: 1\nparts: [go, ts]\nkinds: [" + kinds + "]\n")
		return files
	}
	const lib, binary = `"part:go","part:ts","kind:library"`, cli + `,"concern:go.errors"`
	exempt := func(id string, e model.Exemption) model.Rule {
		return changed(rule(id, "active", "task", "gate"), func(r *model.Rule) { r.Exemptions = []model.Exemption{e} })
	}
	// an exemption by kind holds only where it covers every declared kind, so a
	// kind lifts a rule in place of another, which is a finding of its own
	rules := goRules(
		exempt("go.errors.2", model.Exemption{Tags: []string{"concern:go.errors"}, Reason: "It has no main."}),
		exempt("go.errors.5", model.Exemption{Kinds: []string{"library"}, Reason: "It has no main."}))
	for name, c := range map[string]struct {
		scopeCase
		want []string
		lost int
	}{
		"nothing changed":                      {scopeCase{was: pin(two), now: pin(two)}, nil, 0},
		"a tag added":                          {scopeCase{was: pin(cli), now: pin(binary)}, []string{scopePinFile + ": concern:go.errors is new since the merge base, and 1 must rule that was in play is not with it"}, 0},
		"a kind added beside one not exempted": {scopeCase{was: pin(cli), now: pin(two)}, nil, 0},
		"a tag of no rule":                     {scopeCase{was: pin(cli), now: pin(cli + `,"kind:service"`)}, nil, 0},
		"a kind of a package": {scopeCase{was: with(pin(two), "cli"), now: with(pin(two), "library")},
			[]string{"pkg: kind:library is new since the merge base, and 1 must rule that was in play is not with it"}, 1},
		"the pin's and a package's": {scopeCase{was: with(pin(cli), "cli"), now: with(pin(lib), "library")},
			[]string{scopePinFile + ": kind:library is new since the merge base, and 1 must rule that was in play is not with it"}, 1},
		"no merge base": {scopeCase{noBase: true, now: pin(two)}, nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.rules = rules
			got := c.checked(t)
			said := slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool { return !strings.Contains(n.Msg, "is new since the merge base") })
			var msgs []string
			for _, n := range said {
				msgs = append(msgs, n.Msg)
				if n.Tool != "" || n.Contract {
					t.Errorf("the line %+v ends the run", n)
				}
			}
			if !slices.Equal(msgs, c.want) {
				t.Errorf("lines = %q, want %q", msgs, c.want)
			}
			if f := lost(got); len(f) != c.lost {
				t.Errorf("findings of the scope = %+v, want %d", f, c.lost)
			}
		})
	}
}

// takePin is scopePin of both parts whose entry holds take, "" for none.
func takePin(take, skip string) string {
	pin := scopePin(`"part:go","part:ts"`, skip)
	if take != "" {
		pin = strings.Replace(pin, `"source":"book"`, `"source":"book","take":[`+take+`]`, 1)
	}
	return pin
}

// TestATakeThatDropsAMustRuleIsAFinding: a must rule that the merge base took
// and the pin no longer takes is a finding, unless a line of skip answers, and
// a line of take removed or narrowed later is one again.
// Risk: a project shortens its take and must rules go quiet.
func TestATakeThatDropsAMustRuleIsAFinding(t *testing.T) {
	t.Parallel()
	const all, goOnly = `{"rule":"go.errors.1"},{"rule":"ts.style.1"}`, `{"rule":"go.errors.1"}`
	const skip = `{"rule":"ts.style.1","reason":"Not ours."}`
	for name, c := range map[string]struct {
		was, now, skip string
		dropped        bool
	}{
		"dropped":                    {"", goOnly, "", true},
		"dropped, answered":          {"", goOnly, skip, false},
		"a line removed":             {all, goOnly, "", true},
		"a line narrowed":            {all, goOnly + `,{"rule":"ts.style.1","in":["pkg"]}`, "", true},
		"the same take":              {goOnly, goOnly, "", false},
		"taken more than it was":     {goOnly, all, "", false},
		"the take taken out, so all": {goOnly, "", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := scopeCase{
				was: map[string]string{scopePinFile: takePin(c.was, "")},
				now: map[string]string{scopePinFile: takePin(c.now, c.skip)},
			}.checked(t)
			dropped := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return strings.Contains(f.Msg, "no longer takes") && strings.Contains(f.Msg, "ts.style.1")
			})
			if dropped != c.dropped {
				t.Errorf("findings = %+v, want the dropped rule: %v", got.Findings, c.dropped)
			}
			if c.skip != "" && !slices.ContainsFunc(got.Exempt, func(m string) bool { return strings.HasPrefix(m, "skip of ts.style.1") }) {
				t.Errorf("exempt = %q, want the line listed", got.Exempt)
			}
		})
	}
}

// TestALineThatNamesNothingIsAFinding: a line of take or skip that names a
// subject or rule the release lacks is a finding.
// Risk: a mistyped subject takes or leaves out nothing and nobody is told.
func TestALineThatNamesNothingIsAFinding(t *testing.T) {
	t.Parallel()
	pin := takePin(`{"rule":"go.errors.1"},{"rule":"ts.style.1"},{"subject":"nothing"}`, `{"subject":"nowhere","reason":"None."}`)
	got := scopeCase{was: map[string]string{scopePinFile: pin}, now: map[string]string{scopePinFile: pin}}.checked(t)
	for _, entity := range []string{"take of subject nothing", "skip of subject nowhere"} {
		if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Entity == entity && f.Kind == model.GateOrphanedWaiver }) {
			t.Errorf("no finding for %s: %+v", entity, got.Findings)
		}
	}
}

// TestATagAndATakeThatDropTheSameRuleSayIt: a must rule whose tag and whose
// line of take go in one change is the lost tag's finding, which the tag's line
// of skip answers.
// Risk: each comparison leaves the rule to the other and it goes quiet.
func TestATagAndATakeThatDropTheSameRuleSayIt(t *testing.T) {
	t.Parallel()
	const all, goOnly = `{"rule":"go.errors.1"},{"rule":"ts.style.1"}`, `{"rule":"go.errors.1"}`
	const line, inPkg = `{"tag":"part:ts","reason":"None left."}`, `{"tag":"part:ts","in":["pkg"],"reason":"None left."}`
	narrow, wide := jsonLine("format: 1\nparts: [go]\n"), jsonLine("format: 1\nparts: [go, ts]\n")
	without := func(take, skip string) string {
		return strings.Replace(takePin(take, skip), `,"part:ts"`, "", 1)
	}
	for name, c := range map[string]struct {
		scopeCase
		in []string
	}{
		"both from all": {scopeCase{now: map[string]string{scopePinFile: without(goOnly, "")}}, []string{scopePinFile}},
		"both from a take": {scopeCase{was: map[string]string{scopePinFile: takePin(all, "")},
			now: map[string]string{scopePinFile: without(goOnly, "")}}, []string{scopePinFile}},
		"both, with the tag's line": {scopeCase{now: map[string]string{scopePinFile: without(goOnly, line)}}, nil},
		"a package's part and the take": {scopeCase{was: map[string]string{scopeManifest: wide},
			now: map[string]string{scopeManifest: narrow, scopePinFile: takePin(goOnly, "")}}, []string{"pkg"}},
		"a package's, with the tag's line": {scopeCase{was: map[string]string{scopeManifest: wide},
			now: map[string]string{scopeManifest: narrow, scopePinFile: takePin(goOnly, inPkg)}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.checked(t)
			var in []string
			for _, f := range lost(got) {
				in = append(in, f.Entity)
			}
			if !slices.Equal(in, c.in) {
				t.Errorf("findings of %q, want %q: %+v", in, c.in, got.Findings)
			}
		})
	}
}

// TestARuleNotTakenIsNotAskedFor: check asks no config for a rule the pin does
// not take, and asks for one taken in a folder in that folder alone.
// Risk: a project with a take is red for each rule it left in the rulebook.
func TestARuleNotTakenIsNotAskedFor(t *testing.T) {
	t.Parallel()
	const bare = "version: '3'\ntasks: {}\n"
	const goOnly, inPkg = `{"rule":"go.errors.1"}`, `{"rule":"go.errors.1"},{"rule":"ts.style.1","in":["pkg"]}`
	manifest := jsonLine("format: 1\nparts: [go, ts]\n")
	for name, c := range map[string]struct {
		take  string
		files map[string]string
		asked []string // the files whose findings name ts.style.1
	}{
		"taken":     {"", map[string]string{"Taskfile.yml": bare}, []string{"Taskfile.yml"}},
		"not taken": {goOnly, map[string]string{"Taskfile.yml": bare}, nil},
		"taken in pkg only": {inPkg, map[string]string{"Taskfile.yml": bare, "pkg/Taskfile.yml": bare, scopeManifest: manifest},
			[]string{"pkg/Taskfile.yml"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := maps.Clone(c.files)
			files[scopePinFile] = takePin(c.take, "")
			got := scopeCase{was: files, now: files}.checked(t)
			var asked []string
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "ts.style.1") {
					asked = append(asked, f.File)
				}
			}
			slices.Sort(asked)
			if asked = slices.Compact(asked); !slices.Equal(asked, c.asked) {
				t.Errorf("asked in %q, want %q: %+v", asked, c.asked, got.Findings)
			}
		})
	}
}

// TestARuleNotTakenIsInNoCountOfTheHolds: the record of holds, and the list,
// count a rule the pin does not take neither as held nor as open.
// Risk: status says a rule is open beside the same rule counted as not taken.
func TestARuleNotTakenIsInNoCountOfTheHolds(t *testing.T) {
	t.Parallel()
	bare := map[string]string{"Taskfile.yml": "version: '3'\ntasks: {}\n"}
	for name, c := range map[string]struct {
		take string
		open bool
	}{"taken": {"", true}, "not taken": {`{"rule":"go.errors.1"}`, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := maps.Clone(bare)
			files[scopePinFile] = takePin(c.take, "")
			got := scopeCase{was: files, now: files}.checked(t)
			if got.Holds == nil {
				t.Fatalf("no record of holds: %q", messages(got))
			}
			if open := slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool { return o.Rule == "ts.style.1" }); open != c.open {
				t.Errorf("open = %+v, want ts.style.1 there: %v", got.Holds.Open, c.open)
			}
			if listed := slices.ContainsFunc(got.Listed, func(r model.ListedRule) bool { return r.Rule == "ts.style.1" }); listed != c.open {
				t.Errorf("listed = %+v, want ts.style.1 there: %v", got.Listed, c.open)
			}
		})
	}
}

// TestAPackagePinsTagsAreHeldToTheMergeBase: a must rule lost by a package's
// tag, or by a pin that went with its tags, is a finding, as with a manifest;
// a manifest that became a pin with the same tags is none.
// Risk: a change takes a tag out of a package's pin, or the pin out, and the
// check goes green.
func TestAPackagePinsTagsAreHeldToTheMergeBase(t *testing.T) {
	t.Parallel()
	const own, below = "pkg/.gragas/pin.json", "pkg/sub/.gragas/pin.json"
	const goOnly = `{"format":1,"tags":["part:go"]}` + "\n"
	const both = `{"format":1,"tags":["part:go","part:ts"]}` + "\n"
	narrow := jsonLine("format: 1\nparts: [go]\n")
	sub := func(m map[string]string) map[string]string {
		m["pkg/sub/a.go"] = "package sub\n"
		return m
	}
	for name, c := range map[string]struct {
		scopeCase
		in    []string
		notes string
	}{
		"a tag gone":                 {scopeCase{was: map[string]string{own: both}, now: map[string]string{own: goOnly}}, []string{"pkg"}, ""},
		"tags where there were none": {scopeCase{now: map[string]string{own: goOnly}}, []string{"pkg"}, ""},
		"a manifest that became a pin with its tags": {scopeCase{was: map[string]string{scopeManifest: narrow},
			now: map[string]string{own: goOnly}}, nil, ""},
		"a manifest that became a pin with fewer": {scopeCase{was: map[string]string{scopeManifest: jsonLine("format: 1\nparts: [go, ts]\n")},
			now: map[string]string{own: goOnly}}, []string{"pkg"}, ""},
		"a pin that became a manifest with fewer": {scopeCase{was: map[string]string{own: both},
			now: map[string]string{scopeManifest: narrow}}, []string{"pkg"}, ""},
		"a pin that went with its tags": {scopeCase{was: sub(map[string]string{own: goOnly, below: both}),
			now: sub(map[string]string{own: goOnly})}, []string{"pkg/sub"}, ""},
		"a new package": {scopeCase{was: map[string]string{"pkg/a.go": ""}, now: map[string]string{own: goOnly}},
			nil, "pkg: a package whose folder is new since the merge base: its pin leaves out part:ts, so 1 must rule "},
		"a pin not read at the base": {scopeCase{was: map[string]string{own: `{"format":1,"tags":["part:go"],"x":1}` + "\n"},
			now: map[string]string{own: goOnly}}, nil, scopeUnread},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.checked(t)
			var in []string
			for _, f := range lost(got) {
				in = append(in, f.Entity)
			}
			if !slices.Equal(in, c.in) {
				t.Errorf("findings of %q, want %q: %+v", in, c.in, got.Findings)
			}
			var rows []string
			for _, m := range messages(got) {
				if strings.Contains(m, "got fewer") || strings.Contains(m, "folder is new since") {
					rows = append(rows, m)
				}
			}
			if c.notes == "" && len(rows) != 0 || c.notes != "" && (len(rows) != 1 || !strings.HasPrefix(rows[0], c.notes)) {
				t.Errorf("rows = %q, want one that starts %q", rows, c.notes)
			}
		})
	}
}
