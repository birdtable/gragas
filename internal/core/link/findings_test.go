package link_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// fdTool is the made-up tool every fact below names; no tool of the world is
// called so.
const fdTool = "zq-tool"

// fdRule is a rule of strength s and status st binding fdTool at rung 1.
func fdRule(id string, s model.Strength, st model.Status) model.Rule {
	return model.Rule{ID: model.RuleID(id), Strength: s, Status: st,
		Bindings: []model.Binding{{Tool: fdTool, Target: "code", Key: "k-" + id, Value: true, Severity: model.SeverityError, Rung: 1}}}
}

// fdBook is two active must rules binding fdTool, a should rule and a may
// rule, both planned.
func fdBook() model.Book {
	return model.Book{Rules: []model.Rule{
		fdRule("x.a.1", model.Must, model.Active), fdRule("x.a.2", model.Must, model.Active),
		fdRule("x.a.3", model.Should, model.Proposed), fdRule("x.a.4", model.May, model.Proposed),
	}}
}

// fdConflict is a conflict on fdTool's entry k between x.a.1 and x.a.2,
// settled for x.a.2 when winner.
func fdConflict(winner bool) model.Conflict {
	c := model.Conflict{Entry: model.EntryRef{Tool: fdTool, Target: "code", Key: "k"}, Differs: []string{model.DiffValue},
		Sides: []model.ConflictSide{{Rule: "x.a.1"}, {Rule: "x.a.2"}}}
	if winner {
		c.Winner = "x.a.2"
	}
	return c
}

// fdPlanned is the coverage row of a planned rule with zero-by z.
func fdPlanned(id, z string) model.CoverRule {
	return model.CoverRule{Rule: model.RuleID(id), Standing: model.StandingPlanned, ZeroBy: z}
}

// TestAZeroByFindingOfAMustThatOnlyWarnsSaysToSetItAtError: the rule has a
// binding, so the advice is not to add one.
func TestAZeroByFindingOfAMustThatOnlyWarnsSaysToSetItAtError(t *testing.T) {
	t.Parallel()
	r := fdRule("x.a.1", model.Must, model.Active)
	r.Bindings[0].Severity = model.SeverityWarning
	got := link.Findings(link.Facts{Book: model.Book{Rules: []model.Rule{r}}, Today: "2026-11-17",
		Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.1", "2025-01-01")}}})
	want := "set a binding of the rule x.a.1 at severity error"
	if len(got) != 1 || got[0].Kind != model.GateZeroBy || got[0].Fix != want {
		t.Errorf("the findings are %+v, want one zero-by finding with the fix %q", got, want)
	}
}

// kindsOf are the kinds of fs, in order.
func kindsOf(fs []model.GateFinding) []model.GateKind {
	out := make([]model.GateKind, len(fs))
	for i, f := range fs {
		out[i] = f.Kind
	}
	return out
}

// TestEachLinkFindingHasAPlantAndACleanControl (gates.plants.1): each kind
// is made by its planted fact, with the rule it concerns and its plan's
// command, and its clean control makes none. Risk: a finding that never
// fires, or one that fires on a book with nothing wrong.
func TestEachLinkFindingHasAPlantAndACleanControl(t *testing.T) {
	t.Parallel()
	today := "2026-11-17"
	cases := []struct {
		name         string
		plant, clean link.Facts
		kind         model.GateKind
		rule         model.RuleID
		fix          string
	}{
		{"an open conflict, and one a decision settled",
			link.Facts{Conflicts: []model.Conflict{fdConflict(false)}}, link.Facts{Conflicts: []model.Conflict{fdConflict(true)}},
			model.GateConflict, "x.a.1", "change the bindings list of x.a.1, or record a decision in decisions.jsonl"},
		{"a should rule past its zero-by, and one due today",
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", "2026-11-16")}}},
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", today)}}},
			model.GateZeroBy, "x.a.3", "add a binding under bindings in the rule x.a.3"},
		{"a should rule past its zero-by, and one with no zero-by",
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", "2025-01-01")}}},
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", "")}}},
			model.GateZeroBy, "x.a.3", "add a binding under bindings in the rule x.a.3"},
		{"a should rule past its zero-by, and a may rule past its own",
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", "2025-01-01")}}},
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.4", "2025-01-01")}}},
			model.GateZeroBy, "x.a.3", "add a binding under bindings in the rule x.a.3"},
		{"a should rule past its zero-by, and one a binding holds",
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", "2025-01-01")}}},
			link.Facts{Coverage: model.Coverage{Rules: []model.CoverRule{{Rule: "x.a.3", Standing: model.StandingPlanned, Held: true, ZeroBy: "2025-01-01"}}}},
			model.GateZeroBy, "x.a.3", "add a binding under bindings in the rule x.a.3"},
		{"an unmapped upstream entry, and none",
			link.Facts{Coverage: model.Coverage{Unmapped: []model.CoverUnmapped{{Tool: fdTool, Entry: "e1"}}}}, link.Facts{},
			model.GateUnmapped, "", "add a binding to " + fdTool + " e1 under bindings in the rule that explains it"},
		{"an unserved bound tool, and an unserved tool no active rule binds",
			link.Facts{Unserved: []string{fdTool}}, link.Facts{Unserved: []string{"zq-other"}},
			model.GateNoAdapter, "x.a.1", "gragas plugin add <folder>, with a plugin of " + fdTool},
		{"a target the tool's plugin does not serve, and none",
			link.Facts{UnservedTargets: []link.UnservedTarget{{Rule: "x.a.1", Tool: fdTool, Target: "code"}}}, link.Facts{},
			model.GateNoAdapter, "x.a.1", "in the bindings of x.a.1, name a target the plugin of " + fdTool + " serves"},
		{"a tested version out of range, and an unbound tool's",
			link.Facts{OutOfRange: []link.Range{{Tool: fdTool, Tested: "9.0.0", Served: ">=1 <2"}}},
			link.Facts{OutOfRange: []link.Range{{Tool: "zq-other", Tested: "9.0.0", Served: ">=1 <2"}}},
			model.GateOutOfRange, "x.a.1", "gragas plugin upgrade <source> <name>, to a plugin that serves " + fdTool + " 9.0.0"},
		{"a stale preset, and none",
			link.Facts{Stale: []link.StalePreset{{Tool: fdTool, Path: "presets/" + fdTool + "/a.conf", First: "line 2 differs"}}}, link.Facts{},
			model.GatePreset, "", "gragas preset --apply"},
		{"a list read before the tested version, and one read at it",
			oldList("0.9.0"), oldList("1.0.0"), model.GateOldList, "", "gragas preset --apply"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for _, f := range []*link.Facts{&c.plant, &c.clean} {
				tested := f.Book.Identity.Tested
				f.Book, f.Today = fdBook(), today
				f.Book.Identity.Tested = tested
			}
			got := link.Findings(c.plant)
			if len(got) == 0 || got[0].Kind != c.kind || got[0].Rule != c.rule || got[0].Fix != c.fix || got[0].Msg == "" || got[0].Entity == "" {
				t.Errorf("the plant made %+v, want a %q finding on %q with the fix %q", got, c.kind, c.rule, c.fix)
			}
			for _, f := range got {
				if f.Kind != c.kind {
					t.Errorf("the plant also made a %q finding: %+v", f.Kind, f)
				}
			}
			if clean := link.Findings(c.clean); len(clean) != 0 {
				t.Errorf("the clean control made %+v", clean)
			}
		})
	}
}

// TestALinkFindingOfABoundToolIsOnePerRuleThatBindsIt: an unserved or out of
// range tool is a finding for each active rule binding it, and none for a
// proposed one, whose entries reach no preset yet.
func TestALinkFindingOfABoundToolIsOnePerRuleThatBindsIt(t *testing.T) {
	t.Parallel()
	got := link.Findings(link.Facts{Book: fdBook(), Unserved: []string{fdTool},
		OutOfRange: []link.Range{{Tool: fdTool, Tested: "9", Served: "1"}}})
	var rules []model.RuleID
	for _, f := range got {
		rules = append(rules, f.Rule)
	}
	if want := []model.RuleID{"x.a.1", "x.a.2", "x.a.1", "x.a.2"}; !slices.Equal(rules, want) {
		t.Errorf("the findings concern %v, want %v", rules, want)
	}
}

// TestTheLinkFindingsComeInTheOrderOfTheirKinds: every kind planted at once
// comes back grouped in the order of model.LinkKinds, whatever the order of
// the facts.
func TestTheLinkFindingsComeInTheOrderOfTheirKinds(t *testing.T) {
	t.Parallel()
	got := link.Findings(allPlanted(fdTool))
	if k := slices.Compact(kindsOf(got)); !slices.Equal(k, model.LinkKinds()) {
		t.Errorf("the kinds come as %v, want %v", k, model.LinkKinds())
	}
}

// oldList is a list of fdTool read at version, with 1.0.0 the tested one.
func oldList(version string) link.Facts {
	return link.Facts{Book: model.Book{Identity: model.RulebookIdentity{Tested: &model.Tested{Tools: []model.Version{{Name: fdTool, Version: "1.0.0"}}}}},
		Lists: map[string]model.Upstream{fdTool: {Tool: fdTool, ToolVersion: version}}}
}

// allPlanted is a fact of every kind, each naming tool.
func allPlanted(tool string) link.Facts {
	b := fdBook()
	for i := range b.Rules {
		b.Rules[i].Bindings[0].Tool = tool
	}
	c := fdConflict(false)
	c.Entry.Tool = tool
	b.Identity.Tested = oldList("").Book.Identity.Tested
	b.Identity.Tested.Tools[0].Name = tool
	return link.Facts{Book: b, Today: "2026-11-17",
		Lists:           map[string]model.Upstream{tool: {Tool: tool, ToolVersion: "0.9.0"}},
		Stale:           []link.StalePreset{{Tool: tool, Path: "presets/" + tool + "/a.conf", First: "line 1 differs"}},
		OutOfRange:      []link.Range{{Tool: tool, Tested: "9.0.0", Served: ">=1 <2"}},
		Unserved:        []string{tool},
		UnservedTargets: []link.UnservedTarget{{Rule: "x.a.2", Tool: tool, Target: "code"}},
		Coverage: model.Coverage{Rules: []model.CoverRule{fdPlanned("x.a.3", "2025-01-01")},
			Unmapped: []model.CoverUnmapped{{Tool: tool, Entry: "e1"}}},
		Conflicts: []model.Conflict{c},
		Refused: []link.PluginRefusal{{Tool: tool, Entry: link.Entry{Rules: []model.RuleID{"x.a.1"},
			Binding: model.Binding{Tool: tool, Target: "code", Key: "e1"}}, Path: "/entries/0", Says: "no"}}}
}

// TestTheLinkListingNamesNoToolOfItsOwn (arch.ports.2): every kind planted
// with one made-up tool, then with another, gives the same texts once the
// one is read as the other: each tool's name in the listing comes from the
// facts, and none is the link's own.
func TestTheLinkListingNamesNoToolOfItsOwn(t *testing.T) {
	t.Parallel()
	one, two := link.Findings(allPlanted("zq-one")), link.Findings(allPlanted("zq-two"))
	if len(one) != len(two) || len(one) == 0 {
		t.Fatalf("%d and %d findings", len(one), len(two))
	}
	for i := range one {
		for _, s := range [][2]string{{one[i].Entity, two[i].Entity}, {one[i].Msg, two[i].Msg}, {one[i].Fix, two[i].Fix}, {one[i].File, two[i].File}} {
			if strings.ReplaceAll(s[0], "zq-one", "zq-two") != s[1] {
				t.Errorf("%q is %q with another tool", s[0], s[1])
			}
		}
	}
}

// TestTheLinkFindingTextsAreStable: the bind journey reads these texts,
// so each kind's message is pinned here, word for word.
func TestTheLinkFindingTextsAreStable(t *testing.T) {
	t.Parallel()
	want := []string{
		"zq-tool code: k is set differently by x.a.1 and x.a.2 (value), so neither binding ships",
		"x.a.3 is a should rule no effective binding holds, and its zero-by 2025-01-01 has passed",
		"zq-tool's upstream set holds e1, which no rule explains",
		"x.a.1 binds zq-tool, and no installed plugin writes a preset for it, so its entries reach no preset",
		"x.a.2 binds zq-tool, and no installed plugin writes a preset for it, so its entries reach no preset",
		"x.a.2 binds zq-tool at code, which its installed plugin does not serve, so its entries there reach no preset",
		"x.a.1 binds zq-tool, and the tested set names zq-tool 9.0.0, outside the tool versions >=1 <2 its plugin serves",
		"x.a.2 binds zq-tool, and the tested set names zq-tool 9.0.0, outside the tool versions >=1 <2 its plugin serves",
		"presets/zq-tool/a.conf is not what the book generates for zq-tool: line 1 differs",
		"the plugin of zq-tool refused e1 of x.a.1 at /entries/0: no (its first refusal: a call gives one, and others may follow once this one is mended)",
		"zq-tool's upstream list was read from 0.9.0, older than the tested 1.0.0",
	}
	got := link.Findings(allPlanted(fdTool))
	var msgs []string
	for _, f := range got {
		msgs = append(msgs, f.Msg)
	}
	if !slices.Equal(msgs, want) {
		t.Errorf("the texts are\n%s\nwant\n%s", strings.Join(msgs, "\n"), strings.Join(want, "\n"))
	}
}
