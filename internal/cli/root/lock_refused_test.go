package root

import (
	"encoding/json"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestACommandOverAReleaseRefusedEndsRefused: waive, baseline, preset and
// preset --check in a project whose release has a tag that states another
// fingerprint, or a cached copy that changed, end refused with exit code 5, in
// words and in the document, with the next step that mends it. Over a release that is not in the cache they end not
// ready with exit code 4. None writes a file.
func TestACommandOverAReleaseRefusedEndsRefused(t *testing.T) {
	t.Parallel()
	const lock = ".gragas/lock.json"
	const hold = "hold .gragas/pin.json: content_hash to the content hash the maintainer of demo gives for release 1.0.0"
	set := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply"}
	zeros := "t2:" + strings.Repeat("0", 64)
	for name, args := range map[string][]string{
		"waive": {"waive", "std.errors.2", "--path", "internal/legacy", "--reason", "Old code.", "--waiver-kind", string(model.WaiverKinds()[0]),
			"--waiver-owner", "team-a", "--expiry", "2027-12-31"},
		"baseline":       {"baseline", "old-errors", "--rule", "std.errors.2", "--tool", "standin", "--count", "3", "--baseline-owner", "team-a", "--zero-by", "2027-12-31"},
		"preset":         {"preset"},
		"preset --check": {"preset", "--check"},
	} {
		for how, c := range map[string]struct {
			state      func(t *testing.T, w *porttest.World) // nil for a release not fetched
			word       model.Word
			code       int
			says, next string
		}{
			"another hash stated": {func(_ *testing.T, w *porttest.World) {
				w.SeedTag(lineFrom, "v1.0.0", strings.Repeat("ab", 20), porttest.TagMessage("demo", "1.0.0", zeros))
			}, model.Refused, exit.Refused, "hash-mismatch", hold},
			"a copy that changed": {func(t *testing.T, w *porttest.World) {
				t.Helper()
				held, err := w.Ports().Medium.Held(t.Context(), lineFrom, "1.0.0")
				if err != nil {
					t.Fatal(err)
				}
				w.Seed(string(held.Root), map[string]string{"planted.yaml": "x: 1\n"})
			}, model.Refused, exit.Refused, "the copy changed after it was fetched", "run gragas fetch --apply, or " + hold},
			"not fetched": {nil, model.NotReady, exit.NotReady, "is not in the releases cache", ""},
		} {
			for _, asJSON := range []bool{false, true} {
				title := name + "/" + how
				if asJSON {
					title += " --json"
				}
				t.Run(title, func(t *testing.T) {
					t.Parallel()
					j, _ := releasedInit(t, nil, set...)
					if code := j.run(); code != exit.Done {
						t.Fatalf("init ends %d\n%s", code, j.told())
					}
					pin, held := j.file(pinPath), j.file(lock)
					if c.state == nil {
						j, _ = releasedInit(t, nil)
					} else {
						c.state(t, j.sc.out)
					}
					j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin, lock: held})
					j.p.Args = args
					var out strings.Builder
					if asJSON {
						j.p.Args, j.p.Stdout = append(append([]string{}, args...), "--json"), &out
					}
					code := j.run()
					said := j.told() + sayOf(j) + out.String()
					if code != c.code || !strings.Contains(said, c.says) || !strings.Contains(said, c.next) {
						t.Fatalf("exit %d, want %d, %q and %q\n%s", code, c.code, c.says, c.next, said)
					}
					if j.file(pinPath) != pin || j.file(lock) != held || j.has(".gragas/waivers.json") || j.has(".gragas/baselines.json") {
						t.Error("a file was written")
					}
					if !asJSON {
						return
					}
					var r coreapi.Result
					if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
						t.Fatalf("%v in:\n%s", err, said)
					}
					if r.Ended != string(c.word) || r.Error == nil || r.Error.Kind != strings.ReplaceAll(string(c.word), " ", "-") || c.next != "" && r.Next != c.next {
						t.Errorf("the document ends %q, next %q, error %+v; want %q and next %q", r.Ended, r.Next, r.Error, c.word, c.next)
					}
				})
			}
		}
	}
}
