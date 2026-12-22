package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// FuzzPageDocuments (tests.generated.1): whatever a release folder's files
// hold, taking the page's documents from them does not panic, and a refused
// file gives no document.
func FuzzPageDocuments(f *testing.F) {
	for _, s := range []string{"", "{}", "null", "[]", `{"releases":[{"version":"1.0.0"}]}`, `{"numbers":7}`, `{"cells":[]}`, "{"} {
		for _, path := range []string{FolderChangelog, FolderHealth, FolderProof, "rulemap/a.json", presetsDir + "/a/b", folderCheckers + "/a"} {
			f.Add(path, []byte(s))
		}
	}
	f.Fuzz(func(t *testing.T, path string, data []byte) {
		got, err := pageDocuments([]model.File{{Path: path, Data: data}})
		if err != nil && (got.Changelog != nil || got.Presets != nil) {
			t.Errorf("a refused file gave documents: %+v", got)
		}
	})
}
