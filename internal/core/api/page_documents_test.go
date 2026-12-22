package coreapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func TestPageDocumentsHaveNoNullList(t *testing.T) {
	t.Parallel()
	got, err := pageDocuments([]model.File{
		{Path: FolderChangelog, Data: []byte(`{"releases":[{"version":"1.0.0"},{"version":"0.9.0","entries":null}]}`)},
		{Path: FolderHealth, Data: []byte(`{"numbers":null}`)},
		{Path: FolderProof, Data: []byte(`{"cells":null}`)},
		{Path: "rulemap/a.json", Data: []byte(`{"toward":"a"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Changelog) != 2 || len(got.RuleMaps) != 1 || strings.Contains(string(out), "null") {
		t.Errorf("documents = %s, want both releases, the map and no null", out)
	}
}
