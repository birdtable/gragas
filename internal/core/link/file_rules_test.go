package link_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/port"
)

func TestTheFileQueryBindsThePathAndNeverWritesIt(t *testing.T) {
	t.Parallel()
	const hostile = `src/a'; DROP TABLE rules; --.ts`
	query, params := link.FileRules(hostile)
	if want := []any{hostile}; !reflect.DeepEqual(params, want) {
		t.Errorf("the bound values = %q, want %q", params, want)
	}
	if strings.Contains(query, "DROP") || strings.Count(query, "?") != 1 {
		t.Errorf("the query is %q, want one bound value and no text of the path", query)
	}
	if other, _ := link.FileRules("src/b.ts"); other != query {
		t.Errorf("another path makes another query: %q and %q", query, other)
	}
}

func TestTheFileQueryAsksAViewTheContextHandsOver(t *testing.T) {
	t.Parallel()
	query, _ := link.FileRules("src/a.ts")
	_, from, _ := strings.Cut(query, " FROM ")
	view, _, _ := strings.Cut(from, " ")
	if !slices.ContainsFunc(link.AppliesDefinitions(), func(d port.Definition) bool { return d.Name == view }) {
		t.Errorf("the query reads %q, which is no view of what applies", view)
	}
}
