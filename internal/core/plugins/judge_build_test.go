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
	} {
		err := plugins.JudgeBuild(tool, c.answer, named)
		var refused *plugin.AnswerError
		switch {
		case c.at == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.at != "" && (!errors.As(err, &refused) || refused.Path != c.at):
			t.Errorf("%s: %v, want a refusal at %s", c.name, err, c.at)
		}
	}
}
