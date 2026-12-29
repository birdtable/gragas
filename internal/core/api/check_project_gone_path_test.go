package coreapi_test

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// goneChecked checks a project with an ignore list of the tool scan, work at
// the head and base at the merge base, under skips.
func goneChecked(t *testing.T, work, base, links map[string]string, skips []model.Skip) model.ProjectCheck {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "scan", "key-a"), rule("go.errors.2", "active", "scan", "key-b")), work, "go")
	w.SeedRepo(l.Root, porttest.Repo{Index: work, IndexLinks: links,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	for p, target := range links {
		w.Link(l.Root, p, target)
	}
	l.Pin.Skips = skips
	a := asked()
	a.BaseRef = "origin/main"
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "scan", Kind: "count-only",
		Ignores: []string{".scanignore"}, Lists: map[string]string{".scanignore": "fingerprint"}})
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestAGoneFileAFingerprintNamesIsNoOrphanedSkip: the line waive writes for a
// file that is gone clears the check, in that change and in the next, and a
// missing path stays a finding wherever no fingerprint line accounts for it.
// Planted failure: the line waive writes is itself a finding.
func TestAGoneFileAFingerprintNamesIsNoOrphanedSkip(t *testing.T) {
	t.Parallel()
	const list = ".scanignore"
	plain := map[string]string{"Taskfile.yml": taskfileWith}
	with := func(text string) map[string]string {
		m := maps.Clone(plain)
		m[list] = text
		return m
	}
	named := with("gone/x.env:key-a:3\n")
	standing := skipAt("go.errors.1", ".", "")
	standing.In, standing.Line = nil, 3

	before := goneChecked(t, named, plain, nil, []model.Skip{standing})
	cmd := regexp.MustCompile(`gragas waive (go\.errors\.1) --path ([^\s'",}]+)`).FindStringSubmatch(fmt.Sprintf("%+v", before.Findings))
	if cmd == nil {
		t.Fatalf("no finding names a command: %+v", before.Findings)
	}
	line, err := project.Waive([]model.Skip{standing}, model.WaiveRule{Rule: cmd[1], Path: cmd[2], Reason: "Old.", Owner: "team-a", Expiry: "2027-01-01"},
		[]model.Rule{{ID: "go.errors.1", Status: model.Active}}, today())
	if err != nil || line.Already {
		t.Fatalf("waive: %+v, %v", line, err)
	}
	line.Skip.Line = 4
	both := []model.Skip{standing, line.Skip}
	said := func(got model.ProjectCheck) []string {
		var out []string
		for _, f := range got.Findings {
			if f.Kind == model.GateOrphanedWaiver || strings.Contains(f.Msg, "gone/x.env") {
				out = append(out, string(f.Kind)+" "+f.Msg)
			}
		}
		return out
	}
	for name, c := range map[string]struct{ work, base map[string]string }{
		"the change that writes it": {named, plain},
		"one change later":          {named, named},
	} {
		if got := said(goneChecked(t, c.work, c.base, nil, both)); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
	}

	dated := func(rule, until string, in ...string) model.Skip {
		s := skipAt(rule, in[0], until)
		s.In, s.Line = in, 4
		return s
	}
	ok := dated("go.errors.1", "2027-01-01", "gone/x.env")
	for name, c := range map[string]struct {
		work, links map[string]string
		skip        model.Skip
	}{
		"the fingerprint taken out":        {with(""), nil, ok},
		"a fingerprint of another file":    {with("gone/y.env:key-a:3\n"), nil, ok},
		"one that leaves out another rule": {with("gone/x.env:key-b:3\n"), nil, ok},
		"a skip with no until":             {named, nil, dated("go.errors.1", "", "gone/x.env")},
		"a skip past its until":            {named, nil, dated("go.errors.1", "2026-01-01", "gone/x.env")},
		"two gone paths, one named":        {named, nil, dated("go.errors.1", "2027-01-01", "gone/x.env", "gone/z.env")},
		"an ignore file that is a link":    {plain, map[string]string{list: "other"}, ok},
	} {
		got := goneChecked(t, c.work, c.work, c.links, []model.Skip{standing, c.skip})
		if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
			return f.Kind == model.GateOrphanedWaiver && f.Entity == "skip of go.errors.1"
		}) {
			t.Errorf("%s: no orphaned skip: %+v", name, got.Findings)
		}
	}
}
