package release

import "testing"

// TestTheLargestStepOfRulesAndPluginsSetsTheVersion: a release where a rule
// and a plugin both moved is of the larger of the two sizes.
//
// Risk: a plugin's major goes out as the rules' patch, or takes a rules'
// major down. Planted: the plugin's size alone, and the rules' alone.
func TestTheLargestStepOfRulesAndPluginsSetsTheVersion(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rules, plugin Level
		version       string
	}{
		"the plugin is larger": {LevelPatch, LevelMajor, "2.0.0"},
		"the rule is larger":   {LevelMinor, LevelPatch, "1.3.0"},
		"alike":                {LevelMinor, LevelMinor, "1.3.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := "1.2.3"
			rules := Bumped{Level: c.rules, Version: "1.3.0"}
			if c.rules == LevelPatch {
				rules.Version = "1.2.4"
			}
			got, err := atLeast(rules, v, []PluginStep{{"a step", c.plugin}})
			if err != nil || got.Level != max(c.rules, c.plugin) || got.Version != c.version {
				t.Errorf("atLeast = %v %q, %v; want %q", got.Level, got.Version, err, c.version)
			}
		})
	}
}

// TestTheProposedNoteSaysNothingFalseBesideAPluginsStep: a reworded rule
// beside a plugin's step is told as rewording, whatever size the plugin set.
//
// Risk: the note says rules were added where none was, or that nothing fails
// which passed beside a mended plugin. Planted: the sentence picked by the
// raised size, and the patch's sentence as it is.
func TestTheProposedNoteSaysNothingFalseBesideAPluginsStep(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		raised Level
		line   string
	}{
		"a plugin's patch": {LevelPatch, "the plugin p 1.0.0 to 1.0.1"},
		"a plugin's minor": {LevelMinor, "the plugin p 1.0.0 to 1.1.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := releaseNote(Bumped{Level: c.raised}, LevelPatch, 1, []PluginStep{{c.line, c.raised}})
			want := "This release rewords explanations and fixes. Of what this release ships: " + c.line + "."
			if got != want {
				t.Errorf("note %q; want %q", got, want)
			}
		})
	}
}
