package main

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestAQueryKeepsACopyFromTheRowsItsSettingsSay: over the store main wires, a
// query of a small rulebook keeps no copy, and the rulebook's row, the
// project's setting over the row, and the call's flag over both each move the
// line. It holds in a rulebook's folder and in a project that follows it, and
// each answer is the same. In CI no flag brings a copy.
// Risk: a setting that is read and moves nothing, or a query that never opens
// the copy.
func TestAQueryKeepsACopyFromTheRowsItsSettingsSay(t *testing.T) {
	t.Parallel()
	dir, cfg, _ := queryProjectOver(t)
	row := readIn(t, dir, "book/rulebook.json")
	const low, high = `"copy_threshold_rows":1`, `"copy_threshold_rows":100000`
	const flag = "--copy-threshold"
	copies := filepath.Join(cfg.CacheDir, config.CopyFolder)
	// held is the last query's tree, which holds the copy folder it opened:
	// Windows removes no folder that is held, so it lets go of it first.
	held := newTree(t)
	for _, folder := range []string{"book", "."} {
		// kept says whether one query leaves a copy in an empty cache.
		kept := func(name string, ci bool, row, own string, flags ...string) bool {
			t.Helper()
			if err := held.LetGo(copies); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(copies); err != nil {
				t.Fatal(err)
			}
			writeFiles(t, dir, map[string]string{"book/rulebook.json": row, path.Join(folder, project.SettingsPath): own})
			run := cfg
			run.CI = ci
			tree := newTree(t)
			held = tree
			read := hoststore.Once(copiedStore(tree, run, &hostfs.Lock{Dir: run.StateDir, Clock: clock.Clock{}},
				func(msg string) { t.Errorf("%s in %s: %s", name, folder, msg) }))
			code, said := ranReading(t.Context(), t, run, filepath.Join(dir, folder), runStores{plain: hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), read: read},
				append([]string{"query", "SELECT rule_id FROM rules ORDER BY rule_id"}, flags...)...)
			if err := read.Close(); err != nil {
				t.Error(err)
			}
			if code != 0 || !strings.Contains(said, "go.a.1") {
				t.Errorf("%s in %s: exit %d\n%s", name, folder, code, said)
			}
			found, err := filepath.Glob(filepath.Join(copies, "*", "*.duckdb"))
			if err != nil {
				t.Fatal(err)
			}
			return len(found) != 0
		}
		with := func(set string) string { return strings.Replace(row, "{", "{"+set+",", 1) }
		for _, c := range []struct {
			name, row, own string
			ci             bool
			flags          []string
			want           bool
		}{
			{"nothing set", row, "", false, nil, false},
			{"the row", with(low), "", false, nil, true},
			{"the project over the row", with(low), "{" + high + "}\n", false, nil, false},
			{"the project alone", row, "{" + low + "}\n", false, nil, true},
			{"the flag over both", with(high), "{" + high + "}\n", false, []string{flag, "1"}, true},
			{"the flag over both, the other way", with(low), "{" + low + "}\n", false, []string{flag, "100000"}, false},
			{"the flag in CI", row, "", true, []string{flag, "1"}, false},
		} {
			if got := kept(c.name, c.ci, c.row, c.own, c.flags...); got != c.want {
				t.Errorf("%s in %s: a copy kept is %t, want %t", c.name, folder, got, c.want)
			}
		}
	}
}
