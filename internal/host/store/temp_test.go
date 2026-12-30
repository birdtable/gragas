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

// TestATempFolderWithAColonIsNotReady: with a temp folder whose path holds
// ':', a Load from the files and a Load that opens a copy are each not ready,
// say which variable to set and do not print the path. Risk: the run ends
// failed, in the database library's words. Planted: either call of openable
// gone.
//
//nolint:paralleltest // serial: it sets the temp folder, a variable of the whole process
func TestATempFolderWithAColonIsNotReady(t *testing.T) {
	if os.PathListSeparator == ';' {
		return // Windows takes ':' in no folder's name, so there is nothing to load
	}
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2") // the copy, built while the temp folder is an ordinary one
	c.Report = func(msg string) { t.Errorf("the copy: %s", msg) }
	temp := filepath.Join(t.TempDir(), "a:b")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range configtest.TempNames(t) {
		t.Setenv(name, temp)
	}
	for name, s := range map[string]port.Store{"the files": New(fileOf(), nil), "a copy": WithCache(fileOf(), c)} {
		rb, err := s.Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows("p2"))
		if !errors.Is(err, port.ErrNotReady) {
			t.Errorf("a load from %s: %v, %v; want not ready", name, rb, err)
			continue
		}
		if said := err.Error(); !strings.Contains(said, "set the temp folder (TMPDIR,") || strings.Contains(said, temp) {
			t.Errorf("a load from %s says %q; want the variable to set and not the path", name, said)
		}
	}
}
