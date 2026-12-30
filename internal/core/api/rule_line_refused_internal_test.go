package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// errRow is what a store says of a row a constraint refused: a table, no place.
var errRow error = rowUnplaced{}

type rowUnplaced struct{}

func (rowUnplaced) Error() string {
	return port.ErrRulebookRefused.Error() + ": a row of rules was not loaded"
}
func (rowUnplaced) Is(target error) bool {
	return target == port.ErrRulebookRefused || target == port.ErrRowUnplaced
}

// pickyStore refuses a load whose files hold bad, as a constraint of a filled
// table does: with no file and no line. The stand-in store runs no constraint.
type pickyStore struct {
	port.Store
	bad         string
	open, loads int
}

func (s *pickyStore) Load(_ context.Context, _ []contract.Table, _ []port.TableCheck, _ []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	s.loads++
	for _, f := range files {
		if bytes.Contains(f.Data, []byte(s.bad)) {
			return nil, errRow
		}
	}
	s.open++
	return pickyBook{store: s}, nil
}

type pickyBook struct {
	port.Rulebook
	store *pickyStore
}

func (b pickyBook) Close() error { b.store.open--; return nil }

func ruleLinesOf(first, second []string) model.StoreFile {
	f := model.StoreFile{Name: format.RuleLinesFile}
	for i, lines := range [][]string{first, second} {
		for _, l := range lines {
			f.Data = append(f.Data, l+"\n"...)
		}
		f.From = append(f.From, model.FileLines{Path: []string{"a.jsonl", "b.jsonl"}[i], Lines: len(lines)})
	}
	return f
}

func lineWith(id, statement string) string {
	return `{"id":"` + id + `","statement":"` + statement + `","strength":"must","status":"active","review_by":"2027-01-31","origin":"authored"}`
}

func TestARefusedRuleLineIsNamedByItsOwnFileAndNumber(t *testing.T) {
	t.Parallel()
	files := []model.StoreFile{ruleLinesOf(
		[]string{lineWith("go.a.1", "s"), lineWith("go.a.2", "s"), lineWith("go.a.3", "s")},
		[]string{lineWith("go.b.1", "s"), "", lineWith("go.b.2", "refuse me"), lineWith("go.b.3", "s")},
	)}
	s := &pickyStore{bad: "refuse me"}
	_, err := loadTables(t.Context(), s, files)
	const want = "rule line 3 of b.jsonl, rule go.b.2: the store refuses what it was handed: a row of rules was not loaded"
	if err == nil || err.Error() != want || !errors.Is(err, port.ErrRulebookRefused) {
		t.Errorf("err = %v; want %q", err, want)
	}
	if s.open != 0 {
		t.Errorf("%d books left open", s.open)
	}
}

func TestARefusalThatIsNoRuleLinesStandsAsItWas(t *testing.T) {
	t.Parallel()
	files := []model.StoreFile{
		ruleLinesOf([]string{lineWith("go.a.1", "s"), lineWith("go.a.2", "s")}, nil),
		{Name: "terms.jsonl", Data: []byte(`{"term_id":"a","definition":"refuse me"}` + "\n")},
	}
	s := &pickyStore{bad: "refuse me"}
	_, err := loadTables(t.Context(), s, files)
	if !errors.Is(err, errRow) || err.Error() != errRow.Error() {
		t.Errorf("err = %v; want the store's first one", err)
	}
	if s.open != 0 {
		t.Errorf("%d books left open", s.open)
	}
}

func TestARefusalThatNamesItsPlaceIsNotLookedForAgain(t *testing.T) {
	t.Parallel()
	placed := fmt.Errorf("%w: rules.jsonl: line 2 was not loaded", port.ErrRulebookRefused)
	files := []model.StoreFile{ruleLinesOf([]string{lineWith("go.a.1", "s"), lineWith("go.a.2", "refuse me")}, nil)}
	s := &pickyStore{bad: "refuse me"}
	if err := placedRefusal(t.Context(), s, nil, files, placed); !errors.Is(err, placed) || err.Error() != placed.Error() {
		t.Errorf("err = %v; want %v as it was", err, placed)
	}
	if s.loads != 0 {
		t.Errorf("%d loads more, want none", s.loads)
	}
}
