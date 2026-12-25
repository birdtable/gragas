package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	// afterAnEscape is a line whose escaped letter would be joined to
	// madeUpName once the line is quoted.
	afterAnEscape = "b \u202e" + madeUpName + "\n"
	// loginOverTheCut is a line cut inside the user of its address, so what is
	// left of it reads as a host and tells of no login.
	loginOverTheCut = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa https://someone:kumquat@host.example/r\n"
	loginSaid       = "(not shown: it may hold a login)"
)

// cutSaid is overTheCut as a list that holds madeUpName lets it be said.
func cutSaid() string { return `"` + strings.Repeat("a", 52) + ` <name>\n"` }

// staleMsg is what check says of the one preset of a rulebook that holds have
// where the plugin makes made, under list.
func staleMsg(t *testing.T, have, made, list string) string {
	t.Helper()
	w, root := linkCheckWorld(t, strings.Replace(presetRulesActive(), "target: config", "target: source", 1), false)
	p := servedBy(w, root, "standin", "1.0.0", "lint-a")
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}}
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: made, Role: plugin.RoleBuilt}}}, nil
	}
	ports := w.Ports()
	if err := ports.Writer.Replace(root, pluginPresetFile, []byte(have)); err != nil {
		t.Fatal(err)
	}
	ask := coreapi.CheckAsk{Root: root, BaseRef: "origin/main", OpenHistory: func() (port.History, error) { return ports.History, nil }}
	if list != "" {
		w.SeedOutside("/names", list)
		ask.NamesFile = "/names"
	}
	out, ref, err := coreapi.CheckRulebook(context.Background(), ports, ask)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	for _, f := range out.Gate {
		if f.Kind == model.GatePreset && f.File == pluginPresetFile {
			return f.Msg
		}
	}
	t.Fatalf("check names no preset that differs: %+v", out.Gate)
	return ""
}

// TestCheckHidesAListedNameWhereAPresetDiffers: check in a rulebook says the
// first line that differs with a listed name hidden before the line is cut and
// quoted, never says a login of an address in it, and says the rest as it was,
// with a list and with none.
//
// Risk: the half of a private name before the cut, a name an escape has joined
// to another letter, or a password, in a finding a pull request shows. Planted:
// the difference said as it is, and a line judged after its cut.
func TestCheckHidesAListedNameWhereAPresetDiffers(t *testing.T) {
	t.Parallel()
	const before = pluginPresetFile + " is not what the book generates for lint-a: "
	cut := `"` + strings.TrimSuffix(overTheCut, "\n")[:60] + `"…`
	for name, c := range map[string]struct{ have, made, list, want string }{
		"a name over the cut":      {overTheCut, "one\n", hashOf(madeUpName), `line 1 holds ` + cutSaid() + `, the book makes "one\n"`},
		"a name after an escape":   {"one\n", afterAnEscape, hashOf(madeUpName), `line 1 holds "one\n", the book makes "b <name>\n"`},
		"a login, and no list":     {loginOverTheCut, "one\n", "", `line 1 holds ` + loginSaid + `, the book makes "one\n"`},
		"a login, and a list":      {"one\n", loginOverTheCut, otherHash(), `line 1 holds "one\n", the book makes ` + loginSaid},
		"no list":                  {overTheCut, afterAnEscape, "", `line 1 holds ` + cut + `, the book makes "b \u202e` + madeUpName + `\n"`},
		"a list with no such name": {overTheCut, afterAnEscape, otherHash(), `line 1 holds ` + cut + `, the book makes "b \u202e` + madeUpName + `\n"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := staleMsg(t, c.have, c.made, c.list); got != before+c.want {
				t.Errorf("check says\n%s\nwant\n%s", got, before+c.want)
			}
		})
	}
}

// TestCheckHidesAListedNameAtAWordsEnd: a name that an anchored line of the
// list finds is hidden at a line's end, before a CR LF and beside a tab, in a
// rulebook's preset, whichever side holds it, and in a project's placed file,
// and the line's own white space stands. A placed file is read with one line
// end for both, so its CR LF is said as a newline.
//
// Risk: a private name said raw for the newline or the tab beside it. Planted:
// a line asked with its end on, and one parted at spaces alone.
func TestCheckHidesAListedNameAtAWordsEnd(t *testing.T) {
	t.Parallel()
	const atEnd = madeUpName + "$\n"
	lines := map[string][2]string{
		"the last word":        {"b " + madeUpName + "\n", `"b <name>\n"`},
		"the only word":        {madeUpName + "\n", `"<name>\n"`},
		"the last, and CR LF":  {"b " + madeUpName + "\r\n", `"b <name>\r\n"`},
		"beside a tab":         {"\t" + madeUpName + "\tc\n", `"\t<name>\tc\n"`},
		"the last, and no end": {"b " + madeUpName, `"b <name>"`},
		"in the middle":        {"b " + madeUpName + " c\n", `"b <name> c\n"`},
	}
	if got, want := staleMsg(t, "b a"+madeUpName+"\n", "one\n", atEnd), `line 1 holds "b a<name>\n", `; !strings.Contains(got, want) {
		t.Errorf("of a name at the end of a word check says\n%s\nwant in it\n%s", got, want)
	}
	for ends, list := range map[string]string{"both ends": "^" + atEnd, "the last end": atEnd} {
		for where, line := range lines {
			t.Run(ends+", "+where, func(t *testing.T) {
				t.Parallel()
				if got, want := staleMsg(t, line[0], "one\n", list), "line 1 holds "+line[1]+`, the book makes "one\n"`; !strings.HasSuffix(got, ": "+want) {
					t.Errorf("of a preset's line check says\n%s\nwant\n%s", got, want)
				}
				if got, want := staleMsg(t, "one\n", line[0], list), `line 1 holds "one\n", the book makes `+line[1]; !strings.HasSuffix(got, ": "+want) {
					t.Errorf("of the book's line check says\n%s\nwant\n%s", got, want)
				}
				got, _, err := placedUnder(t, list, placedProject{have: line[0]}).check(t)
				if err != nil {
					t.Fatal(err)
				}
				if said, want := placedSaid(got), "line 1 holds "+strings.Replace(line[1], `\r`, "", 1)+`, release 1.0.0 has "a on\n"`; !strings.Contains(said, want) {
					t.Errorf("of a placed file check says\n%s\nwant in it\n%s", said, want)
				}
			})
		}
	}
}

// goneAt is a placed file that the release places no more.
const goneAt = ".gragas/presets/standin/dropped.conf"

// placedUnder is c with list as its names list, and with the file at goneAt,
// where c has one, held by the lock.
func placedUnder(t *testing.T, list string, c placedProject) placedProject {
	t.Helper()
	var world *porttest.World
	var root model.Root
	c.install = func(w *porttest.World, r model.Root) *porttest.StandinPlugin {
		world, root = w, r
		return reads(w, r)
	}
	c.wrap = func(p *port.Ports, a *coreapi.ProjectAsk) {
		if list != "" {
			world.SeedOutside("/names", list)
			a.NamesFile = "/names"
		}
		if c.files[goneAt] == "" {
			return
		}
		lock, _ := world.File(root, ".gragas/lock.json")
		held := strings.Replace(lock, `"tools":[`, `"tools":[{"digest":"`+digest.Prefixed([]byte(c.files[goneAt]))+`","path":"`+goneAt+`"},`, 1)
		if err := p.Writer.Replace(root, ".gragas/lock.json", []byte(held)); held == lock || err != nil {
			t.Errorf("the lock does not hold the file: %v", err)
		}
	}
	return c
}

// TestCheckHidesAListedNameWhereAPlacedFileDiffers: check in a project does the
// same for a placed file that is out of date, for one that is not the
// release's, and for one the release places no more, whose line says the
// release's version.
// Risk and planted failure: as there, at each of the three.
func TestCheckHidesAListedNameWhereAPlacedFileDiffers(t *testing.T) {
	t.Parallel()
	under := func(list string, c placedProject) placedProject { return placedUnder(t, list, c) }
	listed := hashOf(madeUpName)
	for name, c := range map[string]struct {
		in   placedProject
		want string
	}{
		"out of date, over the cut":      {under(listed, placedProject{have: overTheCut}), `release 1.0.0 writes another: line 1 holds ` + cutSaid() + `, release 1.0.0 has "a on\n"`},
		"out of date, after an escape":   {under(listed, placedProject{have: afterAnEscape}), `release 1.0.0 writes another: line 1 holds "b <name>\n", release 1.0.0 has "a on\n"`},
		"out of date, a login":           {under("", placedProject{have: loginOverTheCut}), `release 1.0.0 writes another: line 1 holds ` + loginSaid + `, release 1.0.0 has "a on\n"`},
		"not the release's, a cut":       {under(listed, placedProject{bare: true, have: overTheCut}), `is not release 1.0.0's: line 1 holds ` + cutSaid() + `, release 1.0.0 has "a on\n"`},
		"not the release's, an escape":   {under(listed, placedProject{bare: true, have: afterAnEscape}), `is not release 1.0.0's: line 1 holds "b <name>\n", release 1.0.0 has "a on\n"`},
		"not the release's, a login":     {under("", placedProject{bare: true, have: loginOverTheCut}), `is not release 1.0.0's: line 1 holds ` + loginSaid + `, release 1.0.0 has "a on\n"`},
		"places no more, no list":        {under("", placedProject{files: map[string]string{goneAt: "old\n"}}), goneAt + `: release 1.0.0 places it no more, so gragas preset --apply takes it away`},
		"places no more, a listed one":   {under(hashOf("1 0 0"), placedProject{files: map[string]string{goneAt: "old\n"}}), goneAt + `: release <name> places it no more, so gragas preset --apply takes it away`},
		"out of date, with another list": {under(otherHash(), placedProject{have: afterAnEscape}), `line 1 holds "b \u202e` + madeUpName + `\n", release 1.0.0 has "a on\n"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := c.in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if said := placedSaid(got); !strings.Contains(said, c.want) {
				t.Errorf("check says\n%s\nwant in it\n%s", said, c.want)
			}
		})
	}
}

// TestPresetsCheckSaysNoLogin: preset --check says that a line holds a login in
// an address, whichever side it is on, and none of the line, with a list and
// with none.
// Risk: a password of the project's own file on a screen. Planted: the line
// judged after its cut, and one of the sides not judged.
func TestPresetsCheckSaysNoLogin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ have, made, want string }{
		"the file's line":    {loginOverTheCut, "one\n", `line 1 holds ` + loginSaid + `, the book makes "one\n"`},
		"the book's line":    {"one\n", loginOverTheCut, `line 1 holds "one\n", the book makes ` + loginSaid},
		"a line too many":    {"one\n" + loginOverTheCut, "one\n", `line 2 is not one the book makes: it holds ` + loginSaid},
		"a line missing":     {"one\n", "one\n" + loginOverTheCut, `line 2 is missing: the book makes ` + loginSaid},
		"an address with no": {"see https://host.example/r\n", "one\n", `line 1 holds "see https://host.example/r\n", the book makes "one\n"`},
	} {
		w, root, p := presetPluginWorld(t, true)
		p.Facts.Build.Mark = false
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: c.made, Role: plugin.RoleBuilt}}}, nil
		}
		if err := w.Ports().Writer.Replace(root, pluginPresetFile, []byte(c.have)); err != nil {
			t.Fatal(err)
		}
		rep, err := coreapi.PresetCheck(t.Context(), w.Ports(), root)
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Files) != 1 || rep.Files[0].First != c.want {
			t.Errorf("%s: the report says %+v, want %s", name, rep.Files, c.want)
		}
		if got := firstsUnder(t, rep, "", otherHash())[pluginPresetFile]; got != c.want {
			t.Errorf("%s: under a list %s, want %s", name, got, c.want)
		}
	}
}
