package root

import (
	"context"
	"errors"
	"fmt"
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
	hand := map[string]string{pinPath: `{"format":1,"rulebook":"demo","source":"` + from +
		`","tags":["part:base"],"version":"0.8.0"}` + "\n"}
	const refused = "source holds"
	hashed := map[string]string{pinPath: `{"content_hash":"t2:aa","format":1,"rulebook":"demo","source":"/src/demo","tags":["part:base"],"version":"0.8.0"}` + "\n"}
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
		"a pin that holds its hash": {files: hashed, code: exit.NotReady, says: "take content_hash out"},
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

// TestInitWithNoVersionHidesAListedNameInARefusedHash: a typed hash that is
// refused before the source is asked for its newest version is said with the
// names list laid on it whole, before it is cut.
//
// Risk: a listed name typed as a hash is shown.
func TestInitWithNoVersionHidesAListedNameInARefusedHash(t *testing.T) {
	t.Parallel()
	hash := "t2:" + strings.Repeat("a", 66) + " zorbquux quux"
	j := initProcess(t, nil, "--kind", "project", "--rulebook", "demo", "--from", "/src/demo", "--parts", "core", "--content-hash", hash)
	var asked atomic.Int32
	j.p.Config.CacheDir = fakeCache()
	j.p.Remote = func(string) (port.Remote, error) { return NoRemote{}, nil }
	j.p.Medium = func(string) (port.Medium, error) { return askCounter{Medium: NoMedium{}, n: &asked}, nil }
	j.sc.out.SeedOutside(namesAt(), "^zorbquux quux$\n")
	j.p.Config.NamesFile = namesAt()
	code := j.run()
	all := j.told() + sayOf(j)
	if code != exit.Usage || !strings.Contains(all, "which is no content hash") || strings.Contains(all, "zorbquux") || asked.Load() != 0 {
		t.Errorf("exit %d, the source asked %d times; want %d, never asked, the hash refused and the name hidden:\n%s", code, asked.Load(), exit.Usage, all)
	}
}

// TestInitOfAProjectHidesALoginAndAListedNameInAListingError: the error of an
// https source that could not be listed is said with a login and a listed name
// in it hidden and the rest as it is, off a terminal and at one.
//
// Risk: the error, or the warning, is said around the mask.
func TestInitOfAProjectHidesALoginAndAListedNameInAListingError(t *testing.T) {
	t.Parallel()
	for name, answers := range map[string][]string{"off a terminal": nil, "at a terminal": {"1.0.0", "", "n"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := initProcess(t, nil, "--kind", "project", "--rulebook", "demo", "--from", "https://example.test/demo.git", "--parts", "core", "--kinds", "go")
			j.p.Config.CacheDir = fakeCache()
			j.p.Remote = func(string) (port.Remote, error) { return NoRemote{}, nil }
			j.p.Medium = func(string) (port.Medium, error) {
				return unlisted{Medium: NoMedium{}, err: errors.New(loginSaid + " by zorbquux")}, nil
			}
			j.sc.out.SeedOutside(namesAt(), "zorbquux\n")
			j.p.Config.NamesFile = namesAt()
			if answers != nil {
				j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: answers})
			}
			j.run()
			all := strings.Join(strings.Fields(j.told()+sayOf(j)), " ")
			if !strings.Contains(all, "could not be listed") || !strings.Contains(all, "refused") {
				t.Errorf("the run lacks the listing's error:\n%s", all)
			}
			if strings.Contains(all, "zq12pw") || strings.Contains(all, "zorbquux") {
				t.Errorf("the run says the login or the listed name:\n%s", all)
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

// TestInitOfAProjectSaysWhyAnSSHSourceNeedsItsVersionNamed: the versions of a
// source that could not be listed end the run with the listing's own error and
// the line that mends it where the adapter gave one, off a terminal; at one
// they are said before the version is asked for. An ssh:// source adds what is
// true of a key only the agent holds, and the two ways round that, unless the
// host was merely late. Planted failure: the listing's error dropped, so a
// person is told that --version has a wrong form, or of the agent alone.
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
	const again = "run it again, or name the version with --version"
	late := fmt.Errorf("run r-1: %w", port.ErrListingLate)
	const tardy = "did not list its versions in time"
	for name, c := range map[string]struct {
		from    string
		err     error
		answers []string
		says    []string
	}{
		"a host that is not there":   {from: ssh, err: errors.New(lost), says: []string{lost, why}},
		"a refusal and its mend":     {from: ssh, err: unknown, says: []string{seen, mend, why}},
		"a refusal, at a terminal":   {from: ssh, err: unknown, answers: []string{"1.0.0", "", "n"}, says: []string{seen, mend, why}},
		"https":                      {from: "https://example.test/demo.git", err: errors.New(lost), says: []string{lost, "--version"}},
		"https, at a terminal":       {from: "https://example.test/demo.git", err: errors.New(lost), answers: []string{"1.0.0", "", "n"}, says: []string{lost}},
		"https, late":                {from: "https://example.test/demo.git", err: late, says: []string{tardy, again}},
		"https, late, at a terminal": {from: "https://example.test/demo.git", err: late, answers: []string{"1.0.0", "", "n"}, says: []string{tardy}},
		"ssh, late":                  {from: ssh, err: late, says: []string{tardy, again}},
		"ssh, late, at a terminal":   {from: ssh, err: late, answers: []string{"1.0.0", "", "n"}, says: []string{tardy}},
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
			agent := c.from == ssh && !errors.Is(c.err, port.ErrListingLate)
			if got := strings.Contains(all, why); got != agent {
				t.Errorf("the run speaks of the agent: %v, want %v for %s\n%s", got, agent, c.from, all)
			}
			if got := strings.Contains(all, "--version") && strings.Contains(all, "clone"); agent && !got {
				t.Errorf("the run lacks a way round, --version or a clone:\n%s", all)
			}
			if asked := len(j.sc.out.Asked) > 0; asked != (c.answers != nil) {
				t.Errorf("the run asked %q, want a question only at a terminal", j.sc.out.Asked)
			}
		})
	}
}

// TestInitOfAProjectJudgesItsAddressFirst: an address with an @ that is not
// the plain user's of an ssh:// URL is refused before its source is asked for
// anything, with a version and without one, planned, applied and as JSON, and
// the refusal names the fault alone. Planted failure: the address not judged.
func TestInitOfAProjectJudgesItsAddressFirst(t *testing.T) {
	t.Parallel()
	const one, two = "kumquat", "parsnip"
	for name, from := range map[string]string{
		"https":                          "https://someone:" + one + "-" + two + "@host.example/r",
		"https, a slash in it":           "https://someone:" + one + "/" + two + "@host.example/r",
		"https, a slash and no user":     "https://" + one + "/" + two + "@host.example/r",
		"ssh":                            "ssh://someone:" + one + "-" + two + "@host.example/r",
		"ssh, a slash in it":             "ssh://someone:" + one + "/" + two + "@host.example/r",
		"one slash":                      "https:/someone:" + one + "-" + two + "@host.example/r",
		"one slash, a slash in it":       "https:/someone:" + one + "/" + two + "@host.example/r",
		"backslashes":                    `https:\\someone:` + one + "-" + two + `@host.example\r`,
		"backslashes, a slash in it":     `https:\\someone:` + one + "/" + two + `@host.example\r`,
		"no slash":                       "https:someone:" + one + "-" + two + "@host.example/r",
		"no scheme":                      "someone:" + one + "/" + two + "@host.example/r",
		"no colon after the scheme":      "https//someone:" + one + "-" + two + "@host.example/r",
		"one slash, a query":             "https:/host.example/r?token=" + one + "-" + two,
		"a user of another scheme's":     "http://" + one + "-" + two + "@host.example/r",
		"a second @ after an ssh user's": "ssh://git@" + one + "/" + two + "@host.example/r",
	} {
		for how, more := range map[string][]string{
			"no version":       nil,
			"no version, json": {"--json"},
			"a version":        {"--version", "1.0.0"},
			"applied":          {"--version", "1.0.0", "--content-hash", "t2:" + strings.Repeat("ab", 32), "--apply"},
			"applied, json":    {"--version", "1.0.0", "--apply", "--json"},
		} {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				j := initProcess(t, nil, append([]string{"--kind", "project", "--rulebook", "demo", "--from", from, "--parts", "core"}, more...)...)
				var asked atomic.Int32
				j.p.Config.CacheDir = fakeCache()
				j.p.Remote = func(string) (port.Remote, error) { return NoRemote{}, nil }
				j.p.Medium = func(string) (port.Medium, error) { return askCounter{Medium: NoMedium{}, n: &asked}, nil }
				var out strings.Builder
				j.p.Stdout = &out
				code := j.run()
				all := j.told() + sayOf(j) + out.String()
				if code != exit.Usage || !strings.Contains(all, "source holds") && !strings.Contains(all, "source names a user") {
					t.Errorf("exit %d, want %d and the source refused\n%s", code, exit.Usage, all)
				}
				if asked.Load() != 0 {
					t.Errorf("the source was asked %d times, want never", asked.Load())
				}
				if strings.Contains(all, one) || strings.Contains(all, two) {
					t.Errorf("the run says a part of it:\n%s", all)
				}
			})
		}
	}
}

// TestInitOfARulebookReadsNoFrom: --from is a project's, so the rulebook
// form's lines and files hold none, planned, applied, as JSON or refused.
// Planted failure: from not in the list of flags the form has no use for.
func TestInitOfARulebookReadsNoFrom(t *testing.T) {
	t.Parallel()
	const one, two = "kumquat", "parsnip"
	for form, from := range map[string]string{
		"no slash in it": "https://someone:" + one + "-" + two + "@host.example/r",
		"a slash in it":  "https://someone:" + one + "/" + two + "@host.example/r",
	} {
		for how, c := range map[string]struct {
			more []string
			code int
		}{
			"planned":        {[]string{"--name", "demo", "--owner", "team-a"}, exit.Declined},
			"planned, json":  {[]string{"--name", "demo", "--owner", "team-a", "--json"}, exit.Declined},
			"applied":        {[]string{"--name", "demo", "--owner", "team-a", "--apply"}, exit.Done},
			"applied, json":  {[]string{"--name", "demo", "--owner", "team-a", "--apply", "--json"}, exit.Done},
			"no name":        {nil, exit.Usage},
			"no owner":       {[]string{"--name", "demo"}, exit.Usage},
			"a bad import":   {[]string{"--name", "demo", "--owner", "team-a", "--import", "x"}, exit.Usage},
			"a refused form": {[]string{"--name", "Not A Slug", "--owner", "team-a", "--json"}, exit.Usage},
		} {
			t.Run(form+"/"+how, func(t *testing.T) {
				t.Parallel()
				j := initProcess(t, nil, append([]string{"--kind", "rulebook", "--from", from}, c.more...)...)
				var out strings.Builder
				j.p.Stdout = &out
				if code := j.run(); code != c.code {
					t.Errorf("exit %d, want %d\n%s", code, c.code, j.told())
				}
				all := j.told() + sayOf(j) + out.String()
				files, err := j.p.World.Tree.List(j.root, "", model.Every)
				if err != nil || j.has("history.jsonl") != (c.code == exit.Done) {
					t.Errorf("the folder holds %v, %v; want a history only once applied", files, err)
				}
				for _, f := range files {
					all += "\n" + f.Path + ": " + j.file(f.Path)
				}
				if strings.Contains(all, one) || strings.Contains(all, two) {
					t.Errorf("the run says or writes a part of it:\n%s", all)
				}
			})
		}
	}
}
