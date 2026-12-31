package coreapi_test

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// gatesRule is one active rule of the gates part that no tool binds, as the rules the tier table cites are.
func gatesRule(id string) model.Rule {
	return model.Rule{ID: model.RuleID(id), Statement: "Hold " + id + ".", Strength: model.Must, Status: model.Active, Origin: model.Authored,
		Sources: []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}}}
}

// heldUnderTiers checks a project of the gates part whose checks file holds one entry for each of rules, each run by
// the pre-push hook, over files and against the tier table gragas carries.
func heldUnderTiers(t *testing.T, files map[string]string, rules ...string) model.ProjectCheck {
	t.Helper()
	return heldUnderBoundTiers(t, files, nil, rules...)
}

// heldUnderBoundTiers is heldUnderTiers over a book whose rules of bound are
// bound to the key tiers.
func heldUnderBoundTiers(t *testing.T, files map[string]string, bound []string, rules ...string) model.ProjectCheck {
	t.Helper()
	return heldUnderParts(t, []string{"gates", "go", "supply"}, files, bound, rules...)
}

// heldUnderParts is heldUnderBoundTiers over a pin that follows parts alone.
func heldUnderParts(t *testing.T, parts []string, files map[string]string, bound []string, rules ...string) model.ProjectCheck {
	t.Helper()
	return heldUnderIndex(t, parts, files, bound, nil, rules...)
}

// heldUnderIndex is heldUnderParts with the history open opens, nil for none.
func heldUnderIndex(t *testing.T, parts []string, files map[string]string, bound []string, open func() (port.History, error), rules ...string) model.ProjectCheck {
	t.Helper()
	return heldUnderAsk(t, parts, files, bound, func(a *coreapi.ProjectAsk) { a.OpenHistory = open }, rules...)
}

// heldUnderAsk is heldUnderIndex with the ask set by set.
func heldUnderAsk(t *testing.T, parts []string, files map[string]string, bound []string, set func(*coreapi.ProjectAsk), rules ...string) model.ProjectCheck {
	t.Helper()
	return heldUnderLoaded(t, parts, files, bound, func(_ *project.Loaded, a *coreapi.ProjectAsk) { set(a) }, rules...)
}

// heldUnderLoaded is heldUnderAsk with set given the loaded project too.
func heldUnderLoaded(t *testing.T, parts []string, files map[string]string, bound []string, set func(*project.Loaded, *coreapi.ProjectAsk), rules ...string) model.ProjectCheck {
	t.Helper()
	stated := func(id string) model.Rule {
		r := gatesRule(id)
		bind := model.Binding{Tool: "gragas", Target: "config", Key: "tiers", Severity: "error", Rung: 0, RunPoint: "push"}
		if slices.Contains(bound, id) {
			r.Bindings = []model.Binding{bind}
		}
		// "other:<id>" binds id to another tool's key of the same name
		if slices.Contains(bound, "other:"+id) {
			bind.Tool = "golangci-lint"
			r.Bindings = []model.Binding{bind}
		}
		return r
	}
	tt := coreapi.LoadTiers(embedded(t).Ports().Assets)
	if tt.Refused != "" {
		t.Fatalf("the embedded tier table is refused: %q", tt.Refused)
	}
	entries := make([]string, len(rules))
	for i, r := range rules {
		entries[i] = `{"rule":"` + r + `","command":"make tiers","wired":{"file":".husky/pre-push","name":""}}`
	}
	files[".husky/pre-push"] = "task pre-push\nmake tiers\n"
	files[checksFile] = jsonLine(`{"format":1,"checks":[` + strings.Join(entries, ",") + `]}`)
	w := tableWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
	concern := func(slug string) model.Concern {
		return model.Concern{Slug: slug, Name: strings.ToUpper(slug[:1]) + slug[1:]}
	}
	var stated3 []model.Rule
	// the rules of the tiers' members are of other parts, bound only where asked
	for _, id := range []string{"gates.command.1", "gates.command.2", "gates.command.12", "gates.hooks.1", "gates.hooks.2", "gates.hooks.4",
		"go.cycle.1", "go.cycle.2", "supply.secrets.1", "supply.scans.7"} {
		stated3 = append(stated3, stated(id))
	}
	book := w.Seed("book", projBook(stated3, func(b *model.Book) {
		b.Structure = model.Structure{Layers: []model.Layer{{Slug: "process", Name: "Process", Parts: []model.Part{
			{Slug: "gates", Name: "Gates", Concerns: []model.Concern{concern("command"), concern("hooks")}},
			{Slug: "go", Name: "Go", Concerns: []model.Concern{concern("cycle")}},
			{Slug: "supply", Name: "Supply", Concerns: []model.Concern{concern("secrets"), concern("scans")}},
		}}}}
	}))
	l := project.Loaded{Root: w.Seed("proj", files), Rulebook: book, PinPath: ".gragas/pin.json",
		Pin: model.Pin{Rulebook: "example", Source: "book", Tags: model.DeclaredTags(parts, nil), Format: 1}}
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files, a.Tiers = names, tt
	set(&l, &a)
	got, err := coreapi.CheckProjectLoaded(t.Context(), w.Ports(), l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Planted failure: a Go project whose Taskfile has no full tier says its own check holds gates.command.1, and the rule
// is counted as held beside the finding that it is not.
func TestAnEntryForARuleTheTierContractHoldsHasNoEffect(t *testing.T) {
	t.Parallel()
	clean, err := os.ReadFile("testdata/tiers/clean/Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	from, to, ok := strings.Cut(string(clean), "  full:\n")
	_, to, ok2 := strings.Cut(to, "  landing:\n")
	if !ok || !ok2 {
		t.Fatal("the clean Taskfile has no full task before its landing task")
	}
	for name, c := range map[string]struct {
		task  string
		found bool
	}{
		"no full task":  {from + "  landing:\n" + to, true},
		"a clean one":   {string(clean), false},
		"no Taskfile":   {"", true},
		"not a mapping": {"- no mapping\n", false},
	} {
		files := map[string]string{"go.mod": "module example.org/p\n", ".gragas/systems": "linux/amd64 darwin/arm64\n"}
		if c.task != "" {
			files["Taskfile.yml"] = c.task
		}
		got := heldUnderTiers(t, files, "gates.command.1", "gates.command.2", "gates.hooks.1", "gates.hooks.4")
		want := []string{"gates.command.1 no-effect", "gates.command.2 wired", "gates.hooks.1 no-effect", "gates.hooks.4 no-effect"}
		if !slices.Equal(heldStates(got), want) {
			t.Errorf("%s: states = %v, want %v", name, heldStates(got), want)
		}
		if held := got.HeldByOwnCheck(); !slices.Equal(held, []string{"gates.command.2"}) {
			t.Errorf("%s: held = %v, want the one rule the table does not cite", name, held)
		}
		found := slices.ContainsFunc(ofKind(got, model.GateTierContract), func(f model.GateFinding) bool { return strings.HasPrefix(f.Msg, "gates.command.1 ") })
		if found != c.found {
			t.Errorf("%s: a tier-contract finding of gates.command.1 = %v, want %v: %+v", name, found, c.found, got.Findings)
		}
	}
}

// Planted failure: a tree the contract is not in play in has its own check of those rules called one with no effect,
// so nothing holds them there and nothing says so.
func TestAnEntryForATierRuleCountsWhereTheContractIsNotInPlay(t *testing.T) {
	t.Parallel()
	rules := []string{"gates.command.1", "gates.hooks.1", "gates.hooks.4"}
	got := heldUnderTiers(t, map[string]string{"package.json": "{}\n"}, rules...)
	if held := got.HeldByOwnCheck(); !slices.Equal(held, rules) {
		t.Errorf("held = %v, want %v: %v", held, rules, heldStates(got))
	}
	if f := ofKind(got, model.GateTierContract); len(f) != 0 {
		t.Errorf("tier findings = %+v, want none", f)
	}
}

// Planted failure: a tree the contract is not in play in calls its own check of
// a rule bound to the key tiers one with no effect, though nothing else holds it.
func TestATiersRuleIsHeldByItsOwnCheckWhereTheContractIsNotInPlay(t *testing.T) {
	t.Parallel()
	bound := []string{"gates.hooks.1"}
	out := heldUnderBoundTiers(t, map[string]string{"package.json": "{}\n"}, bound, "gates.hooks.1")
	if held := out.HeldByOwnCheck(); !slices.Equal(held, bound) {
		t.Errorf("not in play: held = %v, want %v: %v", held, bound, heldStates(out))
	}
	in := heldUnderBoundTiers(t, cleanTiers(t), bound, "gates.hooks.1")
	if got := heldStates(in); !slices.Equal(got, []string{"gates.hooks.1 no-effect"}) {
		t.Errorf("in play: states = %v", got)
	}
}

// cleanTiers is the files of the tree that meets the tier contract.
func cleanTiers(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{".gragas/systems": "linux/amd64 darwin/arm64\n"}
	tree := os.DirFS("testdata/tiers/clean")
	err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(tree, p)
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// what check asks of the hooks beside the tier contract
	shebang, _, _ := strings.Cut(files["hooks/pre-push"], "\n")
	files["hooks/pre-commit"] = shebang + "\nset -e\ngragas check\n"
	files["hooks/pre-push"] = strings.Replace(files["hooks/pre-push"], "\n", "\nset -e\ngragas check\n", 1)
	files[".github/workflows/gragas.yml"] = "on: push\njobs:\n  gragas:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n"
	return files
}

// The rules of the key tiers are checked and held where the contract judged
// them, and said by name and held by nothing where it did not: a rule the
// table does not cite, and every one in a tree the contract is not in play in,
// a member's rule too.
// Planted failure: such a rule counted as held, or in no row.
func TestATiersRuleIsHeldOnlyWhereTheContractJudgedIt(t *testing.T) {
	t.Parallel()
	cited, uncited := []string{"gates.command.12", "gates.hooks.1"}, "gates.command.2"
	members := []string{"go.cycle.1", "go.cycle.2", "supply.secrets.1", "supply.scans.7"}
	for name, c := range map[string]struct {
		files map[string]string
		bound []string
		open  []string
		named []string
	}{
		"judged":               {cleanTiers(t), cited, nil, nil},
		"a rule not cited":     {cleanTiers(t), []string{uncited}, []string{uncited}, []string{uncited}},
		"not in play":          {map[string]string{"package.json": "{}\n"}, cited, cited, cited},
		"not in play, members": {map[string]string{"package.json": "{}\n"}, members, members, members},
		// only gragas's own key is the tier contract's: no row names this one
		"not in play, another tool": {map[string]string{"package.json": "{}\n"}, []string{"other:go.cycle.1"}, nil, nil},
		"not in play, not cited":    {map[string]string{"package.json": "{}\n"}, []string{uncited}, []string{uncited}, []string{uncited}},
	} {
		got := heldUnderBoundTiers(t, c.files, c.bound)
		if got.Holds == nil {
			t.Fatalf("%s: no holds record", name)
		}
		for _, id := range members {
			if !slices.Contains(c.bound, id) && slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return strings.HasPrefix(n.Msg, "tiers: ") && strings.Contains(n.Msg, id)
			}) {
				t.Errorf("%s: a row names %s, which is not bound to the tiers: %+v", name, id, got.NotChecked)
			}
		}
		var named, open []string
		for _, id := range c.bound {
			if slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				// the row of a tree the contract is not in play in names no tool
				says := n.Tool == "gragas" && n.Bindings > 0 || strings.HasPrefix(n.Msg, "tiers: the tier table holds Go members; ")
				return says && (strings.Contains(n.Msg, id+" ") || strings.Contains(n.Msg, id+","))
			}) {
				named = append(named, id)
			}
			if slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool { return o.Rule == model.RuleID(id) }) {
				open = append(open, id)
			}
		}
		if !slices.Equal(named, c.named) || !slices.Equal(open, c.open) {
			t.Errorf("%s: rows name %v, want %v; open %v, want %v: %+v", name, named, c.named, open, c.open, got.NotChecked)
		}
		// only a rule the table does not cite leaves the run not ready; the
		// other tool of its case is not wired, which ends a run by itself
		if name == "not in play, another tool" {
			continue
		}
		unready := slices.Contains(c.named, uncited)
		if name == "judged" && got.Word() != model.Done || (got.Word() == model.NotReady) != unready {
			t.Errorf("%s: word %v: %+v %+v", name, got.Word(), got.Findings, got.NotChecked)
		}
	}
}
