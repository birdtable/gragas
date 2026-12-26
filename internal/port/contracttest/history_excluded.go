package contracttest

import (
	"context"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// excluder is History's capability Excluded, which a caller tests for by
// type assertion (port.History).
type excluder interface {
	Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) ([]string, error)
	ExcludedEach(ctx context.Context, root model.Root, folder string, texts [][]byte, fold bool) ([]model.Match, error)
}

// historyExcluded holds Excluded and ExcludedEach to the index's files that patterns leave
// out from the folder they are read in.
func historyExcluded(t *testing.T, h port.History, root model.Root) {
	t.Helper()
	x, ok := h.(excluder)
	if !ok {
		t.Fatalf("the History %T does not match files against patterns (History.Excluded, ExcludedEach)", h)
	}
	t.Run("patterns leave out the files of the index git would, from their folder", func(t *testing.T) {
		for _, c := range []struct {
			folder, patterns string
			want             []string
		}{
			{"", "*.TXT\n", []string{"new.txt"}},
			{"", "# README\n\nempty\n", []string{"empty"}},
			{"", "*\n!README\n", []string{"empty", "ln", "new.txt", "rules/a.yaml"}},
			{"", "rules/\n", []string{"rules/a.yaml"}},
			{"rules", "/a.yaml\n", []string{"rules/a.yaml"}},
			{"", "/a.yaml\n", []string{}},
			{"", "sub\nside.txt\n", []string{}},
		} {
			if got, err := x.Excluded(t.Context(), root, c.folder, []byte(c.patterns), true); err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("Excluded(%q, %q) = %q, %v; want %q", c.folder, c.patterns, got, err, c.want)
			}
		}
		for patterns, want := range map[string][]string{"*.TXT\n": {}, "readme\n": {}, "README\n": {"README"}} {
			if got, err := x.Excluded(t.Context(), root, "", []byte(patterns), false); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Excluded(%q) by exact case = %q, %v; want %q", patterns, got, err, want)
			}
		}
	})
	t.Run("several texts in one ask are each answered alone, in their order", func(t *testing.T) {
		texts := [][]byte{[]byte("*.TXT\n"), []byte("nothing\n"), []byte("*.TXT\n"), []byte("rules/\n")}
		want := []model.Match{{Files: []string{"new.txt"}}, {Files: []string{}}, {Files: []string{"new.txt"}}, {Files: []string{"rules/a.yaml"}}}
		if got, err := x.ExcludedEach(t.Context(), root, "", texts, true); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ExcludedEach = %+v, %v; want %+v", got, err, want)
		}
	})
}
