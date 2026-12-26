package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// failsOpen refuses to open each plugin it names, with that error.
type failsOpen struct {
	port.Plugins
	why map[string]error
}

func (f failsOpen) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	if err := f.why[ref.Name]; err != nil {
		return nil, err
	}
	return f.Plugins.Open(ctx, root, ref)
}

// Risk: a plugin that does not open hides the one behind it, and check ends
// done or does not say which plugins it is.
func TestCheckNamesEveryPluginThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	firsts := map[string]error{"not installed": port.ErrNotInstalled, "not approved": port.ErrNotApproved}
	books := map[string]string{
		"with a rule bound":               goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")),
		"with no rule of a plugin's tool": goRules(rule("go.errors.1", "active", "task", "lint")),
	}
	for first, why := range firsts {
		for bound, book := range books {
			t.Run(first+" "+bound, func(t *testing.T) {
				t.Parallel()
				w, l := projectOf(t, book, map[string]string{"a.go": "package p\n"}, "go")
				servedBy(w.World, l.Root, "aaa", "1.0.0", "golangci-lint")
				servedBy(w.World, l.Root, "zzz", "1.0.0", "eslint")
				ports := w.Ports()
				a := asked()
				a.Plugins = coreapi.AuditPlugins{
					Plugins: failsOpen{ports.Plugins, map[string]error{"aaa": why, "zzz": port.ErrContract}},
					Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
					Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
				}
				got, err := checkIn(t, w, l, a)
				if err != nil {
					t.Fatalf("check failed: %v", err)
				}
				var said []string
				for _, n := range got.NotChecked {
					said = append(said, n.Msg)
				}
				all := strings.Join(said, "\n")
				// A plugin left uninstalled with no rule of its tool is not named.
				if !strings.Contains(all, "zzz 1.0.0") {
					t.Errorf("said %q, want the second plugin named", all)
				}
				if quiet := first == "not installed" && bound != "with a rule bound"; strings.Contains(all, "aaa 1.0.0") == quiet {
					t.Errorf("said %q, first plugin named = %v", all, !quiet)
				}
				if got.Word() != model.NotReady {
					t.Errorf("check ended %q, want it not ready", got.Word())
				}
			})
		}
	}
}

// Risk: a fresh clone with no rule of a plugin's tool turns red over a plugin
// it has no need to install.
func TestCheckSaysNothingOfAnUninstalledPluginNoRuleNeeds(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"a.go": "package p\n"}, "go")
	servedBy(w.World, l.Root, "aaa", "1.0.0", "golangci-lint")
	ports := w.Ports()
	a := asked()
	a.Plugins = coreapi.AuditPlugins{
		Plugins: failsOpen{ports.Plugins, map[string]error{"aaa": port.ErrNotInstalled}},
		Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "aaa") {
			t.Errorf("said %q", n.Msg)
		}
	}
}
