package root

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// askCounter is a Medium that answers nothing and counts what a source is
// asked for: its versions, and a release fetched or held.
type askCounter struct {
	port.Medium
	n *atomic.Int32
}

func (c askCounter) Versions(ctx context.Context, from string) ([]string, []string, error) {
	c.n.Add(1)
	return c.Medium.Versions(ctx, from)
}

func (c askCounter) Release(ctx context.Context, from, version string) (model.Placed, error) {
	c.n.Add(1)
	return c.Medium.Release(ctx, from, version)
}

func (c askCounter) Held(ctx context.Context, from, version string) (model.Placed, error) {
	c.n.Add(1)
	return c.Medium.Held(ctx, from, version)
}

// TestInitOfAProjectJudgesTheSourceBeforeAnyRead: a source the pin would not
// take is refused before it is asked for its versions or a release, and its
// value is in nothing the run says or asks. One a pin written by hand names is
// refused with that pin.
func TestInitOfAProjectJudgesTheSourceBeforeAnyRead(t *testing.T) {
	t.Parallel()
	const from = "https://u:hunter2@example.test/demo.git"
	hand := map[string]string{pinPath: `{"content_hash":"t2:` + strings.Repeat("ab", 32) + `","format":1,"rulebook":"demo","source":"` + from +
		`","tags":["part:base"],"version":"0.8.0"}` + "\n"}
	const refused = "source holds"
	for name, c := range map[string]struct {
		files         map[string]string
		args, answers []string
		code          int
		says          string
	}{
		"answered":                  {answers: []string{"demo", from, "1.0.0", "", "core", "go", "n"}, code: exit.Usage, says: refused},
		"no version":                {args: []string{"--rulebook", "demo", "--from", from, "--parts", "core"}, code: exit.Usage, says: refused},
		"no version and no name":    {args: []string{"--from", from}, code: exit.Usage, says: refused},
		"no version, at a terminal": {args: []string{"--from", from}, answers: []string{"demo", "1.0.0", "", "core", "go", "n"}, code: exit.Usage, says: refused},
		"a pin by hand":             {files: hand, code: exit.NotReady, says: "already pinned"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := initProcess(t, c.files, append([]string{"--kind", "project"}, c.args...)...)
			var asked atomic.Int32
			j.p.Config.CacheDir = fakeCache()
			j.p.Remote = func(string) (port.Remote, error) { return NoRemote{}, nil }
			j.p.Medium = func(string) (port.Medium, error) { return askCounter{Medium: NoMedium{}, n: &asked}, nil }
			if c.answers != nil {
				j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: c.answers})
			}
			code := j.run()
			all := j.told() + sayOf(j) + strings.Join(j.sc.out.Asked, "\n")
			if code != c.code || !strings.Contains(all, c.says) {
				t.Errorf("exit %d, want %d and %q said\n%s", code, c.code, c.says, all)
			}
			if asked.Load() != 0 {
				t.Errorf("the source was asked %d times, want never", asked.Load())
			}
			if strings.Contains(all, "hunter2") {
				t.Errorf("the run says the source's value:\n%s", all)
			}
		})
	}
}
