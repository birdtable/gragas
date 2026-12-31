package config_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
)

// TestARefusedVariableIsNamedInTheNextStep: every variable config's list says
// it refuses ends on a next step that names it, and the same value from the
// settings file leaves the step to the file. A variable added to the list with
// no bad value here is a failure. Planted: the step left to the file.
func TestARefusedVariableIsNamedInTheNextStep(t *testing.T) {
	dir := testenv.TempDir(t)
	t.Parallel()
	home := filepath.Join(dir, "h")
	missing := func(p string, _ []string) ([]byte, error) {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	bad := map[string]string{
		config.ConfigVar:    "rel",
		config.NamesFileVar: "rel",
		config.BaseRefVar:   "-x",
		config.GitVar:       "rel",
		config.ShellVar:     "tcsh",
		config.MountsVar:    "rel",
		config.HomeVar:      "rel",
	}
	for _, v := range config.Vars() {
		// the other system's home is not read here
		if v.Refused == "never" || strings.HasPrefix(v.Refused, "never;") || (strings.HasPrefix(v.Refused, "unset, or") && v.Name != config.HomeVar) {
			continue
		}
		value, ok := bad[v.Name]
		if !ok {
			t.Errorf("%s is refused by its row and has no bad value here", v.Name)
			continue
		}
		vars := map[string]string{config.HomeVar: home}
		vars[v.Name] = value
		_, err := config.Load(env(vars), "", missing)
		p, ok := errors.AsType[*config.Problem](err)
		if !ok || !strings.Contains(p.Next, v.Name) {
			t.Errorf("%s set to %q: %#v, want a next step that names it", v.Name, value, err)
		}
	}

	file := filepath.Join(folders(t, map[string]string{config.HomeVar: home}).Config, "settings.json")
	for _, row := range []string{`"names-file": "rel"`, `"base-ref": "-x"`, `"shell": "tcsh"`, `"mounts": ["rel"]`} {
		_, err := config.Load(env(map[string]string{config.HomeVar: home}), "", func(p string, m []string) ([]byte, error) {
			if p == file {
				return []byte(doc(row)), nil
			}
			return missing(p, m)
		})
		p, ok := errors.AsType[*config.Problem](err)
		if !ok || p.Kind != config.Refused || p.Next != "" || !strings.Contains(p.What, file) {
			t.Errorf("%q in the settings file: %#v, want it refused at the file, with the step left to the file", row, err)
		}
	}
}

// TestARefusedMountEntryIsNamedByItsPlace: no part of an entry of
// GRAGAS_MOUNTS that mountsOf refuses is said, and the next step says what to
// do with it. Planted: the entry quoted.
func TestARefusedMountEntryIsNamedByItsPlace(t *testing.T) {
	dir := testenv.TempDir(t)
	t.Parallel()
	// the home, and so both files, lie under a folder of the entry's name
	home := filepath.Join(dir, "secretfolder", "h")
	first := filepath.Join(dir, "a")
	sep := string(filepath.ListSeparator)
	for name, entry := range map[string]string{
		"relative": filepath.Join("secretfolder", "x"),
		"unclean":  first + "/secretfolder/../x",
		"control":  filepath.Join(dir, "secretfolder") + "\x01",
	} {
		_, err := config.Load(env(map[string]string{config.HomeVar: home, config.MountsVar: first + sep + entry}), "",
			func(p string, _ []string) ([]byte, error) {
				return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
			})
		p, ok := errors.AsType[*config.Problem](err)
		if !ok || p.Kind != config.Refused || !strings.HasPrefix(p.What, config.MountsVar+"'s 2nd entry ") {
			t.Errorf("%s: %v, want the 2nd entry refused by its place", name, err)
			continue
		}
		for _, said := range []string{p.What, p.Next} {
			if strings.Contains(said, "secretfolder") {
				t.Errorf("%s: %q says part of the entry", name, said)
			}
		}
		if want := "take that entry out of " + config.MountsVar; !strings.Contains(p.Next, want) {
			t.Errorf("%s: next %q, want it to say %q", name, p.Next, want)
		}
	}
}

// refusedEntry is host/trust's refusal of the second entry of the mounts.
type refusedEntry struct{ path string }

func (r refusedEntry) Error() string { return r.path + " is refused" }
func (r refusedEntry) Refusal() (string, []string) {
	return "names " + r.path, []string{"mend " + r.path}
}
func (r refusedEntry) MountsEntry() (int, string) { return 2, "names nothing" }

// TestARefusedMountEntryOfAReadFileHoldsNoPath: the settings file's refusal of
// a mount entry, and the tools file's, name it by its place, say no path and
// say what to do. Planted: the refusal's own words said.
func TestARefusedMountEntryOfAReadFileHoldsNoPath(t *testing.T) {
	dir := testenv.TempDir(t)
	t.Parallel()
	home := filepath.Join(dir, "secretfolder", "h")
	cfg := folders(t, map[string]string{config.HomeVar: home}).Config
	for name, file := range map[string]string{"the settings file": "settings.json", "the tools file": "tools.json"} {
		refuse := filepath.Join(cfg, file)
		_, err := config.Load(env(map[string]string{config.HomeVar: home}), "", func(p string, _ []string) ([]byte, error) {
			if p == refuse {
				return nil, refusedEntry{path: p}
			}
			return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
		})
		p, ok := errors.AsType[*config.Problem](err)
		if !ok || p.Kind != config.Refused || !strings.HasPrefix(p.What, name+" is read with") ||
			!strings.Contains(p.What, config.MountsVar+"'s 2nd entry names nothing") || !strings.Contains(p.Next, "take that entry out") {
			t.Errorf("%s: %#v, want its 2nd entry refused by its place, with what to do", name, err)
			continue
		}
		if said := p.What + p.Next + strings.Join(p.Steps, " "); strings.Contains(said, "secretfolder") {
			t.Errorf("%s: %q says part of the entry", name, said)
		}
	}
}
