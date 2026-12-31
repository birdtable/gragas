package root

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/config"
)

// TestConfigFileIsReadFromTheLineBeforeTheRest: main reads --config before
// the tree runs, by the tree's own parser, so a value is never taken for the
// flag and nothing after -- counts. Risk: a run that reads a settings file
// nobody named, or not the one named.
func TestConfigFileIsReadFromTheLineBeforeTheRest(t *testing.T) {
	t.Parallel()
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := testenv.TempDir(t)
	a := filepath.Join(root, "a", "s.yaml")
	b := filepath.Join(root, "b", "s.yaml")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"after the command", []string{"check", "--config", a}, a},
		{"before the command, with =", []string{"--config=" + a, "cache", "clear", "--apply"}, a},
		{"a relative path is from the working folder", []string{"check", "--config", "s.yaml"}, filepath.Join(here, "s.yaml")},
		{"the last of two, as the tree takes it", []string{"check", "--config", a, "--config", b}, b},
		{"beside the output flags", []string{"--json", "--plain", "check", "--no-color", "--accessible", "--config", a}, a},
		{"none", []string{"check"}, ""},
		{"none at all", nil, ""},
		{"the value of another flag", []string{"init", "--kind", "--config"}, ""},
		{"after --", []string{"check", "--", "--config", a}, ""},
		{"a line the tree cannot parse", []string{"check", "--aply", "--config", a}, ""},
		{"with no value", []string{"check", "--config"}, ""},
		{"an address with a login, as typed", []string{"check", "--config", "https://someone:made-up@host.example/s"}, "https://someone:made-up@host.example/s"},
	}
	named := 0
	for _, tc := range tests {
		if tc.want != "" {
			named++
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ConfigFile(t.Context(), tc.args, outputFlags); got != tc.want {
				t.Errorf("ConfigFile(%q) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}
	if named == 0 {
		t.Fatal("no case names a file")
	}
}

// TestTheTreeTakesConfigAsAFlag: --config is a flag of every command, so
// the run that main read it for does not refuse it as unknown.
func TestTheTreeTakesConfigAsAFlag(t *testing.T) {
	t.Parallel()
	p, _ := process(t, world(t), "version", "--config", filepath.Join(testenv.TempDir(t), "s.yaml"))
	if code, said := executeSaid(t.Context(), t, p); code != 0 {
		t.Errorf("exit %d, said:\n%s", code, said)
	}
}

// TestHelpTakesTheLookFromTheFileConfigNames: a line that asks
// for help is drawn as the settings file --config names says, as every other
// line is. Each of the four forms (--help, -h, the help command, a command
// with --help) is read the way main reads it, ConfigFile and then the
// settings and the look: with a file that says never a terminal gets no
// colour, and with one that says always a pipe gets it, wherever on the line
// --config stands.
// Planted failure: ConfigFile names no file when the line holds the help
// flag, so the help of a run is drawn by the defaults whatever the file says.
func TestHelpTakesTheLookFromTheFileConfigNames(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	never, always := filepath.Join(dir, "never.yaml"), filepath.Join(dir, "always.yaml")
	files := map[string]string{never: `{"version": 1, "colour": "never"}`, always: `{"version": 1, "colour": "always"}`}
	read := func(p string, _ []string) ([]byte, error) {
		if body, ok := files[p]; ok {
			return []byte(body), nil
		}
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	getenv := func(k string) string {
		if k == config.HomeVar {
			return filepath.Join(dir, "home")
		}
		return ""
	}
	look := func(t *testing.T, tty bool, args ...string) config.Look {
		t.Helper()
		cfg, err := config.Load(getenv, ConfigFile(t.Context(), args, outputFlags), read)
		if err != nil {
			t.Fatalf("the settings of %q: %v", args, err)
		}
		return cfg.Look(tty, 80, Flags(args))
	}
	if look(t, true, "--help").ColorBits == 0 || look(t, false, "--help").ColorBits != 0 {
		t.Fatal("with no file a terminal has no colour or a pipe has it, so the cases below prove nothing")
	}
	for _, form := range [][]string{{"--help"}, {"-h"}, {"help"}, {"version", "--help"}} {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			t.Parallel()
			for _, c := range []struct {
				name, file string
				tty, paint bool
			}{
				{"never, on a terminal", never, true, false},
				{"always, in a pipe", always, false, true},
			} {
				for _, args := range [][]string{append([]string{"--config", c.file}, form...), append(append([]string{}, form...), "--config="+c.file)} {
					if got := look(t, c.tty, args...).ColorBits; (got > 0) != c.paint {
						t.Errorf("%s: %q is drawn with %d bits of colour; want colour: %v", c.name, args, got, c.paint)
					}
				}
			}
		})
	}
}

// TestEveryCommandsHelpNamesTheConfigFile: --help and -h on
// every command of the tree, the root and each one below it, leave --config
// read, before the command and after the flag. A command with a --config of
// its own (import's, the files it brings in) names no settings file by it,
// with help on the line as without.
// Planted failure: the fix reaches the root's help alone.
func TestEveryCommandsHelpNamesTheConfigFile(t *testing.T) {
	t.Parallel()
	const flag = "config"
	file := filepath.Join(testenv.TempDir(t), "s.yaml")
	type row struct {
		path []string
		own  bool // the command has a --config of its own
	}
	var rows []row
	var walk func(c *cobra.Command, path []string)
	walk = func(c *cobra.Command, path []string) {
		rows = append(rows, row{path, c.LocalNonPersistentFlags().Lookup(flag) != nil})
		for _, sub := range c.Commands() {
			walk(sub, append(append([]string{}, path...), sub.Name()))
		}
	}
	walk(tree(t), nil)
	named := 0
	for _, r := range rows {
		want := file
		if r.own {
			want = ""
		} else {
			named++
		}
		for _, help := range []string{"--help", "-h"} {
			after := append(append(append([]string{}, r.path...), help), "--"+flag, file)
			if got := ConfigFile(t.Context(), after, outputFlags); got != want {
				t.Errorf("gragas %s %s --config <file> names %q, want %q", strings.Join(r.path, " "), help, got, want)
			}
			before := append(append([]string{"--" + flag, file}, r.path...), help)
			if got := ConfigFile(t.Context(), before, outputFlags); got != want {
				t.Errorf("gragas --config <file> %s %s names %q, want %q", strings.Join(r.path, " "), help, got, want)
			}
		}
	}
	if named < 10 || named == len(rows) {
		t.Fatalf("%d of the %d commands take the settings file by --config; want most of them and not all (import has its own), or the walk proves less than it says", named, len(rows))
	}
}
