package project_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAWaiveOfAPatternOrAPaddedPathIsRefusedAsUsage. Risk: a line written that
// the pin's reader refuses, so that no later command reads the pin.
func TestAWaiveOfAPatternOrAPaddedPathIsRefusedAsUsage(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"src/**", "*.go", "a?", `app\[id]`, " gen", "gen ", "../a", "/a", "a//b"} {
		req := waiveReq()
		req.Path = path
		got, err := project.Waive(nil, req, waiveRules(), waiveToday)
		wr, ok := errors.AsType[*project.WaiveRefused](err)
		if !ok || !wr.Field || got.Skip.Rule != "" {
			t.Errorf("--path %q: %+v, %v; want a usage refusal and no line", path, got.Skip, err)
		}
	}
}

// TestAWaiveOfEachPathTakenIsReadBack. Risk: a path waive takes and the pin's
// reader refuses or reads as another.
func TestAWaiveOfEachPathTakenIsReadBack(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	for path, in := range map[string][]string{
		".": nil, "gen": {"gen"}, "cmd/x.go": {"cmd/x.go"}, "app/[id]": {"app/[id]"},
	} {
		req := waiveReq()
		req.Path = path
		got, err := project.Waive(nil, req, waiveRules(), waiveToday)
		if err != nil {
			t.Errorf("--path %q: %v", path, err)
			continue
		}
		pin, err := project.AddSkip([]byte(ownPin), got.Skip)
		if err != nil {
			t.Fatal(err)
		}
		back, err := project.ParsePin(names, "pin.json", pin)
		if err != nil || len(back.Skips) != 1 || !slices.Equal(back.Skips[0].In, in) {
			t.Errorf("--path %q: read back %+v, %v; want in %q\n%s", path, back.Skips, err, in, pin)
		}
	}
}
