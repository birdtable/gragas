package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// withoutRule drops the rule at i from a book.
func withoutRule(i int) func(*model.Book) {
	return func(b *model.Book) { b.Rules = slices.Delete(slices.Clone(b.Rules), i, i+1) }
}

// refusedWith holds r to a refusal that says each of want, with the pin and the
// lock as they were.
func (s severalProject) refusedWith(t *testing.T, was [2]string, r *model.Refusal, want ...string) {
	t.Helper()
	for _, says := range want {
		if !strings.Contains(said(r), says) {
			t.Errorf("refusal %q, want %q", said(r), says)
		}
	}
	if s.files(t) != was {
		t.Error("the pin or the lock was written")
	}
}

// TestALineNeverGetsWider: a rulebook that adds a rule alike to one a line
// names would bring its rule under the line, so upgrade and switch refuse; with
// no line the plan says the rule is shared now. Risk: a skip written for one
// rulebook's rule silences the rule the other adds.
func TestALineNeverGetsWider(t *testing.T) {
	t.Parallel()
	id := string(followedBook(t).Rules[2].ID)
	same := func(_ int, tree map[string]string) map[string]string { return tree }
	says := "names " + id + " of fixture-parent, and after the move"
	t.Run("upgrade", func(t *testing.T) {
		t.Parallel()
		s := setUpSeveralOf(t, same, withoutRule(2))
		s.releases(t, secondFrom, "1.1.0", secondBook(t))
		s.skips(t, id)
		was := s.files(t)
		_, r := s.upgrade(t, "second")
		s.refusedWith(t, was, r, says, "and "+id+" of second")
	})
	t.Run("switch", func(t *testing.T) {
		t.Parallel()
		s := setUpSeveralOf(t, same, withoutRule(2))
		third := secondBook(t)
		third.Identity.Name = "third"
		s.skips(t, id)
		was := s.files(t)
		_, r := s.switched(t, "second", third, nil)
		s.refusedWith(t, was, r, says, "and "+id+" of third")
	})
	t.Run("no line", func(t *testing.T) {
		t.Parallel()
		s := setUpSeveralOf(t, same, withoutRule(2))
		s.releases(t, secondFrom, "1.1.0", secondBook(t))
		if plan, want := s.moved(t, "second"), "rule "+id+" is shared now: second has it too"; !strings.Contains(plan, want) {
			t.Errorf("the plan lacks %q: %s", want, plan)
		}
	})
}

// TestThePlanSaysARuleIsSharedNoLonger: a shared rule one rulebook drops stands
// for the other alone, and the plan says so. Risk: a rule stops being checked
// for one rulebook with no word of it.
func TestThePlanSaysARuleIsSharedNoLonger(t *testing.T) {
	t.Parallel()
	id := string(followedBook(t).Rules[2].ID)
	s := setUpSeveral(t)
	next := secondBook(t)
	withoutRule(2)(&next)
	s.releases(t, secondFrom, "1.1.0", next)
	want := "rule " + id + " is shared no longer: second has it no more, and it stands for fixture-parent alone"
	if plan := s.moved(t, "second"); !strings.Contains(plan, want) {
		t.Errorf("the plan lacks %q: %s", want, plan)
	}
}

// TestAMoveHoldsEveryKindOfLine: the first rulebook moving, and a level line, a
// change line and a level line of a package's pin, each refuse the move that
// would change what they name, for upgrade and for switch. Risk: one kind of
// line, or one way round, changes its rules without a word.
func TestAMoveHoldsEveryKindOfLine(t *testing.T) {
	t.Parallel()
	book := followedBook(t)
	shared, bound := string(book.Rules[2].ID), string(book.Rules[3].ID)
	level := func(id string) []map[string]any {
		return []map[string]any{{"for": "rule:" + id, "is": "report"}}
	}
	change := []map[string]any{{"rule": bound, "value": false, "reason": "ours"}}
	for name, c := range map[string]struct {
		member string
		value  any
		more   map[string]string
		rule   int
		says   string
	}{
		"a skip":   {"skip", []map[string]any{{"rule": shared, "reason": "ours"}}, nil, 2, "the skip of .gragas/pin.json"},
		"a level":  {"level", level(shared), nil, 2, "the level of .gragas/pin.json names rule"},
		"a change": {"change", change, nil, 3, "the change of .gragas/pin.json"},
		"a package's level": {"", nil, map[string]string{"pkg/.gragas/pin.json": `{"format":1,"level":[{"for":"rule:` + shared + `","is":"report"}]}` + "\n", "pkg/a.go": "package pkg\n"},
			2, "pkg/.gragas/pin.json line 1: the level"},
	} {
		id := string(book.Rules[c.rule].ID)
		split := func(b *model.Book) { b.Rules[c.rule].Statement += " Split." }
		says := []string{"names " + id + " of fixture-parent and " + id + " of second, and after the move of"}
		t.Run(name+", the first moves", func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			next := followedBook(t)
			next.Rules = slices.Clone(next.Rules)
			split(&next)
			s.releases(t, bookFrom, "1.1.0", next)
			s.holds(t, c.member, c.value, c.more)
			was := s.files(t)
			_, r := s.upgrade(t, "fixture-parent")
			s.refusedWith(t, was, r, says...)
		})
		t.Run(name+", the second moves", func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			next := secondBook(t)
			split(&next)
			s.releases(t, secondFrom, "1.1.0", next)
			s.holds(t, c.member, c.value, c.more)
			was := s.files(t)
			_, r := s.upgrade(t, "second")
			s.refusedWith(t, was, r, says...)
		})
		t.Run(name+", a switch", func(t *testing.T) {
			t.Parallel()
			third := secondBook(t)
			third.Identity.Name = "third"
			s := setUpSeveralOf(t, mappedToThird(third))
			split(&third)
			s.holds(t, c.member, c.value, c.more)
			was := s.files(t)
			_, r := s.switched(t, "second", third, nil)
			s.refusedWith(t, was, r, says...)
		})
	}
}

// pluggedSeveral is setUpSeveral with each release shipping what ships names for
// it, all of them approved on this machine.
func pluggedSeveral(t *testing.T, ships ...[]string) severalProject {
	t.Helper()
	var trees []map[string]string
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		for _, tool := range ships[i] {
			shipsPlugin(t, tree, tool, places, mergesOwn()...)
			tree["presets/"+tool+"/"+tool+".conf"] = placedText
		}
		trees = append(trees, tree)
		return tree
	})
	f.Parts = []string{"base"}
	for _, tree := range trees {
		approvesShipped(w, tree)
	}
	hosted(w, root)
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	w.SeedRepo(root, porttest.Repo{})
	w.CommitTip(secondFrom, "withdrawn.json", jsonLine(noneOut))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
	return severalProject{w: w, root: root}
}

// TestAMoveToAReleaseThatDoesNotJoinIsRefused: two releases that ship one
// plugin with other files are refused before a write. Risk: the project is left
// running one rulebook's plugin for both.
func TestAMoveToAReleaseThatDoesNotJoinIsRefused(t *testing.T) {
	t.Parallel()
	s := pluggedSeveral(t, []string{"standin"}, []string{"standin"})
	tree, _ := parentRelease(bookText(t, func() model.Book { b := secondBook(t); b.Identity.Version = "1.1.0"; return b }()))
	shipsPlugin(t, tree, "standin", places)
	tree["presets/standin/standin.conf"] = placedText
	s.w.SeedAnnotatedRelease(secondFrom, "v1.1.0", "second", tree)
	was := s.files(t)
	_, r := s.upgrade(t, "second")
	s.refusedWith(t, was, r, "standin")
}

// TestASwitchOfSeveralToSettingsThatDifferIsRefused: a target that sets a tool
// another way than the rulebook beside it is refused before a write. Risk: a
// switch leaves a project whose joined settings hold one of the two.
func TestASwitchOfSeveralToSettingsThatDifferIsRefused(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	third := secondBook(t)
	third.Identity.Name = "third"
	third.Rules[3].Bindings = slices.Clone(third.Rules[3].Bindings)
	third.Rules[3].Bindings[0].Value = false
	was := s.files(t)
	_, r, err := s.askSwitch(t, "second", third, nil)
	if err == nil || !strings.Contains(err.Error(), "is set two ways") {
		t.Errorf("switch ends %q, %v", said(r), err)
	}
	if s.files(t) != was {
		t.Error("the pin or the lock was written")
	}
}

// TestASwitchOfSeveralAsksTheApprovalOfTheArrivingPlugins: the plugins of the
// rulebooks that stay are approved already, so the plan asks for the target's
// alone. Risk: a switch asks again for what a person said yes to, or for
// nothing of what arrives.
func TestASwitchOfSeveralAsksTheApprovalOfTheArrivingPlugins(t *testing.T) {
	t.Parallel()
	s := pluggedSeveral(t, []string{"standin"}, nil)
	third := secondBook(t)
	third.Identity.Name = "third"
	ch, r := s.switched(t, "second", third, func(tree map[string]string) {
		shipsPlugin(t, tree, "other", extending)
		tree["presets/other/other.conf"] = "other lines\n"
	})
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	ch.Apply(t.Context(), "")
	shown, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", shown)
	}
	var lines []string
	for _, section := range shown.Plan.Sections {
		lines = append(lines, section.Lines...)
	}
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, "other 1.0.0 is not approved") || strings.Contains(all, "standin 1.0.0 is not approved") {
		t.Errorf("the plan asks otherwise:\n%s", all)
	}
}

// TestPlanOfSeveralTakesTheRulebook: plan reads the move of the rulebook its
// flag names, and names the flag where a later entry's version moved and none
// is named. Risk: a later rulebook's new version is planned as an edit of the
// pin, or plan asks for a flag it does not have.
func TestPlanOfSeveralTakesTheRulebook(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ rulebook, says string }{
		"named":     {"second", "only the rulebook second moves"},
		"not named": {"", "name the one that moves with --rulebook"},
		"another":   {"third", "does not list the rulebook third"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			next := secondBook(t)
			next.Rules[1].Statement += " New."
			s.releases(t, secondFrom, "1.1.0", next)
			pin := s.parsed(t, s.files(t)[0])
			pin.More[0].Version = "1.1.0"
			s.holds(t, "rulebooks", []map[string]string{
				{"name": pin.Rulebook, "source": pin.Source, "version": pin.Version},
				{"name": "second", "source": secondFrom, "version": "1.1.0"},
			}, nil)
			p := s.w.Ports()
			a := asked()
			a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
			a.Files.Lock, a.Files.Manifest = ".gragas/lock.json", ".gragas/manifest.json"
			a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
			a.OpenHistory = func() (port.History, error) { return p.History, nil }
			a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Root: s.root}
			ch, r, err := coreapi.ProjectPlan(t.Context(), p, model.ChangeAsk{Command: "gragas plan", Applies: "gragas plan", Who: testWho, Run: "dry-run"},
				coreapi.UpgradeAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Rulebook: c.rulebook, Project: a})
			if err != nil {
				t.Fatal(err)
			}
			got := said(r)
			if r == nil {
				shown, _ := ch.Preview(t.Context())
				for _, section := range shown.Plan.Sections {
					got += strings.Join(section.Lines, "\n") + "\n"
				}
			}
			if !strings.Contains(got, c.says) {
				t.Errorf("plan says %q, want %q", got, c.says)
			}
		})
	}
}
