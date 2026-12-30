package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/port"
)

// TestATempFolderTheDatabaseOpensNothingInIsNotReady: with a temp folder whose
// path holds a character go-sql takes in no database's path, a Load from the
// files and a Load that opens a copy are each not ready, say which variable to
// set and do not print the path. Risk: the run ends failed, in the database
// library's words. Planted: either call of openable gone, or a character gone
// from unopened.
func TestATempFolderTheDatabaseOpensNothingInIsNotReady(t *testing.T) {
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2") // the copy, built while the temp folder is an ordinary one
	c.Report = func(msg string) { t.Errorf("the copy: %s", msg) }
	top := t.TempDir()
	names := configtest.TempNames(t)
	t.Setenv(names[0], top) // said here, so that no linter asks for t.Parallel
	parted := []string{"a;b", "a%b", "a#b", "a'b"}
	if os.PathListSeparator != ';' {
		parted = append(parted, "a:b", "a?b") // Windows takes neither in a folder's name
	}
	for _, folder := range parted {
		temp := filepath.Join(top, folder)
		if err := os.Mkdir(temp, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			t.Setenv(name, temp)
		}
		for name, s := range map[string]port.Store{"the files": New(fileOf(), nil), "a copy": WithCache(fileOf(), c)} {
			rb, err := s.Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows("p2"))
			if !errors.Is(err, port.ErrNotReady) {
				t.Errorf("%s, a load from %s: %v, %v; want not ready", folder, name, rb, err)
				continue
			}
			if said := err.Error(); !strings.Contains(said, "set the temp folder (TMPDIR,") || strings.Contains(said, temp) {
				t.Errorf("%s, a load from %s says %q; want the variable to set and not the path", folder, name, said)
			}
		}
	}
}
