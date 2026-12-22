package root

import (
	"context"
	"errors"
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

// refusedListing is a listing an adapter refused, with the one line that mends it.
type refusedListing struct{ model.Refusal }

func (e refusedListing) Error() string { return e.Observed() }

// unlisted is a Medium whose sources' versions cannot be listed, for err.
type unlisted struct {
	port.Medium
	err error
}

func (m unlisted) Versions(context.Context, string) ([]string, []string, error) {
	return nil, nil, m.err
}

// TestInitOfAProjectSaysWhyAnSSHSourceNeedsItsVersionNamed: the versions of an
// ssh:// source that could not be listed end the run with the listing's own
// error, the line that mends it where the adapter gave one, what is true of a
// key only the agent holds, and the two ways round that, off a terminal; at
// one they are said before the version is asked for. A source of another kind
// is asked for its version as before. Planted failure: the listing's error
// dropped, so a person with an unknown host key is told of the agent alone.
func TestInitOfAProjectSaysWhyAnSSHSourceNeedsItsVersionNamed(t *testing.T) {
	t.Parallel()
	const (
		why  = "a key that only your ssh agent holds"
		ssh  = "ssh://git@example.test/demo.git"
		lost = "the host is not there"
		seen = "the host's key is not known"
		mend = "add the host's key to known_hosts"
	)
	r, err := model.NewRefusal(model.Refused, seen, nil, mend)
	if err != nil {
		t.Fatal(err)
	}
	unknown := refusedListing{r}
	for name, c := range map[string]struct {
		from    string
		err     error
		answers []string
		says    []string
	}{
		"a host that is not there":   {from: ssh, err: errors.New(lost), says: []string{lost, why}},
		"a refusal and its mend":     {from: ssh, err: unknown, says: []string{seen, mend, why}},
		"a refusal, at a terminal":   {from: ssh, err: unknown, answers: []string{"1.0.0", "", "n"}, says: []string{seen, mend, why}},
		"https, asked for as it was": {from: "https://example.test/demo.git", err: errors.New(lost)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := initProcess(t, nil, "--kind", "project", "--rulebook", "demo", "--from", c.from, "--parts", "core", "--kinds", "go")
			j.p.Config.CacheDir = fakeCache()
			j.p.Remote = func(string) (port.Remote, error) { return NoRemote{}, nil }
			j.p.Medium = func(string) (port.Medium, error) { return unlisted{Medium: NoMedium{}, err: c.err}, nil }
			if c.answers != nil {
				j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: c.answers})
			}
			code := j.run()
			all := strings.Join(strings.Fields(j.told()+sayOf(j)), " ")
			if c.answers == nil && code != exit.Usage {
				t.Errorf("exit %d, want %d\n%s", code, exit.Usage, all)
			}
			for _, want := range c.says {
				if !strings.Contains(all, want) {
					t.Errorf("the run lacks %q:\n%s", want, all)
				}
			}
			if c.says == nil && strings.Contains(all, why) {
				t.Errorf("the run speaks of the agent for %s:\n%s", c.from, all)
			}
			if got := strings.Contains(all, "--version") && strings.Contains(all, "clone"); c.says != nil && !got {
				t.Errorf("the run lacks a way round, --version or a clone:\n%s", all)
			}
			if asked := len(j.sc.out.Asked) > 0; asked != (c.answers != nil) {
				t.Errorf("the run asked %q, want a question only at a terminal", j.sc.out.Asked)
			}
		})
	}
}
