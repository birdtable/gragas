package status_test

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/status"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session answers status with what it was given, and keeps how the run ended.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         model.ProjectStatus
	ended       []kit.Ending
}

func (s *session) Status(context.Context) (model.ProjectStatus, error) { return s.got, nil }

func (s *session) End(e kit.Ending) int {
	s.ended = append(s.ended, e)
	return 0
}

func (s *session) Exit(int) error { return nil }
func (s *session) JSON() bool     { return false }

// TestStatusDrawsHowFarTheRulesAreHeld: under the heading Rules the screen has
// the four counts of the last whole check, with each open rule and why, or the
// reason there is no count and the line that makes one, or that no rule
// applies.
//
// Risk: a count under another count's name, an open rule left out, or no word
// at all where there is no count. Planted: held and held in part changed over.
func TestStatusDrawsHowFarTheRulesAreHeld(t *testing.T) {
	t.Parallel()
	applying := []model.StatusGroup{{Rules: []model.StatusRule{{ID: "go.errors.1", Statement: "Wrap an error."}}}}
	counts := func(open ...model.StatusOpen) *model.StatusHolds {
		return &model.StatusHolds{Counts: &model.HoldsCounts{Held: 5, Half: 4, Reader: 3, Open: open}}
	}
	for name, c := range map[string]struct {
		groups []model.StatusGroup
		holds  *model.StatusHolds
		want   []model.Block
	}{
		"counts, two rules open": {
			applying,
			counts(model.StatusOpen{Rule: "go.errors.1", Why: "no tool is bound"}, model.StatusOpen{Rule: "go.errors.2", Why: "its tool did not run"}),
			[]model.Block{
				model.List{Items: []string{"held by a tool: 5", "held in part: 4", "a reader judges: 3", "open: 2"}},
				model.Table{
					Columns: []model.Column{{Title: "open rule", Priority: 9}, {Title: "why", Priority: 7}},
					Rows:    [][]string{{"go.errors.1", "no tool is bound"}, {"go.errors.2", "its tool did not run"}},
				},
			},
		},
		"counts, none open": {applying, counts(), []model.Block{
			model.List{Items: []string{"held by a tool: 5", "held in part: 4", "a reader judges: 3", "open: 0"}},
		}},
		"no counts": {applying, &model.StatusHolds{Reason: "not compared: it cannot be read"}, []model.Block{
			model.Note{Text: "How many rules hold is not compared: it cannot be read. Run gragas check."},
		}},
		"no rule applies": {nil, counts(), []model.Block{
			model.Note{Text: "No rule of the rulebook applies to these parts and kinds."},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &session{got: model.ProjectStatus{Groups: c.groups, Holds: c.holds}}
			cmd := status.New(s)
			cmd.SetArgs([]string{}) // never nil: cobra reads os.Args for a nil list
			if err := cmd.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(s.ended) != 1 || s.ended[0].Word != model.Done {
				t.Fatalf("ended %+v, want once, done", s.ended)
			}
			lead, at := s.ended[0].Lead, -1
			for i, b := range lead {
				if reflect.DeepEqual(b, model.Heading{Text: "Rules"}) {
					at = i
				}
			}
			if at < 0 || !reflect.DeepEqual(lead[at+1:], c.want) {
				t.Errorf("the lead is %+v\nwant under the heading Rules %+v", lead, c.want)
			}
		})
	}
}

// TestStatusRefusesAnEmptyRulebookFolder: --try-rulebook given an empty path is
// a usage error, never a run by the pinned release.
//
// Risk: an unset variable, and the release read without a word. Planted: the
// empty path taken as no flag.
func TestStatusRefusesAnEmptyRulebookFolder(t *testing.T) {
	t.Parallel()
	s := &session{}
	cmd := status.New(s)
	cmd.SetArgs([]string{"--try-rulebook", ""})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.ended) != 1 || s.ended[0].Word != model.Usage || s.ended[0].What != kit.RulebookEmpty {
		t.Errorf("ended %+v, want once, the usage error", s.ended)
	}
}
