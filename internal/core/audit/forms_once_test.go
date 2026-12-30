package audit_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWordReadAnywhereCountsOnceALine: a word that stands anywhere in a line has the tool pass over
// the line, so it is one exception a line for its kind however often it stands, in a line of one
// piece or of several. An ignore comment with an opening is a directive of its own each time, and
// two kinds on a line are two exceptions. Risk: a project's count of exceptions is too high, or a
// second directive on a line is hidden.
func TestAWordReadAnywhereCountsOnceALine(t *testing.T) {
	t.Parallel()
	form := func(kind, word string, after ...string) model.CommentForm {
		return model.CommentForm{Kind: kind, Words: []string{word}, After: after, Files: []string{"*"}}
	}
	tools := []audit.Counting{{Forms: []model.CommentForm{
		form("any", "pass:allow", audit.AfterAny),
		form("other", "also:allow", audit.AfterAny),
		form("open", "nolint", "//"),
	}}}
	long := strings.Repeat("x", 70<<10)
	for claim, c := range map[string]struct {
		text string
		want []int // the line of each row
	}{
		"two on one line":                     {`a := "pass:allow" // pass:allow`, []int{1}},
		"one on each of two lines":            {"pass:allow\npass:allow", []int{1, 2}},
		"two in two pieces of one line":       {"pass:allow " + long + " pass:allow", []int{1}},
		"a long line, then another":           {"pass:allow " + long + " pass:allow\npass:allow", []int{1, 2}},
		"two with an opening on one line":     {"a //nolint b //nolint", []int{1, 1}},
		"two kinds on one line, each twice":   {"pass:allow also:allow pass:allow also:allow", []int{1, 1}},
		"a kind read anywhere beside another": {"pass:allow //nolint pass:allow //nolint", []int{1, 1, 1}},
	} {
		rows, err := audit.CountForms(tools, "a.go", strings.NewReader(c.text))
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, r := range rows {
			got = append(got, r.Line)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: rows on lines %v, want %v", claim, got, c.want)
		}
	}
}
