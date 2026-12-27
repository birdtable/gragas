package plugins_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestJudgeBuild holds a build answer to the manifest's patterns and packages.
func TestJudgeBuild(t *testing.T) {
	t.Parallel()
	own := "mine.conf"
	tool := plugin.Tool{Build: &plugin.ManifestBuild{Own: &own, Names: []string{"lint.conf", "parts/*.conf"}, Requires: []plugin.RequiredPackage{{Name: "@made-up/more", Versions: ">=1.0.0"}}}}
	file := func(p string) plugin.BuildResponse {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: p}}}
	}
	needs := func(n string) plugin.BuildResponse {
		return plugin.BuildResponse{Requires: []plugin.Requirement{{Name: n}}}
	}
	named := func(p string) bool { return p == "lint.conf" || p == "parts/web.conf" || p == "Mine.conf" }
	asked := []plugin.BuildPackage{{Folder: ""}, {Folder: "apps/web"}}
	below := func(folder, p string) plugin.BuildResponse {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: p, Folder: folder}}}
	}
	for _, c := range []struct {
		name   string
		answer plugin.BuildResponse
		at     string
	}{
		{"a named file", file("lint.conf"), ""},
		{"a file in a subfolder", file("parts/web.conf"), ""},
		{"an unnamed file", file("other.conf"), "/files/0/path"},
		{"the project's own file", file("Mine.conf"), "/files/0/path"},
		{"a listed package", needs("@made-up/more"), ""},
		{"an unlisted package", needs("@made-up/else"), "/requires/0/name"},
		{"a package's file", below("apps/web", "apps/web/lint.conf"), ""},
		{"a folder that is no package of the call", below("apps/api", "apps/api/lint.conf"), "/files/0/folder"},
		{"a path not below its folder", below("apps/web", "lint.conf"), "/files/0/path"},
		{"a path in another package's folder", below("apps/web", "apps/api/lint.conf"), "/files/0/path"},
	} {
		err := plugins.JudgeBuild(tool, ".gragas/presets/lint", asked, c.answer, named)
		var refused *plugin.AnswerError
		switch {
		case c.at == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.at != "" && (!errors.As(err, &refused) || refused.Path != c.at):
			t.Errorf("%s: %v, want a refusal at %s", c.name, err, c.at)
		}
	}
}
