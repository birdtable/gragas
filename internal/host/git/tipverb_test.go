package git

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"
)

// TestATipFetchIsEachTransportsFetchWithHEADForTheTag: tipOf of each of
// the four fetch verbs keeps every word, pair and pin before the last slot,
// and --no-tags among them, and puts the fixed refspec +HEAD:refs/gragas/tip
// where the tag's slot was, with that slot's kind gone; its name says
// fetch-tip; and the verb it was made from is
// left as it was, its tag slot in place. Planted failures: the refspec
// left a slot (so a caller's value would fill it), a tag's refspec fixed
// in its place, and tipOf writing through to the verb it was handed.
func TestATipFetchIsEachTransportsFetchWithHEADForTheTag(t *testing.T) {
	t.Parallel()
	g := &Git{cfg: Config{Agent: "/work/scratch/agent.sock"}}
	for _, v := range []verb{verbFetch(), g.verbFetchHTTPS(), g.verbFetchHelper(), verbFetchSSH()} {
		t.Run(v.v.Name, func(t *testing.T) {
			t.Parallel()
			was := slices.Clone(v.v.Args)
			wasKinds := len(v.kinds)
			tip := tipOf(v)
			n := len(tip.v.Args)
			if n != len(was) || !slices.Equal(tip.v.Args[:n-1], was[:n-1]) {
				t.Fatalf("tipOf(%s) args = %v; want %v but the last", v.v.Name, tip.v.Args, was)
			}
			if tip.v.Args[n-1] != gitrun.Word("+HEAD:refs/gragas/tip") {
				t.Errorf("tipOf(%s)'s last word = %v; want the fixed refspec +HEAD:refs/gragas/tip", v.v.Name, tip.v.Args[n-1])
			}
			if !slices.Contains(tip.v.Args, gitrun.Word("--no-tags")) {
				t.Errorf("tipOf(%s) fetches tags: no --no-tags in %v", v.v.Name, tip.v.Args)
			}
			if len(tip.kinds) != wasKinds-1 {
				t.Errorf("tipOf(%s) checks %d slots; want %d, the tag's gone", v.v.Name, len(tip.kinds), wasKinds-1)
			}
			if want := strings.Replace(v.v.Name, "fetch-tag", "fetch-tip", 1); tip.v.Name != want || want == v.v.Name {
				t.Errorf("tipOf(%s) is named %s; want %s", v.v.Name, tip.v.Name, want)
			}
			if !slices.Equal(v.v.Args, was) || len(v.kinds) != wasKinds {
				t.Errorf("tipOf changed the verb it was handed: %v, %d kinds", v.v.Args, len(v.kinds))
			}
		})
	}
}
