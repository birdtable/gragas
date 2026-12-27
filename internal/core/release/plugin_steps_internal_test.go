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
