package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAPanicWithALoginInItIsNotShown: wherever the address stands in the
// text, the whole message gives way to the sentence; any other is as raised.
func TestAPanicWithALoginInItIsNotShown(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"alone":                  "https://made-up:made-up@example.invalid/x",
		"a user and no password": "open ssh://made-up@example.invalid: refused",
		"in quotes":              `Get "https://made-up:made-up@example.invalid": refused`,
		"a plain link first":     "from https://example.invalid to (https://made-up:made-up@example.invalid)",
		"after a name":           "url=https://made-up:made-up@example.invalid",
		"on a second line":       "it failed\nat:https://made-up:made-up@example.invalid",
		"one slash":              "https:/made-up:made-up@example.invalid",
		"after digits":           "1.https://made-up:made-up@example.invalid",
	} {
		if got := panicSaid(text); got != loginNotShown {
			t.Errorf("%s: said %q, want the sentence", name, got)
		}
	}
	for name, text := range map[string]string{
		"no address":          "index out of range [3] with length 2",
		"an address":          "open https://example.invalid/a@b: refused",
		"a port in quotes":    `Get "https://example.invalid:8080": refused`,
		"a mail name":         "no author made-up@example.invalid",
		"a colon and a slash": ":/ is not a name",
	} {
		if got := panicSaid(text); got != text {
			t.Errorf("%s: said %q, want it as raised", name, got)
		}
	}
}

// sweepRaises is a file journal whose forget panics with a made-up login.
type sweepRaises struct{ port.FileJournal }

func (sweepRaises) Forget(model.Root, string) error {
	panic("fetch https://made-up:made-up@example.invalid/x failed")
}

// TestALoginInAPanicReachesNeitherStreamNorRecord: the trace's first line,
// the closing sentence, error.msg and the run's record all say the sentence.
func TestALoginInAPanicReachesNeitherStreamNorRecord(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{"text": {"--apply"}, "json": {"--apply", "--json"}} {
		runs := &panicRuns{}
		_, sc, out := cacheRun(t.Context(), t, world(t), func(p *Process) {
			runs.inner, p.Runs, p.World.FileJournal = p.Runs, runs, sweepRaises{p.World.FileJournal}
		}, args...)
		if runs.opened == nil {
			t.Fatalf("%s: no run record was opened", name)
		}
		diag := strings.Join(sc.diag.Said, "\n")
		for place, got := range map[string]string{"stdout": sc.output() + out.String(), "stderr": diag, "the record": runs.opened.what} {
			if strings.Contains(got, "made-up") || !strings.Contains(got, loginNotShown) {
				t.Errorf("%s: %s holds %q; want the sentence and no login", name, place, got)
			}
		}
		if !strings.Contains(diag, "goroutine") {
			t.Errorf("%s: the trace of functions is gone:\n%s", name, diag)
		}
	}
}
