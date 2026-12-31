package config_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/appdirs"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
)

// TestOnlyTheAccountsOwnStateFolderIsTheDefault: the state
// folder the home alone gives, the home the system's, is the account's own;
// one the state variable moves, one a home variable naming another folder
// moves, and every doubt are not, so they are judged. Planted failure:
// DefaultState answering true for any state folder, or comparing against the
// home the variable names.
func TestOnlyTheAccountsOwnStateFolderIsTheDefault(t *testing.T) {
	dir := testenv.TempDir(t)
	t.Parallel()
	for _, tc := range accountRows(t, dir) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := config.FromEnv(env(tc.env)).DefaultState(tc.home); got != tc.want {
				t.Errorf("DefaultState = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestOnlyTheAccountsOwnCacheFolderIsTheDefault: the cache folder is held to
// the same rows as the state folder, so one a variable moved is judged before
// a copy is kept in it. Planted failure: DefaultCache answering true for any
// cache folder.
func TestOnlyTheAccountsOwnCacheFolderIsTheDefault(t *testing.T) {
	dir := testenv.TempDir(t)
	t.Parallel()
	for _, tc := range accountRows(t, dir) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := config.FromEnv(env(tc.env)).DefaultCache(tc.home); got != tc.want {
				t.Errorf("DefaultCache = %v, want %v", got, tc.want)
			}
		})
	}
}

// accountRow is an environment, the home the system says, and whether the
// folders the environment gives are the account's own.
type accountRow struct {
	name string
	env  map[string]string
	home func() (string, error)
	want bool
}

// accountRows is the rows a folder of the account is held to, the state
// folder and the cache folder alike, with the homes in dir.
func accountRows(t *testing.T, dir string) []accountRow {
	t.Helper()
	own := filepath.Join(dir, "h")
	system := func() (string, error) { return own, nil }
	home := map[string]string{appdirs.HomeVar: own}
	return []accountRow{
		{"the home alone, the system's", home, system, true},
		{"its own variable moves it", moving(t, home, func(f string) string { return filepath.Join(dir, "moved", f) }), system, false},
		{"a home variable naming another folder moves it", map[string]string{appdirs.HomeVar: filepath.Join(dir, "other")}, system, false},
		{"the system cannot say the home", home, func() (string, error) { return "", errors.New("no home") }, false},
		{"a system home appdirs would not join", home, func() (string, error) { return "h", nil }, false},
		{"no home, so no folder", map[string]string{}, system, false},
	}
}
