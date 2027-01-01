package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPlaceIsWeakerByTheFilesItTakesIn: a place falls short where a tracked
// file it held is held no more, and one that lets the rule through where it
// takes in a file it did not. Risk: a narrowed pattern leaves code unchecked and
// the check says nothing, or a file moved with its pattern is a finding.
func TestAPlaceIsWeakerByTheFilesItTakesIn(t *testing.T) {
	t.Parallel()
	paths := model.Place{ID: "views", Shape: "paths"}
	exempts := model.Place{ID: "generated", Shape: "paths", Exempts: true}
	words := model.Place{ID: "names", Shape: "words"}
	holed := model.Place{ID: "golden-files", Shape: "paths", Example: `["cmd/{command}/testdata/{kind}.golden"]`}
	files := []string{"gen/a", "new/x", "src/a/x", "src/b/y"}
	for name, c := range map[string]struct {
		place         model.Place
		before, after []string
		want          string
	}{
		"the same":                 {paths, []string{"src/**"}, []string{"src/**"}, ""},
		"narrowed":                 {paths, []string{"src/**"}, []string{"src/a/**"}, "no longer takes in src/b/y"},
		"two files lost":           {paths, []string{"src/**"}, []string{"gen/**"}, "no longer takes in src/a/x and 1 more"},
		"a folder for its files":   {paths, []string{"src/b"}, []string{"src/a"}, "no longer takes in src/b/y"},
		"moved with its file":      {paths, []string{"old/**"}, []string{"new/**"}, ""},
		"not named now":            {paths, []string{"old/**"}, nil, "it is not named now"},
		"newly named":              {paths, nil, []string{"src/**"}, ""},
		"an exemption grown":       {exempts, []string{"gen/**"}, []string{"gen/**", "src/b/**"}, "now takes in src/b/y"},
		"an exemption newly named": {exempts, nil, []string{"gen/**"}, "now takes in gen/a"},
		"an exemption dropped":     {exempts, []string{"gen/**"}, nil, ""},
		"a word lost":              {words, []string{"a", "b"}, []string{"a"}, "no longer takes in b"},
		"a word added":             {words, []string{"a"}, []string{"a", "b"}, ""},
		"a hole no tool fills":     {paths, []string{"src/**"}, []string{"src/{x}/**"}, "no longer takes in src/a/x and 1 more"},
		"a hole a checker fills":   {holed, []string{"src/**"}, []string{"src/{x}/**"}, ""},
	} {
		if got := weaker(c.place, c.before, c.after, files); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestEachPatternIsSaidWithItsFiles: the plan of init --places counts the files
// under each pattern. Risk: a pattern that takes in nothing reads as one that
// holds.
func TestEachPatternIsSaidWithItsFiles(t *testing.T) {
	t.Parallel()
	got := withCounts(model.Place{}, []string{"src/**", "gen", "none/**"}, []string{"gen/a", "src/a/x", "src/b/y"})
	want := []string{"src/** (2 files)", "gen (1 file)", "none/** (0 files)"}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestALiveWaiverAtThePinClearsAWeakenedPlace. Risk: a project a person agreed
// to loosen can never pass, or a waiver elsewhere or past its day clears it.
func TestALiveWaiverAtThePinClearsAWeakenedPlace(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{
		{Fills: map[string]any{"/files": "views"}},
	}}}}
	waiver := skipAt("go.a.1", ".gragas/pin.json", "2030-01-02")
	elsewhere := skipAt("go.a.1", "src", "2030-01-02")
	whole := skipAt("go.a.1", ".", "2030-01-02")
	two := model.Book{Rules: []model.Rule{book.Rules[0], {ID: "go.b.1", Status: model.Active, Bindings: book.Rules[0].Bindings}}}
	var both project.Loaded
	both.PinPath, both.Pin.Rulebook = ".gragas/pin.json", "r"
	both.Pin.Tags, both.Pin.Skips = []string{model.PartDimension + ":go"}, []model.Skip{waiver}
	left := placeWeaker(both, baseRules{book: two}, weakened{"views", "views", "it is not named now"}, "2030-01-01", model.ProjectCheck{})
	if len(left.Findings) != 1 || left.Findings[0].Rule != "go.b.1" || len(left.Exempt) != 1 {
		t.Errorf("a waiver of one of two rules: findings %+v, exempt %q; want the other's finding", left.Findings, left.Exempt)
	}
	for name, c := range map[string]struct {
		waivers []model.Skip
		today   string
		cleared bool
	}{
		"no waiver":            {nil, "2030-01-01", false},
		"a waiver at the pin":  {[]model.Skip{waiver}, "2030-01-01", true},
		"a line with no until": {[]model.Skip{forGood(waiver)}, "2030-01-01", false},
		"past its day":         {[]model.Skip{waiver}, "2030-01-03", false},
		"at another path":      {[]model.Skip{elsewhere}, "2030-01-01", false},
		"of the whole project": {[]model.Skip{whole}, "2030-01-01", false},
	} {
		var l project.Loaded
		l.PinPath, l.Pin.Rulebook = ".gragas/pin.json", "r"
		l.Pin.Tags = []string{model.PartDimension + ":go"}
		l.Pin.Skips = c.waivers
		out := placeWeaker(l, baseRules{book: book}, weakened{"views", "views", "it is not named now"}, c.today, model.ProjectCheck{})
		if got := len(out.Findings) == 0 && len(out.Exempt) == 1; got != c.cleared {
			t.Errorf("%s: findings %+v, exempt %q; cleared want %v", name, out.Findings, out.Exempt, c.cleared)
		}
	}
}

// TestAnExemptingPatternThatTakesInNothingIsSaid. Risk: a pattern waits in the
// pin and lets files through once they are put under it, with no word.
func TestAnExemptingPatternThatTakesInNothingIsSaid(t *testing.T) {
	t.Parallel()
	d := model.Place{ID: "generated", Shape: "paths", Exempts: true}
	files := []string{"gen/a"}
	if got := ahead(d, "generated", nil, []string{"gen/**"}, files); len(got) != 0 {
		t.Errorf("a pattern that takes in a file: %+v", got)
	}
	if got := ahead(d, "generated", []string{"later/**"}, []string{"later/**"}, files); len(got) != 0 {
		t.Errorf("a pattern the merge base had: %+v", got)
	}
	if got := ahead(d, "generated", nil, []string{"later/**"}, files); len(got) != 1 {
		t.Errorf("a new pattern that takes in nothing: %+v", got)
	}
	if got := ahead(d, "generated", nil, []string{"{gen,later}/**"}, files); len(got) != 1 || strings.Contains(got[0].Msg, "no tracked file") || !strings.Contains(got[0].Msg, "does not read the sign {") {
		t.Errorf("a pattern with a sign that is not read: %+v", got)
	}
}

// TestAPinWhosePlacesTheReleaseRefusesIsOneFinding. Risk: a made-up id in the
// pin turns off what holds places, and check ends green.
func TestAPinWhosePlacesTheReleaseRefusesIsOneFinding(t *testing.T) {
	t.Parallel()
	book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}}}}
	for name, c := range map[string]struct {
		places map[string]any
		red    bool
	}{
		"a known place": {map[string]any{"views": []any{"web/**"}}, false},
		"an unknown id": {map[string]any{"made-up": []any{"zorb"}}, true},
		"a wrong form":  {map[string]any{"views": map[string]any{"g": []any{"zorb"}}}, true},
	} {
		var l project.Loaded
		l.PinPath, l.Pin.Places = ".gragas/pin.json", c.places
		out := placesRefused(book, l, nil, model.ProjectCheck{})
		if (len(out.Findings) == 1) != c.red || c.red && (!out.Findings[0].Fails() || strings.Contains(out.Findings[0].Msg, "zorb")) {
			t.Errorf("%s: %+v; want a failing finding with no value: %v", name, out.Findings, c.red)
		}
	}
}
