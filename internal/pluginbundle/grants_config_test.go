package pluginbundle_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestTheReadOfTheConfigIsAGrant: what a config names is in the grants' digest
// and in the list held. Risk: a release reads another file and the approval
// says the grants are as they were.
func TestTheReadOfTheConfigIsAGrant(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, c := range []*plugin.ToolConfig{nil, {Files: []string{"a.yml"}}, {Files: []string{"b.yml"}}} {
		m := plugin.Tool{Name: "lint", Config: c}
		sum, err := pluginbundle.GrantsDigest(m)
		if err != nil {
			t.Fatal(err)
		}
		held, err := pluginbundle.GrantsHeld(m)
		if err != nil {
			t.Fatal(err)
		}
		if c != nil && (len(held) != 1 || held[0].ID != pluginbundle.ConfigGrant || seen[string(held[0].Digest)]) {
			t.Errorf("%v is held as %v", c.Files, held)
		}
		if c != nil {
			seen[string(held[0].Digest)] = true
		}
		if seen[string(sum)] {
			t.Errorf("two reads have one grants digest %s", sum)
		}
		seen[string(sum)] = true
	}
}
