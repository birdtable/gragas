package contracttest

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// startsNone is s for a manifest that starts no program, its tool the installed
// package at version. The program the scope came with is still found here.
func startsNone(s plugin.Scope, version string) plugin.Scope {
	s.Manifest.Needs = []string{plugin.FeatureNoProgram}
	s.Manifest.Programs = []plugin.Program{}
	s.Manifest.ToolVersions = ">=7.0.0 <9.0.0"
	s.Installed = plugin.Installed{Package: "@example/rulebook", At: "node_modules/@example/rulebook", Version: version}
	return s
}

// stepsInstalled: a manifest that starts no program is bound by the installed
// package's version alone, with nothing asked or journalled, and a run step of
// it is refused before its note. A version that is unknown, no version or
// outside tool_versions is not ready. A manifest with a grant is bound by its
// program and never by an installed package.
func stepsInstalled(t *testing.T, build StepsMaker) {
	t.Helper()
	t.Parallel()
	t.Run("bound by its version, and starts nothing", func(t *testing.T) {
		t.Parallel()
		n := &notes{}
		x, s, _ := build(t, n.note)
		tool := s.Manifest.Tool
		r := bindOrFail(t, x, startsNone(s, "7.1.0"))
		if f := r.Tool(); f.Path != "" || f.Version != "7.1.0" {
			t.Errorf("Tool() = %+v, want version 7.1.0 and no path", f)
		}
		if _, err := r.Run(t.Context(), 1, 1, plugin.Step{Run: &plugin.Run{Program: tool}}); !errors.Is(err, port.ErrGrant) {
			t.Errorf("a run step = %v, want port.ErrGrant", err)
		}
		if asks, steps := len(n.asked()), n.count(); asks != 0 || steps != 0 {
			t.Errorf("%d version asks and %d steps were noted, want none", asks, steps)
		}
	})
	for name, version := range map[string]string{"unknown": "", "no version": "latest", "below": "6.9.9", "above": "9.0.0"} {
		t.Run("not ready: "+name, func(t *testing.T) {
			t.Parallel()
			x, s, _ := build(t, (&notes{}).note)
			if _, err := x.Bind(t.Context(), startsNone(s, version)); !errors.Is(err, port.ErrStepNotReady) {
				t.Errorf("Bind at %q = %v, want port.ErrStepNotReady", version, err)
			}
		})
	}
	t.Run("a grant whose program is missing", func(t *testing.T) {
		t.Parallel()
		x, s, _ := build(t, (&notes{}).note)
		s.Installed = startsNone(s, "1.2.3").Installed
		s.Manifest.Tool, s.Manifest.ToolVersions = "gragas-no-such-program", ">=1.0.0 <2.0.0"
		s.Manifest.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: s.Manifest.Tool, Versions: ">=1.0.0 <2.0.0", VersionArgv: []string{"--version"}}}}
		if _, err := x.Bind(t.Context(), s); !errors.Is(err, port.ErrStepNotReady) {
			t.Errorf("Bind = %v, want port.ErrStepNotReady", err)
		}
	})
}
