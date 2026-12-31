package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pinEntry is an entry of a pin, with more members after its version.
func pinEntry(name, from, version, more string) string {
	return `{"name":"` + name + `","source":"` + from + `","version":"` + version + `"` + more + `}`
}

// unbuiltOfSeveral is a project of the pin text, with no lock, where each
// rulebook has an unbuilt release 0.8.0, and the form of init that names a
// built one of each.
func unbuiltOfSeveral(t *testing.T, pin string, edits ...func(*model.Book)) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w, _, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, edits...)
	w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
	w.SeedAnnotatedRelease(secondFrom, "v0.8.0", "second", map[string]string{"rulebook.yaml": "format: 3\nname: second\n"})
	files := gitDir()
	files[".gragas/pin.json"] = pin
	return w, w.Seed("repo", files), f
}

// TestInitReplacesAnUnbuiltReleaseOfSeveral: a pin that lists a release that is
// not built is replaced by, or with, one of several. The plan says each entry
// that goes, comes and stays. An entry that stays keeps what it holds: its
// take, its publishers and the lines that name its rules. The lines of one
// that goes go. Risk: a built rulebook's lines are lost with another's, or a
// dropped line stays in the file under rules nobody has.
func TestInitReplacesAnUnbuiltReleaseOfSeveral(t *testing.T) {
	t.Parallel()
	const (
		kept = `,"take":[{"rule":"std.errors.2"}],"publishers":["@oak"]`
		head = `{"format":1,"rulebooks":[`
		tail = `],"tags":["part:base"],"skip":[{"rule":"std.errors.2","reason":"first"},{"rule":"second:std.errors.2","reason":"second"}]}`
	)
	firstUnbuilt, secondUnbuilt := pinEntry("fixture-parent", bookFrom, "0.8.0", ""), pinEntry("second", secondFrom, "0.8.0", "")
	firstBuilt, secondBuilt := pinEntry("fixture-parent", bookFrom, "0.9.0", kept), pinEntry("second", secondFrom, "1.0.0", kept)
	for name, c := range map[string]struct {
		entries     string
		says, not   []string
		stays, gone int
		goes, held  string
	}{
		"the first goes": {entries: firstUnbuilt + "," + secondBuilt, gone: 1, stays: 1, goes: `"reason":"first"`, held: `"reason":"second"`,
			says: []string{"the entry it replaces: fixture-parent 0.8.0", "release 0.8.0 of fixture-parent holds no rulebook.json", "the entry that comes: fixture-parent 0.9.0", "the entry that stays: second 1.0.0"}},
		"a later one goes": {entries: firstBuilt + "," + secondUnbuilt, gone: 1, stays: 0, goes: `"reason":"second"`, held: `"reason":"first"`,
			says: []string{"the entry that stays: fixture-parent 0.9.0", "the entry it replaces: second 0.8.0", "release 0.8.0 of second holds no rulebook.json", "the entry that comes: second 1.0.0"}},
		"one by several": {entries: firstUnbuilt, gone: 2, stays: -1, goes: `"reason"`,
			says: []string{"the entry it replaces: fixture-parent 0.8.0", "the entry that comes: fixture-parent 0.9.0", "the entry that comes: second 1.0.0"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := unbuiltOfSeveral(t, head+c.entries+tail)
			change := newProjectInit(t, w, root, f, true)
			shown, ok := change.Preview(t.Context())
			if !ok {
				t.Fatalf("no plan was made, %s: %s %v", shown.Word, said(shown.Refusal), shown.Cause)
			}
			plan := strings.Join(shown.Plan.Sections[0].Lines, "\n")
			for _, want := range c.says {
				if !strings.Contains(plan, want) {
					t.Errorf("the plan says\n%s\nand not %q", plan, want)
				}
			}
			var dropped []string
			for _, s := range shown.Plan.Sections {
				if strings.HasPrefix(s.Title, "The lines of the old pin that go") {
					dropped = s.Lines
				}
			}
			if text := strings.Join(dropped, "\n"); strings.Count(text, "std.errors.2") != c.gone {
				t.Errorf("the plan names as going\n%s", text)
			}
			if out := change.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the yes ended %+v, %v", out.Refusal, out.Cause)
			}
			text, _ := w.File(root, ".gragas/pin.json")
			pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(text))
			if err != nil || len(pin.More) != 1 || pin.Version != "0.9.0" || pin.More[0].Version != "1.0.0" {
				t.Fatalf("the pin holds %s, %v", text, err)
			}
			if strings.Contains(text, c.goes) || c.held != "" && !strings.Contains(text, c.held) {
				t.Errorf("the pin holds %s; want the line %s gone and %s kept", text, c.goes, c.held)
			}
			for i, e := range pin.Entries() {
				has := len(e.Take) == 1 && len(e.Publishers) == 1
				if has != (i == c.stays) {
					t.Errorf("entry %d holds take %v and publishers %v", i, e.Take, e.Publishers)
				}
			}
		})
	}
}

// TestInitKeepsTheEntriesThatStayAsTheyAre: over a pin of several with an
// unbuilt entry, the command names each rulebook of the pin in its order, says
// of one that stays what the pin says, and moves the one that goes. Anything
// else is refused and the pin stays. Risk: init drops a rulebook, which is a
// switch, or moves a built one.
func TestInitKeepsTheEntriesThatStayAsTheyAre(t *testing.T) {
	t.Parallel()
	pin := `{"format":1,"rulebooks":[` + pinEntry("fixture-parent", bookFrom, "0.8.0", "") + "," + pinEntry("second", secondFrom, "1.0.0", "") + `],"tags":["part:base"]}`
	for name, c := range map[string]struct {
		edit func(*coreapi.ProjectInit)
		want string
	}{
		"one rulebook left out": {func(f *coreapi.ProjectInit) { f.More = nil }, "lists the rulebooks fixture-parent, second, and the command names fixture-parent"},
		"another order": {func(f *coreapi.ProjectInit) {
			m := f.More[0]
			f.More = []coreapi.FurtherRulebook{{Rulebook: f.Rulebook, Source: f.Source, Version: f.Version, ContentHash: f.ContentHash}}
			f.Rulebook, f.Source, f.Version, f.ContentHash = m.Rulebook, m.Source, m.Version, m.ContentHash
		}, "names the rulebook fixture-parent, and the command gives second"},
		"a built one moved":     {func(f *coreapi.ProjectInit) { f.More[0].Version, f.More[0].ContentHash = "1.1.0", "" }, "release 1.0.0 of second is built, and init keeps that entry as .gragas/pin.json says it: the command says something else with --version"},
		"the unbuilt one stays": {func(f *coreapi.ProjectInit) { f.Version, f.ContentHash = "0.8.0", "" }, "does not read it, and it is the one .gragas/pin.json names already"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := unbuiltOfSeveral(t, pin)
			tree, _ := parentRelease(bookText(t, followedBook(t)))
			w.SeedAnnotatedRelease(secondFrom, "v1.1.0", "second", tree)
			c.edit(&f)
			done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if got := fmt.Sprint(said(done.Refusal), done.Cause); done.Word == model.Done || !strings.Contains(got, c.want) {
				t.Errorf("init ends %s: %s, want %q", done.Word, got, c.want)
			}
			if now, _ := w.File(root, ".gragas/pin.json"); now != pin {
				t.Errorf("the pin changed: %s", now)
			}
		})
	}
}

// TestAMoveOfThePartsMasksOneSettingTwoRulebooksSetTwoWays: what a move
// of the parts refuses of two rulebooks that set one setting two ways says no name of the list. Risk: a
// listed name of a rulebook's rule reaches the screen.
func TestAMoveOfThePartsMasksOneSettingTwoRulebooksSetTwoWays(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = false
	})
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	pin, _ := w.File(root, ".gragas/pin.json")
	files := gitDir()
	files[".gragas/pin.json"] = pin
	for _, path := range []string{".gragas/lock.json", ".gragas/history.jsonl"} {
		files[path], _ = w.File(root, path)
	}
	w.Seed(string(root), files)
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "errorlint\n")
	f.Moves, f.Parts, f.NamesFile = true, []string{"base", "std"}, "/names"
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if got := fmt.Sprint(said(done.Refusal), done.Cause); !strings.Contains(got, "is set two ways") || strings.Contains(got, "errorlint") {
		t.Errorf("init ends %s: %s; want the two ways said with the name masked", done.Word, got)
	}
}

// TestInitSortsEveryFormOfALineByItsRulebook: a line of level, change or skip
// goes with the rulebook whose rule it names, and one that names no rulebook's
// rule stays while an entry does. The file holds what stays, the plan names
// what goes, and check finds nothing in what init wrote. Risk: a level set for
// a rule of the old release holds for the new one, or a built rulebook's line
// is lost.
func TestInitSortsEveryFormOfALineByItsRulebook(t *testing.T) {
	t.Parallel()
	lines := []struct {
		list, line, said string
		of               int // the entry whose rule it names, -1 for none
	}{
		{"level", `{"for":"all","is":"error"}`, `level "all"`, -1},
		{"level", `{"for":"new","is":"report"}`, `level "new"`, -1},
		{"level", `{"for":"subject:wraps","is":"warn"}`, `level "subject:wraps"`, -1},
		{"level", `{"for":"rule:std.errors.2","is":"warn"}`, `level "rule:std.errors.2"`, 0},
		{"level", `{"for":"rule:second:std.errors.2","is":"warn"}`, `level "rule:second:std.errors.2"`, 1},
		{"level", `{"for":"book:fixture-parent","is":"warn"}`, `level "book:fixture-parent"`, 0},
		{"level", `{"for":"book:second","is":"warn"}`, `level "book:second"`, 1},
		{"change", `{"rule":"std.errors.1","value":false,"reason":"r"}`, `change "std.errors.1"`, 0},
		{"change", `{"rule":"second:std.errors.1","value":false,"reason":"r"}`, `change "second:std.errors.1"`, 1},
		{"skip", `{"rule":"std.errors.3","reason":"r"}`, `skip "std.errors.3"`, 0},
		{"skip", `{"rule":"second:std.errors.3","reason":"r"}`, `skip "second:std.errors.3"`, 1},
	}
	for name, unbuilt := range map[string]int{"the first goes": 0, "a later one goes": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			versions := []string{"0.9.0", "1.0.0"}
			versions[unbuilt] = "0.8.0"
			members := map[string][]string{}
			for _, l := range lines {
				members[l.list] = append(members[l.list], l.line)
			}
			w, root, f := unbuiltOfSeveral(t, `{"format":1,"rulebooks":[`+pinEntry("fixture-parent", bookFrom, versions[0], "")+","+
				pinEntry("second", secondFrom, versions[1], "")+`],"tags":["part:base"],"level":[`+strings.Join(members["level"], ",")+
				`],"change":[`+strings.Join(members["change"], ",")+`],"skip":[`+strings.Join(members["skip"], ",")+`]}`, apart)
			change := newProjectInit(t, w, root, f, true)
			shown, ok := change.Preview(t.Context())
			if !ok {
				t.Fatalf("no plan was made, %s: %s %v", shown.Word, said(shown.Refusal), shown.Cause)
			}
			var dropped []string
			for _, s := range shown.Plan.Sections {
				if strings.HasPrefix(s.Title, "The lines of the old pin that go") {
					dropped = s.Lines
				}
			}
			if out := change.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the yes ended %+v, %v", out.Refusal, out.Cause)
			}
			text, _ := w.File(root, ".gragas/pin.json")
			if _, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(text)); err != nil {
				t.Errorf("the pin init wrote is refused: %v", err)
			}
			for _, l := range lines {
				goes := l.of == unbuilt
				if strings.Contains(text, l.line) == goes {
					t.Errorf("the line %s is held: %v; the pin holds %s", l.line, !goes, text)
				}
				if slices.Contains(dropped, l.said) != goes {
					t.Errorf("the plan names %s as going: %v; it names %q", l.said, !goes, dropped)
				}
			}
			// the stand-in rules have no subject, so check says of that line that it
			// names nothing
			checkFindsNothing(t, w, root, "level of subject:wraps")
		})
	}
}

// apart gives the second rulebook its own statement of the first and third
// rule too, so that a pin names each as second:id.
func apart(b *model.Book) {
	b.Rules[0].Statement += " Apart."
	b.Rules[2].Statement += " Apart."
}

// checkFindsNothing holds gragas check over root to what init wrote there, but
// for the findings of the entities named.
func checkFindsNothing(t *testing.T, w *porttest.World, root model.Root, but ...string) {
	t.Helper()
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a := asked()
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "check", Engine: "v0.0.0-test"}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), ".gragas/pin.json", a)
	found := slices.DeleteFunc(got.Findings, func(f model.GateFinding) bool { return slices.Contains(but, f.Entity) })
	if err != nil || len(found) != 0 {
		t.Errorf("check of what init wrote = %+v, %v; want no finding", found, err)
	}
}

// TestInitBuildsWithTheLinesThatStay: a line of skip of a rulebook that stays
// settles what two rulebooks set two ways for init as it does in the pin it
// writes. Risk: init ends on a conflict the pin has already answered.
func TestInitBuildsWithTheLinesThatStay(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = false
	})
	w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
	files := gitDir()
	files[".gragas/pin.json"] = `{"format":1,"rulebooks":[` + pinEntry("fixture-parent", bookFrom, "0.8.0", "") + "," + pinEntry("second", secondFrom, "1.0.0", "") +
		`],"tags":["part:base","part:std"],"skip":[{"rule":"second:std.errors.4","reason":"one way"}]}`
	w.Seed(string(root), files)
	f.Parts = []string{"base", "std"}
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("init ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	checkFindsNothing(t, w, root)
}

// TestInitPlacesFilesWithTheLinesThatStay: the files init places are built with
// the lines of level and change of a rulebook that stays. Risk: the pin says a
// level or a value that the file the tool reads lacks.
func TestInitPlacesFilesWithTheLinesThatStay(t *testing.T) {
	t.Parallel()
	var first map[string]string
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		tree["presets/standin/standin.conf"] = placedText
		if i == 0 {
			first = tree
		}
		return tree
	}, func(b *model.Book) {
		b.Rules[1].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "a", Value: true, Severity: model.SeverityError}}
	})
	approvesShipped(w, first)
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
	files := gitDir()
	files[".gragas/pin.json"] = `{"format":1,"rulebooks":[` + pinEntry("fixture-parent", bookFrom, "0.8.0", "") + "," + pinEntry("second", secondFrom, "1.0.0", "") +
		`],"tags":["part:base","part:std"],"level":[{"for":"rule:second:std.errors.2","is":"report"}],"change":[{"rule":"second:std.errors.2","tool":"standin","key":"a","value":false,"reason":"r"}]}`
	w.Seed(string(root), files)
	l := &levelledInit{w: w, f: f}
	l.f.Parts = []string{"base", "std"}
	l.host(root)
	l.apply(t, root)
	text, _ := w.File(root, placedAt)
	for _, want := range []string{"level second:std.errors.2 report", "change second:std.errors.2 a"} {
		if !strings.Contains(text, want) {
			t.Errorf("init placed the file without %q:\n%s", want, text)
		}
	}
	checkFindsNothing(t, w, root)
}
