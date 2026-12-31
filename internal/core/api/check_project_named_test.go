package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	namedTask = "Taskfile.yml"
	namedRun  = "standin --config " + placedAt
)

// atSetting turns the stand-in's setting into the form that names a place in
// the tool's config, which the reader row below says is standin.yml.
func atSetting() []string {
	return []string{
		`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}`,
		`"setting": {"file": "standin.conf", "at": "/ruleDirs", "form": "list"}`,
	}
}

// namedRows is what check says of whether anything names the placed file.
func namedRows(p model.ProjectCheck) []string {
	var out []string
	for _, n := range p.NotChecked {
		if strings.Contains(n.Msg, "nothing loads") || strings.Contains(n.Msg, "lists neither") || strings.Contains(n.Msg, "names neither") || strings.Contains(n.Msg, "no config of its own") || strings.Contains(n.Msg, "is named in none") || strings.Contains(n.Msg, "is loaded is not known") || strings.Contains(n.Msg, "is named is not known") {
			// a row names its tool only where a must rule of it isn't judged
			if (n.Tool != "") != strings.Contains(n.Msg, "; not judged: ") {
				out = append(out, "A TOOL FIELD: "+n.Msg)
			}
			out = append(out, n.Msg)
		}
	}
	return out
}

func readerOfStandin(t *testing.T) func(*port.Ports, *coreapi.ProjectAsk) {
	t.Helper()
	assets := embedded(t).Ports().Assets
	return func(p *port.Ports, a *coreapi.ProjectAsk) {
		a.Tiers = coreapi.LoadTiers(assets)
		if a.BaseRef == "" {
			history := basedOn{History: p.History}
			a.OpenHistory = func() (port.History, error) { return history, nil }
		}
		a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "standin", Files: []string{"standin.yml", "standin.yaml"}, Kind: "no-config"})
	}
}

// TestCheckSaysWhenNothingNamesAPlacedFile: a placed file nothing names is a
// row that names no tool, so no exit code moves. Risk: a tool's rules placed
// and never in force, under a green check; or a project called wrong that
// loads its file. Planted failure: the row dropped, a comment taken for the
// line, or another project's path taken for this one's.
func TestCheckSaysWhenNothingNamesAPlacedFile(t *testing.T) {
	t.Parallel()
	const unnamed = "standin: " + placedAt + " is named in none of the files check looks at ("
	const untold = ", so check can't tell whether its rules are in force here; " +
		"add to an entry of the list at /ruleDirs in standin.yml"
	const unloaded = "standin: standin.yml at /ruleDirs lists neither " + placedAt + " nor a folder that holds it, and none of the files check looks at names it" + untold
	const unconfigured = "standin: no config of its own was found (standin.yml, standin.yaml), and none of the files check looks at names " + placedAt + untold
	for name, c := range map[string]struct {
		at    bool
		str   bool // the place holds one text, not a list
		files map[string]string
		want  []string // what the one row holds, none for no row
	}{
		"argv, in a Taskfile":     {files: map[string]string{namedTask: "tasks:\n  lint:\n    cmds:\n      - " + namedRun + "\n"}},
		"argv, in a hook":         {files: map[string]string{wiredPreCommit: namedRun + "\n"}},
		"argv, in CI":             {files: map[string]string{wiredCI: "- run: " + namedRun + "\n"}},
		"argv, in package.json":   {files: map[string]string{"package.json": `{"scripts":{"lint":"` + namedRun + `"}}`}},
		"argv, by another path":   {files: map[string]string{namedTask: "- standin --config ./" + placedAt + "\n"}},
		"argv, from a variable":   {files: map[string]string{namedTask: "- standin --config {{.ROOT}}/" + placedAt + "\n"}},
		"argv, in no file at all": {want: []string{unnamed, "so check can't tell whether its rules are in force here", "--config " + placedAt}},
		"argv, in a comment alone": {files: map[string]string{wiredPreCommit: "# " + namedRun + "\ntrue\n"},
			want: []string{unnamed + wiredPreCommit + ")"}},
		"argv, in a Makefile": {files: map[string]string{"Makefile": "lint:\n\t" + namedRun + "\n"},
			want: []string{unnamed}},
		"argv, another project's file": {files: map[string]string{wiredCI: "- run: standin --config packages/other/" + placedAt + "\n"},
			want: []string{unnamed + wiredCI + ")"}},
		"at, listed":                  {at: true, files: map[string]string{"standin.yml": "ruleDirs:\n  - " + placedAt + "\n"}},
		"at, its folder listed":       {at: true, files: map[string]string{"standin.yml": "ruleDirs:\n  - ./.gragas/presets/standin\n"}},
		"at, the second file name":    {at: true, files: map[string]string{"standin.yaml": "ruleDirs: [.gragas/presets/standin]\n"}},
		"at, run by a command":        {at: true, files: map[string]string{wiredCI: "- run: " + namedRun + "\n"}},
		"at, no config":               {at: true, want: []string{unconfigured}},
		"at, in a Makefile":           {at: true, files: map[string]string{"Makefile": "lint:\n\t" + namedRun + "\n"}, want: []string{unconfigured}},
		"argv, in a trailing comment": {files: map[string]string{wiredPreCommit: "true # " + namedRun + "\n"}, want: []string{unnamed}},
		"argv, a longer path":         {files: map[string]string{wiredPreCommit: namedRun + ".bak\n"}, want: []string{unnamed}},
		"argv, a path then a quote":   {files: map[string]string{"package.json": `{"scripts":{"lint":"` + namedRun + `"}}`}},
		"at, a text that names another": {at: true, str: true, files: map[string]string{"standin.yml": "ruleDirs: rules\n"},
			want: []string{"standin.yml at /ruleDirs names neither " + placedAt + " nor a folder that holds it, and none of the files"}},
		"at, a hook past the cap": {at: true, files: map[string]string{"standin.yml": "ruleDirs: [rules]\n", wiredPreCommit: strings.Repeat("a", 8<<20+1)},
			want: []string{"standin: whether " + placedAt + " is named is not known: " + wiredPreCommit + " is larger than"}},
		"at, only in a comment":     {at: true, files: map[string]string{"standin.yml": "# " + placedAt + "\nruleDirs: [rules]\n"}, want: []string{unloaded}},
		"at, a folder above hidden": {at: true, files: map[string]string{"standin.yml": "ruleDirs: [.]\n"}, want: []string{unloaded}},
		"at, a config not read": {at: true, files: map[string]string{"standin.yml": "ruleDirs: [\n"},
			want: []string{"standin: whether " + placedAt + " is loaded is not known: standin.yml"}},
		"at, a pattern that may reach it": {at: true, files: map[string]string{"standin.yml": "ruleDirs: ['.gragas/presets/standin/*.yml']\n"},
			want: []string{"is loaded is not known: standin.yml at /ruleDirs has a pattern"}},
		"at, a pattern elsewhere": {at: true, files: map[string]string{"standin.yml": "ruleDirs: ['rules/*.yml']\n"}, want: []string{unloaded}},
		"at, not a list": {at: true, files: map[string]string{"standin.yml": "ruleDirs: rules\n"},
			want: []string{"is loaded is not known", "/ruleDirs is not a list"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := placedProject{files: c.files, wrap: readerOfStandin(t), bundle: boundStandin(t)}
			if c.at {
				in.manifest = atSetting()
			}
			if c.str {
				in.manifest[1] = strings.Replace(in.manifest[1], `"list"`, `"string"`, 1)
			}
			got, _, err := in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := namedRows(got)
			if len(c.want) == 0 && len(said) != 0 || len(c.want) > 0 && len(said) != 1 {
				t.Fatalf("check says %q, want %d rows", said, min(len(c.want), 1))
			}
			for _, want := range c.want {
				if !strings.Contains(said[0], want) {
					t.Errorf("check says\n%s\nwant %q in it", said[0], want)
				}
			}
			if len(c.want) > 0 && (!strings.Contains(said[0], "; not judged: go.errors.9") || !slices.Contains(got.Unread, "go.errors.9")) {
				t.Errorf("check says\n%s\nunread %v, want the must rules not judged", said[0], got.Unread)
			}
		})
	}
}

// A placed file the lock does not hold, or that is not there, is another
// finding's to say.
func TestCheckSaysNothingOfAFileThatWasNotPlaced(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]placedProject{
		"not in the lock": {bare: true, wrap: readerOfStandin(t)},
		"gone":            {gone: true, held: presetKeys, wrap: readerOfStandin(t)},
	} {
		got, _, err := c.check(t)
		if err != nil {
			t.Fatal(err)
		}
		if said := namedRows(got); len(said) != 0 {
			t.Errorf("%s: check says %q, want nothing", name, said)
		}
	}
}

// A listed name in a file's name is masked in the row. Planted failure: the
// row added after the rows are masked.
func TestCheckHidesAListedNameOfAFileItLookedIn(t *testing.T) {
	t.Parallel()
	in := placedProject{
		files: map[string]string{wiredPreCommit: "true\n"},
		wrap:  readerOfStandin(t),
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			w.SeedOutside("/names", "githooks\n")
			return reads(w, root)
		},
	}
	got, _, err := in.check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := namedRows(got)
	if len(said) != 1 || strings.Contains(said[0], "githooks") || !strings.Contains(said[0], "/pre-commit") {
		t.Fatalf("check says %q, want one row with the listed name hidden", said)
	}
}

// A config that is a link is never taken for no config. Planted failure: the
// link passed over.
func TestCheckNeverTakesALinkedConfigForNone(t *testing.T) {
	t.Parallel()
	for name, target := range map[string]string{"inside the project": "other.yml", "outside it": "../other.yml"} {
		in := placedProject{
			manifest: atSetting(),
			files:    map[string]string{"other.yml": "ruleDirs: [rules]\n"},
			wrap:     readerOfStandin(t),
			links:    map[string]string{"standin.yml": target},
		}
		got, _, err := in.check(t)
		if err != nil {
			t.Fatal(err)
		}
		said := namedRows(got)
		if len(said) != 1 || strings.Contains(said[0], "no config of its own") {
			t.Errorf("%s: check says %q, want one row that knows of the config", name, said)
		}
	}
}

// A hook file that is a link is not read, so what it names is not known.
// Planted failure: the link taken for a file that is not there.
func TestCheckKnowsNothingOfALinkedHook(t *testing.T) {
	t.Parallel()
	in := placedProject{
		files: map[string]string{"hook": namedRun + "\n"},
		wrap:  readerOfStandin(t),
		links: map[string]string{wiredPreCommit: "../hook"},
	}
	got, _, err := in.check(t)
	if err != nil {
		t.Fatal(err)
	}
	said := namedRows(got)
	if len(said) != 1 || !strings.Contains(said[0], "is named is not known: "+wiredPreCommit+" is a link") {
		t.Errorf("check says %q, want that the linked hook was not read", said)
	}
}

// A file the tool may take its config from, which gragas didn't look inside,
// leaves a must rule of the tool not judged. Planted failure: a plain row, and
// check done over a rule it does not know to be in force.
func TestCheckJudgesNoMustRuleBesideAConfigItDidNotRead(t *testing.T) {
	t.Parallel()
	in := placedProject{manifest: ownConfig(), files: map[string]string{"package.json": "{}\n", namedTask: "- " + namedRun + "\n"},
		wrap: readerOfStandin(t), bundle: boundStandin(t)}
	got, _, err := in.check(t)
	if err != nil {
		t.Fatal(err)
	}
	beside := func(n model.NotChecked) bool {
		return n.Tool == "standin" && strings.Contains(n.Msg, "may take its config from package.json") && strings.HasSuffix(n.Msg, "; not judged: go.errors.9")
	}
	if !slices.ContainsFunc(got.NotChecked, beside) || !slices.Contains(got.Unread, "go.errors.9") {
		t.Errorf("check says %v, unread %v", got.NotChecked, got.Unread)
	}
}
