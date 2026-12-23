package release

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// linkListed is a tree that lists the folder at, which is a link, as the disk
// lists one: by itself, Special, with nothing beneath it.
type linkListed struct {
	port.Tree
	at string
}

func (l linkListed) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	all, err := l.Tree.List(root, dir, scope)
	out := []model.Entry{{Path: l.at, Special: true}}
	for _, e := range all {
		if e.Path != l.at && !strings.HasPrefix(e.Path, l.at+"/") {
			out = append(out, e)
		}
	}
	return out, err
}

// TestAFileWithASecondNameIsHeldAndOneBehindALinkIsRefused: a file of the
// fetched copy can be given a second name, by a hard link, or a folder of it
// made a link, by anything else on the machine. A second name changes no byte,
// so the copy holds and lists the digests it listed before; other bytes at a
// path are caught by the sum however they came there, as the control shows. A
// linked folder is refused before its files are listed. The plants are made in
// the copy the Remote placed. Planted failure: SoleName in place of AnyName in
// listTree refuses the second name, and a link passed over in it is refused as
// changed, not as a link.
func TestAFileWithASecondNameIsHeldAndOneBehindALinkIsRefused(t *testing.T) {
	t.Parallel()
	const cache = "/cache/releases"
	files := map[string]string{
		RulebookTable:          `{"contract":2,"name":"example","version":"1.2.3"}` + "\n",
		"go/errors/rules.yaml": "rules: []\n",
		"rulebook.yaml":        "rules: []\n",
	}
	const source, tag = "example.com/rulebook", "v1.2.3"
	want := Want{Source: source, Version: "1.2.3", Field: "rulebook.yaml: extends.content_hash"}

	for name, c := range map[string]struct {
		plant   func(w *porttest.World, root model.Root)
		linked  string // the folder the plant made a link
		refused Cause  // "" for a copy that holds
	}{
		"a second name of the same bytes": {plant: func(w *porttest.World, root model.Root) { w.Name(root, "rulebook.yaml", "go/errors/rules.yaml") }},
		"a second name of other bytes":    {plant: func(w *porttest.World, root model.Root) { w.Name(root, RulebookTable, "go/errors/rules.yaml") }, refused: HashMismatch},
		"a folder that is a link":         {plant: func(w *porttest.World, root model.Root) { w.Link(root, "go", "../elsewhere") }, linked: "go", refused: FileNotPlain},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed(cache, nil)
			w.SeedAnnotatedRelease(source, tag, "example", files)
			p := w.Ports()
			held, err := p.Medium.Release(t.Context(), source, strings.TrimPrefix(tag, "v"))
			if err != nil {
				t.Fatal(err)
			}
			root := held.Root
			before, err := verify(t.Context(), p.Remote, p.Tree, cache, held, want)
			if err != nil {
				t.Fatalf("verify of the copy as seeded = %v; want it to hold", err)
			}
			c.plant(w, root)
			if c.linked != "" {
				p.Tree = linkListed{Tree: p.Tree, at: c.linked}
			}
			got, err := verify(t.Context(), p.Remote, p.Tree, cache, held, want)
			if c.refused == "" {
				if err != nil || !slices.Equal(got.List.Files, before.List.Files) {
					t.Fatalf("verify = %+v, %v; want the files listed before, %+v", got.List.Files, err, before.List.Files)
				}
				return
			}
			if r, ok := errors.AsType[*Refused](err); !ok || r.Cause != c.refused {
				t.Fatalf("verify = %+v, %v; want it refused as %s", got, err, c.refused)
			}
		})
	}
}
