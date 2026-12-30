package kit_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// TestATriedRunsFirstLineNamesBothFolders: the first line of a --try-rulebook
// listing says what was not used, the project's folder and the rulebook's.
//
// Risk: the run reads as one by the pinned release, or as one of another folder.
func TestATriedRunsFirstLineNamesBothFolders(t *testing.T) {
	t.Parallel()
	for folderPin, want := range map[bool]string{
		false: "the pinned release was not used: the project /proj was read against the rulebook folder book",
		true:  "the folder the pin names was not used: the project /proj was read against the rulebook folder book",
	} {
		u := &model.UnreleasedRulebook{Folder: "book", Project: "/proj", FolderPin: folderPin}
		for _, said := range [][]model.Block{kit.Tried(u), kit.TriedQuery(u, "")} {
			if n, ok := said[0].(model.Note); !ok || n.Text != want {
				t.Errorf("folder pin %v: the first line is %+v, want %q", folderPin, said[0], want)
			}
		}
	}
}
