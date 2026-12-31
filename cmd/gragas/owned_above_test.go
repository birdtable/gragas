package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/config"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// TestTheSettingsAndToolsFilesAreReadOnlyBelowFoldersThisAccountHolds:
// the settings file and the
// tools file name the programs gragas runs, and main reads both through
// host/trust's ReadOwned, which judges every folder on the way. For each
// file, the four rows each end the run refused, with the folder
// named and a fix that names it: the file in a folder others can write;
// this account's other file put at the name by a hard link there; a missing
// file in such a folder, which would otherwise be the defaults or no tools;
// and a link on the way, in a folder of this account's, to a folder others
// can write that holds the file. The control, each file in a folder only
// this account writes, loads with no problem. Risk: an account that writes
// a folder above either file swaps it, and gragas runs the programs the
// substitute names. Planted: host/trust's walk of the folders above taken
// out, so each row loads the substitute, or the defaults for a missing one.
func TestTheSettingsAndToolsFilesAreReadOnlyBelowFoldersThisAccountHolds(t *testing.T) {
	t.Parallel()
	folder := func(t *testing.T, base, name string, open bool) string {
		t.Helper()
		p := filepath.Join(base, name)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if open {
			trusttest.Loosen(t, p, trusttest.OthersWrite)
		}
		return p
	}
	put := func(t *testing.T, p string) {
		t.Helper()
		filestest.WriteFile(t, p, []byte(`{"version": 1}`))
	}
	// Each row makes its folders below base and answers the file's path and
	// the folder the refusal names, "" for the control.
	rows := []struct {
		name string
		make func(t *testing.T, base string) (file, named string)
	}{
		{"a file in a folder only this account writes loads", func(t *testing.T, base string) (string, string) {
			t.Helper()
			safe := folder(t, base, "safe", false)
			put(t, filepath.Join(safe, "file.yaml"))
			return filepath.Join(safe, "file.yaml"), ""
		}},
		{"a file in a folder others can write is refused", func(t *testing.T, base string) (string, string) {
			t.Helper()
			open := folder(t, base, "open", true)
			put(t, filepath.Join(open, "file.yaml"))
			return filepath.Join(open, "file.yaml"), open
		}},
		{"this account's other file put at the name by a hard link is refused", func(t *testing.T, base string) (string, string) {
			t.Helper()
			safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
			put(t, filepath.Join(safe, "other.yaml"))
			if err := os.Link(filepath.Join(safe, "other.yaml"), filepath.Join(open, "file.yaml")); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(open, "file.yaml"), open
		}},
		{"a missing file in a folder others can write is refused, not missing", func(t *testing.T, base string) (string, string) {
			t.Helper()
			open := folder(t, base, "open", true)
			return filepath.Join(open, "file.yaml"), open
		}},
		{"a link on the way to a folder others can write is refused", func(t *testing.T, base string) (string, string) {
			t.Helper()
			safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
			put(t, filepath.Join(open, "file.yaml"))
			testenv.Link(t, open, filepath.Join(safe, "way"))
			return filepath.Join(safe, "way", "file.yaml"), open
		}},
	}
	// The settings file is the one --config names; the tools file the one
	// the tools key of a settings file in a folder of this account's names.
	files := map[string]func(t *testing.T, base, file string) (flag string){
		"the settings file": func(_ *testing.T, _, file string) string { return file },
		"the tools file": func(t *testing.T, base, file string) string {
			t.Helper()
			settings := filepath.Join(folder(t, base, "settings", false), "settings.json")
			filestest.WriteFile(t, settings, fmt.Appendf(nil, `{"version": 1, "tools": %q}`, filepath.ToSlash(file)))
			return settings
		},
	}
	for what, flagFor := range files {
		for _, row := range rows {
			t.Run(what+": "+row.name, func(t *testing.T) {
				t.Parallel()
				// The base is named as the walk names it, with the links on
				// the way resolved and, on Windows, in its long form, not its
				// 8.3 short one, so the refusal names the folder as built.
				base, err := filepath.EvalSymlinks(testenv.TempDir(t))
				if err != nil {
					t.Fatal(err)
				}
				file, named := row.make(t, base)
				flag := flagFor(t, base, file)
				home := testenv.TempDir(t)
				_, problem := config.Load(func(k string) string {
					if k == config.HomeVar {
						return home
					}
					return ""
				}, flag, hosttrust.ReadOwned)
				if named == "" {
					if problem != nil {
						t.Errorf("%v; want it loaded", problem)
					}
					return
				}
				p, ok := errors.AsType[*config.Problem](problem)
				// A fix of one step ends What; a fix of more is Steps.
				var why, fix string
				if ok {
					var said bool
					why, fix, said = strings.Cut(p.What, "Fix it with")
					if !said {
						fix = strings.Join(p.Steps, "\n")
					}
				}
				switch {
				case !ok || p.Kind != config.Refused:
					t.Errorf("%v; want the run refused", problem)
				case !strings.Contains(why, what) || !strings.Contains(why, named) || !strings.Contains(fix, named):
					t.Errorf("%q, steps %q; want %s refused, its folder %s named in why and in the fix", p.What, p.Steps, what, named)
				}
			})
		}
	}
}
