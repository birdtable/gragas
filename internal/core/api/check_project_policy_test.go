package coreapi_test

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// policyRules binds two rules of a Conftest policy.
const policyRules = `  - id: go.errors.1
    statement: Deny root.
    strength: must
    status: active
    origin: authored
    sources:
      - {ref: effective-go, backs: rule}
    bindings:
      - {tool: conftest, target: config, key: main.deny_root, severity: error, rung: 0, run_point: push}
  - id: go.errors.2
    statement: Deny latest.
    strength: must
    status: active
    origin: authored
    sources:
      - {ref: effective-go, backs: rule}
    bindings:
      - {tool: conftest, target: config, key: main.deny_latest, severity: error, rung: 0, run_point: push}
`

const policyGlobOf = "policy/**/*.rego"

// conftestCheck is conftestCheckOf with the glob conftest's plugin reads.
func conftestCheck(t *testing.T, files map[string]string, links ...[2]string) (model.ProjectCheck, *porttest.World, *scriptedSandbox) {
	t.Helper()
	return conftestCheckOf(t, policyGlobOf, files, links...)
}

// conftestCheckOf is the check of a project of files, with the readers gragas
// ships and a stand-in plugin of conftest, whose read of the policy folder
// finds the rule main.deny_root.
func conftestCheckOf(t *testing.T, glob string, files map[string]string, links ...[2]string) (model.ProjectCheck, *porttest.World, *scriptedSandbox) {
	t.Helper()
	const tool = "conftest"
	w, l := projectOf(t, goRules(policyRules), files, "go")
	l.Root = w.Seed("/proj", files)
	tracked := slices.Collect(maps.Keys(files))
	indexed := map[string]string{}
	for _, ln := range links {
		w.Link(l.Root, ln[0], ln[1])
		tracked = append(tracked, ln[0])
		indexed[ln[0]] = ln[1]
	}
	w.Track(l.Root, tracked...)
	w.SeedRepo(l.Root, porttest.Repo{Index: files, IndexLinks: indexed})
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = tool
	readsTheProject(p, "conftest.toml")
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=0.1.0", VersionArgv: []string{"--version"}}}}
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "0.71.1"})
	w.Seed(scratchDir, nil)
	w.SeedRead(glob, nil)
	rounds := 0
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		rounds++
		if rounds == 1 {
			return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: glob}}}}, nil
		}
		return plugin.PlanResponse{Final: true}, nil
	}
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		if in.Target != plugin.TargetConfig {
			t.Errorf("the read's target = %q, want config, the one the plugin serves", in.Target)
		}
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "main.deny_root", On: true}}}, nil
	}
	w.PluginsOf().Install(string(l.Root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
	ports := w.Ports()
	a := asked()
	a.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	sb := &scriptedSandbox{level: model.Sandboxed}
	a.Plugins = coreapi.AuditPlugins{OpenHistory: func() (port.History, error) { return w.Ports().History, nil },
		Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: sb, Tree: ports.Tree, Writer: ports.Writer,
		FileJournal: ports.FileJournal, Clock: &tickingClock{}, Root: l.Root, Command: "check", Engine: "v0.0.0-test"}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got, w.World, sb
}

// conftestSays is the findings and the not checked rows of conftest.
func conftestSays(got model.ProjectCheck) []string {
	var out []string
	for _, f := range got.Findings {
		out = append(out, f.Msg)
	}
	for _, n := range got.NotChecked {
		if n.Tool == "conftest" {
			out = append(out, "not checked: "+n.Msg)
		}
	}
	return out
}

// TestCheckListsAPolicyRuleTheProjectDoesNotHold: with no conftest.toml and
// with one, the policy files are mirrored and read at the sandboxed level, the
// rule they hold is silent and the one they lack is listed.
// Planted: no project read without a config (the scratch and level lines red).
func TestCheckListsAPolicyRuleTheProjectDoesNotHold(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"no config": {"policy/a.rego": "package main\n"},
		"a config":  {"policy/a.rego": "package main\n", "conftest.toml": ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, w, sb := conftestCheck(t, files)
			says := conftestSays(got)
			if len(says) != 1 || !strings.Contains(says[0], "no rule main.deny_latest is in the policy folders") {
				t.Errorf("check says %q, want the one rule the policy lacks", says)
			}
			if _, err := w.Ports().Tree.Read(model.Root(scratchDir), "policy/a.rego"); err != nil {
				t.Errorf("the policy file was not mirrored: %v", err)
			}
			if len(sb.prepared) != 1 || sb.prepared[0].Level != model.Sandboxed {
				t.Errorf("prepared %+v, want one folder at the sandboxed level", sb.prepared)
			}
		})
	}
}

// TestAConfigConftestMayReadInItsPlaceIsNotChecked: conftest.json beside the
// TOML, or alone, is what the tool may read, so nothing is said to be held.
// Planted: no beside list (red on a finding, and on silence).
func TestAConfigConftestMayReadInItsPlaceIsNotChecked(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"beside the TOML": {"policy/a.rego": "package main\n", "conftest.toml": "", "conftest.json": "{}"},
		"alone":           {"policy/a.rego": "package main\n", "conftest.json": "{}"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			isNotChecked(t, files)
		})
	}
}

func isNotChecked(t *testing.T, files map[string]string) {
	t.Helper()
	got, _, sb := conftestCheck(t, files)
	says := conftestSays(got)
	if len(says) != 1 || !strings.HasPrefix(says[0], "not checked: ") || !strings.Contains(says[0], "conftest.json") {
		t.Errorf("check says %q, want not checked, naming conftest.json", says)
	}
	if len(sb.prepared) != 0 {
		t.Errorf("a folder was prepared for a read that is not made: %+v", sb.prepared)
	}
}

// TestAPolicyBehindALinkIsNotChecked: the tool follows a link the mirror does
// not, so a rule or an exception behind it would be missed.
// Planted: a link passed over (red: a finding, no not-checked row).
func TestAPolicyBehindALinkIsNotChecked(t *testing.T) {
	t.Parallel()
	for name, link := range map[string][2]string{
		"the folder": {"policy", "elsewhere"},
		"a file":     {"policy/b.rego", "../elsewhere/b.rego"},
		"a folder":   {"policy/lib", "../elsewhere"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"elsewhere/b.rego": "package main\n"}
			if link[0] != "policy" {
				files["policy/a.rego"] = "package main\n"
			}
			got, _, _ := conftestCheck(t, files, link)
			says := conftestSays(got)
			if !slices.ContainsFunc(says, func(s string) bool { return strings.HasPrefix(s, "not checked: ") && strings.Contains(s, link[0]) }) || len(says) != 1 {
				t.Errorf("check says %q, want only not checked, naming %s", says, link[0])
			}
		})
	}
}

// TestAGlobFromTheRootRefusesEveryLink: a glob whose first name has a wildcard
// may go through any link, so a link refuses the read.
// Planted: the start "." taken for a folder's name (red on both).
func TestAGlobFromTheRootRefusesEveryLink(t *testing.T) {
	t.Parallel()
	for glob, link := range map[string]string{"**/*.rego": "lib", "pol*/**/*.rego": "policy2"} {
		t.Run(link, func(t *testing.T) {
			t.Parallel()
			got, _, _ := conftestCheckOf(t, glob, map[string]string{"policy/a.rego": "package main\n"}, [2]string{link, "elsewhere"})
			says := conftestSays(got)
			if len(says) != 1 || !strings.HasPrefix(says[0], "not checked: ") || !strings.Contains(says[0], link+" is a link") {
				t.Errorf("check says %q, want only not checked, naming the link %s", says, link)
			}
		})
	}
}

// TestANameInAnotherCaseIsNotChecked: a disk that folds case gives the tool a
// config or a policy folder written in another case.
// Planted: names compared exactly (red: a finding or silence).
func TestANameInAnotherCaseIsNotChecked(t *testing.T) {
	t.Parallel()
	for name, other := range map[string]string{
		"the config":     "Conftest.toml",
		"a file beside":  "Conftest.json",
		"the folder":     "Policy/b.rego",
		"a folder alone": "POLICY/a.rego",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{other: "package main\n"}
			if name != "a folder alone" {
				files["policy/a.rego"] = "package main\n"
			}
			got, _, _ := conftestCheck(t, files)
			says := conftestSays(got)
			if len(says) != 1 || !strings.HasPrefix(says[0], "not checked: ") || !strings.Contains(says[0], "by case alone") {
				t.Errorf("check says %q, want only not checked, for the case of %s", says, other)
			}
		})
	}
}

// TestARootThatCannotBeListedIsNotChecked: without the root's names, which
// config the tool reads is not known.
// Planted: no refusal on an unlisted root (red: a finding).
func TestARootThatCannotBeListedIsNotChecked(t *testing.T) {
	t.Parallel()
	src := audit.Source{Tool: "conftest", Files: []string{"conftest.toml"}, Beside: []string{"conftest.json"}, Kind: audit.KindEntries}
	got := audit.Check(t.Context(), audit.Input{
		Sources: []audit.Source{src}, Repo: unlistedRoot{fstest.MapFS{"conftest.toml": {}}},
		Bindings: []audit.Binding{{Rule: "go.errors.1", Tool: "conftest", Key: "main.deny_root"}},
	})
	if len(got.Findings) != 0 || len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Why, "the root cannot be listed") {
		t.Errorf("%+v, want only not checked, for the unlisted root", got)
	}
}

// unlistedRoot is a file system whose root opens files and lists nothing.
type unlistedRoot struct{ fstest.MapFS }

func (unlistedRoot) ReadDir(string) ([]fs.DirEntry, error) { return nil, fs.ErrPermission }
