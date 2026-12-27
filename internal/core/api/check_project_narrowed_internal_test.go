package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestTheNarrowedRowMasksAPackagesFolder: the row hides a listed name in a
// package's folder itself, not by the masking of every row at the end.
// Risk: the row is shown by another way and prints a private name.
func TestTheNarrowedRowMasksAPackagesFolder(t *testing.T) {
	t.Parallel()
	u := unit{dir: "zorbquux", scope: project.Scope{Parts: []string{"go"}}}
	u.scope.Manifest = "zorbquux/.gragas/manifest.json"
	got := narrowedRows(project.Scope{Parts: []string{"go", "ts"}}, []unit{u},
		func(s string) string { return strings.ReplaceAll(s, "zorbquux", "hidden") })
	if len(got) != 1 || !strings.HasSuffix(got[0].Msg, ": hidden/ (part ts)") {
		t.Errorf("rows %+v", got)
	}
}
