package root

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALineToTypeUnderAnAnchoredListLineIsNotGiven: a release's line to approve
// a plugin, and a line with a name of two words inside its quotes, give help in
// their place where the list holds the name with ^ and $.
//
// Risk: the reason hides a name and the line under it says it. Planted: ^ and $
// of a list line read as the text's two ends.
func TestALineToTypeUnderAnAnchoredListLineIsNotGiven(t *testing.T) {
	t.Parallel()
	unapproved := &coreapi.UnapprovedPlugin{Ref: model.PluginRef{Name: "zorbquux", Version: "1.0.0"}, Err: errors.New("no approval")}
	for what, tc := range map[string]struct {
		list, name string
		end        func(*session)
	}{
		"a release's approve line": {"^zorbquux$\n", "zorbquux", func(s *session) { s.releaseFailed(unapproved) }},
		"two words in quotes": {"^zorb quux$\n", "zorb quux", func(s *session) {
			s.reported(s.apart(ending{word: model.Refused, what: "no", next: `gragas release --releases "/out/zorb quux"`}))
		}},
	} {
		j := newJournal(t, nil, "check")
		names := filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(names, tc.list)
		j.p.Config.NamesFile = names
		tc.end(&session{p: j.p})
		if got := j.sc.output() + j.told(); !strings.Contains(got, "gragas --help") || strings.Contains(got, tc.name) {
			t.Errorf("%s:\n%s", what, got)
		}
	}
}

// init that meets a plugin not approved, under a list that holds its name,
// says it masked in every stream.
func TestInitThatMeetsAPluginNotApprovedSaysNoListedName(t *testing.T) {
	t.Parallel()
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	seedPlugin(j, harnessManifest([]byte("changed")), []byte("changed"))
	names := filepath.Join(testenv.TempDir(t), "names")
	j.sc.out.SeedOutside(names, "^helper$\n")
	j.p.Config.NamesFile = names
	stdout, stderr, shown := len(j.sc.output()), len(j.sc.diag.Said), len(sayOf(j))
	code := j.run()
	all := fmt.Sprintf("closing %q\nstdout:\n%s\nstderr:\n%s\nshown:\n%s", j.sc.closing(),
		j.sc.output()[stdout:], strings.Join(j.sc.diag.Said[stderr:], "\n"), sayOf(j)[shown:])
	if code != codeOf(model.NotReady) || !strings.Contains(all, "<name>") || strings.Contains(all, "helper") {
		t.Errorf("exit %d:\n%s", code, all)
	}
}

// TestAnUpgradeThatMeetsAPluginNotApprovedSaysNoListedName: the reason an
// upgrade stops on is said with the plugin's name hidden, and so is its line.
//
// Risk: the plugin's own words name what an anchored line of the list holds.
// Planted: ^ and $ of a list line read as the text's two ends.
func TestAnUpgradeThatMeetsAPluginNotApprovedSaysNoListedName(t *testing.T) {
	t.Parallel()
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	nextReleaseWith(t, j, []byte("changed"))
	stdout, stderr, shown := len(j.sc.output()), len(j.sc.diag.Said), len(sayOf(j))
	names := filepath.Join(testenv.TempDir(t), "names")
	j.sc.out.SeedOutside(names, "^helper$\n")
	j.p.Config.NamesFile = names
	j.p.Args = []string{"upgrade", "--apply"}
	code := j.run()
	all := fmt.Sprintf("closing %q\nstdout:\n%s\nstderr:\n%s\nshown:\n%s", j.sc.closing(),
		j.sc.output()[stdout:], strings.Join(j.sc.diag.Said[stderr:], "\n"), sayOf(j)[shown:])
	if code != codeOf(model.NotReady) || !strings.Contains(all, "<name>") || strings.Contains(all, "helper") {
		t.Errorf("exit %d:\n%s", code, all)
	}
}

// TestAListWithARefusedLineStopsACommandBeforeItSaysAName: the command ends not
// ready on the line's number, on both streams, and writes nothing.
//
// Risk: a list that is partly read lets through the name its other line holds.
// Planted: the refused line skipped.
func TestAListWithARefusedLineStopsACommandBeforeItSaysAName(t *testing.T) {
	t.Parallel()
	for list, says := range map[string]string{
		"demo\nzorbquux(?!x)\n": "line 2 of the names file is not a pattern that compiles",
		"demo\n\\p{L}quux\n":    "line 2 of the names file cannot be read",
		"demo\n(?i)zorbquux\n":  "line 2 of the names file sets a flag",
	} {
		j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
		if code := j.run(); code != exit.Done {
			t.Fatalf("init ends %d\n%s", code, j.told())
		}
		nextRelease(t, j)
		stdout, stderr, shown := len(j.sc.output()), len(j.sc.diag.Said), len(sayOf(j))
		before := treeOf(t, j)
		names := filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(names, list)
		j.p.Config.NamesFile = names
		j.p.Args = []string{"upgrade", "--apply"}
		code := j.run()
		all := fmt.Sprintf("closing %q\nstdout:\n%s\nstderr:\n%s\nshown:\n%s", j.sc.closing(),
			j.sc.output()[stdout:], strings.Join(j.sc.diag.Said[stderr:], "\n"), sayOf(j)[shown:])
		after := treeOf(t, j)
		if code != exit.NotReady || !strings.Contains(all, says) || strings.Contains(all, "demo") || strings.Contains(all, "quux") || !maps.Equal(before, after) {
			t.Errorf("%q: exit %d, files as they were: %t:\n%s", list, code, maps.Equal(before, after), all)
		}
	}
}

// treeOf is what every file of j's project holds.
func treeOf(t *testing.T, j *journalProcess) map[string]string {
	t.Helper()
	files, err := j.p.World.Tree.List(j.root, "", model.Every)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		if !f.Dir {
			out[f.Path] = j.file(f.Path)
		}
	}
	return out
}

// init over a tool's plugin nobody approved, and the project's own settings for
// that tool, says a listed name masked. The line it ends on approves the plugins
// of the release, by its source and its hash, so it holds no name and is whole.
func TestInitOverAToolsPluginNotApprovedSaysNoListedName(t *testing.T) {
	t.Parallel()
	const tool, at = "zorbquux", "plugins/zorbquux/1.0.0/"
	mod := "\x00asm\x01\x00\x00\x00" + tool
	for want, args := range map[int][]string{exit.Declined: nil, exit.NotReady: {"--apply"}} {
		j, hash := releasedInit(t, map[string]string{
			"presets/" + tool + "/standin.conf": "lines\n",
			at + "plugin.wasm":                  mod,
			at + "plugin.json": `{"contract":4,"needs":[],"kind":"tool","name":"` + tool + `","version":"1.0.0","tool":"` + tool + `","tool_versions":">=1.0.0 <2.0.0",` +
				`"targets":["source"],"provides":["entries","build"],"build":{"names":["standin.conf"],"inputs":["standin.conf"],"mark":false,"own":"project.json"},"delivery":"place","extends":false,"warning":false,"place":["standin.conf"],` +
				`"setting":{"file":"standin.conf","argv":["--config","{file}"]},"programs":[{"id":"` + tool + `","path":"bin/standin","version_argv":["--version"],"versions":">=1.0.0 <2.0.0"}],` +
				`"wasm":"` + digest.Prefixed([]byte(mod)) + `"}` + "\n",
		}, append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"}, args...)...)
		j.sc.out.Seed(".", map[string]string{".gragas/presets/" + tool + "/project.json": "{}\n"})
		p := porttest.NewStandinPlugin()
		p.Facts.Name, p.Facts.Tool, p.OpenErr = tool, tool, port.ErrNotApproved
		j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
		names := filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(names, "^"+tool+"$\n")
		j.p.Config.NamesFile = names
		code := j.run()
		all := fmt.Sprintf("closing %q\n%s", j.sc.closing(), j.told()+sayOf(j))
		line := "gragas plugin approve --from " + lineFrom + " --version 1.0.0 --content-hash " + hash
		if code != want || !strings.Contains(all, line) || !strings.Contains(all, "<name>") || strings.Contains(all, tool) {
			t.Errorf("%v: exit %d, want %d:\n%s", args, code, want, all)
		}
	}
}
