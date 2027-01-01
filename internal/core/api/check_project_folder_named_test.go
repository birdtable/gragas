package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAPlacedFileNoneNamesIsSaidWithTheProjectsFolder: a project below the
// repository's root is told of the config in its own folder. Risk: the fix
// names a second file at the root, and says the config just read is not there.
// Planted failure: the file looked for at the repository's root.
func TestAPlacedFileNoneNamesIsSaidWithTheProjectsFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		there bool
	}{
		"a config that lists another": {map[string]string{"standin.yml": "ruleDirs: [rules]\n"}, true},
		"no config":                   {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{files: c.files, folder: "sub", manifest: atSetting(), wrap: readerOfStandin(t), bundle: boundStandin(t)}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			below := rowsWith(got, "counted right")
			if len(below) != 1 || !strings.HasSuffix(below[0].Msg, "; not judged: go.errors.9") || !slices.Contains(got.Unread, "go.errors.9") {
				t.Errorf("check counts %v for the rows %+v", got.Unread, below)
			}
			said := namedRows(got)
			if len(said) != 1 || !strings.Contains(said[0], "in sub/standin.yml") || c.there && strings.Contains(said[0], "not there yet") {
				t.Errorf("check says %q, want one row that adds to sub/standin.yml", said)
			}
		})
	}
}

// TestAShownToolInAFolderHasNoRowOfItsPaths: a tool the readers file says was
// shown in a folder gets no row saying nobody has shown it, and a placed file
// its config doesn't take in still leaves its must rule said. Risk: check ends
// ready over a rule nobody judged. Planted failure: the row of a shown tool
// kept, or that of one not shown or not named dropped.
func TestAShownToolInAFolderHasNoRowOfItsPaths(t *testing.T) {
	t.Parallel()
	served := map[string]string{"standin": "project"}
	for name, c := range map[string]struct {
		folders map[string]string
		shown   []string
		rows    int
	}{
		"shown":                {served, []string{"standin"}, 0},
		"served and not shown": {served, []string{"other"}, 1},
		"not named":            {nil, nil, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			standin := readerOfStandin(t)
			got, _, err := placedProject{
				files: map[string]string{"standin.yml": "ruleDirs: [rules]\n"}, folder: "sub", manifest: atSetting(), bundle: boundStandin(t),
				wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
					standin(p, a)
					a.Readers.Folders, a.Readers.Shown = c.folders, c.shown
				}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			below := rowsWith(got, "counted right")
			if len(below) != c.rows || c.rows == 1 && !strings.HasPrefix(below[0].Msg, "standin: ") {
				t.Errorf("rows of the paths: %+v, want %d", below, c.rows)
			}
			said := namedRows(got)
			if len(said) != 1 || !strings.HasSuffix(said[0], "; not judged: go.errors.9") || !slices.Equal(got.Unread, []model.RuleID{"go.errors.9"}) {
				t.Errorf("check counts %v and says %q of the placed file; all rows %+v", got.Unread, said, got.NotChecked)
			}
		})
	}
}

// TestTheShippedReadersFileNamesTheShownTools. Risk: the list gragas ships is
// read as none, and a shown tool keeps the row.
func TestTheShippedReadersFileNamesTheShownTools(t *testing.T) {
	t.Parallel()
	got := coreapi.LoadReaders(embedded(t).Ports().Assets)
	if want := []string{"ast-grep", "golangci-lint", "markdownlint-cli2", "tsc"}; got.Refused != "" || !slices.Equal(got.Shown, want) {
		t.Errorf("shown %q, refused %q", got.Shown, got.Refused)
	}
}
