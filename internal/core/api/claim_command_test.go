package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// claimedCommand is a project whose pin claims go.errors.1 with a command, as
// verify approve reads it.
type claimedCommand struct {
	try, file, program, names string
	// pairs are laid over the release, by path below pairs/go.errors.1
	pairs map[string]string
	// at is where the rule's binding places the first pair's example
	at string
}

// listsOnePair is oneStandinRule whose rule lists its first example pair.
func listsOnePair(t *testing.T) func(string) string {
	t.Helper()
	return listsPairs(t, `{"number": 1}`)
}

// listsPairs is listsOnePair with the rule listing pairs.
func listsPairs(t *testing.T, pairs string) func(string) string {
	t.Helper()
	one := oneStandinRule(t)
	return func(book string) string {
		return strings.Replace(one(book), `"id": "go.errors.1",`, `"id": "go.errors.1", "pairs": [`+pairs+`],`, 1)
	}
}

// bundle lists the rule's pairs: the second where c holds one.
func (c claimedCommand) bundle(t *testing.T) func(string) string {
	t.Helper()
	listed := listsOnePair(t)
	if c.pairs["2/bad.go"] != "" {
		listed = listsPairs(t, `{"number": 1}, {"number": 2}`)
	}
	if c.at == "" {
		return listed
	}
	return func(book string) string {
		return strings.Replace(listed(book), `"key": "a",`, `"key": "a", "pair": 1, "pair_path": "`+c.at+`",`, 1)
	}
}

// read is the project's world, ports, ask and folder.
func (c claimedCommand) read(t *testing.T) (*porttest.World, port.Ports, coreapi.ProjectAsk, string) {
	t.Helper()
	var (
		world *porttest.World
		ports port.Ports
		ask   coreapi.ProjectAsk
		start string
	)
	release := map[string]string{}
	for at, text := range c.pairs {
		release["pairs/go.errors.1/"+at] = text
	}
	_, _, err := placedProject{
		release: release,
		own:     "d on\n", have: "d on\n", names: c.names, bundle: c.bundle(t),
		files:   map[string]string{"lint.yml": c.file},
		changes: `{"rule":"go.errors.1","by":{"tool":"ktlint","rule":"no-x"},"files":["lint.yml"],"try":` + c.try + `,"reason":"r"}`,
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			world, start = w, string(root)
			w.SeedClaimProgram("ktlint", c.program)
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
			return p
		},
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) { ports, ask = *p, *a },
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	return world, ports, ask, start
}

// shown is the one command verify approve shows of the project.
func (c claimedCommand) shown(t *testing.T) model.ClaimCommand {
	t.Helper()
	_, ports, ask, start := c.read(t)
	got, err := coreapi.ShowClaimCommands(t.Context(), ports, start, ".gragas/pin.json", ask)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("%d commands are shown", len(got))
	}
	return got[0]
}

// plainCommand is a claim's command as the tests start from it.
func plainCommand() claimedCommand {
	return claimedCommand{try: `["ktlint","-a b","{file}"]`, file: "x: 1\n", program: "/tools/ktlint"}
}

// TestEachClaimCommandHasItsOwnDigest: the digest is of named fields, so
// arguments cannot run into each other, and of the file's content and the
// program's place.
// Planted failure: two commands that differ by one of these share a digest.
func TestEachClaimCommandHasItsOwnDigest(t *testing.T) {
	t.Parallel()
	base := plainCommand().shown(t)
	if !base.Digest.CommandFormed() || base.Digest.Formed() || base.Program != "/tools/ktlint" || base.Approved {
		t.Fatalf("the command is shown as %+v", base)
	}
	if again := plainCommand().shown(t); again.Digest != base.Digest {
		t.Errorf("the same command has %s and %s", base.Digest, again.Digest)
	}
	apart, file, program := plainCommand(), plainCommand(), plainCommand()
	apart.try = `["ktlint","-a","b","{file}"]`
	file.file = "x: 2\n"
	program.program = "/other/ktlint"
	for what, c := range map[string]claimedCommand{"an argument split": apart, "the file changed": file, "the program moved": program} {
		if got := c.shown(t); got.Digest == base.Digest || !got.Digest.CommandFormed() {
			t.Errorf("%s: the digest is %q", what, got.Digest)
		}
	}
	placed, moved := plainCommand(), plainCommand()
	placed.at, moved.at = "src/a.go", ".ktlintrc"
	placed.pairs = map[string]string{"1/good.go": "good\n", "1/bad.go": "bad\n"}
	moved.pairs = placed.pairs
	if a, b := placed.shown(t), moved.shown(t); a.Digest == b.Digest {
		t.Errorf("the example's place moved: the digest is %q for both", a.Digest)
	}
}

// TestACommandTheNamesListHidesHasNoDigest: a yes is to all of a command, seen.
// Planted failure: a command with a hidden argument is given a digest.
func TestACommandTheNamesListHidesHasNoDigest(t *testing.T) {
	t.Parallel()
	c := plainCommand()
	c.names, c.try = "quuxname\n", `["ktlint","--for=quuxname","{file}"]`
	got := c.shown(t)
	if got.Digest != "" || got.Why == "" || strings.Contains(strings.Join(got.Try, " "), "quuxname") {
		t.Errorf("shown as %+v", got)
	}
}

// noDigest is a yes that names no digest.
const noDigest model.Digest = ""

// TestAnApprovalNeedsTheDigestShown: with no digest, or another, nothing is
// recorded.
// Planted failure: a yes is taken for a command that was not named by its digest.
func TestAnApprovalNeedsTheDigestShown(t *testing.T) {
	t.Parallel()
	w, ports, ask, start := plainCommand().read(t)
	for given, want := range map[model.Digest]error{
		noDigest: coreapi.ErrNoCommandDigest,
		model.Digest(model.CommandPrefix + "sha256:" + strings.Repeat("0", 64)): coreapi.ErrCommandDigest,
	} {
		_, err := coreapi.ApproveClaimCommand(t.Context(), ports, start, ".gragas/pin.json", ask, given)
		if !errors.Is(err, want) {
			t.Errorf("digest %q: %v", given, err)
		}
	}
	if got := w.Approvals(); len(got) != 0 {
		t.Errorf("recorded: %+v", got)
	}
}
