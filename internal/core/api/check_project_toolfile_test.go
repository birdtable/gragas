package coreapi_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// toolFile is the fixture's tool baseline file, a file -> rule -> {count}
// file that counts 6.
const (
	toolFile     = ".golangci-baseline.json"
	toolFileText = `{"a.go":{"errcheck":{"count":2},"govet":{"count":1}},"b.go":{"errcheck":{"count":3}}}` + "\n"
)

// byRuleCount is how the fixture's plugin says to count toolFile.
func byRuleCount() *plugin.ToolBaseline {
	return &plugin.ToolBaseline{Format: plugin.BaselineFormatJSON, Each: []string{"*", "*"}, Count: []string{"count"}}
}

// toolFileWorld is a project whose baseline b-1, for golangci-lint at count,
// points at toolFile, which holds text ("" leaves it out); with served, a
// plugin serves golangci-lint, its manifest's baseline how. plant changes the
// world before the check.
type toolFileWorld struct {
	count  int
	text   string
	served bool
	how    *plugin.ToolBaseline
	plant  func(w projWorld, l project.Loaded)
}

// check is the check of the world c says, with the world and the project.
func (c toolFileWorld) check(t *testing.T) (model.ProjectCheck, projWorld, project.Loaded) {
	t.Helper()
	files := map[string]string{baselinesFile: baselinesOf(baselineRow("b-1", c.count, "2027-06-01") + "    tool_file: " + toolFile + "\n"), "Taskfile.yml": taskfileWith}
	if c.text != "" {
		files[toolFile] = c.text
	}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	if c.served {
		p := servedBy(w.World, l.Root, "golangci-plugin", "1.0.0", "golangci-lint")
		p.Facts.Baseline = c.how
		if c.how != nil {
			p.Facts.Needs = []string{plugin.FeatureToolBaseline}
		}
	}
	if c.plant != nil {
		c.plant(w, l)
	}
	names := coreapi.ProjectNames{Baselines: baselinesFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the baselines file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	a.Today = func() string { return "2026-11-22" }
	ports := w.Ports()
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got, w, l
}

// toolFileFindings are the growth findings of got in toolFile, each its
// entity and message.
func toolFileFindings(got model.ProjectCheck) []string {
	var out []string
	for _, f := range got.Findings {
		if f.File == toolFile {
			out = append(out, string(f.Kind)+" "+f.Entity+": "+f.Msg)
		}
	}
	return out
}

// toolFileRows are the rows of got that say toolFile was not counted.
func toolFileRows(got model.ProjectCheck) []model.NotChecked {
	var out []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "the count in "+toolFile) {
			out = append(out, n)
		}
	}
	return out
}

// TestAToolsBaselineFileIsCountedAndNeverWritten: a baseline that points at
// the tool's own baseline file is counted from that file, as the tool's
// plugin's manifest says: a count above the record's is a growth finding in
// the file, naming both counts; the same count or a smaller one is none. The
// file's bytes are the same after each check, and the check writes nothing,
// though the plugins it reads through are handed a writer.
// Risk: the tool's file grows past its record and the check passes it in
// silence, or the engine writes the tool's own file (spec S60).
func TestAToolsBaselineFileIsCountedAndNeverWritten(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		count int
		want  []string
	}{
		"a file above its record": {5, []string{"baseline-grown baseline b-1: baseline b-1 for go.errors.1 (golangci-lint): its tool file " + toolFile + " counts 6, above the record's count of 5; a count may only shrink"}},
		"a file at its record":    {6, nil},
		"a file below its record": {7, nil},
	} {
		got, w, l := toolFileWorld{count: row.count, text: toolFileText, served: true, how: byRuleCount()}.check(t)
		if found := toolFileFindings(got); !slices.Equal(found, row.want) {
			t.Errorf("%s: findings in the tool file %q, want %q", name, found, row.want)
		}
		if rows := toolFileRows(got); len(rows) != 0 {
			t.Errorf("%s: the tool file was counted, and has rows %+v", name, rows)
		}
		after, err := w.Ports().Tree.Read(l.Root, toolFile)
		if err != nil || !bytes.Equal(after, []byte(toolFileText)) {
			t.Errorf("%s: the tool file after the check is %q, %v; want its bytes as they were", name, after, err)
		}
		if len(w.Writes) != 0 {
			t.Errorf("%s: the check wrote %d files", name, len(w.Writes))
		}
	}
}

// TestAToolsBaselineFileThatCannotBeCountedIsARow: with no plugin for the
// tool, a plugin whose manifest holds no baseline, a file that is missing,
// has a second name, is past MaxToolFile, or that the counter refuses, the
// file is not counted: one row names the file, the baseline and why, and no
// tool, so the check still ends done and no growth finding is made of it.
// Risk: a file that could not be counted passes as counted, or its count is
// taken from bytes another name or a bound would have kept out.
func TestAToolsBaselineFileThatCannotBeCountedIsARow(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		w    toolFileWorld
		says string
	}{
		"no plugin":                  {toolFileWorld{count: 1, text: toolFileText}, "so its baseline file cannot be counted"},
		"a plugin with no baseline":  {toolFileWorld{count: 1, text: toolFileText, served: true}, "says not how to count its baseline file"},
		"a missing file":             {toolFileWorld{count: 1, served: true, how: byRuleCount()}, "it cannot be read"},
		"a key written twice":        {toolFileWorld{count: 1, text: `{"a.go":{"r":{"count":1}},"a.go":{"r":{"count":9}}}`, served: true, how: byRuleCount()}, "cannot be counted"},
		"a shape the plugin misses":  {toolFileWorld{count: 1, text: `[1, 2, 3]`, served: true, how: byRuleCount()}, "each step 1 (*)"},
		"a file with a second name":  {toolFileWorld{count: 1, text: toolFileText, served: true, how: byRuleCount(), plant: func(w projWorld, l project.Loaded) { w.Name(l.Root, toolFile, "elsewhere.json") }}, "names"},
		"a file past the bound read": {toolFileWorld{count: 1, text: "[" + strings.Repeat(" ", project.MaxToolFile) + "]", served: true, how: byRuleCount()}, "it cannot be read"},
	} {
		got, _, _ := row.w.check(t)
		rows := toolFileRows(got)
		if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, "baseline b-1") || !strings.Contains(rows[0].Msg, row.says) {
			t.Errorf("%s: tool file rows %+v, want one naming baseline b-1 and saying %q", name, rows, row.says)
		}
		if found := toolFileFindings(got); len(found) != 0 {
			t.Errorf("%s: findings in a tool file that was not counted: %q", name, found)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", name, got.Word())
		}
	}
}
