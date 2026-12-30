package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// shows is a manifest whose line runs the tool with its second file.
func shows() modelplugin.Tool {
	line := "lintel -c {shown} ."
	return modelplugin.Tool{Wiring: &modelplugin.Wiring{RunLineShown: &line}}
}

// TestALineWithAPathAShellSplitsIsNotPrinted. Risk: a person pastes the line
// and a shell reads a part of the file's name as another word or a command.
func TestALineWithAPathAShellSplitsIsNotPrinted(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a b", `a"b`, "a'b", "a$b", "a;b", "a,b", "a%b", "a=b", "a`b"} {
		line, why := filledShownLine("lintel", shows(), ".gragas/presets/lintel/"+name+".conf", runWords{})
		if line != "" || !strings.Contains(why, "a shell reads") {
			t.Errorf("%q: line %q, why %q; want no line and why", name, line, why)
		}
	}
}

// TestEachSecondFileHasItsLine: a build of several folders answers a file for
// each, and each is run by its own line.
func TestEachSecondFileHasItsLine(t *testing.T) {
	t.Parallel()
	c := &placedCheck{from: toPlace{manifests: map[string]modelplugin.Tool{"lintel": shows()}}}
	c.runShown("lintel", []project.PlaceFile{{Tool: "lintel", Name: "report.conf"}, {Tool: "lintel", Name: "svc/report.conf"}}, nil)
	want := []string{
		"lintel: lintel -c .gragas/presets/lintel/report.conf .",
		"lintel: lintel -c .gragas/presets/lintel/svc/report.conf .",
	}
	if !slices.Equal(c.out.RunShown, want) {
		t.Errorf("lines %q, want %q", c.out.RunShown, want)
	}
}

// TestARuleAPluginCannotReportIsListedAsNotChecked. Risk: a person asks for a
// rule at report, it stays in the build, and check does not say so.
func TestARuleAPluginCannotReportIsListedAsNotChecked(t *testing.T) {
	t.Parallel()
	c := &placedCheck{}
	c.runShown("lintel", nil, []modelplugin.NotDone{
		{Rule: "r.a", What: "level-report", Folders: []string{"svc"}, Why: "lintel turns nothing off"},
		{Rule: "r.b", What: "level-warn", Folders: []string{""}, Why: "lintel has no warning level"},
	})
	if len(c.out.NotChecked) != 1 || !strings.HasPrefix(c.out.NotChecked[0].Msg, "r.a is not checked at report by lintel") ||
		!strings.HasSuffix(c.out.NotChecked[0].Msg, ": lintel turns nothing off") {
		t.Errorf("not checked: %+v, want the one rule that can't be reported", c.out.NotChecked)
	}
}
