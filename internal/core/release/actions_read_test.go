package release_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/host/assets"
)

func TestTheEmbeddedActionTableIsClosed(t *testing.T) {
	t.Parallel()
	data, err := assets.New().Read(release.ActionsPath)
	if err != nil {
		t.Fatalf("read the embedded table: %v", err)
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
		"not every key": `{"none": "a"}`,
	} {
		if _, err := release.ReadActions([]byte(in)); err == nil {
			t.Errorf("%s: the table was read", name)
		} else if !strings.Contains(err.Error(), "consumer actions") {
			t.Errorf("%s: the refusal does not name the table: %v", name, err)
		}
	}
}
