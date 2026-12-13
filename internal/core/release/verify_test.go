package release

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFileWithASecondNameOrBehindALinkIsRefused: a git checkout makes no
// hard link and the fetched copy is the cache's, but a file the cache holds
// can still be given a second name, or a folder of it made a link, by
// anything else on the machine. Either is refused before its bytes are
// held to the list, so a write through the other name cannot change what
// was checked. Fetch seeds its own copy, so the plants are made in a copy
// seeded by hand where the Remote would put one. Planted failure: Read in
// place of ReadWithin of SoleName in holds, or a link followed.
func TestAFileWithASecondNameOrBehindALinkIsRefused(t *testing.T) {
	t.Parallel()
	const cache = "/cache/releases"
	files := map[string]string{
		"go/errors/rules.yaml": "rules: []\n",
		"rulebook.yaml":        "rules: []\n",
	}
	l := List{Format: model.FormatVersion, Contract: model.ContractVersion}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		l.Files = append(l.Files, Entry{Path: p, Digest: digest.Hex([]byte(files[p]))})
	}
	list := MarshalList(l)
	tree := maps.Clone(files)
	tree[ListPath] = string(list)
	want := Want{Source: "example.com/rulebook", Version: "1.2.3", ContentHash: digest.Prefixed(list), Field: "rulebook.yaml: extends.content_hash"}

	for name, plant := range map[string]func(w *porttest.World, root model.Root){
		"a second name":           func(w *porttest.World, root model.Root) { w.Name(root, "rulebook.yaml", "go/errors/rules.yaml") },
		"a folder that is a link": func(w *porttest.World, root model.Root) { w.Link(root, "go", "../elsewhere") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed(cache, nil)
			root := w.Seed(cache+"/0123456789abcdef", tree)
			p := w.Ports()
			if _, err := verify(t.Context(), p.Remote, p.Tree, cache, root, want); err != nil {
				t.Fatalf("verify of the copy as seeded = %v; want it to hold", err)
			}
			plant(w, root)
			got, err := verify(t.Context(), p.Remote, p.Tree, cache, root, want)
			r, ok := errors.AsType[*Refused](err)
			if !ok || r.Cause != FileNotPlain {
				t.Fatalf("verify = %+v, %v; want it refused as %s", got, err, FileNotPlain)
			}
		})
	}
}

// TestAContractWithNoWholeMajorIsRefused: ParseList holds the contract to
// major.minor, but versions reads the major again, and a List built by any
// other caller with no whole major is refused as malformed, never read as
// contract 0. Planted failure: the error of strconv.Atoi dropped in
// versions.
func TestAContractWithNoWholeMajorIsRefused(t *testing.T) {
	t.Parallel()
	err := versions(List{Format: model.FormatVersion, Contract: "x.1"})
	r, ok := errors.AsType[*Refused](err)
	if !ok || r.Cause != ListMalformed {
		t.Fatalf("versions of contract x.1 = %v; want it refused as %s", err, ListMalformed)
	}
}
