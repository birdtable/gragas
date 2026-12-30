package tags_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/tags"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps each call the command makes.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	called      []call
}

type call struct {
	tag    string
	remove bool
}

func (s *session) TagSuggestions(context.Context) (model.TagSuggestions, error) {
	return model.TagSuggestions{}, nil
}
func (s *session) Tags(_ context.Context, _ kit.Cmd, tag string, remove bool) int {
	s.called = append(s.called, call{tag, remove})
	return 0
}

func (s *session) Exit(int) error { return nil }

// TestAddAndRemoveGiveTheRunTheirTagAndDirection: each of the two hands the
// run the tag typed and which way it goes, and a line with no tag or with two
// reaches nothing.
//
// Risk: remove run as add, which puts in the pin the tag a person asked out.
// Planted: the two directions changed over.
func TestAddAndRemoveGiveTheRunTheirTagAndDirection(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		want []call
	}{
		"add":      {[]string{"add", "kind:service"}, []call{{"kind:service", false}}},
		"remove":   {[]string{"remove", "kind:service", "--apply"}, []call{{"kind:service", true}}},
		"no tag":   {[]string{"add"}, nil},
		"two tags": {[]string{"remove", "kind:service", "part:go"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &session{}
			cmd := tags.New(s)
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs(c.args)
			err := cmd.ExecuteContext(t.Context())
			if (err != nil) != (c.want == nil) {
				t.Errorf("error %v", err)
			}
			if !slices.Equal(s.called, c.want) {
				t.Errorf("calls %v, want %v", s.called, c.want)
			}
		})
	}
}
