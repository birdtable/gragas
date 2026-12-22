package handbook_test

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/handbook"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session answers with the handbook it was given, and keeps what the run
// printed and how it ended.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         model.Handbook
	found       bool
	json        bool
	asked       []string
	said        []string
	documents   []any
	ended       []kit.Ending
}

func (s *session) Handbook(name string) (model.Handbook, bool, error) {
	s.asked = append(s.asked, name)
	return s.got, s.found, nil
}

func (s *session) End(e kit.Ending) int {
	s.ended = append(s.ended, e)
	return 0
}

func (s *session) Exit(int) error  { return nil }
func (s *session) JSON() bool      { return s.json }
func (s *session) Say(line string) { s.said = append(s.said, line) }
func (s *session) Document(v any)  { s.documents = append(s.documents, v) }

// end runs handbook with args and returns the one ending of the run.
func end(t *testing.T, s *session, args ...string) kit.Ending {
	t.Helper()
	c := handbook.New(s)
	c.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for a nil list
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.ended) != 1 {
		t.Fatalf("%v ended %d times, want once: %+v", args, len(s.ended), s.ended)
	}
	return s.ended[0]
}

// book is a handbook of two chapters.
func book() model.Handbook {
	return model.Handbook{Chapters: []model.HandbookChapter{{Name: "one", Title: "The first"}, {Name: "two", Title: "The second"}}}
}

// TestHandbookListsItsChapters: without a chapter the names and titles are
// listed. Risk: a chapter gragas carries cannot be found.
func TestHandbookListsItsChapters(t *testing.T) {
	t.Parallel()
	s := &session{got: book(), found: true}
	got := end(t, s)
	want := []model.Block{
		model.Heading{Text: "gragas handbook"},
		model.Table{Columns: []model.Column{{Title: "Chapter", Priority: 9}, {Title: "About", Priority: 7}},
			Rows: [][]string{{"one", "The first"}, {"two", "The second"}}},
	}
	if got.Word != model.Done || !reflect.DeepEqual(got.Lead, want) || !reflect.DeepEqual(s.asked, []string{""}) {
		t.Errorf("ended %s with %+v after asking %q, want %s with %+v", got.Word, got.Lead, s.asked, model.Done, want)
	}
}

// TestHandbookPrintsOneChapter: the chapter asked for is printed line by
// line. Risk: a reader gets the name and none of the text.
func TestHandbookPrintsOneChapter(t *testing.T) {
	t.Parallel()
	s := &session{found: true, got: model.Handbook{Chapters: []model.HandbookChapter{{Name: "two", Text: "first line\nsecond line"}}}}
	got := end(t, s, "two")
	if want := []string{"first line", "second line"}; got.Word != model.Done || !reflect.DeepEqual(s.said, want) {
		t.Errorf("ended %s and said %q, want %s and %q", got.Word, s.said, model.Done, want)
	}
}

// TestHandbookWithAnUnknownChapterIsUsage: the run ends as usage and lists
// the chapters there are.
func TestHandbookWithAnUnknownChapterIsUsage(t *testing.T) {
	t.Parallel()
	got := end(t, &session{got: book()}, "three")
	want := []model.Block{model.List{Items: []string{"one", "two"}}}
	if got.Word != model.Usage || !reflect.DeepEqual(got.Lead, want) {
		t.Errorf("ended %s with %+v, want %s with %+v", got.Word, got.Lead, model.Usage, want)
	}
}

// TestHandbookAnswersInJSONWithTheDocument: under --json the list and one
// chapter are each given as the document, and no text is printed beside it.
func TestHandbookAnswersInJSONWithTheDocument(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"one"}} {
		s := &session{got: book(), found: true, json: true}
		end(t, s, args...)
		if !reflect.DeepEqual(s.documents, []any{book()}) || len(s.said) != 0 {
			t.Errorf("%v: documents %+v and said %q, want the handbook alone", args, s.documents, s.said)
		}
	}
}
