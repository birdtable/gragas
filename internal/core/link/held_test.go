package link_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestHeldAgainstSaysHowAProjectsEntryStands: each word, against what the release's
// own file reads back. Risk: a rule a project switched off or loosened reads as
// held, or a fault of the release reads as the project's.
func TestHeldAgainstSaysHowAProjectsEntryStands(t *testing.T) {
	t.Parallel()
	entry := func(on bool, severity string, options canon.Value) plugin.Entry {
		s := plugin.Severity(severity)
		return plugin.Entry{Key: "k", On: on, Severity: &s, Options: options}
	}
	set := entry(true, "warning", canon.Object{"max": canon.Int(4)})
	added := entry(true, "warning", canon.Object{"max": canon.Int(4), "allow": canon.String("x")})
	bare := plugin.Entry{Key: "k", On: true, Options: set.Options}
	for name, c := range map[string]struct {
		want, got []plugin.Entry
		word      link.HeldWord
	}{
		"the same":             {[]plugin.Entry{set}, []plugin.Entry{set}, link.HeldAsSet},
		"a higher severity":    {[]plugin.Entry{set}, []plugin.Entry{entry(true, "error", set.Options)}, link.HeldTighter},
		"a lower severity":     {[]plugin.Entry{entry(true, "error", nil)}, []plugin.Entry{entry(true, "warning", nil)}, link.HeldWeaker},
		"switched off":         {[]plugin.Entry{set}, []plugin.Entry{entry(false, "warning", nil)}, link.HeldOff},
		"not there":            {[]plugin.Entry{set}, nil, link.HeldAbsent},
		"an option added":      {[]plugin.Entry{set}, []plugin.Entry{added}, link.HeldDiffers},
		"no severity here":     {[]plugin.Entry{set}, []plugin.Entry{bare}, link.HeldDiffers},
		"no severity there":    {[]plugin.Entry{bare}, []plugin.Entry{set}, link.HeldDiffers},
		"the release's twice":  {[]plugin.Entry{set, set}, []plugin.Entry{set}, link.HeldNotJudged},
		"the project's twice":  {[]plugin.Entry{set}, []plugin.Entry{set, set}, link.HeldDiffers},
		"the release reads no": {nil, []plugin.Entry{set}, link.HeldNotJudged},
		"the release's is off": {[]plugin.Entry{entry(false, "warning", nil)}, []plugin.Entry{set}, link.HeldNotJudged},
	} {
		got := link.HeldAgainst([]link.HeldEntry{{Key: "k", On: true, Rules: []model.RuleID{"a.b.1"}}}, c.want, c.got)
		if len(got) != 1 || got[0].Word != c.word || !slices.Equal(got[0].Rules, []model.RuleID{"a.b.1"}) {
			t.Errorf("%s: got %+v, want %s", name, got, c.word)
		}
	}
	unbound := link.HeldAgainst(nil, []plugin.Entry{set}, []plugin.Entry{added})
	if len(unbound) != 1 || unbound[0].Word != link.HeldUnmapped || unbound[0].Rules != nil {
		t.Errorf("an entry no binding names: got %+v", unbound)
	}
	if same := link.HeldAgainst(nil, []plugin.Entry{set}, []plugin.Entry{set}); len(same) != 0 {
		t.Errorf("an entry no binding names, held the same: got %+v", same)
	}
}

// TestJoinedPresetSetsWhatThePresetSets: two rules' options of one key are one
// entry. Risk: a config that sets both reads as differing from each.
func TestJoinedPresetSetsWhatThePresetSets(t *testing.T) {
	t.Parallel()
	of := func(name string, severity model.Severity) model.PresetEntry {
		return model.PresetEntry{Binding: model.Binding{Tool: "lint", Key: "depguard", Severity: severity, MembersAdd: []string{"rules"}, Options: map[string]any{"rules": map[string]any{name: true}}}}
	}
	preset := []model.PresetEntry{of("a", "error"), of("b", "error"), of("c", model.SeverityOff)}
	got := link.JoinedPreset(preset, nil, func(int) bool { return true })
	for i, want := range []string{"map[rules:map[a:true b:true]]", "map[rules:map[a:true b:true]]", "map[rules:map[c:true]]"} {
		if said := fmt.Sprint(got[i].Binding.Options); said != want {
			t.Errorf("entry %d sets %s, want %s", i, said, want)
		}
	}
	// a rule not judged brings its options to its own entry alone
	got = link.JoinedPreset(preset, nil, func(i int) bool { return i == 0 })
	for i, want := range []string{"map[rules:map[a:true]]", "map[rules:map[a:true b:true]]"} {
		if said := fmt.Sprint(got[i].Binding.Options); said != want {
			t.Errorf("with a alone judged, entry %d sets %s, want %s", i, said, want)
		}
	}
}

// TestHeldAgainstComparesExceptionsByWhatTheySay: both sides are decoded apart,
// as two reads of a config are. Risk: equal exceptions read as a difference, or
// another exception reads as held.
func TestHeldAgainstComparesExceptionsByWhatTheySay(t *testing.T) {
	t.Parallel()
	read := func(excepts ...string) []plugin.Entry {
		v, err := canon.Decode([]byte(`{"key":"k","on":true,"severity":"error","except":[` +
			strings.Join(excepts, ",") + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		var e plugin.Entry
		if err := e.FromCanon(v); err != nil {
			t.Fatal(err)
		}
		return []plugin.Entry{e}
	}
	const (
		tests = `{"files":["test/**"],"on":true,"severity":"warning","value":{"max":4}}`
		gen   = `{"outside":["gen/**"],"on":false}`
		cut   = `{"on":true,"partial":true,"at":"a/overrides"}`
	)
	other := func(from, to string) string { return strings.Replace(tests, from, to, 1) }
	for name, c := range map[string]struct {
		want, got []plugin.Entry
		word      link.HeldWord
	}{
		"the same":                {read(tests, gen), read(tests, gen), link.HeldAsSet},
		"in another order":        {read(tests, gen), read(gen, tests), link.HeldDiffers},
		"another severity":        {read(tests), read(other(`"warning"`, `"error"`)), link.HeldDiffers},
		"another on":              {read(tests), read(other(`"on":true`, `"on":false`)), link.HeldDiffers},
		"another value":           {read(tests), read(other(`4`, `5`)), link.HeldDiffers},
		"another folder in files": {read(tests), read(other(`test/**`, `src/**`)), link.HeldDiffers},
		"another place in at":     {read(cut), read(strings.Replace(cut, "a/", "b/", 1)), link.HeldDiffers},
		"one more here":           {read(tests), read(tests, gen), link.HeldDiffers},
		"one more there":          {read(tests, gen), read(tests), link.HeldDiffers},
		"one twice for another":   {read(tests, gen), read(tests, tests), link.HeldDiffers},
	} {
		got := link.HeldAgainst([]link.HeldEntry{{Key: "k", On: true}}, c.want, c.got)
		if len(got) != 1 || got[0].Word != c.word {
			t.Errorf("%s: got %+v, want %s", name, got, c.word)
		}
	}
}
