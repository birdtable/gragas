package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// installedLint is a path of installed_at as a package manager lays a tool out.
const installedLint = "deps/lib/lint-{version}.info"

// installedTool is the manifest of tool, which serves versions and is installed at paths.
func installedTool(tool, versions string, paths ...string) plugin.Tool {
	return plugin.Tool{Name: tool, Tool: tool, ToolVersions: versions, InstalledAt: paths}
}

// versionsHeld is what versionChecks says of a project of files, by look, whose
// manifests are of tools: each has a rule in play in every folder of dirs.
func versionsHeld(t *testing.T, files, dirs []string, tools []plugin.Tool, change func(*versionLook)) (model.ProjectCheck, []string) {
	t.Helper()
	w := porttest.NewWorld(t)
	seeded := map[string]string{"readme": ""}
	for _, f := range files {
		seeded[f] = ""
	}
	root := w.Seed("proj", seeded)
	look := versionLook{opened: map[string]plugin.Tool{}, pinPath: "pin.json", show: func(s string) string { return s },
		rulesOf: func(string) (int, []model.RuleID) { return 1, nil }}
	var bs []audit.Binding
	for _, m := range tools {
		look.opened[m.Tool] = m
		bs = append(bs, audit.Binding{Rule: "a.b.1", Tool: m.Tool, Key: "k"})
	}
	for _, dir := range dirs {
		look.units, look.inUnit = append(look.units, unit{dir: dir}), append(look.inUnit, bs)
	}
	if change != nil {
		change(&look)
	}
	return versionChecks(w.Ports().Tree, root, look, model.ProjectCheck{})
}

// TestCheckHoldsAnInstalledToolToWhatItsPluginServes: a version the plugin
// serves is not mentioned; one it does not serve is a finding that names the
// folder, the version and the plugin's range, and ends no run; one that is not
// known is a row with the path, never a finding and never a pass in silence.
//
// Risk: rules judged for one version of a tool are read as held by another.
// Planted: the case of a version not served taken out loses each finding.
func TestCheckHoldsAnInstalledToolToWhatItsPluginServes(t *testing.T) {
	t.Parallel()
	const at = "deps/lib/lint-"
	for name, c := range map[string]struct {
		versions, found, row string
		files                []string
	}{
		"served":                  {versions: ">=1.0.0 <3.0.0", files: []string{at + "2.4.0.info"}},
		"served, in two steps":    {versions: ">=24.0.0", files: []string{at + "24.0.info"}},
		"past the range":          {versions: ">=1.0.0 <3.0.0", files: []string{at + "3.0.0.info"}, found: "lint 3.0.0"},
		"below it, in two steps":  {versions: ">=24.1.0", files: []string{at + "24.0.info"}, found: "lint 24.0"},
		"a pre-release":           {versions: ">=1.0.0", files: []string{at + "1.0rc1.info"}, row: "1.0rc1"},
		"a build for one system":  {versions: ">=1.16.0", files: []string{at + "1.16.0-arm64-darwin.info"}, row: "no part after a -"},
		"two, one of them served": {versions: ">=1.0.0 <3.0.0", files: []string{at + "2.4.0.info", at + "3.0.0.info"}, row: "2 files or folders fit"},
	} {
		got, outside := versionsHeld(t, c.files, []string{""}, []plugin.Tool{installedTool("lint", c.versions, installedLint)}, nil)
		if c.found == "" && len(got.Findings) > 0 || c.found != "" && len(got.Findings) != 1 {
			t.Errorf("%s: findings %+v, want one: %v", name, got.Findings, c.found != "")
			continue
		}
		if c.found != "" {
			f := got.Findings[0]
			if f.Kind != model.GateUntestedVersion || f.Fails() || f.Entity != "tool lint" || f.File != "pin.json" || f.Fix == "" ||
				!strings.Contains(f.Msg, c.found+", installed in the folder .,") || !strings.Contains(f.Msg, "its plugin serves, "+c.versions) {
				t.Errorf("%s: finding %+v", name, f)
			}
		}
		if !slices.Equal(outside, wantOutside(c.found)) {
			t.Errorf("%s: outside %v", name, outside)
		}
		if c.row == "" && len(got.NotChecked) > 0 || c.row != "" && len(got.NotChecked) != 1 {
			t.Errorf("%s: rows %+v, want one: %v", name, got.NotChecked, c.row != "")
			continue
		}
		if c.row != "" && (!strings.Contains(got.NotChecked[0].Msg, c.row) || !strings.Contains(got.NotChecked[0].Msg, installedLint)) {
			t.Errorf("%s: the row %q says neither %q nor the path", name, got.NotChecked[0].Msg, c.row)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the run ends %s", name, got.Word())
		}
	}
}

// wantOutside is lint where found names a version of it.
func wantOutside(found string) []string {
	if found == "" {
		return nil
	}
	return []string{"lint"}
}

// TestTheToolsNothingWasFoundOfAreOneRow: a tool whose paths are not there, and
// one whose first step alone is, are named in one row with no path. One found in
// some folders is named with the number of the others, and what was found and
// says no version keeps a row of its own.
//
// Risk: a project whose package manager writes no version in a name gets a line
// for each tool on every check. Planted: the case of nothing found taken out.
func TestTheToolsNothingWasFoundOfAreOneRow(t *testing.T) {
	t.Parallel()
	tools := []plugin.Tool{
		installedTool("away", ">=1.0.0", "node_modules/.pnpm/away@{version}"),
		installedTool("bare", ">=1.0.0", "deps/lib/bare-{version}.info"),
		installedTool("peer", ">=1.0.0", "store/peer@{version}"),
		installedTool("some", ">=1.0.0", "deps/lib/some-{version}.info"),
	}
	files := []string{"deps/lib/some-1.0.0.info", "store/peer@1.0.0_x@2.0.0/f", "pkg/deps/lib/other"}
	got, outside := versionsHeld(t, files, []string{"", "pkg"}, tools, nil)
	if len(got.Findings) > 0 || len(outside) > 0 || len(got.NotChecked) != 2 {
		t.Fatalf("findings %+v, outside %v, rows %+v: want two rows", got.Findings, outside, got.NotChecked)
	}
	if own := got.NotChecked[0].Msg; !strings.HasPrefix(own, "peer: ") || !strings.Contains(own, "what stands for {version} is no version") {
		t.Errorf("the row of what was found: %q", own)
	}
	if one := got.NotChecked[1].Msg; !strings.Contains(one, "not known for away, bare, some (in 1 of 2 folders): nothing was found") {
		t.Errorf("the row of what was not: %q", one)
	}
	if got.Word() != model.Done {
		t.Errorf("the run ends %s", got.Word())
	}
}

// TestARowShowsAPathWithAnAtWhole: the hiding of logins, which takes a word with
// an "@" and a ":" for a user at a host, leaves a path of installed_at as it is, in a row of check and where a plugin
// is shown before the yes.
//
// Risk: the row names no path a reader can look at. Planted: the row masked by
// hideLogins, as an error is, hides it.
func TestARowShowsAPathWithAnAtWhole(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"node_modules/.pnpm/eslint@", "node_modules/.pnpm/typescript@", "node_modules/.pnpm/@ast-grep+cli@"} {
		files := []string{at + "1.0.0/f", at + "2.0.0/f"}
		got, _ := versionsHeld(t, files, []string{""}, []plugin.Tool{installedTool("lint", ">=1.0.0", at+"{version}")}, nil)
		if len(got.NotChecked) != 1 {
			t.Fatalf("%s: rows %+v, want one", at, got.NotChecked)
		}
		msg := got.NotChecked[0].Msg
		if showRows(got.NotChecked, maskedShown(nil)); got.NotChecked[0].Msg != msg || !strings.Contains(msg, at+"{version}") {
			t.Errorf("%s: the row is shown as %q", at, got.NotChecked[0].Msg)
		}
		if said := saidBy("/", at+"{version}", loginsThen(func(s string) string { return s })); said != at+"{version}" {
			t.Errorf("%s: before the yes to a plugin the path is shown as %q", at, said)
		}
	}
}

// TestToolsWithNoInstalledPathAreOneRow: the tools whose plugin says nowhere
// that they are installed are named in one row, which fails no run. A tool whose
// version the run read already, and one with no rule in play, are not in it.
//
// Risk: a version nobody looked at reads as checked. Planted: the row left out.
func TestToolsWithNoInstalledPathAreOneRow(t *testing.T) {
	t.Parallel()
	tools := []plugin.Tool{installedTool("b", ">=1.0.0"), installedTool("a", ">=1.0.0"), installedTool("read", ">=1.0.0"), installedTool("gone", ">=1.0.0")}
	got, outside := versionsHeld(t, nil, []string{"", "pkg"}, tools, func(look *versionLook) {
		look.found, look.gone = []model.StateTool{{Name: "read", Version: "1.0.0"}}, map[string]bool{"gone": true}
		look.opened["unplayed"] = installedTool("unplayed", ">=1.0.0")
	})
	if len(got.Findings) > 0 || len(outside) > 0 || len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Msg, "not checked for a, b: ") {
		t.Fatalf("findings %+v, outside %v, rows %+v: want one row of a and b", got.Findings, outside, got.NotChecked)
	}
	if got.Word() != model.Done {
		t.Errorf("the run ends %s", got.Word())
	}
}

// TestEachFolderOfAMonorepoIsHeldToTheToolItUses: a unit with a tool of its own
// is held by that one, and one the units share is mentioned once.
//
// Risk: the root's version is taken for a package's own. Planted: the search
// begun at the root for each unit.
func TestEachFolderOfAMonorepoIsHeldToTheToolItUses(t *testing.T) {
	t.Parallel()
	lint := []plugin.Tool{installedTool("lint", ">=2.0.0", installedLint)}
	dirs := []string{"", "pkg/a", "pkg/b"}
	own, _ := versionsHeld(t, []string{"deps/lib/lint-2.0.0.info", "pkg/a/deps/lib/lint-1.0.0.info", "pkg/b/x"}, dirs, lint, func(look *versionLook) {
		look.show = strings.ToUpper
	})
	if len(own.Findings) != 1 || len(own.NotChecked) > 0 || !strings.Contains(own.Findings[0].Msg, "lint 1.0.0, installed in the folder PKG/A,") {
		t.Errorf("findings %+v, rows %+v: want pkg/a's alone, its folder as it may be shown", own.Findings, own.NotChecked)
	}
	shared, outside := versionsHeld(t, []string{"deps/lib/lint-1.0.0.info", "pkg/a/x", "pkg/b/x"}, dirs, lint, nil)
	if len(shared.Findings) != 1 || !slices.Equal(outside, []string{"lint"}) {
		t.Errorf("findings %+v, outside %v: want one", shared.Findings, outside)
	}
	none, _ := versionsHeld(t, []string{"pkg/a/x", "pkg/b/x"}, dirs, lint, nil)
	if len(none.NotChecked) != 1 {
		t.Errorf("rows %+v, want one", none.NotChecked)
	}
}

// TestAMustRuleOfAToolOutsideInOneFolderEndsNotReady: of two folders, one with a
// version the plugin does not serve, the row names that one alone, and the run
// ends not ready with the rule not judged. With two such folders each has its
// row, and the rule is counted once.
//
// Risk: a package's own tool is outside the range and the root's version hides
// it. Planted: the row left out; the folder left out of it.
func TestAMustRuleOfAToolOutsideInOneFolderEndsNotReady(t *testing.T) {
	t.Parallel()
	lint := []plugin.Tool{installedTool("lint", ">=2.0.0", installedLint)}
	must := func(look *versionLook) {
		look.rulesOf = func(string) (int, []model.RuleID) { return 3, []model.RuleID{"a.b.1", "a.b.2"} }
	}
	for name, c := range map[string]struct {
		files, rows []string
	}{
		"one of two": {[]string{"deps/lib/lint-2.0.0.info", "pkg/a/deps/lib/lint-1.0.0.info"}, []string{"lint 1.0.0, installed in the folder pkg/a,"}},
		"both": {[]string{"deps/lib/lint-1.1.0.info", "pkg/a/deps/lib/lint-1.0.0.info"},
			[]string{"lint 1.1.0, installed in the folder .,", "lint 1.0.0, installed in the folder pkg/a,"}},
	} {
		got, outside := versionsHeld(t, c.files, []string{"", "pkg/a"}, lint, must)
		if len(got.Findings) > 0 || len(got.NotChecked) != len(c.rows) || got.Word() != model.NotReady || !slices.Equal(outside, []string{"lint"}) {
			t.Errorf("%s: findings %+v, rows %+v, outside %v, ends %s", name, got.Findings, got.NotChecked, outside, got.Word())
			continue
		}
		for i, want := range c.rows {
			n := got.NotChecked[i]
			if n.Tool != "lint" || n.Bindings != 3 || n.Cause != model.CauseVersion || !strings.Contains(n.Msg, want) || !strings.HasSuffix(n.Msg, "; not judged: a.b.1, a.b.2") {
				t.Errorf("%s: row %+v, want %q", name, n, want)
			}
		}
		if !slices.Equal(got.Unread, []model.RuleID{"a.b.1", "a.b.2"}) {
			t.Errorf("%s: unread %v", name, got.Unread)
		}
	}
}

// TestNoRuleOfAToolOutsideItsPluginsVersionsCountsAsHeld: whatever the read of
// its config found, and whatever the rule's strength; a rule of another tool is
// held all the same.
//
// Risk: a should rule counts as held though its tool may judge it in another
// way. Planted: the case of outside taken out of notHeldIn.
func TestNoRuleOfAToolOutsideItsPluginsVersionsCountsAsHeld(t *testing.T) {
	t.Parallel()
	why := notHeldIn(holdsFrom{outside: []string{"lint"}, judged: []audit.Judged{{Rule: "a.1", Tool: "lint", Key: "k"}, {Rule: "a.1", Tool: "other", Key: "k"}}})
	if got := why("a.1", model.Binding{Tool: "lint", Key: "k"}); got != whyUncompared {
		t.Errorf("a rule of a tool outside: %q", got)
	}
	if got := why("a.1", model.Binding{Tool: "other", Key: "k"}); got != "" {
		t.Errorf("a rule of another tool: %q", got)
	}
}

// TestAVersionTheRunReadIsNotSaidToBeUnknown: a package manager that lays its
// packages flat has nothing where a plugin's installed_at looks. A tool whose
// version the run read in another way is left out of the row of what was not
// found, where that is all of its folders: the version read names no folder.
//
// Risk: check says a version is not known that it read itself. Planted: the
// read version not looked at; looked at for a tool found in some folders.
func TestAVersionTheRunReadIsNotSaidToBeUnknown(t *testing.T) {
	t.Parallel()
	const flat, laid = "node_modules/lint/package.json", "node_modules/.pnpm/lint@{version}"
	read := func(l *versionLook) { l.found = []model.StateTool{{Name: "lint", Version: "1.0.0"}} }
	for name, c := range map[string]struct {
		files, dirs []string
		read        func(*versionLook)
		row         string
	}{
		"flat, the version read": {files: []string{flat}, dirs: []string{""}, read: read},
		"flat, no version read":  {files: []string{flat}, dirs: []string{""}, row: "not known for lint: nothing was found"},
		"one folder of two": {files: []string{"pkg/node_modules/.pnpm/lint@1.0.0/f"}, dirs: []string{"", "pkg"}, read: read,
			row: "not known for lint (in 1 of 2 folders): nothing was found"},
	} {
		got, _ := versionsHeld(t, c.files, c.dirs, []plugin.Tool{installedTool("lint", ">=1.0.0", laid)}, c.read)
		var rows []string
		for _, n := range got.NotChecked {
			rows = append(rows, n.Msg)
		}
		if c.row == "" && len(rows) > 0 || c.row != "" && (len(rows) != 1 || !strings.Contains(rows[0], c.row)) {
			t.Errorf("%s: rows %q, want %q", name, rows, c.row)
		}
	}
}
