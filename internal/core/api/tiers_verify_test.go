package coreapi_test

import (
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestTheFullTierAsksThatGoModVerifyRuns: the full tier of a tree with a go.mod
// runs go mod verify, and a tree with none is asked nothing.
//
// Risk: a module's files in the cache are changed and no tier says so.
func TestTheFullTierAsksThatGoModVerifyRuns(t *testing.T) {
	t.Parallel()
	w := embedded(t)
	tt, rd := coreapi.LoadTiers(w.Ports().Assets), coreapi.LoadReaders(w.Ports().Assets)
	full := func(cmds string) []byte {
		return []byte("version: '3'\ntasks:\n  full:\n    cmds:\n" + cmds)
	}
	without, with := "      - {cmd: gragas check, timeout: 2m}\n", "      - {cmd: go mod verify, timeout: 2m}\n"
	mod := &fstest.MapFile{Data: []byte("module example.org/p\n")}
	for name, c := range map[string]struct {
		repo fstest.MapFS
		want bool
	}{
		"a go.mod and no go mod verify": {fstest.MapFS{"go.mod": mod, "Taskfile.yml": {Data: full(without)}}, true},
		"a go.mod and go mod verify":    {fstest.MapFS{"go.mod": mod, "Taskfile.yml": {Data: full(without + with)}}, false},
		"no go.mod":                     {fstest.MapFS{"package.json": {Data: []byte("{}")}, "Taskfile.yml": {Data: full(without)}}, false},
	} {
		got := false
		for _, l := range findingLines(coreapi.TierContract(c.repo, rd, tt, "2027-01-01")) {
			got = got || strings.Contains(l, "supply.intake.12") && strings.Contains(l, "verify")
		}
		if got != c.want {
			t.Errorf("%s: a finding of go mod verify = %v, want %v", name, got, c.want)
		}
	}
}
