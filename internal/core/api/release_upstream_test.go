package coreapi_test

import (
	"path"
	"testing"
)

// TestAReleaseCarriesTheUpstreamLists: each upstream/<tool>.flat.json of the
// rulebook is a file of the release folder as it stands, where coverage in a
// project reads it, and a file the reader does not take is left behind. Risk:
// a project's coverage saying nothing is unexplained because the list never
// shipped.
func TestAReleaseCarriesTheUpstreamLists(t *testing.T) {
	t.Parallel()
	const list = "{\"version\": 2, \"tool\": \"zq-tool\", \"tool_version\": \"1.0.0\", \"sets\": [], \"observed\": [\"alpha\"]}\n"
	w, ask := ownerWorldOf(t, "package wrap\n", map[string]string{"upstream/zq-tool.flat.json": list, "upstream/notes.txt": "not a list\n"})
	got := map[string]string{}
	for _, f := range plannedOf(t, w, ask).Files {
		if path.Dir(f.Path) == "upstream" {
			got[f.Path] = string(f.Data)
		}
	}
	if len(got) != 1 || got["upstream/zq-tool.flat.json"] != list {
		t.Errorf("the release's upstream files are %q; want the one list as the rulebook holds it", got)
	}
}
