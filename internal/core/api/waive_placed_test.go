package coreapi_test

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAWaivedFolderIsLeftOutOfThePlacedFile: waive of a folder, then the
// build, gives a placed file with the rule off in that folder and on
// elsewhere: the build is handed the rule as left out of that folder alone,
// with the rule still in its entry, and what it answers is what is placed.
// Risk: a waiver that changes nothing the tool reads, or one that switches the
// rule off for the whole project.
func TestAWaivedFolderIsLeftOutOfThePlacedFile(t *testing.T) {
	t.Parallel()
	const rule = "base.errors.9"
	u := waivable(t, rule, map[string]string{"internal/legacy/a.go": "package legacy\n"})
	w, root, _, change := presetIn(t, u)
	standin := joins(w, root)
	var asked []plugin.BuildRequest
	standin.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		asked = append(asked, in)
		text := releaseAndOwn(in)
		for _, l := range in.LeftOut {
			text += l.Rule + " off in " + strings.Join(l.Folders, ", ") + "\n"
		}
		return builtConf(text), nil
	}
	c := waivedFolder(t, w, u, rule)
	if out := c.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the waive ended %+v, want done", out)
	}
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	ch.Preview(t.Context())
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the build ended %+v, want done", out)
	}
	if len(asked) == 0 {
		t.Fatal("nothing was built")
	}
	last := asked[len(asked)-1]
	want := []plugin.RuleLeftOut{{Rule: rule, Folders: []string{"internal/legacy"}, Until: "2099-12-31"}}
	if !reflect.DeepEqual(last.LeftOut, want) {
		t.Errorf("the build is handed left_out %+v, want %+v", last.LeftOut, want)
	}
	on := slices.ContainsFunc(last.Packages, func(p plugin.BuildPackage) bool {
		return slices.ContainsFunc(p.Entries, func(e plugin.BuildEntry) bool { return slices.Contains(e.Rules, rule) })
	})
	if !on {
		t.Errorf("no package of the build holds %s, so it is off everywhere: %+v", rule, last.Packages)
	}
	got, _ := w.File(root, placedAt)
	if line := rule + " off in internal/legacy\n"; !strings.HasSuffix(got, line) {
		t.Errorf("%s holds %q, want it to end %q", placedAt, got, line)
	}
}

// waivable is a placed project that can waive rule, which its release binds to
// the stand-in's tool, holding files beside what the release placed.
func waivable(t *testing.T, rule string, files map[string]string) upProject {
	t.Helper()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn()}
	u.ask = func(a *coreapi.ProjectAsk) { a.Today = func() string { return "2026-12-30" } }
	// the pin names the part base, which the stand-in's release lacks, and it
	// binds no rule to the stand-in's tool, so a rule of that part is added
	bound := boundStandin(t)
	u.ships = func(tree map[string]string) {
		tree[format.RulebookFile] = strings.NewReplacer(`go.errors.9`, rule, `"parts": ["go"]`, `"parts": ["base"]`).Replace(bound(tree[format.RulebookFile]))
		tree[format.RulebookFile] = strings.Replace(tree[format.RulebookFile], "\"structure\": {\n    \"format\": 0\n  }",
			`"structure": {"format": 0, "layers": [{"name": "Base", "order": 1, "slug": "bases",
    "parts": [{"concerns": [], "layer": "bases", "name": "Base", "order": 1, "slug": "base"}]}]}`, 1)
	}
	u.files = map[string]string{upLock: presetHolds(t, u, placedText), placedAt: placedText}
	maps.Copy(u.files, files)
	return u
}

// waivedFolder is the waive of rule under internal/legacy in u's project in w.
func waivedFolder(t *testing.T, w *porttest.World, u upProject, rule string) *coreapi.Change {
	t.Helper()
	c, r, err := coreapi.Waive(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "waive-1"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
		model.WaiveRule{Rule: rule, Path: "internal/legacy", Reason: "Old code.", Owner: "team-a", Expiry: "2099-12-31"})
	if err != nil || r != nil {
		t.Fatalf("refused %v, err %v; want the change", r, err)
	}
	return c
}

// TestWaiveSaysWhereAToolLeavesNoRuleOutByFolder: of a waiver of one folder,
// the next build is asked with the waiver in it, and a tool whose build answers
// that it does not leave that rule out there is told so. One whose build does,
// or answers that of another rule or folder, is told nothing.
// Risk: the person takes the built file to leave the rule on there, or writes a
// comment the built file makes needless.
func TestWaiveSaysWhereAToolLeavesNoRuleOutByFolder(t *testing.T) {
	t.Parallel()
	const rule = "base.errors.9"
	const said = "standin: the built file does not leave " + rule + " out there (no key for a folder): write the comment"
	undone := func(rule, folder string) []plugin.NotDone {
		return []plugin.NotDone{{Rule: rule, What: string(plugin.AbilityLeaveOutFolder), Folders: []string{folder}, Why: "no key for a folder"}}
	}
	for name, c := range map[string]struct {
		undone []plugin.NotDone
		want   bool
	}{
		"the build does it":        {},
		"not done for this rule":   {undone(rule, "internal/legacy"), true},
		"not done for another one": {undone: undone("other", "internal/legacy")},
		"not done in another one":  {undone: undone(rule, "cmd")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := waivable(t, rule, map[string]string{"internal/legacy/a.go": "package legacy\n"})
			w, root, _, _ := presetIn(t, u)
			standin := joins(w, root)
			standin.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				out := builtConf(releaseAndOwn(in))
				if len(in.LeftOut) > 0 {
					out.NotDone = c.undone
				}
				return out, nil
			}
			out, ok := waivedFolder(t, w, u, rule).Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			var lines []string
			for _, s := range out.Plan.Sections {
				if s.Title == "suppression" {
					lines = s.Lines
				}
			}
			if got := slices.Contains(lines, said); got != c.want || len(lines) == 0 {
				t.Errorf("waive says %q; the line %q there: %t, want %t", lines, said, got, c.want)
			}
		})
	}
}

// TestAWaiveNamesTheOwnLineThatStillWins: where a line of the project's own
// linter file turns the waived rule off everywhere, the plan of waive says the
// line still wins and names it to be taken out. With no such line, with one of
// another folder alone and with one of another rule, it says nothing of them.
// Risk: the waiver reads as if it were enough, and the rule stays off.
func TestAWaiveNamesTheOwnLineThatStillWins(t *testing.T) {
	t.Parallel()
	const rule = "base.errors.9"
	const own = "a off\n"
	for name, c := range map[string]struct {
		line    plugin.CompareLine
		want    []string
		verdict plugin.Verdict
		unseen  []plugin.Unread
	}{
		"off everywhere": {line: plugin.CompareLine{Rule: rule, Folders: []string{}}, want: []string{
			ownAt + `:1: standin ` + rule + ` is "off" in your line, and release 1.0.0 asks "error"; take out line 1: "a off"`}},
		"off in the waived folder": {line: plugin.CompareLine{Rule: rule, Folders: []string{"internal"}}, want: []string{
			ownAt + `:1: standin ` + rule + ` is "off" in your line, and release 1.0.0 asks "error"; take out line 1: "a off"`}},
		"off in another folder": {line: plugin.CompareLine{Rule: rule, Folders: []string{"cmd"}}},
		"off for another rule":  {line: plugin.CompareLine{Rule: "other", Folders: []string{}}},
		"a line the plugin can't judge": {line: plugin.CompareLine{Rule: rule, Folders: []string{}}, verdict: plugin.VerdictTwice, want: []string{
			ownAt + `:1: standin ` + rule + ` is "off" in your line, and release 1.0.0 asks "error"; the plugin can't tell whether this is weaker, so read line 1`}},
		"a covered line that is not judged": {line: plugin.CompareLine{Rule: rule, Folders: []string{}}, verdict: plugin.VerdictCovered},
		"a file not seen whole": {line: plugin.CompareLine{Rule: "other", Folders: []string{}},
			unseen: []plugin.Unread{{File: ownAt, Why: "it imports another file"}}, want: []string{
				`standin: ` + ownAt + ` was not seen whole (it imports another file): a line there that turns ` + rule + ` off still wins over this waiver`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := waivable(t, rule, map[string]string{ownAt: own})
			w, root, _, _ := presetIn(t, u)
			standin := comparing(w, root)
			if c.unseen != nil {
				standin.Facts.Needs = append(standin.Facts.Needs, plugin.FeatureCompareUnseen)
			}
			standin.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
				loose := true
				for _, f := range in.Own {
					l := c.line
					l.File, l.Line, l.EndLine, l.Verdict, l.Looser = f.Path, 1, 1, plugin.VerdictWeaker, &loose
					l.Theirs, l.Ours = canon.String("off"), canon.String("error")
					if c.verdict != "" {
						l.Verdict, l.Looser = c.verdict, nil
					}
					out.Lines = append(out.Lines, l)
				}
				out.Unseen = c.unseen
				return out, nil
			}
			ch := waivedFolder(t, w, u, rule)
			out, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			var got []string
			for _, s := range out.Plan.Sections {
				if strings.HasPrefix(s.Title, "your own lines that still win") {
					got = s.Lines
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("waive says %q, want %q", got, c.want)
			}
		})
	}
}

// TestWaiveNamesPresetWhereItChangesAPlacedFile: where the build with the
// waiver differs from the build without it in a file the project has placed,
// the plan of waive and its applied end name gragas preset --apply. Where it
// differs in none, neither says a word of it.
// Risk: the person runs check next, which ends 1 on a file the waiver made
// old, or is sent to write files that are right.
func TestWaiveNamesPresetWhereItChangesAPlacedFile(t *testing.T) {
	t.Parallel()
	const rule = "base.errors.9"
	const line = "gragas preset --apply"
	for name, changes := range map[string]bool{"the built file changes": true, "it stays as it was": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := waivable(t, rule, map[string]string{"internal/legacy/a.go": "package legacy\n"})
			w, root, _, _ := presetIn(t, u)
			standin := joins(w, root)
			standin.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				text := releaseAndOwn(in)
				if changes && len(in.LeftOut) > 0 {
					text += "left out\n"
				}
				return builtConf(text), nil
			}
			ch := waivedFolder(t, w, u, rule)
			out, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			var said []string
			for _, s := range out.Plan.Sections {
				if s.Title == "what you do next" {
					said = s.Lines
				}
			}
			var want []string
			wantNext := ""
			if changes {
				want, wantNext = []string{"once this is applied: " + line + ", which writes the placed files again"}, line
			}
			if !slices.Equal(said, want) {
				t.Errorf("waive's plan says %q next, want %q", said, want)
			}
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the waive ended %+v, want done", out)
			}
			if _, next := ch.Closing(); next != wantNext {
				t.Errorf("waive ends on the next line %q, want %q", next, wantNext)
			}
		})
	}
}
