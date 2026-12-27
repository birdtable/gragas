package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// oldPlugin refuses a plugin of an earlier contract, as pluginbundle does.
type oldPlugin string

func (o oldPlugin) Error() string          { return fmt.Sprintf("%v: %s is old", port.ErrContract, string(o)) }
func (o oldPlugin) Unwrap() error          { return port.ErrContract }
func (o oldPlugin) OlderThanReads() string { return string(o) }

// TestCheckSaysToTakeANewerRulebook: a plugin the pinned release ships, of a
// contract this gragas no longer reads, ends its row on the upgrade; one the
// release does not ship, or of another contract that is not older, does not.
// Planted failure: check says only that the contract is another.
func TestCheckSaysToTakeANewerRulebook(t *testing.T) {
	t.Parallel()
	const want = "; release 1.0.0 of the rulebook is older than this gragas can open: take a newer one with `gragas upgrade`"
	for name, c := range map[string]struct {
		why  error
		says bool
	}{
		"the release's": {oldPlugin("standin 1.0.0"), true},
		"another's":     {oldPlugin("mine 1.0.0"), false},
		"not older":     {port.ErrContract, false},
	} {
		for bound, bundle := range map[string]func(string) string{"no rule of it": nil, "a rule of it": bindsStandin} {
			t.Run(name+", "+bound, func(t *testing.T) {
				t.Parallel()
				got, _, err := placedProject{bundle: bundle, wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
					a.Plugins.Plugins = failsOpen{a.Plugins.Plugins, map[string]error{"standin": c.why}}
				}}.check(t)
				if err != nil {
					t.Fatal(err)
				}
				says := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
					return strings.HasSuffix(n.Msg, want)
				})
				if says != c.says || got.Word() != model.NotReady {
					t.Errorf("word %q, said the upgrade %v, want %v; rows %+v", got.Word(), says, c.says, got.NotChecked)
				}
			})
		}
	}
}

// bindsStandin adds a rule of the part go that standin holds.
func bindsStandin(book string) string {
	const rules = `"rules": [`
	return strings.Replace(book, rules, rules+`{"id": "go.errors.9", "statement": "Hold it.", "strength": "must", "status": "active",
		"reasoning": {}, "origin": "authored", "scope": {"parts": ["go"]},
		"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
}
