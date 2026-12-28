package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnOwnLineThatLoosensARuleIsAFinding holds that no own line that fails a
// check is only listed: one that turns a rule off, lowers its level or loosens
// its value, and one the plugin can't judge.
func TestAnOwnLineThatLoosensARuleIsAFinding(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	for name, c := range map[string]struct {
		verdict plugin.Verdict
		theirs  string
		looser  *bool
		want    int
	}{
		"off":      {plugin.VerdictWeaker, "off", &yes, 1},
		"level":    {plugin.VerdictWeaker, "warn", &yes, 1},
		"value":    {plugin.VerdictWeaker, "20", &yes, 1},
		"unjudged": {plugin.VerdictTwice, "20", nil, 1},
		"stricter": {plugin.VerdictStricter, "5", &no, 0},
		"covered":  {plugin.VerdictCovered, "10", nil, 0},
		"extra":    {plugin.VerdictExtra, "10", nil, 0},
	} {
		check := &placedCheck{}
		check.judgeCompared("lint", "own.json", plugin.CompareResponse{Lines: []plugin.CompareLine{
			{File: "own.json", Line: 2, Rule: "a.rule", Verdict: c.verdict, Theirs: canon.String(c.theirs), Looser: c.looser},
		}})
		if len(check.out.Findings) != c.want {
			t.Errorf("%s: %+v", name, check.out.Findings)
		}
	}
}

// TestARuleMissingInTheRootSaysNoEmptyFolder: the project's own folder has an
// empty name, which is said only beside other folders.
//
// Risk: a finding that ends "in " and names nothing.
func TestARuleMissingInTheRootSaysNoEmptyFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folders []string
		want    string
	}{
		"the root alone":        {[]string{""}, ""},
		"the root beside tools": {[]string{"", "tools"}, " in the root, tools"},
	} {
		if got := inFolders(c.folders, func(s string) string { return s }); got != c.want {
			t.Errorf("%s: inFolders(%q) = %q, want %q", name, c.folders, got, c.want)
		}
	}
}
