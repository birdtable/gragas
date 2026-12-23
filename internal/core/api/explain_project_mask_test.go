package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// namedTool is a tool the fixture's release binds, whose config file the
// project of namedWorld names after the made-up name.
const namedTool = "stylelint"

// namedWorld is an explainWorld with a names list that holds the made-up name
// by its hash. Its plugin of namedTool answers with entries, or with err.
func namedWorld(t *testing.T, entries []plugin.Entry, err error, extra map[string]string) *explained {
	t.Helper()
	const config = madeUpName + ".json"
	files := map[string]string{config: "{}\n"}
	maps.Copy(files, extra)
	e := explainWorld(t, files)
	// a rule asked fetches the release, which a path and tools read of the cache
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.SeedTool(namedTool, model.Found{Path: "/tools/" + namedTool, Version: "2.5.0"})
	e.SeedStep(namedTool, plugin.Result{Kind: plugin.KindRun})
	p := servedBy(e.World, e.root, "s-lint", "1.0.0", namedTool)
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: namedTool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: entries}, err
	}
	ports := e.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a := &e.ask.Plugins
	a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, ports.Sandbox, ports.FileJournal, ports.Clock
	e.ask.Readers.Rows = append(e.ask.Readers.Rows, coreapi.Reader{Tool: namedTool, Files: []string{config}, Kind: "entries"})
	e.SeedOutside("/names", madeUpHash())
	e.ask.NamesFile = "/names"
	return e
}

// tools is the tools listing of the project.
func (e *explained) tools(t *testing.T) (model.ProjectTools, error) {
	t.Helper()
	return coreapi.ToolsProject(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
}

// answerSaid is every string of an answer, those its document leaves out too.
func answerSaid(t *testing.T, answer any) string {
	t.Helper()
	data, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	said := string(data)
	if e, ok := answer.(model.ProjectExplained); ok {
		said += "\n" + e.NoProject
	}
	return strings.ReplaceAll(strings.ReplaceAll(said, `\u003c`, "<"), `\u003e`, ">")
}

// TestExplainHidesAListedName: explain in a project says a typed path, a typed
// tool, an entry's key, a nested pin's folder, an installed build's folder and a
// plugin's message without the listed name they hold, also where the name follows a character that a
// line shows escaped.
//
// Risk: a private name is printed, and stands in the document under --json.
// Planted: ExplainProject answers with the fields as they were read.
func TestExplainHidesAListedName(t *testing.T) {
	t.Parallel()
	const after = "x/\u202e" + madeUpName // the name after a character no screen shows
	entry := []plugin.Entry{{Key: madeUpName, On: true}}
	build := below(madeUpName+"/"+installedAt, explainWorld(t, nil).release)
	failed := &plugin.CallError{Code: plugin.CodeUnreadable, Path: after, Message: "cannot read:\n" + madeUpName}
	for name, c := range map[string]struct {
		entries []plugin.Entry
		err     error
		extra   map[string]string
		here    string
		asked   []string
		want    string // what the answer still says
	}{
		"an entry's key":                {entries: entry, asked: []string{namedTool, madeUpName}, want: "no rule explains this entry (" + namedTool + ")"},
		"a tool that is not there":      {asked: []string{madeUpName, "k"}, want: `"key":"k"`},
		"a typed path":                  {asked: []string{madeUpName + "/a.go"}, want: `"asked":"` + format.MaskedName},
		"a nested pin that is refused":  {extra: map[string]string{after + "/.gragas/pin.json": "nope\n"}, asked: []string{after + "/a.go"}, want: "it is no project of its own"},
		"a nested pin written as YAML":  {extra: map[string]string{after + "/.gragas/pin.yaml": "a: b\n"}, asked: []string{after + "/a.go"}, want: "is a YAML pin, which gragas does not read"},
		"a member a nested pin holds":   {extra: map[string]string{"n/.gragas/pin.json": `{"\n` + madeUpName + `":1,"format":1}` + "\n"}, asked: []string{"n/a.go"}, want: "n: n/.gragas/pin.json"},
		"a plugin's message":            {err: failed, asked: []string{namedTool, "k"}, want: "the plugin answered unreadable at " + format.MaskedName + ": " + format.MaskedName},
		"a plugin's answer not its own": {err: &plugin.AnswerError{Path: after, Why: "holds\n" + madeUpName}, asked: []string{namedTool, "k"}, want: "the plugin's answer is not one at " + format.MaskedName},
		"an installed build's folder":   {extra: build, here: madeUpName, asked: []string{untooled}, want: `"installed":"` + format.MaskedName + `"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := namedWorld(t, c.entries, c.err, c.extra).explain(t, c.here, c.asked...)
			if err != nil {
				t.Fatal(err)
			}
			said := answerSaid(t, got)
			if strings.Contains(said, madeUpName) {
				t.Errorf("the listed name is said: %s", said)
			}
			if !strings.Contains(said, c.want) || !strings.Contains(said, format.MaskedName) {
				t.Errorf("said %s, want %q and the mask", said, c.want)
			}
		})
	}
}

// TestToolsOfAProjectHidesAListedName: tools below a pin names a config file,
// an entry and a plugin's message without the listed name they hold.
//
// Risk: as of explain, whose rows these are. Planted: ToolsProject answers with
// the rows as they were read.
func TestToolsOfAProjectHidesAListedName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		entries []plugin.Entry
		err     error
		want    string
	}{
		"its file and its entry": {entries: []plugin.Entry{{Key: madeUpName, On: true}}, want: `"files":["` + format.MaskedName + `"]`},
		"its plugin's message":   {err: &plugin.CallError{Code: plugin.CodeUnreadable, Path: "x", Message: "cannot read:\n" + madeUpName}, want: "the plugin answered unreadable at x: " + format.MaskedName},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := namedWorld(t, c.entries, c.err, nil).tools(t)
			if err != nil {
				t.Fatal(err)
			}
			if said := answerSaid(t, got); strings.Contains(said, madeUpName) || !strings.Contains(said, c.want) {
				t.Errorf("said %s, want %q and no listed name", said, c.want)
			}
		})
	}
}

// TestExplainAndToolsSayNothingUnderAListThatCannotBeRead: with a names list
// that cannot be read both end not ready, and neither the answer nor the error
// holds a word of the project.
//
// Risk: what the list might hide is shown. Planted: the list read after the
// project, or its error left out.
func TestExplainAndToolsSayNothingUnderAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	e := namedWorld(t, []plugin.Entry{{Key: madeUpName, On: true}}, nil, nil)
	e.SeedOutside("/names", "re:(\n")
	explained, explainErr := e.explain(t, "", madeUpName+"/a.go")
	tools, toolsErr := e.tools(t)
	for _, c := range []struct {
		of     string
		answer any
		empty  bool
		err    error
	}{
		{"explain", explained, reflect.DeepEqual(explained, model.ProjectExplained{}), explainErr},
		{"tools", tools, reflect.DeepEqual(tools, model.ProjectTools{}), toolsErr},
	} {
		if !errors.Is(c.err, coreapi.ErrNotReady) || strings.Contains(c.err.Error(), madeUpName) {
			t.Errorf("%s: err = %v, want not ready with no word of the project", c.of, c.err)
		}
		if !c.empty {
			t.Errorf("%s answers %+v, want nothing", c.of, c.answer)
		}
	}
	cold := explainWorld(t, nil)
	cold.SeedOutside("/names", "re:(\n")
	cold.ask.NamesFile = "/names"
	if _, err := cold.explain(t, "", untooled); !errors.Is(err, coreapi.ErrNotReady) || cold.fetched != 0 {
		t.Errorf("a rule asked with no release in the cache: err = %v after %d fetches, want not ready and none", err, cold.fetched)
	}
}

// TestExplainAndToolsAreAsReadWithNoNamesList: with no names list, and with one
// that names nothing the project holds, both answer with the words as read.
//
// Risk: the mask changes an answer it has nothing to hide in. Planted: a mask
// of every key.
func TestExplainAndToolsAreAsReadWithNoNamesList(t *testing.T) {
	t.Parallel()
	type answers struct {
		entry, below model.ProjectExplained
		tools        model.ProjectTools
	}
	read := func(names string) answers {
		t.Helper()
		// a world each: a read run is named by the instant, which stands still
		world := func() *explained {
			e := namedWorld(t, []plugin.Entry{{Key: madeUpName, On: true}}, nil, map[string]string{"n/.gragas/pin.json": "nope\n"})
			e.SeedOutside("/other", "quuxzorb\n")
			e.ask.NamesFile = names
			return e
		}
		var out answers
		var errs [3]error
		out.entry, errs[0] = world().explain(t, "", namedTool, madeUpName)
		out.below, errs[1] = world().explain(t, "", "n/a.go")
		out.tools, errs[2] = world().tools(t)
		if err := errors.Join(errs[:]...); err != nil {
			t.Fatal(err)
		}
		return out
	}
	none := read("")
	if none.entry.Asked != namedTool+" "+madeUpName || len(none.entry.Observations) != 1 || none.entry.Observations[0].Key != madeUpName {
		t.Errorf("with no list, the entry = %+v, want the key as read", none.entry)
	}
	if !strings.Contains(none.below.NoProject, "n/.gragas/pin.json") || !strings.Contains(answerSaid(t, none.tools), madeUpName+".json") {
		t.Errorf("with no list, said %q and %+v, want the pin and the file as read", none.below.NoProject, none.tools)
	}
	if other := read("/other"); !reflect.DeepEqual(other, none) {
		t.Errorf("with a list that names nothing here, %+v, want %+v", other, none)
	}
}
