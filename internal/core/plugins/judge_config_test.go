package plugins_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheConfigNamesPlainFiles: a config names plain files that are neither
// git's nor gragas's, each once. Risk: a plugin reads a path outside its own.
func TestTheConfigNamesPlainFiles(t *testing.T) {
	t.Parallel()
	with := func(c plugin.ToolConfig) plugin.Tool {
		m := placing()
		m.Config = &c
		return m
	}
	// named is a manifest of tool, whose program bears the tool's id.
	named := func(tool string, c plugin.ToolConfig) plugin.Tool {
		m := with(c)
		m.Tool, m.Programs[0].Script.ID = tool, tool
		return m
	}
	if err := plugins.Judge(named("gitleaks", plugin.ToolConfig{Files: []string{".lint.yml", ".gitleaks.toml"}, Beside: []string{"lint.toml"}})); err != nil {
		t.Fatalf("a plain config is refused: %v", err)
	}
	other := named("gitmodules", plugin.ToolConfig{Files: []string{".gitmodules"}})
	as := named("gitleaks", plugin.ToolConfig{Files: []string{"a"}, RuleFiles: &plugin.ConfigRules{Dirs: "d", Ext: []string{".yml"}, As: ".gitleaks.toml"}})
	cased := named("gitleaks", plugin.ToolConfig{Files: []string{".GITLEAKS.toml"}})
	for _, c := range []struct {
		at string
		m  plugin.Tool
	}{{"/config/files/0", other}, {"/config/files/0", cased}, {"/config/rule_files/as", as}} {
		var refused *plugins.ManifestError
		if err := plugins.Judge(c.m); !errors.As(err, &refused) || refused.Path != c.at {
			t.Errorf("tool %s: %v, want it refused at %s", c.m.Tool, err, c.at)
		}
	}
	for _, c := range []struct {
		name, at string
		config   plugin.ToolConfig
	}{
		{"a path", "/config/files/0", plugin.ToolConfig{Files: []string{"a/b"}}},
		{"the folder above", "/config/beside/0", plugin.ToolConfig{Files: []string{"a"}, Beside: []string{".."}}},
		{"git's", "/config/files/0", plugin.ToolConfig{Files: []string{".GIT"}}},
		{"another tool's name", "/config/files/0", plugin.ToolConfig{Files: []string{".gitleaks.toml"}}},
		{"gragas's", "/config/files/0", plugin.ToolConfig{Files: []string{".gragas"}}},
		{".gitleaks.toml.x", "/config/files/0", plugin.ToolConfig{Files: []string{".gitleaks.toml.x"}}},
		{".GITLEAKS.TOML", "/config/files/0", plugin.ToolConfig{Files: []string{".GITLEAKS.TOML"}}},
		{".gitconfig", "/config/files/0", plugin.ToolConfig{Files: []string{".gitconfig"}}},
		{".gitattributes", "/config/files/0", plugin.ToolConfig{Files: []string{".gitattributes"}}},
		{".gitmodules", "/config/files/0", plugin.ToolConfig{Files: []string{".gitmodules"}}},
		{".GITMODULES", "/config/files/0", plugin.ToolConfig{Files: []string{".GITMODULES"}}},
		{".git", "/config/files/0", plugin.ToolConfig{Files: []string{".git"}}},
		{"twice", "/config/beside/0", plugin.ToolConfig{Files: []string{"a"}, Beside: []string{"A"}}},
		{"a rule file's name", "/config/rule_files/as", plugin.ToolConfig{Files: []string{"a"}, RuleFiles: &plugin.ConfigRules{Dirs: "d", Ext: []string{".yml"}, As: "../x"}}},
		{"a set's word", "/config/sets/of/1/word", plugin.ToolConfig{Files: []string{"a"}, Sets: &plugin.ConfigSets{Of: []plugin.ConfigWord{{Word: "all"}, {Word: "all"}}}}},
	} {
		var refused *plugins.ManifestError
		if err := plugins.Judge(with(c.config)); !errors.As(err, &refused) || refused.Path != c.at {
			t.Errorf("%s: %v, want it refused at %s", c.name, err, c.at)
		}
	}
}
