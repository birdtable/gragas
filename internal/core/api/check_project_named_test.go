package coreapi_test

import (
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
		if strings.Contains(n.Msg, "nothing loads") || strings.Contains(n.Msg, "does not load") || strings.Contains(n.Msg, "no config of its own") || strings.Contains(n.Msg, "is named in none") || strings.Contains(n.Msg, "is loaded is not known") || strings.Contains(n.Msg, "is named is not known") {
			if n.Tool != "" {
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
	return func(_ *port.Ports, a *coreapi.ProjectAsk) {
		a.Tiers = coreapi.LoadTiers(assets)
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
	const untold = ", so check can't tell whether its rules are in force here; add to "
	const unloaded = "standin: standin.yml at /ruleDirs does not load " + placedAt + ", and none of the files check looks at names it" + untold
	const unconfigured = "standin: no config of its own was found (standin.yml, standin.yaml), and none of the files check looks at names " + placedAt + untold
	for name, c := range map[string]struct {
		at    bool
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
		"at, only in a comment":       {at: true, files: map[string]string{"standin.yml": "# " + placedAt + "\nruleDirs: [rules]\n"}, want: []string{unloaded}},
		"at, a folder above hidden":   {at: true, files: map[string]string{"standin.yml": "ruleDirs: [.]\n"}, want: []string{unloaded}},
		"at, a config not read": {at: true, files: map[string]string{"standin.yml": "ruleDirs: [\n"},
			want: []string{"standin: whether " + placedAt + " is loaded is not known: standin.yml"}},
		"at, not a list": {at: true, files: map[string]string{"standin.yml": "ruleDirs: rules\n"},
			want: []string{"is loaded is not known", "/ruleDirs is not a list"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := placedProject{files: c.files, wrap: readerOfStandin(t)}
			if c.at {
				in.manifest = atSetting()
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
