package fetch_test

import (
	"context"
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

func (s *session) ApplyFlag() *bool                           { return &s.apply }
func (s *session) Applying() bool                             { return s.apply }
func (s *session) Fetch(context.Context) (model.Fetch, error) { return s.got, nil }
func (s *session) Data(any)                                   {}
func (s *session) Exit(int) error                             { return nil }

func (s *session) End(e kit.Ending) int {
	s.ended = e
	return 0
}

// TestAFirstPinSaysWhatItsHashWasHeldTo: the hash of a first pin is printed
// with what it was compared with: the fingerprint the release's tag states, or
// nothing, and then the line says to compare it with the publisher's. An
// answer that does not say is printed as one that compared nothing. Risk: a
// hash nothing was compared with reads as one held to the tag.
func TestAFirstPinSaysWhatItsHashWasHeldTo(t *testing.T) {
	t.Parallel()
	const (
		same    = "tag states the same fingerprint"
		nothing = "nothing was compared: compare the hash with the one the rulebook's publisher gives"
	)
	for name, c := range map[string]struct {
		held        model.FetchHeldTo
		says, lacks string
	}{
		"the tag":  {model.FetchHeldToTag, same, nothing},
		"nothing":  {model.FetchHeldToNothing, nothing, same},
		"not said": {"", nothing, same},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sum := "t2:" + strings.Repeat("a", 64)
			s := &session{got: model.Fetch{Pin: ".gragas/pin.json", Rulebook: "book", Version: "1.0.0", Source: "https://example.com/book",
				State: model.FetchFirst, Sum: sum, HeldTo: c.held}}
			cmd := fetch.New(s)
			cmd.SetArgs([]string{"--apply"})
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			if err := cmd.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{sum, "nothing was kept", "add the member above", c.says} {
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
