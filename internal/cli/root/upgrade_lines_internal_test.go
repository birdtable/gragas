package root

import (
	"errors"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAnUpgradeSaysTheLinesToAddToChangeAndToTakeOut: each under words that name
// the releases, a changed line over what it was, and what the held release asked
// for said as not known where it cannot be read. Nothing is said where no line
// differs. Risk: a person adds a line beside the one it replaces, or takes out one
// the project still wants.
func TestAnUpgradeSaysTheLinesToAddToChangeAndToTakeOut(t *testing.T) {
	t.Parallel()
	hook := func(text string) model.WiringLine {
		return model.WiringLine{Kind: model.WiringHook, Tool: "zorb", Tier: model.TierPreCommit, Text: text, Where: ".husky/pre-commit"}
	}
	from := coreapi.AskedLines{From: "1.0.0", To: "2.0.0"}
	for name, c := range map[string]struct {
		set  func(m *coreapi.AskedLines)
		want []string
	}{
		"nothing": {func(*coreapi.AskedLines) {}, nil},
		"new": {func(m *coreapi.AskedLines) { m.New = []model.WiringLine{hook("zorb --all")} }, []string{
			"Release 2.0.0 asks for lines that 1.0.0 did not. Add these, which upgrade prints and does not write:",
			"  hook pre-commit  zorb --all", "    goes in .husky/pre-commit"}},
		"not known": {func(m *coreapi.AskedLines) {
			m.New, m.Unknown = []model.WiringLine{hook("zorb --all")}, "the lines release 1.0.0 asked for could not be read"
		}, []string{
			"What changed is not known, since the lines release 1.0.0 asked for could not be read. Release 2.0.0 asks for these, which upgrade prints and does not write:",
			"  hook pre-commit  zorb --all", "    goes in .husky/pre-commit"}},
		"changed": {func(m *coreapi.AskedLines) {
			was, now := hook("zorb"), hook("zorb --all")
			now.Was = &was
			m.Changed = []model.WiringLine{now}
		}, []string{
			"These lines changed. Put the new one in place of the old:",
			"  hook pre-commit  zorb --all", "    goes in .husky/pre-commit",
			"    was  hook pre-commit  zorb", "        in .husky/pre-commit"}},
		"gone": {func(m *coreapi.AskedLines) { m.Gone = []model.WiringLine{hook("zorb")} }, []string{
			"Release 2.0.0 asks for these no more. Take out what the project does not use itself; a file under .gragas that a setting names goes with this upgrade:",
			"  hook pre-commit  zorb", "    was for .husky/pre-commit"}},
		"a CI in words": {func(m *coreapi.AskedLines) { m.CIStep = "put node on the PATH." }, []string{
			"Release 2.0.0 is the first here with a tool that runs as node. In your CI, put node on the PATH."}},
	} {
		m := from
		c.set(&m)
		if got := movedBlock(m); !slices.Equal(got, c.want) {
			t.Errorf("%s: it says\n%q\nwant\n%q", name, got, c.want)
		}
	}
}

// TestTheLinesAnUpgradeChangesAreSaidOnceAndNeverBesideADocument. Risk: the lines
// are printed twice, or prose is written into the JSON of a run, or they stand below
// a plan that was cut short.
func TestTheLinesAnUpgradeChangesAreSaidOnceAndNeverBesideADocument(t *testing.T) {
	t.Parallel()
	moved := func() coreapi.AskedLines { return coreapi.AskedLines{From: "1.0.0", To: "2.0.0", New: inWorkflow()} }
	s := &session{moved: moved}
	if first, again := s.belowLines(), s.belowLines(); len(first) != 3 || len(again) != 0 {
		t.Errorf("said %q, then %q; want three lines, then none", first, again)
	}
	if got := (&session{moved: moved, json: true}).belowLines(); len(got) != 0 {
		t.Errorf("beside a document it says %q", got)
	}
	if got := (&session{moved: moved, cutBy: errors.New("stopped")}).belowLines(); len(got) != 0 {
		t.Errorf("below a plan that is not whole it says %q", got)
	}
}
