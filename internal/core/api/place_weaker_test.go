package coreapi_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ownThree is a settings file of the project's with one line weaker than a
// rule, one stricter and one extra.
const ownThree = "a off\n  b on {\"max\":1}\nd on\n"

// comparing installs joins' plugin, which compares too, and answers each line
// of the project's own file with the verdict of its place in ownThree.
func comparing(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	p := joins(w, root)
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
	p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
		loose, tight := true, false
		for _, f := range in.Own {
			for i, c := range []plugin.CompareLine{
				{Rule: "a", Verdict: plugin.VerdictWeaker, Looser: &loose, Theirs: canon.String("off"), Ours: canon.String("error")},
				{Rule: "b", Verdict: plugin.VerdictStricter, Looser: &tight},
				{Rule: "d", Verdict: plugin.VerdictExtra},
			} {
				c.File, c.Line, c.EndLine, c.Folders = f.Path, i+1, i+1, []string{}
				out.Lines = append(out.Lines, c)
			}
		}
		return out, nil
	}
	return p
}

// comparingBound is comparing over a release with a rule behind the weaker
// line, so there is something to ask about it.
func comparingBound(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Rules = append(book.Rules, model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must,
			Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
		return book, ok
	})
	p := comparing(w, root)
	// as a real plugin does, it names a line by the rule, and only for a rule
	// it is handed
	every := p.OnCompare
	p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		out, err := every(in)
		handed := slices.ContainsFunc(in.Packages, func(pkg plugin.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e plugin.BuildEntry) bool { return slices.Contains(e.Rules, "base.errors.9") })
		})
		lines := []plugin.CompareLine{}
		for _, l := range out.Lines {
			if l.Rule == "a" {
				if !handed {
					continue
				}
				l.Rule = "base.errors.9"
			}
			lines = append(lines, l)
		}
		out.Lines = lines
		return out, err
	}
	return p
}

// weakerSaid is the lines of p's section on the project's weaker lines.
func weakerSaid(p model.Plan) []string {
	for _, s := range p.Sections {
		if strings.HasPrefix(s.Title, "Your lines that are weaker") {
			return s.Lines
		}
	}
	return nil
}

// TestAWeakerLineUnderANamesListIsMaskedOnTheScreenAlone: the plan of each
// command holds the true words of a weaker line and shows the listed name
// masked, and a line that may hold a login is said by neither.
//
// Risk: a plan masked in its own lines is asked about as though nothing were
// hidden, and its digest moves with the list. Planted: the masked words as the
// plan's lines.
func TestAWeakerLineUnderANamesListIsMaskedOnTheScreenAlone(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	for command, run := range placersUnder(names, "^zorbquux$\n") {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			said := func(own string) (lines, shown string) {
				for _, s := range run(t, map[string]string{ownAt: own}, comparing).plan.Sections {
					if strings.HasPrefix(s.Title, "Your lines that are weaker") {
						return strings.Join(s.Lines, "\n"), strings.Join(s.Shown.Lines, "\n")
					}
				}
				t.Fatalf("%s: no section for %q", command, own)
				return "", ""
			}
			lines, shown := said("a off zorbquux\n")
			if !strings.Contains(lines, "zorbquux") || strings.Contains(shown, "zorbquux") || !strings.Contains(shown, "<name>") {
				t.Errorf("%s: the plan holds %q and shows %q", command, lines, shown)
			}
			lines, shown = said("a off https://me:hunter2@example.test/x\n")
			if strings.Contains(lines+shown, "hunter2") {
				t.Errorf("%s: a login is said: %q, shown %q", command, lines, shown)
			}
		})
	}
}

// TestAPlanNamesEachOwnLineThatIsWeakerThanARule:over a project whose own
// file holds a weaker, a stricter and an extra line, the plan of init, preset
// and upgrade names the weaker one alone, with what it sets, what the release
// asks and the line to take out, asks about that one line, and the file keeps
// its bytes. A plugin that
// compares nothing has the plan say nothing of the lines, and the run ends as
// it does without the section.
//
// Risk: a person is told to take out a line that is no weaker, or gragas
// writes into their file. Planted: every verdict named.
func TestAPlanNamesEachOwnLineThatIsWeakerThanARule(t *testing.T) {
	t.Parallel()
	versions := map[string]string{"init": "0.9.0", "preset": "1.0.0", "upgrade": "1.1.0"}
	for command, run := range placers() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			got := run(t, map[string]string{ownAt: ownThree}, comparingBound)
			want := []string{ownAt + `:1: standin base.errors.9 is "off" in your line, and release ` + versions[command] + ` asks "error"; take out line 1: "a off"`}
			if said := weakerSaid(got.plan); !slices.Equal(said, want) {
				t.Errorf("%s (%s %s): the plan says %q, want %q", command, got.word, got.why, said, want)
			}
			if len(got.open) != 1 || got.open[0].Span != "line 1" || len(got.open[0].Rules) == 0 {
				t.Errorf("%s: asked about %+v, want the weaker line alone", command, got.open)
			}
			if have, _ := got.w.File(got.root, ownAt); have != ownThree {
				t.Errorf("%s: the project's file holds %q, want %q", command, have, ownThree)
			}
			bare := run(t, map[string]string{ownAt: ownThree}, joins)
			if said := weakerSaid(bare.plan); said != nil || bare.word != got.word {
				t.Errorf("%s, a plugin that compares nothing: %s with %q, want %s with no line", command, bare.word, said, got.word)
			}
		})
	}
}

// TestAKeptRuleIsLeftOutOfTheSameBuildAndASkippedOneIsCovered: a line kept
// before the yes has its rule left out of what that plan places, and a line of
// a rule the pin skips stands among the covered ones.
//
// Risk: the next check calls the placed files stale, or a skipped line is
// said nothing of.
func TestAKeptRuleIsLeftOutOfTheSameBuildAndASkippedOneIsCovered(t *testing.T) {
	t.Parallel()
	const rule = "base.errors.9"
	versions := map[string]string{"preset": "1.0.0", "upgrade": "1.1.0"}
	for command := range versions {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			var left []plugin.RuleLeftOut
			install := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := comparingBound(w, root)
				build := p.OnBuild
				p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
					left = in.LeftOut
					return build(in)
				}
				return p
			}
			keeps := placersKeeping(func(ch *coreapi.Change) {
				if open := ch.OpenLines(); len(open) != 1 {
					t.Errorf("asked about %+v", open)
				} else if err := ch.Keep(open[0], "", "r", ""); err != nil {
					t.Errorf("keep: %v", err)
				}
			})
			got := keeps[command](t, map[string]string{ownAt: ownThree}, install)
			pin, _ := got.w.File(got.root, ".gragas/pin.json")
			if len(left) != 1 || left[0].Rule != rule || !strings.Contains(pin, rule) {
				t.Errorf("%s %s: the build leaves out %+v, and the pin holds %s", got.word, got.why, left, pin)
			}
			skipped := strings.Replace(upPin("1.0.0"), "{", `{"skip":[{"rule":"`+rule+`","reason":"r"}],`, 1)
			again := placers()[command](t, map[string]string{ownAt: ownThree, ".gragas/pin.json": skipped}, comparingBound)
			covered := slices.ContainsFunc(again.plan.Sections, func(s model.Section) bool {
				return s.Title == "Your lines the pin's skip covers" && strings.Contains(strings.Join(s.Lines, "\n"), rule)
			})
			if !covered || len(again.open) != 0 {
				t.Errorf("%s %s: the plan's sections are %+v, asked about %+v", again.word, again.why, again.plan.Sections, again.open)
			}
		})
	}
}
