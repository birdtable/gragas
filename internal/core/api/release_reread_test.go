package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// rebuilt is a Tree over w whose folder dir is written again, with files, as
// its file is read for the second time.
type rebuilt struct {
	port.Tree
	w         *porttest.World
	dir, file string
	files     map[string]string
	n         *int
}

func (r rebuilt) Read(root model.Root, name string) ([]byte, error) {
	if string(root) == r.dir && name == r.file {
		if *r.n++; *r.n == 2 {
			r.w.Seed(r.dir, r.files)
		}
	}
	return r.Tree.Read(root, name)
}

// TestAReleaseOfACheckerBuiltAgainWhileItIsReadIsRefused: the digest a check's
// review is asked at and the files the release holds are of two reads of one
// folder.
//
// Risk: a build that ends between the two ships, and lists, files nobody
// reviewed. Planted: the comparison of the two digests taken out plans the
// release.
func TestAReleaseOfACheckerBuiltAgainWhileItIsReadIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		checker, dir, file string
		files              map[string]string
	}{
		"a built check": {checker: "house-eslint", dir: ownerESLint, file: "index.js",
			files: map[string]string{"index.js": "export default {other: 1}\n", "rules/no-x.js": "export const x = 1\n"}},
		"the Go analyzers": {checker: release.GoAnalyzers, dir: "/owner/analyzers", file: "wrap/wrap.go",
			files: map[string]string{"go.mod": "module house/analyzers\n", "wrap/wrap.go": "package wrap\n\nvar X int\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorld(t, "package wrap\n")
			p := w.Ports()
			n := 0
			p.Tree = rebuilt{Tree: p.Tree, w: w, dir: c.dir, file: c.file, files: c.files, n: &n}
			plan, err := coreapi.PlanRelease(t.Context(), p, ask)
			want := "the files of the checker " + c.checker + " changed while the release read them"
			if n < 2 {
				t.Fatalf("%s was read %d times, want the second read", c.file, n)
			}
			if err == nil || !strings.Contains(err.Error(), want) || plan.Files != nil || plan.Fingerprint != "" {
				t.Errorf("err %v, %d files, fingerprint %q; want %q", err, len(plan.Files), plan.Fingerprint, want)
			}
		})
	}
}
