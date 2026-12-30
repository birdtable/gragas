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
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate"), style, should), index, "go")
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
		a.BaseRef, a.Files.Baselines = "", "baselines.json"
		l.Records.Baselines.Baselines = []model.Baseline{{ID: "b", Rule: "go.errors.1", Tool: "task"}}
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
// Risk: a project with a baselines file loses a tag and no line says that its
// tags were not compared.
func TestATagThatWentWithNoBaseRefNamedIsSaidNotCompared(t *testing.T) {
	t.Parallel()
	got := messages(scopeCase{noRef: true, now: map[string]string{scopePinFile: scopePin(`"part:go"`, "")}}.checked(t))
	for _, want := range []string{"whether a baseline grew since the merge base was not checked: ", "what judged a must rule at the merge base was not compared: "} {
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
