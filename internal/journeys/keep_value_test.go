package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// judgedByValue is judgedByStandin where base.errors.1 holds a setting, the
// severity errorlint is on at, and the stand-in takes an entry's value for that
// severity, in build from the pin's change and in compare from the entry. The
// stand-in as it is judges by severity alone and names a change as not done.
func judgedByValue(t *testing.T, s builtSource) {
	t.Helper()
	const errs, grid = "core/base/rules/errors.jsonl", "proof/grid.json"
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), `"tool":"task","target":"config","entry":"gate","value":true`,
		`"tool":"golangci-lint","target":"source","entry":"errorlint","value":"error"`, 1))
	write(t, s.book, grid, replaced(t, read(t, s.book, grid), "base.errors.1/task/gate", "base.errors.1/golangci-lint/errorlint", 1))
	const decoded = `err = in.FromCanon(v)`
	module := configtest.StandinWasmChanged(t, "build.go", decoded, decoded+`
		var packages []plugin.BuildPackage
		var changed []plugin.RuleChange
		switch r := in.(type) {
		case *plugin.BuildRequest:
			packages, changed = r.Packages, r.Changed
			// a config holds a key once: one the own file gives stands as its line alone
			beside, _ := besideOf(r.Own)
			for i := range packages {
				packages[i].Entries = slices.DeleteFunc(slices.Clone(packages[i].Entries), func(e plugin.BuildEntry) bool {
					return slices.ContainsFunc(strings.Split(beside, "\n"), func(l string) bool {
						own, refused := entryOf(strings.TrimSpace(l), "")
						return refused == nil && own.Key == e.Key
					})
				})
			}
		case *plugin.CompareRequest:
			packages = r.Packages
		}
		for _, p := range packages {
			for i, e := range p.Entries {
				value := e.Value
				for _, c := range changed {
					if c.Key == e.Key && slices.Contains(e.Rules, c.Rule) {
						value = c.Value
					}
				}
				if v, ok := value.(canon.String); ok {
					severity := plugin.Severity(v)
					p.Entries[i].Severity = &severity
				}
			}
		}`)
	serveModule(t, s.book, func(args ...string) result { return run(t, s.book, s.env, args...) },
		servedPlugin{"golangci-lint", "golangci-lint", `"entries", "build", "compare"`, placedWiring}, module)
}

// TestAWeakerValueKeptAtATerminalEndsCheckDone: a project whose own line gives
// a setting a weaker value keeps that value for good. The pin takes a line of
// change, the project's file keeps its bytes, check says the own line can go,
// and with the line taken out as printed the built file still gives the value
// and check ends 0. Risk: the value is gone from the built file with the line
// the person was told to take out.
func TestAWeakerValueKeptAtATerminalEndsCheckDone(t *testing.T) {
	t.Parallel()
	env, _, _, dir := initOnBuiltRelease(t, judgedByValue)
	put(t, dir, map[string]string{".github/workflows/gragas.yml": "on:\n  pull_request:\n  merge_group:\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n" +
		"      - run: golangci-lint --config " + placedPreset + "\n"})
	served := linterServed(t, dir, env)
	if served {
		gitIn(t, dir, env, "add", "--", ".gragas/presets")
		ends(t, "check after init", run(t, dir, env, "check"), 0, "done")
		checked(t, dir, env, "once more after init")
	}
	if built := read(t, dir, placedPreset); !strings.Contains(built, "\nerrorlint error\n") {
		t.Fatalf("the built config does not give the release's value:\n%s", built)
	}
	const own = "errorlint warning\n"
	put(t, dir, map[string]string{ownPreset: own})
	commitAll(t, dir, env)

	shown := answeredAt(t, dir, env, []reply{
		{"follow the rule, keep this value for good", "value"},
		{"why, in one sentence?", "our errors are warnings for now"},
		{"apply?", "y"},
	}, "preset")
	takeOut := "takeoutline1of" + ownPreset + "yourself"
	if !strings.Contains(shown, takeOut) {
		t.Errorf("the run does not print the line to take out:\n%s", shown)
	}
	const changed = `{"rule": "base.errors.1", "value": "warning", "was": "error", "reason": "our errors are warnings for now"}`
	if pin := read(t, dir, filepath.Join(".gragas", "pin.json")); !strings.Contains(pin, changed) || strings.Count(pin, `"rule":`) != 1 {
		t.Errorf("want the line %s and no other line of a rule:\n%s", changed, pin)
	}
	if got := read(t, dir, ownPreset); got != own {
		t.Errorf("the project's own file is %q, want %q", got, own)
	}
	if !served {
		ends(t, "with no block", run(t, dir, env, "check"), 4, "golangci-lint rules were not checked")
		return
	}
	commitAll(t, dir, env)
	ends(t, "check with both", run(t, dir, env, "check"), 0, "the same as the release's: delete the line")

	write(t, dir, ownPreset, "")
	ends(t, "preset with the line taken out", run(t, dir, env, "preset", "--apply"), 0, "")
	if built := read(t, dir, placedPreset); !strings.Contains(built, "\nerrorlint warning\n") || strings.Contains(built, "errorlint error") {
		t.Errorf("the built file does not give the value the project had:\n%s", built)
	}
	commitAll(t, dir, env)
	checked(t, dir, env, "with the line taken out")
}
