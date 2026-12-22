package docs_test

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/docs"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session answers an export with what it was given, and keeps how the run
// ended.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         model.DocsExport
	err         error
	asked       []string
	ended       []kit.Ending
}

func (s *session) DocsExport(_ context.Context, profile, out string) (model.DocsExport, error) {
	s.asked = append(s.asked, profile+" "+out)
	return s.got, s.err
}

func (s *session) End(e kit.Ending) int {
	s.ended = append(s.ended, e)
	return 0
}

func (s *session) Exit(int) error                { return nil }
func (s *session) JSON() bool                    { return false }
func (s *session) Line([]string) (string, error) { return "", nil }

// end runs docs with args and returns the one ending of the run.
func end(t *testing.T, s *session, args ...string) kit.Ending {
	t.Helper()
	c := docs.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.ended) != 1 {
		t.Fatalf("%v ended %d times, want once: %+v", args, len(s.ended), s.ended)
	}
	return s.ended[0]
}

// whole is a command line with both of its flags.
func whole() []string { return []string{"--profile", "markdown", "--out", "pages"} }

// TestDocsListsWhatTheExportFoundAndKept: the findings, the edited files that
// were replaced and the old ones that stay each stand under their heading
// above the closing word, and an export with none of them lists nothing.
// Risk: a page edited by hand is replaced and the run does not name it.
func TestDocsListsWhatTheExportFoundAndKept(t *testing.T) {
	t.Parallel()
	full := &session{got: model.DocsExport{Word: model.Findings,
		Findings: []model.Finding{{Entity: "go.errors.1", Msg: "has no page"}},
		Edited:   []string{"a.md"}, Left: []string{"b.md"}}}
	want := []model.Block{
		model.Heading{Text: "Findings"},
		model.Table{Columns: []model.Column{{Title: "about", Priority: 9}, {Title: "what is wrong", Priority: 9}},
			Rows: [][]string{{"go.errors.1", "has no page"}}},
		model.Heading{Text: "Replaced, though edited by hand"}, model.List{Items: []string{"a.md"}},
		model.Heading{Text: "Left, because edited by hand"}, model.List{Items: []string{"b.md"}},
	}
	if got := end(t, full, whole()...); got.Word != model.Findings || !reflect.DeepEqual(got.Lead, want) {
		t.Errorf("ended %s with %+v, want %s with %+v", got.Word, got.Lead, model.Findings, want)
	}
	if got := end(t, &session{got: model.DocsExport{Word: model.Done}}, whole()...); len(got.Lead) != 0 {
		t.Errorf("an export with nothing to name lists %+v", got.Lead)
	}
}

// TestDocsEndsByWhatTheExportAnswered: a wrong --out ends as usage, a
// rulebook that is not ready as not ready, and an export that ran as done
// with its counts. Risk: a run that exported nothing closes as done.
func TestDocsEndsByWhatTheExportAnswered(t *testing.T) {
	t.Parallel()
	wrongOut := fmt.Errorf("%w: pages", coreapi.ErrDocsOut)
	notReady := fmt.Errorf("the profile: %w", coreapi.ErrNotReady)
	for name, c := range map[string]struct {
		s    *session
		word model.Word
		what string
	}{
		"a wrong --out": {&session{err: wrongOut}, model.Usage, wrongOut.Error()},
		"not ready":     {&session{err: notReady}, model.NotReady, coreapi.Reason(notReady)},
		"done": {&session{got: model.DocsExport{Word: model.Done, Rules: 2, Written: []string{"a.md", "b.md", "c.md"}, Removed: []string{"d.md"}}},
			model.Done, "2 rules exported, 3 files written, 1 removed"},
	} {
		if got := end(t, c.s, whole()...); got.Word != c.word || got.What != c.what {
			t.Errorf("%s: ended %s %q, want %s %q", name, got.Word, got.What, c.word, c.what)
		}
	}
}

// TestDocsWithoutItsTwoFlagsIsUsage: without --profile or --out the run ends
// as usage and no export is asked for.
func TestDocsWithoutItsTwoFlagsIsUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--out", "pages"}, {"--profile", "markdown"}} {
		s := &session{}
		if got := end(t, s, args...); got.Word != model.Usage || len(s.asked) != 0 {
			t.Errorf("%v: ended %s, asked %v; want %s and no export", args, got.Word, s.asked, model.Usage)
		}
	}
}
