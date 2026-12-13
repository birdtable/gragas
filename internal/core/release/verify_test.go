package release

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFileWithASecondNameOrBehindALinkIsRefused: a git checkout makes no
// hard link and the fetched copy is the cache's, but a file the cache holds
// can still be given a second name, or a folder of it made a link, by
// anything else on the machine. Either is refused before its bytes are
// listed, so a write through the other name cannot change what was
// checked. The plants are made in the copy the Remote placed. Planted
// failure: Read in place of ReadSoleWithin in listTree, or a link followed.
func TestAFileWithASecondNameOrBehindALinkIsRefused(t *testing.T) {
	t.Parallel()
	const cache = "/cache/releases"
	files := map[string]string{
		"bundle.json":          "{\"contract\":\"" + model.ContractVersion + "\"}\n",
		"go/errors/rules.yaml": "rules: []\n",
		"rulebook.yaml":        "rules: []\n",
	}
	const source, tag = "example.com/rulebook", "v1.2.3"
	want := Want{Source: source, Version: "1.2.3", Field: "rulebook.yaml: extends.content_hash"}

	for name, plant := range map[string]func(w *porttest.World, root model.Root){
		"a second name":           func(w *porttest.World, root model.Root) { w.Name(root, "rulebook.yaml", "go/errors/rules.yaml") },
		"a folder that is a link": func(w *porttest.World, root model.Root) { w.Link(root, "go", "../elsewhere") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed(cache, nil)
			w.SeedAnnotatedRelease(source, tag, "example", files)
			p := w.Ports()
			root, err := p.Remote.Fetch(t.Context(), source, tag)
			if err != nil {
				t.Fatal(err)
			}
			info, err := p.Remote.TagInfo(t.Context(), source, tag)
			if err != nil {
				t.Fatal(err)
			}
			held := model.Placed{Root: root, Info: info}
			if _, err := verify(t.Context(), p.Remote, p.Tree, cache, held, want); err != nil {
				t.Fatalf("verify of the copy as seeded = %v; want it to hold", err)
			}
			plant(w, root)
			got, err := verify(t.Context(), p.Remote, p.Tree, cache, held, want)
			r, ok := errors.AsType[*Refused](err)
			if !ok || r.Cause != FileNotPlain {
				t.Fatalf("verify = %+v, %v; want it refused as %s", got, err, FileNotPlain)
			}
		})
	}
}
