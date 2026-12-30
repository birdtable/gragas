package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoRuleOfAProjectsBuildIsLostInSilence: over made-up books and projects,
// every rule that binds the tool below the last rung in a part the project
// follows is in the build's request, or is left out for exactly one known
// reason, and the two add up. Risk: a rule drops out of the placed file and
// nothing accounts for it.
func TestNoRuleOfAProjectsBuildIsLostInSilence(t *testing.T) {
	t.Parallel()
	const source, elsewhere = model.TargetType(plugin.TargetSource), model.TargetType(plugin.TargetContainer)
	bind := func(target model.TargetType, key string) model.Binding {
		return model.Binding{Tool: "standin", Target: target, Key: key, Severity: model.SeverityError}
	}
	rule := func(id model.RuleID, scope *model.RuleScope, b model.Binding) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Scope: scope, Bindings: []model.Binding{b}}
	}
	service := &model.RuleScope{Kinds: []string{"service"}}
	filled := bind(source, "views")
	filled.Options, filled.Fills = map[string]any{"deny": []any{nil}}, map[string]any{"/deny/0": "views"}
	looser, tighter := bind(source, "chained"), bind(source, "chained")
	looser.Severity, tighter.Tightens = model.SeverityWarning, "go.chain.1"
	split, apart := bind(source, "split"), bind(source, "split")
	split.Value, apart.Value = true, false
	books := map[string][]model.Rule{
		"rules that share a key": {
			rule("go.key.1", nil, bind(source, "shared")),
			rule("go.key.2", &model.RuleScope{Paths: []string{"web/**"}}, bind(source, "shared")),
			rule("go.key.3", nil, bind(source, "shared")),
			rule("go.key.4", service, bind(source, "shared")),
		},
		"a rule for each way out": {
			rule("go.in.1", nil, bind(source, "in")),
			rule("go.target.1", nil, bind(elsewhere, "target")),
			rule("go.place.1", nil, filled),
			rule("go.chain.1", nil, looser),
			rule("go.chain.2", nil, tighter),
			rule("go.kind.1", service, bind(source, "kind")),
			rule("go.split.1", nil, split),
			rule("go.split.2", nil, apart),
			rule("web.part.1", nil, bind(source, "part")),
		},
	}
	projects := map[string][]project.Scope{
		"no kind named":            {{Parts: []string{"go"}}},
		"a kind named":             {{Parts: []string{"go"}, Kinds: []string{"service"}}},
		"one package of each kind": {{Parts: []string{"go"}, Kinds: []string{"library"}}, {Parts: []string{"web"}, Kinds: []string{"service"}}},
	}
	// the words a project is told each reason in
	reasons := map[string]string{
		"a target the tool's plugin doesn't cover": "target not served",
		"a place the project hasn't named":         "waits for a place not named",
		"another binding of the entry stands":      "withheld by the chain",
		"a kind the project hasn't named":          "not judged in the package",
		"an open entry conflict":                   "in an open conflict",
	}
	seen := map[string]int{}
	for bookName, rules := range books {
		for projectName, scopes := range projects {
			name := bookName + ", " + projectName
			book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}}}, Rules: rules}
			in := projectBooked{book: book}
			for i, s := range scopes {
				in.units = append(in.units, unit{dir: []string{".", "web"}[i], scope: s})
			}
			w := porttest.NewWorld(t)
			o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
			var got []plugin.BuildPackage
			var to toPlace
			if err := o.buildTool(t.Context(), asked{got: &got}, in, &to); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			asked := map[model.RuleID]bool{}
			for _, p := range got {
				for _, e := range p.Entries {
					for _, id := range e.Rules {
						asked[model.RuleID(id)] = true
					}
				}
			}
			wanted, inRequest, leftOut := 0, 0, 0
			for _, r := range rules {
				applies, undecided := false, false
				for _, s := range scopes {
					v := s.Applies(r).Verdict
					applies, undecided = applies || v == project.InScope, undecided || v == project.Undecided
				}
				if !applies && !undecided {
					continue
				}
				wanted++
				if asked[r.ID] {
					inRequest++
					continue
				}
				var why []string
				for _, line := range linesOf(to.lacking) {
					named, reason, ok := strings.Cut(strings.TrimPrefix(line, "the file placed for standin leaves out "), ", for ")
					if !ok {
						named, reason, ok = strings.Cut(named, ", since ")
					}
					for said, known := range reasons {
						if ok && strings.HasPrefix(reason, said) && slices.Contains(strings.Split(named, ", "), string(r.ID)) {
							why = append(why, known)
						}
					}
				}
				if len(why) != 1 {
					t.Errorf("%s: %s is not in the request, for %d known reasons: %q of %q", name, r.ID, len(why), why, linesOf(to.lacking))
					continue
				}
				leftOut++
				seen[why[0]]++
			}
			if wanted == 0 || inRequest+leftOut != wanted {
				t.Errorf("%s: %d in the request and %d left out, of %d rules", name, inRequest, leftOut, wanted)
			}
		}
	}
	// a reason no case reaches would leave its half of the count untried
	for _, why := range reasons {
		if seen[why] == 0 {
			t.Errorf("no case leaves a rule out as %q", why)
		}
	}
}
