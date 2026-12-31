package switchcmd_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	switchcmd "github.com/birdtable/gragas/internal/cli/cmd/switch"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         *model.SwitchRulebook
	confirmed   string
	ended       *kit.Ending
	apply       bool
}

func (s *session) Switch(_ context.Context, _ kit.Cmd, r model.SwitchRulebook, confirmed string) int {
	s.got, s.confirmed = &r, confirmed
	return 0
}

func (s *session) End(e kit.Ending) int {
	s.ended = &e
	return 0
}

func (s *session) Exit(int) error { return nil }

func (s *session) ApplyFlag() *bool { return &s.apply }

func exec(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := switchcmd.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(context.Background())
}

// TestSwitchHandsTheRunTheReleaseAndTheName: each word lands where the run reads
// it, and a --confirm not given is empty, so the run asks or declines.
//
// Risk: --confirm read as the rulebook, so a run confirms itself.
func TestSwitchHandsTheRunTheReleaseAndTheName(t *testing.T) {
	t.Parallel()
	const from, hash = "https://example.test/globex.git", "t2:aa"
	s := &session{}
	if err := exec(t, s, "globex", "2.0.0", "--from", from, "--content-hash", hash, "--publisher", "a", "--publisher", "b", "--confirm", "acme", "--apply"); err != nil {
		t.Fatal(err)
	}
	if s.got == nil || s.got.Rulebook != "globex" || s.got.Version != "2.0.0" || s.got.Source != from || s.got.ContentHash != hash ||
		!slices.Equal(s.got.Publishers, []string{"a", "b"}) || s.confirmed != "acme" || !s.apply {
		t.Fatalf("handed %+v confirmed %q, apply %v", s.got, s.confirmed, s.apply)
	}
	s = &session{}
	if err := exec(t, s, "globex", "2.0.0", "--from", from, "--content-hash", hash); err != nil {
		t.Fatal(err)
	}
	if s.got == nil || len(s.got.Publishers) != 0 || s.confirmed != "" || s.apply {
		t.Fatalf("with no more flags handed %+v confirmed %q, apply %v; want none", s.got, s.confirmed, s.apply)
	}
}

// TestSwitchNeedsTheSourceAndTheHash: a switch without the source or the hash of
// the release, or with one given empty, is a usage error that names the flag, and
// the run is never reached.
//
// Risk: a release read from a place nobody named, or held to no hash.
func TestSwitchNeedsTheSourceAndTheHash(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		says string
	}{
		"neither":         {nil, "switch needs --from and --content-hash"},
		"no source":       {[]string{"--content-hash", "t2:aa"}, "switch needs --from"},
		"no hash":         {[]string{"--from", "/versions"}, "switch needs --content-hash"},
		"an empty source": {[]string{"--from", "", "--content-hash", "t2:aa"}, "--from is empty: "},
		"an empty hash":   {[]string{"--from", "/versions", "--content-hash", ""}, "--content-hash is empty: "},
	} {
		s := &session{}
		if err := exec(t, s, append([]string{"globex", "2.0.0", "--confirm", "globex", "--apply"}, c.args...)...); err != nil {
			t.Fatal(err)
		}
		if s.got != nil || s.ended == nil || s.ended.Word != model.Usage || !strings.HasPrefix(s.ended.What, c.says) || s.ended.Next != "gragas switch --help" {
			t.Errorf("%s: run reached %v, ended %+v; want a usage error saying %q", name, s.got != nil, s.ended, c.says)
		}
	}
}

// TestSwitchTakesARulebookAndAVersion: any other number of words is a usage
// error and the run is never reached.
//
// Risk: a version left out and the newest release taken.
func TestSwitchTakesARulebookAndAVersion(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"globex"}, {"globex", "2.0.0", "2.1.0"}} {
		s := &session{}
		if err := exec(t, s, append(args, "--from", "/versions", "--content-hash", "t2:aa")...); err == nil || s.got != nil || s.ended != nil {
			t.Errorf("switch %q: err %v, run reached %v; want a usage error and no run", args, err, s.got != nil)
		}
	}
}

// TestSwitchHandsTheRunEachPairOfSame: --same repeats, each old=new one pair,
// and one with a side left out is a usage error before the run.
//
// Risk: half a pair read as a rule paired with nothing.
func TestSwitchHandsTheRunEachPairOfSame(t *testing.T) {
	t.Parallel()
	args := []string{"globex", "2.0.0", "--from", "/versions", "--content-hash", "t2:aa"}
	s := &session{}
	if err := exec(t, s, append(args, "--same", "a.1=g.1", "--same", "a.2=g.2")...); err != nil {
		t.Fatal(err)
	}
	if want := []model.PinPair{{Old: "a.1", New: "g.1"}, {Old: "a.2", New: "g.2"}}; s.got == nil || !slices.Equal(s.got.Same, want) {
		t.Fatalf("handed %+v, want the pairs %+v", s.got, want)
	}
	for _, pair := range []string{"a.1", "a.1=", "=g.1"} {
		s = &session{}
		if err := exec(t, s, append(args, "--same", pair)...); err != nil {
			t.Fatal(err)
		}
		if s.got != nil || s.ended == nil || s.ended.Word != model.Usage || !strings.HasPrefix(s.ended.What, "--same takes") {
			t.Errorf("--same %s: run reached %v, ended %+v; want a usage error", pair, s.got != nil, s.ended)
		}
	}
}
