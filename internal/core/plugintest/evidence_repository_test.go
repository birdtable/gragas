package plugintest

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// prints is a plugin whose read-back is the entries it holds.
type prints struct {
	Caller
	entries []plugin.Entry
}

func (p prints) Entries(context.Context, plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return plugin.EntriesResponse{Entries: p.entries}, nil
}

func ask(key, rule string, sev plugin.Severity, value string) plugin.BuildEntry {
	return plugin.BuildEntry{Key: key, Target: plugin.TargetSource, Severity: &sev, Value: canon.String(value), Rules: []string{rule}}
}

func got(key string, sev plugin.Severity, value string) plugin.Entry {
	return plugin.Entry{Key: key, On: true, Severity: &sev, Value: canon.String(value)}
}

func off(e plugin.BuildEntry) plugin.BuildEntry {
	yes := true
	e.Off = &yes
	return e
}

func trialled(e plugin.BuildEntry) plugin.BuildEntry {
	e.Trial = true
	return e
}

func folder(name string, entries ...plugin.BuildEntry) plugin.BuildPackage {
	return plugin.BuildPackage{Folder: name, Entries: entries}
}

func row(rule, why string, folders ...string) plugin.NotDone {
	return plugin.NotDone{Rule: rule, Why: why, Folders: folders}
}

func settingsFile() []plugin.File { return []plugin.File{{Path: "settings.json"}} }

func someOptions() canon.Value { return canon.Object{"x": canon.String("1")} }

func opts(e plugin.BuildEntry) plugin.BuildEntry {
	e.Options = someOptions()
	return e
}

func shown(e plugin.Entry) plugin.Entry {
	e.Options = someOptions()
	return e
}

func bare(e plugin.Entry) plugin.Entry {
	e.Severity = nil
	return e
}

// TestAReadBackForTheRepositoryIsTheUnionAndEverySpillIsSaid: with one config
// for the repository, the root's files are read back against all packages
// together, and each key a folder gets without asking for it that way has its
// own not_done row.
func TestAReadBackForTheRepositoryIsTheUnionAndEverySpillIsSaid(t *testing.T) {
	t.Parallel()
	const e, w = plugin.SeverityError, plugin.SeverityWarning
	api := folder("api", ask("deps", "one", e, "a"))
	web := folder("web", ask("exports", "one", e, "a"))
	both := []plugin.BuildPackage{folder("api", ask("deps", "one", e, "a"), ask("devDeps", "one", e, "a")), web}
	print2 := []plugin.Entry{got("deps", e, "a"), got("devDeps", e, "a"), got("exports", e, "a")}
	pair := []plugin.Entry{got("deps", e, "a"), got("exports", e, "a")}
	// the rows the pair of api and web needs
	toWeb, toAPI := row("one", "`deps` is on for the repository", "web"), row("one", "`exports` is on for the repository", "api")
	for name, c := range map[string]struct {
		pkgs     []plugin.BuildPackage
		print    []plugin.Entry
		rows     []plugin.NotDone
		defaults map[string]bool
		built    string
		inputs   []plugin.File
		unplaced bool
		red      string
	}{
		"each spill has its row": {pkgs: []plugin.BuildPackage{api, web}, print: pair, rows: []plugin.NotDone{toWeb, toAPI}},
		"a spill has no row":     {pkgs: []plugin.BuildPackage{api, web}, print: pair, rows: []plugin.NotDone{toWeb}, red: `folder "api" gets exports`},
		"one row for two keys of one rule": {
			pkgs: both, print: print2,
			rows: []plugin.NotDone{row("one", "`deps` and `devDeps` are on", "web"), row("one", "exports", "api")},
			red:  `folder "web" gets devDeps`,
		},
		"a row each for two keys of one rule": {
			pkgs: both, print: print2,
			rows: []plugin.NotDone{row("one", "`deps` and `devDeps` are on", "web"), row("one", "`deps` is on", "web"), row("one", "exports", "api")},
		},
		"a row that names only a longer key": {pkgs: []plugin.BuildPackage{api, web}, print: pair, rows: []plugin.NotDone{row("one", "ts/deps", "web"), toAPI}, red: `folder "web" gets deps`},
		"a row for the root alone":           {pkgs: []plugin.BuildPackage{api, web}, print: pair, rows: []plugin.NotDone{row("one", "deps", ""), toAPI}, red: `folder "web" gets deps`},
		"a row with no folder":               {pkgs: []plugin.BuildPackage{api, web}, print: pair, rows: []plugin.NotDone{row("one", "deps"), toAPI}, red: `folder "web" gets deps`},
		"a row of another rule":              {pkgs: []plugin.BuildPackage{api, web}, print: pair, rows: []plugin.NotDone{row("two", "deps", "web"), toAPI}, red: `folder "web" gets deps`},
		"a package with no entries":          {pkgs: []plugin.BuildPackage{api, folder("lib")}, print: pair[:1], red: `folder "lib" gets deps`},
		"off against on, said": {
			pkgs: []plugin.BuildPackage{api, folder("web", off(ask("deps", "two", e, "a")))}, print: pair[:1],
			rows: []plugin.NotDone{row("one", "deps", "web")},
		},
		"off against on, silent": {pkgs: []plugin.BuildPackage{api, folder("web", off(ask("deps", "two", e, "a")))}, print: pair[:1], red: `folder "web" gets deps`},
		"off everywhere and on":  {pkgs: []plugin.BuildPackage{folder("web", off(ask("deps", "one", e, "a")))}, print: pair[:1], red: "bound off"},
		"a trial in one package of two": {
			pkgs:  []plugin.BuildPackage{folder("api", trialled(ask("deps", "one", e, "a"))), folder("web")},
			print: pair[:1], red: "read back and not in the preset",
		},
		"a trial in every package": {pkgs: []plugin.BuildPackage{folder("api", trialled(ask("deps", "one", e, "a")))}, print: pair[:1]},
		"a default no one asks":    {pkgs: []plugin.BuildPackage{api}, print: pair, defaults: map[string]bool{"exports": true}},
		"a key no one asks":        {pkgs: []plugin.BuildPackage{api}, print: pair, red: "exports of source is read back and not in the preset"},
		"a key asked and dropped":  {pkgs: []plugin.BuildPackage{api, web}, print: pair[:1], rows: []plugin.NotDone{toWeb}, red: "exports of source is in the preset and not read back"},
		"a warning against an error, said": {
			pkgs:  []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a")), folder("web", ask("deps", "two", e, "a"))},
			print: pair[:1], rows: []plugin.NotDone{row("one", "deps", "api")},
		},
		"a stricter severity with the other package's rule": {
			pkgs:  []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a")), folder("web", ask("deps", "two", e, "a"))},
			print: pair[:1], rows: []plugin.NotDone{row("two", "deps", "api")}, red: `folder "api" gets deps`,
		},
		"a key raised by another of its package": {
			pkgs:  []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a"), ask("exports", "two", e, "a"))},
			print: pair, rows: []plugin.NotDone{row("one", "deps", "api")},
		},
		"a key raised by another of its package, silent": {
			pkgs:  []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a"), ask("exports", "two", e, "a"))},
			print: pair, red: `folder "api" gets deps`,
		},
		"a severity no entry asks for": {
			pkgs:  []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a"))},
			print: pair[:1], rows: []plugin.NotDone{row("one", "deps", "api")}, red: "a severity that no entry asks for",
		},
		"a weaker severity with a row": {
			pkgs:  []plugin.BuildPackage{api, web},
			print: []plugin.Entry{got("deps", w, "a"), got("exports", e, "a")},
			rows:  []plugin.NotDone{row("one", "deps", "api"), toWeb, toAPI}, red: "weaker severity",
		},
		"another value, said": {
			pkgs:  []plugin.BuildPackage{api, folder("web", ask("deps", "two", e, "b"))},
			print: pair[:1], rows: []plugin.NotDone{row("two", "deps", "web")},
		},
		"another value, silent": {pkgs: []plugin.BuildPackage{api, folder("web", ask("deps", "two", e, "b"))}, print: pair[:1], red: `folder "web" gets deps`},
		"a mix no one asked for": {
			pkgs:  []plugin.BuildPackage{api, folder("web", ask("deps", "two", e, "b"))},
			print: []plugin.Entry{got("deps", e, "ab")}, red: "no package asks for",
		},
		"a file built in a package's folder":                   {pkgs: []plugin.BuildPackage{api}, print: pair[:1], built: "api", red: "is built in folder api"},
		"one package gave the options read back, silent":       {pkgs: []plugin.BuildPackage{api, folder("web", opts(ask("deps", "two", e, "a")))}, print: []plugin.Entry{shown(got("deps", e, "a"))}, inputs: settingsFile(), red: `folder "api" gets deps`},
		"one package gave the options read back, said":         {pkgs: []plugin.BuildPackage{api, folder("web", opts(ask("deps", "two", e, "a")))}, print: []plugin.Entry{shown(got("deps", e, "a"))}, inputs: settingsFile(), rows: []plugin.NotDone{row("one", "deps", "api")}},
		"one value with another package's options":             {pkgs: []plugin.BuildPackage{api, folder("web", opts(ask("deps", "two", e, "b")))}, print: []plugin.Entry{shown(got("deps", e, "a"))}, inputs: settingsFile(), rows: []plugin.NotDone{row("one", "deps", "api"), row("two", "deps", "web")}, red: "no package asks for"},
		"options no package gave, from a settings file":        {pkgs: []plugin.BuildPackage{api}, print: []plugin.Entry{shown(got("deps", e, "a"))}, inputs: settingsFile()},
		"on trial in one package and asked by another, silent": {pkgs: []plugin.BuildPackage{folder("api", trialled(ask("deps", "one", e, "a"))), folder("web", ask("deps", "two", e, "a"))}, print: pair[:1], red: `folder "api" gets deps`},
		"on trial in one package and asked by another, said":   {pkgs: []plugin.BuildPackage{folder("api", trialled(ask("deps", "one", e, "a"))), folder("web", ask("deps", "two", e, "a"))}, print: pair[:1], rows: []plugin.NotDone{row("two", "deps", "api")}},
		"no severity placed":                                   {pkgs: []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a")), folder("web", ask("deps", "two", e, "a"))}, print: []plugin.Entry{bare(got("deps", e, "a"))}, unplaced: true},
		"no severity placed, one read back":                    {pkgs: []plugin.BuildPackage{folder("api", ask("deps", "one", w, "a")), folder("web", ask("deps", "two", e, "a"))}, print: pair[:1], unplaced: true, red: "severity"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			built := plugin.BuildResponse{Files: []plugin.BuiltFile{{Folder: c.built, Path: "c.json", Text: "{}", Role: plugin.RoleBuilt}}, NotDone: c.rows}
			rb := readbackRule{severity: !c.unplaced, repository: true, defaults: c.defaults}
			what, _ := rb.readRepository(context.Background(), prints{entries: c.print}, "x", &plugin.BuildRequest{Packages: c.pkgs, Inputs: c.inputs}, recording{}, built)
			switch said := strings.Join(what, "\n"); {
			case c.red == "" && said != "":
				t.Errorf("red: %s", said)
			case c.red != "" && !strings.Contains(said, c.red):
				t.Errorf("said %q, want %q", said, c.red)
			}
		})
	}
}
