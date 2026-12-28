package source_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/source"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps the request the word hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which this test never reaches
	got         *model.NewSource
}

func (s *session) SourceNew(_ context.Context, _ kit.Cmd, r model.NewSource) int {
	s.got = &r
	return 0
}

func (s *session) Exit(int) error { return nil }

// TestSourceNewHandsTheRunWhatWasGiven: each flag lands in its field.
// Risk: a flag wired to the wrong field, so a source is written with its title
// for its locator.
func TestSourceNewHandsTheRunWhatWasGiven(t *testing.T) {
	t.Parallel()
	s := &session{}
	c := source.New(s)
	c.SetArgs([]string{"new", "--slug", "a", "--source-kind", "guide", "--title", "T", "--locator", "L", "--attribution", "W"})
	if err := c.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := model.NewSource{Slug: "a", Kind: "guide", Title: "T", Locator: "L", Attribution: "W"}
	if g := s.got; g == nil || g.Slug != want.Slug || g.Kind != want.Kind || g.Title != want.Title || g.Locator != want.Locator || g.Attribution != want.Attribution {
		t.Errorf("source new handed %+v", g)
	}
}
