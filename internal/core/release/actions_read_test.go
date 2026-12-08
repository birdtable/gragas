package release_test

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// TestTheEmbeddedActionTableIsClosed reads the data file the engine embeds,
// from its folder beside the adapter, as the writer is handed it.
func TestTheEmbeddedActionTableIsClosed(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/release/actions.json")
	if err != nil {
		t.Fatal(err)
	}
	tbl, err := release.ReadActions(data)
	if err != nil {
		t.Fatalf("the embedded table: %v", err)
	}
	for _, a := range release.Actions() {
		if tbl[a] == "" {
			t.Errorf("the action %q has no phrase", a)
		}
	}
}

func TestAnActionTableFileIsRefusedUnlessItIsOneObjectOfPhrases(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]string{
		"empty":         ``,
		"an array":      `[]`,
		"a number":      `{"none": 1}`,
		"text after":    `{} x`,
		"a key twice":   `{"none": "a", "none": "b"}`,
		"not every key": `{"none": "a"}`,
	} {
		if _, err := release.ReadActions([]byte(in)); err == nil {
			t.Errorf("%s: the table was read", name)
		} else if !strings.Contains(err.Error(), "consumer actions") && !strings.Contains(err.Error(), "the phrase of the action") {
			t.Errorf("%s: the refusal does not name the table: %v", name, err)
		}
	}
}
