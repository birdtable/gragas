package coreapi_test

import (
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckReadsAnAstGrepProjectsRuleFolders: with the shipped readers, a
// project's sgconfig.yml and its ruleDirs lead check to the entries the
// ast-grep plugin reads: a bound rule that no rule file holds, or one that is
// off, is a finding at sgconfig.yml, a held one is none, and no line says that
// no reader is held. The stand-in plugin reads a line as an entry and one that
// opens with "-" as off. Planted failure: the shipped row gone leaves the
// rules not checked.
// Risk: a rule of the tool passes, or is never read.
func TestCheckReadsAnAstGrepProjectsRuleFolders(t *testing.T) {
	t.Parallel()
	const tool = "ast-grep"
	shipped := coreapi.LoadReaders(embedded(t).Ports().Assets)
	for name, tc := range map[string]struct{ rule, want string }{
		"held":    {"no-log", ""},
		"off":     {"-no-log", "no-log is off"},
		"missing": {"other", "no file in the ruleDirs of sgconfig.yml holds the entry no-log"},
	} {
		w, l := projectOf(t, goRules(rule("go.errors.1", "active", tool, "no-log")),
			map[string]string{"sgconfig.yml": "ruleDirs: [rules]\n", "rules/a.yml": tc.rule}, "go")
		w.Instant(time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC))
		// The plugin runs in a root of its own, an absolute one.
		root := w.Seed("/repo", map[string]string{"a": "b"})
		p := porttest.NewStandinPlugin()
		p.Facts.Tool = tool
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
		w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
		w.PluginsOf().Install(string(root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
		ports := w.Ports()
		a := asked()
		a.Readers = shipped
		a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: &scriptedSandbox{level: model.Isolated},
			FileJournal: ports.FileJournal, Clock: ports.Clock, Root: root, Command: "check", Engine: "v0.0.0-test"}
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatal(err)
		}
		found := ofKind(got, model.GateToolConfig)
		if row, unread := rowOf(got, tool); unread {
			t.Errorf("%s: not checked: %s", name, row.Msg)
		}
		switch {
		case tc.want == "" && len(found) != 0:
			t.Errorf("%s: findings %+v, want none", name, found)
		case tc.want != "" && (len(found) != 1 || found[0].File != "sgconfig.yml" || !strings.Contains(found[0].Msg, tc.want)):
			t.Errorf("%s: findings %+v, want one at sgconfig.yml with %q", name, found, tc.want)
		}
	}
}
