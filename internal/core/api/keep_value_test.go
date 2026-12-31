package coreapi_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// limited is levelledWorld where std.errors.1 holds a number of standin's, and
// standin merges and compares it: its built file gives key a one value, the
// release's, the pin's changed one over it, or the own file's over both.
func limited(t *testing.T) *levelledInit {
	t.Helper()
	book := followedBook(t)
	book.Rules[0].Bindings = append(book.Rules[0].Bindings,
		model.Binding{Tool: "standin", Target: model.TargetSource, Key: "a", Value: int64(3), Severity: model.SeverityError})
	w, _, f := placingWorld(t, placingReleaseOf(t, bookText(t, book)))
	readStandIns(w)
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	f.Parts = []string{"base", "std"}
	return &levelledInit{w: w, f: f}
}

// ownLimit is the number the own lines of files give key a.
func ownLimit(files []plugin.File) (value int, line int) {
	for _, f := range files {
		for i, text := range strings.Split(*f.Data.Text, "\n") {
			if n, err := strconv.Atoi(strings.TrimPrefix(text, "a ")); err == nil {
				value, line = n, i+1
			}
		}
	}
	return value, line
}

// limits installs in root the plugins, standin's build and compare reading the
// number.
func (l *levelledInit) limits(root model.Root) {
	l.host(root)
	p := reads(l.w, root)
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		l.built = append(l.built, in)
		limit := 3
		for _, row := range in.Changed {
			if n, ok := row.Value.(canon.Int); ok && row.Key == "a" {
				limit = int(n)
			}
		}
		if own, line := ownLimit(in.Own); line > 0 {
			limit = own
		}
		return builtConf("a " + strconv.Itoa(limit) + "\n"), nil
	}
	p.OnCompare = comparesLimit("std.errors.1")
}

// comparesLimit compares the number the own lines give key a with the entry's
// of rule: a higher one is weaker.
func comparesLimit(rule string) func(plugin.CompareRequest) (plugin.CompareResponse, error) {
	return func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
		theirs, at := ownLimit(in.Own)
		for _, pkg := range in.Packages {
			for _, e := range pkg.Entries {
				ours, ok := e.Value.(canon.Int)
				if at == 0 || !ok || e.Key != "a" || !slices.Contains(e.Rules, rule) {
					continue
				}
				line := plugin.CompareLine{Rule: rule, Verdict: plugin.VerdictCovered, File: in.Own[0].Path,
					Line: at, EndLine: at, Folders: []string{}, Ours: ours, Theirs: canon.Int(theirs)}
				if int(ours) < theirs {
					looser := true
					line.Verdict, line.Looser = plugin.VerdictWeaker, &looser
				}
				out.Lines = append(out.Lines, line)
			}
		}
		return out, nil
	}
}

// TestAWeakerLinesValueIsKeptAsAChange: init offers to keep the value of a
// weaker line for good, the plan shows the line of change and the line to take
// out before the yes, the project's file keeps its bytes, check says the two
// say the same, and with the own line taken out the tool gets what it had and
// check is clean.
// Planted failure: no line of change is written, or one with no was; the build
// or the comparison does not take it in the same run.
func TestAWeakerLinesValueIsKeptAsAChange(t *testing.T) {
	t.Parallel()
	l := limited(t)
	const own = "a 5\n"
	root := l.w.Seed("proj", map[string]string{".git": "gitdir: elsewhere\n", ownAt: own})
	l.limits(root)
	ch := newProjectInit(t, l.w, root, l.f, true)
	open := asksAfterThePlan(t, ch)
	if len(open) != 1 || !ch.Offers(open[0]) {
		t.Fatalf("asked about %+v, offered none", open)
	}
	if err := ch.KeepValue(open[0], ""); err == nil {
		t.Error("a value was kept with no reason")
	}
	if err := ch.KeepValue(open[0], "big files"); err != nil {
		t.Fatal(err)
	}
	if _, still := ch.StillOpen(open[0]); still {
		t.Error("the line kept is still asked about")
	}
	out, _ := ch.Preview(t.Context())
	const changed = `{"rule": "std.errors.1", "tool": "standin", "key": "a", "value": 5, "was": 3, "reason": "big files"}`
	var said []string
	for _, s := range out.Plan.Sections {
		said = append(said, s.Lines...)
	}
	for _, want := range []string{
		"std.errors.1: kept for good, as the pin's change line " + changed,
		"take out line 1 of " + ownAt + " yourself",
	} {
		if !slices.Contains(said, want) {
			t.Errorf("the plan says %q, without %q", said, want)
		}
	}
	if said := weakerSaid(out.Plan); said != nil {
		t.Errorf("the plan still calls the line weaker: %q", said)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	if last := l.built[len(l.built)-1]; len(last.Changed) != 1 || last.Changed[0].Value != canon.Value(canon.Int(5)) {
		t.Errorf("the file was built with the changed rows %+v", last.Changed)
	}
	pin, _ := l.w.File(root, ".gragas/pin.json")
	if !strings.Contains(pin, `"change": [`+changed+`]`) {
		t.Errorf("the pin holds %s", pin)
	}
	if have, _ := l.w.File(root, ownAt); have != own {
		t.Errorf("the project's file holds %q", have)
	}
	built, _ := l.w.File(root, placedAt)
	both := l.checked(t, root)
	if len(both.Findings) != 0 || !slices.ContainsFunc(both.Own, func(e model.OwnEntry) bool { return e.Word == model.OwnCovered }) {
		t.Errorf("check with both: findings %+v, own lines %+v", both.Findings, both.Own)
	}
	if err := l.w.Ports().Writer.Replace(root, ownAt, []byte("")); err != nil {
		t.Fatal(err)
	}
	after := l.checked(t, root)
	if len(after.Findings) != 0 || built != "a 5\n" {
		t.Errorf("check with the line taken out: %+v; the built file is %q", after.Findings, built)
	}
}

// limitBound is comparingBound where the added rule holds a number.
func limitBound(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Rules = append(book.Rules, model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must,
			Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: int64(3), Options: map[string]any{}}}})
		return book, ok
	})
	p := joins(w, root)
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
	p.OnCompare = comparesLimit("base.errors.9")
	return p
}

// TestPresetAndUpgradeKeepAWeakerValueToo: each command that asks writes the
// line of change with the value it replaces, of a must rule too, and leaves the
// project's file alone. A rule whose value is kept takes no skip after it.
// Planted failure: the pin is left as it was, or takes a skip of a rule it
// also changes.
func TestPresetAndUpgradeKeepAWeakerValueToo(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"preset", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			const own = "a 5\n"
			keeps := placersKeeping(func(ch *coreapi.Change) {
				open := ch.OpenLines()
				if len(open) != 1 || !ch.Offers(open[0]) {
					t.Errorf("asked about %+v, offered none", open)
					return
				}
				if err := ch.KeepValue(open[0], "r"); err != nil {
					t.Errorf("keep: %v", err)
				}
				if ch.Offers(open[0]) {
					t.Error("the value is offered twice")
				}
				if err := ch.Keep(open[0], "", "r", ""); err == nil {
					t.Error("a rule with a kept value was left out too")
				}
			})
			got := keeps[command](t, map[string]string{ownAt: own}, limitBound)
			pin, _ := got.w.File(got.root, ".gragas/pin.json")
			const line = `{"rule": "base.errors.9", "value": 5, "was": 3, "reason": "r"}`
			if !strings.Contains(pin, line) || strings.Contains(pin, `"skip"`) {
				t.Errorf("%s %s: the pin holds %s", got.word, got.why, pin)
			}
			if have, _ := got.w.File(got.root, ownAt); have != own {
				t.Errorf("the project's file holds %q", have)
			}
		})
	}
}

// TestAKeptValueHoldsInTheFolderItsLineCovers: a weaker line that covers one
// folder has its value kept there alone.
// Planted failure: the line of change holds in the whole project.
func TestAKeptValueHoldsInTheFolderItsLineCovers(t *testing.T) {
	t.Parallel()
	keeps := placersKeeping(func(ch *coreapi.Change) {
		open := ch.OpenLines()
		if len(open) != 1 || !ch.Offers(open[0]) {
			t.Errorf("asked about %+v, offered none", open)
			return
		}
		if err := ch.KeepValue(open[0], "r"); err != nil {
			t.Errorf("keep: %v", err)
		}
	})
	got := keeps["preset"](t, map[string]string{ownAt: "a 5\n"}, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := limitBound(w, root)
		compare := p.OnCompare
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			out, err := compare(in)
			for i := range out.Lines {
				out.Lines[i].Folders = []string{"web"}
			}
			return out, err
		}
		return p
	})
	pin, _ := got.w.File(got.root, ".gragas/pin.json")
	const line = `{"rule": "base.errors.9", "value": 5, "was": 3, "in": ["web"], "reason": "r"}`
	if !strings.Contains(pin, line) {
		t.Errorf("%s %s: the pin holds %s", got.word, got.why, pin)
	}
}

// TestOneAnswerKeepsOneSetting: two rules with a setting of its own each, on
// one line of the project's file and given one number, are not offered it: a
// line of change keeps one setting. Two rules that share a setting are.
// Planted failure: the rows of one line are held to be one setting by the line
// that would be written, which names no key where its rule has one setting.
func TestOneAnswerKeepsOneSetting(t *testing.T) {
	t.Parallel()
	for name, second := range map[string]string{"two keys": "b", "one key": "a"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			offered := false
			keeps := placersKeeping(func(ch *coreapi.Change) {
				open := ch.OpenLines()
				if len(open) != 1 || len(open[0].Rules) != 2 {
					t.Errorf("asked about %+v", open)
					return
				}
				offered = ch.Offers(open[0])
			})
			got := keeps["preset"](t, map[string]string{ownAt: "a 5\n"}, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				keys := map[string]string{"base.errors.8": "a", "base.errors.9": second}
				w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
					book, ok := bookIn(data)
					for _, id := range []model.RuleID{"base.errors.8", "base.errors.9"} {
						book.Rules = append(book.Rules, model.Rule{ID: id, Status: model.Active, Strength: model.Must,
							Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: keys[string(id)], Rung: 1, RunPoint: model.RunCommit, Value: int64(3), Options: map[string]any{}}}})
					}
					return book, ok
				})
				p := joins(w, root)
				p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
				p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
					out, err := comparesLimit("base.errors.8")(in)
					other, _ := comparesLimit("base.errors.9")(in)
					if second == "b" {
						for i := range other.Lines {
							other.Lines[i] = plugin.CompareLine{Rule: "base.errors.9", Verdict: out.Lines[0].Verdict, Looser: out.Lines[0].Looser,
								File: out.Lines[0].File, Line: 1, EndLine: 1, Folders: []string{}, Ours: canon.Int(3), Theirs: canon.Int(5)}
						}
						if len(other.Lines) == 0 {
							for _, l := range out.Lines {
								l.Rule = "base.errors.9"
								other.Lines = append(other.Lines, l)
							}
						}
					}
					out.Lines = append(out.Lines, other.Lines...)
					return out, err
				}
				return p
			})
			if want := second == "a"; offered != want {
				t.Errorf("%s %s: offered %t", got.word, got.why, offered)
			}
		})
	}
}

// checked is check over root.
func (l *levelledInit) checked(t *testing.T, root model.Root) model.ProjectCheck {
	t.Helper()
	ports := l.w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords(), Rows: []coreapi.Reader{{Tool: "standin", Files: []string{"a.json"}, Kind: "entries"}}}
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "check", Engine: "v0.0.0-test"}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: l.w.Ports().Schema}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return got
}
