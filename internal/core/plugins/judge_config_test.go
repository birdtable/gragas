package plugins_test

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// backslashPath is the path with a backslash that testdata/backslash-path.txt
// states.
func backslashPath(t *testing.T) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "backslash-path.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(data), "\n")
}

// TestTheConfigNamesPlainFiles: a config names files below the project's
// folder that are neither git's nor gragas's, each once, up to 128 a list. Risk: a plugin reads a path outside its own.
// The two lists of 129 are the bound, one over (boundary: maxConfigNames).
func TestTheConfigNamesPlainFiles(t *testing.T) {
	t.Parallel()
	with := func(c plugin.ToolConfig) plugin.Tool {
		m := placing()
		m.Config = &c
		return m
	}
	many := func(n int) []string {
		names := make([]string, n)
		for i := range names {
			names[i] = "n" + strconv.Itoa(i)
		}
		return names
	}
	if err := plugins.Judge(with(plugin.ToolConfig{Files: []string{".lint.yml", ".config/lint.yml"}, Beside: many(128)})); err != nil {
		t.Fatalf("a config of paths is refused: %v", err)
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
		{"a path out", "/config/files/0", plugin.ToolConfig{Files: []string{"a/../b"}}},
		{"a path from the root", "/config/files/0", plugin.ToolConfig{Files: []string{"/a"}}},
		{"a path not clean", "/config/files/0", plugin.ToolConfig{Files: []string{"a//b"}}},
		{"a backslash", "/config/files/0", plugin.ToolConfig{Files: []string{backslashPath(t)}}},
		{"a pattern", "/config/beside/0", plugin.ToolConfig{Files: []string{"a"}, Beside: []string{"b/*.yml"}}},
		{"git's folder", "/config/files/0", plugin.ToolConfig{Files: []string{"a/.git/b"}}},
		{"too long", "/config/files/0", plugin.ToolConfig{Files: []string{strings.Repeat("a/", 64) + "b"}}},
		{"files over the bound", "/config/files", plugin.ToolConfig{Files: many(129)}},
		{"beside over the bound", "/config/beside", plugin.ToolConfig{Files: []string{"a"}, Beside: many(129)}},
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

// TestAConfigMayLieBelowTheGithubFolder: a path of exactly two steps in files
// and beside may begin with .github, and nothing else of git's passes there
// or anywhere a plugin's file is placed. Risk: a plugin reads git's own files,
// or writes below .github.
func TestAConfigMayLieBelowTheGithubFolder(t *testing.T) {
	t.Parallel()
	with := func(c plugin.ToolConfig) plugin.Tool {
		m := placing()
		m.Config = &c
		return m
	}
	both := plugin.ToolConfig{Files: []string{".github/actionlint.yaml", ".github/.lint.yml"}, Beside: []string{".github/zizmor.yml"}}
	if err := plugins.Judge(with(both)); err != nil {
		t.Fatalf("a config below .github is refused: %v", err)
	}
	for _, name := range []string{
		".github", ".github/workflows/x.yml", ".GitHub/x", ".git/config", ".github/.gitconfig",
		".github/.gragas", "x/.github/y",
	} {
		for at, c := range map[string]plugin.ToolConfig{
			"/config/files/0":  {Files: []string{name}},
			"/config/beside/0": {Files: []string{"a"}, Beside: []string{name}},
		} {
			var refused *plugins.ManifestError
			if err := plugins.Judge(with(c)); !errors.As(err, &refused) || refused.Path != at {
				t.Errorf("%s: %v, want it refused at %s", name, err, at)
			}
		}
	}
	as := with(plugin.ToolConfig{Files: []string{"a"}, RuleFiles: &plugin.ConfigRules{Dirs: "d", Ext: []string{".yml"}, As: ".github/x.yml"}})
	placed := placing()
	placed.Place[0] = ".github/x.yml"
	for at, m := range map[string]plugin.Tool{"/config/rule_files/as": as, "/place/0": placed} {
		var refused *plugins.ManifestError
		if err := plugins.Judge(m); !errors.As(err, &refused) || refused.Path != at {
			t.Errorf("%v, want it refused at %s", err, at)
		}
	}
}
