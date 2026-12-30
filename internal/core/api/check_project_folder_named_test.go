package coreapi_test

import (
	"slices"
	"strings"
	"testing"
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
