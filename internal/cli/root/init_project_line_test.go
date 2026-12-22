package root

import (
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const lineFrom = "https://example.test/demo.git"

// releasedInit is a run of init --kind project with args, over an empty
// folder, where the source lineFrom holds release 1.0.0 of the rulebook demo:
// the stand-in's bundle, and beside it the files of more. It answers the
// release's fingerprint too.
func releasedInit(t *testing.T, more map[string]string, args ...string) (j *journalProcess, hash string) {
	t.Helper()
	j = initProcess(t, nil, append([]string{"--kind", "project"}, args...)...)
	read := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const schemas = "../../host/assets/contract/schema/v2"
	entries, err := os.ReadDir(schemas)
	if err != nil {
		t.Fatal(err)
	}
	assets := map[string]string{}
	for _, e := range entries {
		assets["contract/schema/v2/"+e.Name()] = read(path.Join(schemas, e.Name()))
	}
	w := j.sc.out
	w.SeedSchemas("v2/document-bundle.schema.json", "v3/history.schema.json")
	w.SeedAssets(assets)
	tree := map[string]string{"bundle.json": read("../../core/api/testdata/parent/bundle.json")}
	maps.Copy(tree, more)
	hash = w.SeedAnnotatedRelease(lineFrom, "v1.0.0", "demo", tree)
	w.CommitTip(lineFrom, "withdrawn.yaml", "format: 1\nwithdrawn: []\n")
	j.p.Config.CacheDir = "/cache" // where the world places a release it fetches
	w.Seed(config.ReleasesDir(j.p.Config.CacheDir), nil)
	j.p.Contract = j.p.World.Schema
	return j, hash
}

// applyLine is the one line j's plan ends on, as its words after gragas init
// --kind project. It fails t unless the run declined, writing no pin.
func applyLine(t *testing.T, j *journalProcess) []string {
	t.Helper()
	if code := j.run(); code != exit.Declined || j.has(pinPath) {
		t.Fatalf("exit %d, want a plan declined and no pin\n%s%s", code, sayOf(j), j.told())
	}
	var next []string
	for _, s := range j.sc.out.Shown {
		for _, b := range s.Blocks() {
			if c, ok := b.(model.Closing); ok {
				next = c.Next()
			}
		}
	}
	if len(next) != 1 || !strings.HasPrefix(next[0], initProject+" ") {
		t.Fatalf("the plan ends on %q, want one init line", next)
	}
	return strings.Fields(strings.TrimPrefix(next[0], initProject))
}

// TestInitOfAProjectHoldsTheLineToApplyToTheReleasePlanned: the line a plan
// ends on names the content hash of the release it showed, once, whether a
// flag gave it, a person typed it or the tag's message did. That line writes the pin at that
// hash, and over a tag moved in between it is refused and writes nothing.
// Risk: a person says yes to one release and gets another.
func TestInitOfAProjectHoldsTheLineToApplyToTheReleasePlanned(t *testing.T) {
	t.Parallel()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--parts", "base"}
	_, hash := releasedInit(t, nil)
	for name, c := range map[string]struct{ args, answers []string }{
		"no version and no hash": {args: given},
		"a version, no hash":     {args: append(slices.Clone(given), "--version", "1.0.0")},
		"both":                   {args: append(slices.Clone(given), "--version", "1.0.0", "--content-hash", hash)},
		"the hash answered":      {args: given, answers: []string{"1.0.0", hash, "", "n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, c.args...)
			if c.answers != nil {
				j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: c.answers})
			}
			line := applyLine(t, j)
			if at := slices.Index(line, "--content-hash"); at < 0 || line[at+1] != hash || strings.Count(strings.Join(line, " "), "--content-hash") != 1 {
				t.Fatalf("the line to apply is %q, want it to name %s once", line, hash)
			}
			same, _ := releasedInit(t, nil, line...)
			if code := same.run(); code != exit.Done {
				t.Fatalf("the line ends %d\n%s%s", code, sayOf(same), same.told())
			}
			if pin, _ := same.sc.out.File(same.root, pinPath); !strings.Contains(pin, hash) {
				t.Errorf("the pin does not hold %s:\n%s", hash, pin)
			}
			moved, other := releasedInit(t, map[string]string{"changelog.json": "{}\n"}, line...)
			if code := moved.run(); code == exit.Done || moved.has(pinPath) || other == hash || !strings.Contains(moved.told(), "hash-mismatch") {
				t.Errorf("over a tag moved the line ends %d, want it refused by the hash and no pin\n%s%s", code, sayOf(moved), moved.told())
			}
		})
	}
}
