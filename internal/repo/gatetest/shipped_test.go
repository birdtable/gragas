package gatetest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/core/link"
)

// shippedFixture writes files below a new folder and answers the Book over it: a lint-g plugin in
// the lock that writes presets/lint-g/lint.yml, and the files named.
func shippedFixture(t *testing.T, files map[string]string) Book {
	t.Helper()
	dir := testenv.TempDir(t)
	all := map[string]string{
		"plugins/lock.yaml":                "version: 1\nplugins:\n  -\n    name: lint-g\n    version: 1.0.0\n    source: local\n",
		"plugins/lint-g/1.0.0/plugin.yaml": "name: lint-g\nversion: 1.0.0\ntool: lint-g\npreset:\n  path: lint.yml\n  mark: true\n",
	}
	maps.Copy(all, files)
	for rel, text := range all {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Book{Dir: dir, Rulebook: os.DirFS(filepath.Join(dir, "rulebook")), Root: dir}
}

func generatedBlock(id string) string {
	return "# generated:linters:begin\n  - lint # " + id + "\n# generated:linters:end\n"
}

// errRecorder is a testing.TB that keeps what Shipped reports with Errorf, so a test can hold
// the report and not fail on it.
type errRecorder struct {
	testing.TB
	errs []string
}

func (r *errRecorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, strings.TrimSpace(fmt.Sprintf(format, args...)))
}

// TestShippedReadsTheMarkedFilesOfTheComparedToolsAlone: of three
// files that each name a rule on a generated line, Shipped reads the marked one of a tool
// preset --check compares, and leaves out the marked one of a tool the identity lists in
// hand_written_presets and the one whose mark a project removed. Planted failures: a Shipped
// that reads every marked file ships hand.listed.2, and one that finds the mark anywhere ships
// took.over.3.
func TestShippedReadsTheMarkedFilesOfTheComparedToolsAlone(t *testing.T) {
	t.Parallel()
	mark := "# " + link.Mark() + "\n"
	b := shippedFixture(t, map[string]string{
		"rulebook/rulebook.yaml":    "name: book\nhand_written_presets: [lint-h]\n",
		"presets/lint-g/lint.yml":   mark + generatedBlock("gen.served.1"),
		"presets/lint-h/lint.yml":   mark + generatedBlock("hand.listed.2"),
		"presets/lint-o/lint.yml":   "# owned now\n" + mark + generatedBlock("took.over.3"),
		"presets/lint-g/notes.text": "no mark\n" + generatedBlock("not.generated.4"),
	})
	if got := slices.Sorted(maps.Keys(b.Shipped(t))); !slices.Equal(got, []string{"gen.served.1"}) {
		t.Errorf("Shipped = %q, want [gen.served.1]", got)
	}
}

// TestShippedRefusesAMarkedFileNoPluginWrites: a marked file with a generated block naming a rule,
// in a folder no plugin serves (presets/prettier) and in a folder a plugin serves but not by that
// name (presets/lint-g/extra.yml), is a failure of Shipped naming the file, and ships none of its
// rules; the plugin's own file still ships. Planted failure: a Shipped that reads every marked
// file of a tool not hand-written ships both rules and reports nothing.
// Risk: a marked file that preset --check never compares counts as held in the register test.
func TestShippedRefusesAMarkedFileNoPluginWrites(t *testing.T) {
	t.Parallel()
	mark := "# " + link.Mark() + "\n"
	b := shippedFixture(t, map[string]string{
		"presets/lint-g/lint.yml":   mark + generatedBlock("gen.served.1"),
		"presets/lint-g/extra.yml":  mark + generatedBlock("extra.unserved.2"),
		"presets/prettier/base.yml": mark + generatedBlock("prettier.unserved.3"),
	})
	rec := &errRecorder{TB: t}
	got := slices.Sorted(maps.Keys(b.Shipped(rec)))
	if !slices.Equal(got, []string{"gen.served.1"}) {
		t.Errorf("Shipped = %q, want [gen.served.1]", got)
	}
	if len(rec.errs) != 2 || !strings.Contains(rec.errs[0], "presets/lint-g/extra.yml") || !strings.Contains(rec.errs[1], "presets/prettier/base.yml") {
		t.Errorf("Shipped reported %q, want one failure for presets/lint-g/extra.yml and one for presets/prettier/base.yml", rec.errs)
	}
}

// TestTheComparedPresetsComeFromEitherLockAndNeverFromNone: lock.json is read where it is, with each
// plugin's plugin.json, lock.yaml where it is not, and a folder with neither is an error. Planted
// failure: a comparedIn that answers an empty map for a missing lock passes the third case.
// Risk: the lock changes its name and the register test compares nothing.
func TestTheComparedPresetsComeFromEitherLockAndNeverFromNone(t *testing.T) {
	t.Parallel()
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	both := fstest.MapFS{
		"lock.json":             file(`{"plugins":[{"name":"new","version":"1.0.0"}]}`),
		"new/1.0.0/plugin.json": file(`{"tool":"new","preset":{"path":"a.yml"}}`),
		"lock.yaml":             file("plugins:\n  - {name: old, version: 1.0.0}\n"),
		"old/1.0.0/plugin.yaml": file("tool: old\npreset: {path: b.yml}\n"),
	}
	old := fstest.MapFS{"lock.yaml": both["lock.yaml"], "old/1.0.0/plugin.yaml": both["old/1.0.0/plugin.yaml"]}
	for _, c := range []struct {
		plugins fstest.MapFS
		want    []string
	}{{both, []string{"new/a.yml"}}, {old, []string{"old/b.yml"}}} {
		got, err := comparedIn(c.plugins)
		if keys := slices.Sorted(maps.Keys(got)); err != nil || !slices.Equal(keys, c.want) {
			t.Errorf("comparedIn = %q, %v; want %q", keys, err, c.want)
		}
	}
	if got, err := comparedIn(fstest.MapFS{}); err == nil || !strings.Contains(err.Error(), "neither lock.json nor lock.yaml") {
		t.Errorf("comparedIn with no lock = %v, %v; want the refusal", got, err)
	}
}
