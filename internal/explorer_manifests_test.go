package internal

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestEachExplorerManifestNamesThePinsParts holds the parts of every manifest under explorer/ to the pin's. A
// manifest narrows the pin's parts to its own, so a part the pin takes on later would be left out there and nothing
// would say so.
func TestEachExplorerManifestNamesThePinsParts(t *testing.T) {
	var pin struct{ Tags []string }
	if err := json.Unmarshal([]byte(read(t, ".gragas/pin.json")), &pin); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, tag := range pin.Tags {
		if part, ok := strings.CutPrefix(tag, "part:"); ok {
			want = append(want, part)
		}
	}
	if len(want) == 0 {
		t.Fatal("the pin names no part")
	}
	seen := 0
	for f := range strings.FieldsSeq(string(configtest.MustGit(t, root, configtest.Inherited(), "ls-files", "explorer"))) {
		if !strings.HasSuffix(f, "/.gragas/manifest.json") {
			continue
		}
		seen++
		var m struct{ Parts []string }
		if err := json.Unmarshal([]byte(read(t, f)), &m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, part := range want {
			if !slices.Contains(m.Parts, part) {
				t.Errorf("add %q to \"parts\" in %s: the pin has it", part, f)
			}
		}
		for _, part := range m.Parts {
			if !slices.Contains(want, part) {
				t.Errorf("take %q out of \"parts\" in %s: the pin does not have it", part, f)
			}
		}
	}
	// explorer/ and its seven packages.
	if seen < 8 {
		t.Errorf("read %d manifests under explorer/, want the 8 of the folder and its packages", seen)
	}
}
