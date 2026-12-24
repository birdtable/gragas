package release_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// sumsAsked counts the walks asked of the Remote.
type sumsAsked struct {
	port.Remote
	n int
}

func (s *sumsAsked) SumFiles(ctx context.Context, root model.Root) (model.TreeSum, error) {
	s.n++
	return s.Remote.SumFiles(ctx, root)
}

// TestAWalkGivenHoldsTheFolderItWasMadeOf: Held takes the walk a run already
// made of the release's folder in place of its own, and lists the digests it
// lists without one. A walk of another folder, though it has the release's
// fingerprint, is not taken: the folder is walked. Either way the bundle's
// bytes are kept as the walk held them. A walk whose fingerprint is not the one
// wanted is a mismatch. A file the walk gives another digest, or none, is
// refused as changed, and so is one it gives that the folder does not hold; but
// one in .git, which no fingerprint covers, is listed by its own bytes.
//
// Risk: a walk that is taken for a folder it was not made of holds a release
// nobody judged. Planted: the Root test in sumOf taken out takes the other
// folder's walk.
func TestAWalkGivenHoldsTheFolderItWasMadeOf(t *testing.T) {
	t.Parallel()
	other := digest.Hex([]byte("other\n"))
	for name, c := range map[string]struct {
		walk    func(s *model.TreeSum)
		sums    int
		refused release.Cause // "" for a release that holds
	}{
		"its own walk":        {walk: func(*model.TreeSum) {}},
		"no walk":             {walk: func(s *model.TreeSum) { *s = model.TreeSum{} }, sums: 1},
		"another folder's":    {walk: func(s *model.TreeSum) { s.Root += "-other"; s.Files["rulebook.yaml"] = other }, sums: 1},
		"another fingerprint": {walk: func(s *model.TreeSum) { s.Fingerprint = "t2:" + strings.Repeat("1", 64) }, refused: release.HashMismatch},
		"another rulebook":    {walk: func(s *model.TreeSum) { s.Files[release.RulebookTable] = other }, refused: release.FileChanged},
		"a file not walked":   {walk: func(s *model.TreeSum) { delete(s.Files, "rulebook.yaml") }, refused: release.FileChanged},
		"a walked file gone":  {walk: func(s *model.TreeSum) { s.Files["gone.yaml"] = other }, refused: release.FileChanged},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := maps.Clone(releaseFiles())
			w := world(t, files)
			hash := fingerprintOf(files)
			if _, err := fetch(t, w, hash, nil); err != nil {
				t.Fatal(err)
			}
			book := cached(t, w)
			files[".git/config"] = "[core]\n"
			w.Seed(string(book), files)
			plain, err := held(t, w, hash)
			if err != nil {
				t.Fatal(err)
			}
			p := w.Ports()
			sum, err := p.Remote.SumFiles(t.Context(), book)
			if err != nil {
				t.Fatal(err)
			}
			c.walk(&sum)
			remote := &sumsAsked{Remote: p.Remote}
			got, err := release.Held(t.Context(), p.Medium, remote, p.Tree, cache, release.Want{Source: source, Version: version, ContentHash: hash, Field: field, Sum: sum})
			if remote.n != c.sums {
				t.Errorf("Held walked the folder %d times, want %d", remote.n, c.sums)
			}
			if c.refused != "" {
				refusedAs(t, err, c.refused)
				return
			}
			if err != nil || !slices.Equal(got.List.Files, plain.List.Files) || got.Hash != plain.Hash {
				t.Fatalf("Held = %+v, %v; want what it lists with no walk, %+v", got, err, plain)
			}
			if kept := string(got.List.FormBytes); kept != files[release.RulebookTable] {
				t.Errorf("the rulebook.json kept is %q, want the bytes the walk held, %q", kept, files[release.RulebookTable])
			}
		})
	}
}
