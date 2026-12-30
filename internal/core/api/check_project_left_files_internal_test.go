package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAFileAnotherConfigTakesInIsNotLeftOut: two configs of one tool, at the
// root and in app, both of which hold the key a. Risk: a finding for a file
// another config checks, one for a file that is no source, or none for a file
// no config takes in. Planted failure: each config judged by itself.
func TestAFileAnotherConfigTakesInIsNotLeftOut(t *testing.T) {
	t.Parallel()
	off := false
	out := func(globs ...string) takenAway {
		return takenAway{"a", []string{"x.a.1"}, plugin.Except{Files: globs, On: &off}}
	}
	outside := func(globs ...string) takenAway {
		return takenAway{"a", []string{"x.a.1"}, plugin.Except{Outside: globs, On: &off}}
	}
	config := func(file string, held []string, away ...takenAway) saidConfig {
		var judged []audit.Judged
		for _, key := range held {
			judged = append(judged, audit.Judged{Rule: "x.a.1", Tool: "t", Key: key})
		}
		return saidConfig{"source", file, judged, away}
	}
	root, app, a := "t.json", "app/t.json", []string{"a"}
	const one = "1 rule is off for app/x.ts, which no t.json with it on names: x.a.1"
	for name, c := range map[string]struct {
		configs []saidConfig
		sources []string
		paths   []string
		waived  bool
		want    string
	}{
		"held by the config below":  {configs: []saidConfig{config(root, a, out("app/**")), config(app, a)}, paths: []string{"app/x.ts"}},
		"held by the config above":  {configs: []saidConfig{config(root, a), config(app, a, out("x.ts"))}, paths: []string{"app/x.ts"}},
		"left out by both":          {configs: []saidConfig{config(root, a, out("app/**")), config(app, a, out("x.ts"))}, paths: []string{"app/x.ts"}, want: one},
		"the other holds it not":    {configs: []saidConfig{config(root, a, out("app/**")), config(app, nil)}, paths: []string{"app/x.ts"}, want: one},
		"the other is beside it":    {configs: []saidConfig{config(root, a, out("lib/**")), config(app, a)}, paths: []string{"lib/y.ts"}, want: "1 rule is off for lib/y.ts, which no t.json with it on names: x.a.1"},
		"no source file outside":    {configs: []saidConfig{config(root, a, outside("src/**"))}, sources: []string{"*.ts"}, paths: []string{"README.md", "package.json", "src/x.ts"}},
		"a source file outside":     {configs: []saidConfig{config(root, a, outside("src/**"))}, sources: []string{"*.ts"}, paths: []string{"README.md", "app/x.ts", "src/x.ts"}, want: one},
		"no source files named":     {configs: []saidConfig{config(root, a, outside("src/**"))}, paths: []string{"README.md", "src/x.ts"}, want: "1 rule is off for README.md, which no t.json with it on names: x.a.1"},
		"a recorded line":           {configs: []saidConfig{config(root, a, out("app/**"))}, paths: []string{"app/x.ts"}, waived: true},
		"more files than are named": {configs: []saidConfig{config(root, a, out("**/*.ts"))}, paths: []string{"a.ts", "b.ts", "c.ts", "d.ts", "e.ts"}, want: "1 rule is off for a.ts, b.ts, c.ts and 2 more, which no t.json with it on names: x.a.1"},
	} {
		m := plugin.Tool{}
		if c.sources != nil {
			m.Comments = &plugin.ManifestComments{Files: c.sources}
		}
		p := pluginTools{bound: map[string]plugin.Tool{"t": m}, show: func(s string) string { return s },
			exempt: func(string, string) (string, bool) { return "a line", c.waived }}
		got := []audit.Result{{Judged: []audit.Judged{{Rule: "x.a.1", Tool: "t", Key: "a"}}}}
		p.judgeLeft("t", c.configs, nil, audit.TrackedFiles{Known: true, Paths: c.paths}, got)
		var said []string
		for _, f := range got[0].Findings {
			said = append(said, f.Missing)
		}
		var want []string
		why := ""
		if c.want != "" {
			want, why = []string{c.want}, whyWeaker
		}
		if c.waived {
			why = whyWaived + "a line"
		}
		if c.waived != (len(got[0].Exempt) == 1) {
			t.Errorf("%s: exempt = %v", name, got[0].Exempt)
		}
		if !slices.Equal(said, want) || got[0].Judged[0].Why != why {
			t.Errorf("%s: findings %q, judged %q; want %q, %q", name, said, got[0].Judged[0].Why, want, why)
		}
	}
}

// TestAnotherConfigThatIsNotKnownOrIsWaivedMakesNoFinding: the root leaves
// app out, and app's config could not be compared, holds the rule under a
// waiver, or leaves out files that are not known. Risk: a run turned red for
// what is not known or is waived, or a rule kept as held that was not judged.
// Planted failure: only a config that holds the key takes a file in.
func TestAnotherConfigThatIsNotKnownOrIsWaivedMakesNoFinding(t *testing.T) {
	t.Parallel()
	off, partial := false, true
	for name, c := range map[string]struct {
		app         string
		rootPartial bool
		waived      string
		findings    int
		row, exempt bool
		why         string
	}{
		"could not be compared": {app: whyUncompared, row: true, why: whyNotJudged},
		"not judged":            {app: whyNotJudged, row: true, why: whyNotJudged},
		"waived there":          {app: whyWaived + "2027-01-01"},
		"off there":             {app: whyOff, findings: 1, why: whyWeaker},
		"waived here":           {app: whyOff, waived: "t.json", exempt: true, why: whyWaived + "2027-01-01"},
		"read in part":          {app: whyOff, rootPartial: true, row: true, why: whyNotJudged},
		"read in part, waived":  {app: whyOff, rootPartial: true, waived: "t.json", why: whyWaived + "2027-01-01"},
	} {
		x := plugin.Except{Files: []string{"app/**"}, On: &off}
		if c.rootPartial {
			x = plugin.Except{Partial: &partial}
		}
		p := pluginTools{show: func(s string) string { return strings.ReplaceAll(s, "\n", `\n`) },
			exempt: func(_, file string) (string, bool) { return "2027-01-01", file == c.waived }}
		got := []audit.Result{{Judged: []audit.Judged{{Rule: "x.a.1", Tool: "t", Key: "a"}}}}
		p.judgeLeft("t", []saidConfig{
			{"source", "t.json", got[0].Judged[:0], []takenAway{{"a", []string{"x.a.1"}, x}}},
			{"source", "app/t.json", []audit.Judged{{Rule: "x.a.1", Tool: "t", Key: "a", Why: c.app}}, nil},
		}, nil, audit.TrackedFiles{Known: true, Paths: []string{"app/x\ny.ts"}}, got)
		r := got[0]
		if len(r.Findings) != c.findings || (len(r.NotChecked) == 1) != c.row || (len(r.Exempt) == 1) != c.exempt || r.Judged[0].Why != c.why {
			t.Errorf("%s: findings %v, rows %v, exempt %v, judged %q", name, r.Findings, r.NotChecked, r.Exempt, r.Judged[0].Why)
		}
		for _, f := range r.Findings {
			if strings.Contains(f.Missing, "\n") || !strings.HasPrefix(toolFix(audit.KindEntries, f), "add those files to what t.json includes") {
				t.Errorf("%s: finding %q, fix %q", name, f.Missing, toolFix(audit.KindEntries, f))
			}
		}
		for _, e := range r.Exempt {
			if strings.Contains(e.Missing, "\n") {
				t.Errorf("%s: exempt %q holds the name as it is", name, e.Missing)
			}
		}
		for _, n := range r.NotChecked {
			if strings.Contains(n.Why, "\n") {
				t.Errorf("%s: row %q holds the name as it is", name, n.Why)
			}
		}
	}
}

// TestAnExceptionIsAskedOnce: the root and a package put one exception on each
// of three entries. Risk: time that grows with keys times files. Planted
// failure: each key asks anew. The row of the settings read in part names each
// config.
func TestAnExceptionIsAskedOnce(t *testing.T) {
	t.Parallel()
	off, partial, asked := false, true, 0
	p := pluginTools{show: func(s string) string { return s }, exempt: func(string, string) (string, bool) { return "", false },
		reached: func(tr audit.TrackedFiles, base string, x plugin.Except, sources []string, show func(string) string) ([]string, string) {
			asked++
			return audit.Reached(tr, base, x, sources, show)
		}}
	at := "include"
	var away []takenAway
	var judged []audit.Judged
	for _, key := range []string{"a", "b", "c"} {
		rules := []string{"x." + key + ".1"}
		away = append(away, takenAway{key, rules, plugin.Except{Files: []string{"**/*.gen"}, On: &off}},
			takenAway{key, rules, plugin.Except{Partial: &partial, At: &at}})
		judged = append(judged, audit.Judged{Rule: rules[0], Tool: "t", Key: key})
	}
	got := []audit.Result{{Judged: judged}}
	p.judgeLeft("t", []saidConfig{{"source", "t.json", nil, away}, {"source", "app/t.json", nil, away}},
		nil, audit.TrackedFiles{Known: true, Paths: []string{"app/x.gen", "y.gen"}}, got)
	if asked != 2 {
		t.Errorf("asked %d times, want once a folder", asked)
	}
	const want = "a setting was not read whole, in app/t.json at include, in t.json at include, so what it leaves out is not judged for x.a.1, x.b.1, x.c.1"
	if r := got[0]; len(r.NotChecked) != 1 || r.NotChecked[0].Why != want || len(r.Findings) != 1 {
		t.Errorf("rows %v, findings %v", r.NotChecked, r.Findings)
	}
}
