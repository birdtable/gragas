package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestALineOfAPackageIsListedUnderItAndFoundInItsPin. Risk: a finding sends a
// person to the project's pin for a line that is not there.
func TestALineOfAPackageIsListedUnderItAndFoundInItsPin(t *testing.T) {
	t.Parallel()
	l := project.Loaded{PinPath: ".gragas/pin.json", Packages: []project.PackagePin{{
		Folder: "web", Path: "web/.gragas/pin.json",
		Pin: model.Pin{Levels: []model.PinLevel{{For: "all", Is: model.LoudWarn}, {For: "rule:go.none.1", Is: model.LoudWarn, Line: 4}}},
	}}}
	out := levelChecks(l, []model.Rule{{ID: "go.names.1"}}, "", model.ProjectCheck{})
	if len(out.Exempt) != 1 || !strings.HasPrefix(out.Exempt[0], "level of all, package web: at warn") {
		t.Errorf("listed %q", out.Exempt)
	}
	if len(out.Findings) != 1 || out.Findings[0].File != "web/.gragas/pin.json" || !strings.Contains(out.Findings[0].Fix, "web/.gragas/pin.json") {
		t.Errorf("findings %+v", out.Findings)
	}
}
