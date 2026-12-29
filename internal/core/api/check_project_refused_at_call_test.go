package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// The host compiles a plugin's module at its first call, so a module it refuses
// is refused there and not at Open.

// refusedAtCall scripts every operation check asks of p to refuse as the host
// does a module at its first call, with an import of that name.
func refusedAtCall(p *porttest.StandinPlugin, imported string) {
	why := fmt.Errorf("the plugin a-lint 1.0.0 could not be opened: %w",
		fmt.Errorf("%w: it imports %s, which WASI preview 1 has not", port.ErrModule, plugin.Shown(imported)))
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{}, why }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) { return plugin.EntriesResponse{}, why }
}

// TestCheckEndsTheSameWayOverAModuleRefusedAtItsCall: a tool has a rule and a
// config, and its plugin's module is refused. Check ends as it does where the
// same module is refused at Open, never done, and says no listed name that the
// module's imports hold.
//
// Risk: a refusal that comes late read as a tool with nothing to say, or an
// author's words said unmasked.
func TestCheckEndsTheSameWayOverAModuleRefusedAtItsCall(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	ended := map[bool]model.Word{}
	for _, atCall := range []bool{false, true} {
		w, l, a := releaseWorldOn(t, releaseStated(testedIdentity("0.1.0"), "k"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
		p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
		p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		if atCall {
			refusedAtCall(p, name)
		} else {
			p.OpenErr = fmt.Errorf("%w: it imports %s", port.ErrModule, plugin.Shown(name))
		}
		a.OpenHistory = tracked(t, w, l, map[string]string{"a.go": "package p\n", "a.json": "{}\n"}).OpenHistory
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("refused at its call %v: check failed: %v", atCall, err)
		}
		ended[atCall] = got.Word()
		said := fmt.Sprintf("%+v %+v", got.NotChecked, got.Findings)
		if strings.Contains(said, name) || !strings.Contains(said, format.MaskedName) {
			t.Errorf("refused at its call %v: said %s", atCall, said)
		}
		if atCall && len(p.Calls()) == 0 {
			t.Error("no call was made of the plugin, so the case says nothing")
		}
	}
	if ended[true] != ended[false] || ended[true] == model.Done {
		t.Errorf("check ended %q over a module refused at its call and %q at Open, want the same and not done", ended[true], ended[false])
	}
}

// TestCheckDoesNotNoticeARefusedModuleNoRuleCallsFor: with no rule of its tool
// no call is made of a plugin, so a module that would be refused is neither
// compiled nor named, and check ends as it does with a sound one.
func TestCheckDoesNotNoticeARefusedModuleNoRuleCallsFor(t *testing.T) {
	t.Parallel()
	ended := map[bool]model.Word{}
	for _, refused := range []bool{false, true} {
		w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"a.go": "package p\n"}, "go")
		p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "golangci-lint")
		if refused {
			refusedAtCall(p, "unused")
		}
		ports := w.Ports()
		a := asked()
		a.Plugins = pluginsOf(ports, l)
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("refused %v: check failed: %v", refused, err)
		}
		ended[refused] = got.Word()
		if said := fmt.Sprintf("%+v", got.NotChecked); strings.Contains(said, "a-lint") || len(p.Calls()) != 0 {
			t.Errorf("refused %v: calls %v, said %s", refused, p.Calls(), said)
		}
	}
	if ended[true] != ended[false] {
		t.Errorf("check ended %q with a refused module no rule calls for and %q with a sound one", ended[true], ended[false])
	}
}

// pluginsOf is the plugin reads of a check of l over ports.
func pluginsOf(ports port.Ports, l project.Loaded) coreapi.AuditPlugins {
	return coreapi.AuditPlugins{
		Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal,
		Clock: ports.Clock, Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
	}
}
