package fetch_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/fetch"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session answers fetch --apply with got, and keeps how the run ended.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         model.Fetch
	apply       bool
	ended       kit.Ending
}

func (s *session) ApplyFlag() *bool                               { return &s.apply }
func (s *session) Applying() bool                                 { return s.apply }
func (s *session) Fetch(context.Context) (model.Fetch, error)     { return s.got, nil }
func (s *session) FetchPlan(context.Context) (model.Fetch, error) { return s.got, nil }
func (s *session) Change(verb, what string) string                { return verb + " " + what }
func (s *session) Data(any)                                       {}
func (s *session) Exit(int) error                                 { return nil }

func (s *session) End(e kit.Ending) int {
	s.ended = e
	return 0
}

// TestABumpedPinsReleaseIsSaidAsHeldOrNot: a run says of the release a bumped
// pin names whether it matched what its tag states, or could not be held and
// was not kept. Risk: a release nothing was compared with reads as one held to
// its tag.
func TestABumpedPinsReleaseIsSaidAsHeldOrNot(t *testing.T) {
	t.Parallel()
	const (
		held = "matches what its tag states"
		not  = "it could not be held, and this run kept nothing of it"
	)
	for name, c := range map[string]struct {
		state       model.FetchState
		says, lacks string
	}{
		"held": {model.FetchPlaced, held, not},
		"not":  {model.FetchFirst, not, held},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sum := "t2:" + strings.Repeat("a", 64)
			s := &session{got: model.Fetch{Pin: ".gragas/pin.json", Rulebook: "book", Version: "1.0.0", Source: "https://example.com/book",
				State: model.FetchHeld, ContentHash: sum, Sum: sum, Pinned: &model.FetchPinned{Version: "1.1.0", State: c.state}}}
			cmd := fetch.New(s)
			cmd.SetArgs([]string{"--apply"})
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			if err := cmd.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"release 1.0.0 of book", "The pin names release 1.1.0", c.says} {
				if !strings.Contains(s.ended.What, want) {
					t.Errorf("What = %q, want it to say %q", s.ended.What, want)
				}
			}
			if s.ended.Word != model.Done || strings.Contains(s.ended.What, c.lacks) {
				t.Errorf("ended %q, %q, want %q without %q", s.ended.Word, s.ended.What, model.Done, c.lacks)
			}
		})
	}
}

// TestAPinOfSeveralIsSaidReleaseByRelease: a run says what it did for each
// rulebook of the pin, warns of each one's withdrawal, and plans a fetch for
// a later one when the first is held. Risk: the first's answer reads as the
// run's.
func TestAPinOfSeveralIsSaidReleaseByRelease(t *testing.T) {
	t.Parallel()
	one := model.Fetch{Pin: ".gragas/pin.json", Rulebook: "book", Version: "1.0.0", Source: "https://example.com/book",
		State: model.FetchHeld, ContentHash: "t2:" + strings.Repeat("a", 64)}
	two := one
	two.Rulebook, two.State = "other", model.FetchMissing
	two.Withdrawn = &model.FetchWithdrawn{Release: &model.FetchWithdrawal{Reason: "bad rule", Date: "2026-11-20"}}
	got := one
	got.Further = []model.Fetch{two}
	for name, apply := range map[string]bool{"planned": false, "applied": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &session{got: got}
			cmd := fetch.New(s)
			args := []string{}
			if apply {
				args = []string{"--apply"}
			}
			cmd.SetArgs(args)
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			if err := cmd.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			said := s.ended.What + fmt.Sprintf("%v", s.ended.Lead)
			want := []string{"release 1.0.0 of other", "into the releases cache"}
			if apply {
				want = []string{"release 1.0.0 of book", "release 1.0.0 of other", "warning: release 1.0.0 of other is withdrawn"}
			}
			for _, w := range want {
				if !strings.Contains(said, w) {
					t.Errorf("the run says %q, want it to say %q", said, w)
				}
			}
		})
	}
}
