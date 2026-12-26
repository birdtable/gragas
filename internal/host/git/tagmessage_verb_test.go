package git

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"
)

// TestATagsMessageIsEachTransportsFetchWithAFilter: tagOnly of each fetch verb
// of a host is that verb with --filter=tree:0 as the last of its options, and
// of a path's the verb with no filter; nothing else is changed: its pins, its transport, its home and its
// deadline are the fetch's. Planted failures: the filter put after
// --end-of-options, and tagOnly writing through to the verb it was handed.
func TestATagsMessageIsEachTransportsFetchWithAFilter(t *testing.T) {
	t.Parallel()
	g := &Git{cfg: Config{Agent: "/work/scratch/agent.sock"}}
	for _, v := range []verb{verbFetch(), g.verbFetchHTTPS(), g.verbFetchHelper(), verbFetchSSH()} {
		t.Run(v.v.Name, func(t *testing.T) {
			t.Parallel()
			was := slices.Clone(v.v.Args)
			got := tagOnly(v)
			at := slices.Index(got.v.Args, gitrun.Word("--filter=tree:0"))
			if v.v.Name == "fetch-tag" {
				if at >= 0 {
					t.Fatalf("tagOnly(%s) args = %v; want no filter for a path", v.v.Name, got.v.Args)
				}
				at = len(got.v.Args)
			} else if at < 0 || got.v.Args[at+1] != gitrun.Word("--end-of-options") {
				t.Fatalf("tagOnly(%s) args = %v; want the filter just before --end-of-options", v.v.Name, got.v.Args)
			}
			if rest := slices.Delete(slices.Clone(got.v.Args), at, min(at+1, len(got.v.Args))); !slices.Equal(rest, was) {
				t.Errorf("tagOnly(%s) without the filter = %v; want %v", v.v.Name, rest, was)
			}
			if !slices.Contains(got.v.Args, gitrun.Word("transfer.fsckObjects=true")) {
				t.Errorf("tagOnly(%s) checks no object: %v", v.v.Name, got.v.Args)
			}
			if !slices.Equal(v.v.Args, was) {
				t.Errorf("tagOnly changed the verb it was handed: %v", v.v.Args)
			}
			if want := strings.Replace(v.v.Name, "fetch-tag", "fetch-message", 1); got.v.Name != want || want == v.v.Name {
				t.Errorf("tagOnly(%s) is named %s; want %s", v.v.Name, got.v.Name, want)
			}
			if got.v.NoHome != v.v.NoHome || got.v.NoAccount != v.v.NoAccount || got.v.Long != v.v.Long || got.v.Max != v.v.Max ||
				!slices.Equal(got.v.Transports, v.v.Transports) || len(got.kinds) != len(v.kinds) {
				t.Errorf("tagOnly(%s) = %+v; want every pin of %+v", v.v.Name, got.v, v.v)
			}
		})
	}
}
