package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-sql/ddl"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/port"
)

// tally fills a derived table of the tests' own, which no file is read for:
// how many children each parent has.
const tally = "INSERT INTO tally SELECT parent_id, count(*) FROM children GROUP BY parent_id"

// tallied are the test tables and the one tally fills.
func tallied() []ddl.Table {
	return append(testTables(), ddl.Table{
		Name:       "tally",
		Columns:    []ddl.Column{{Name: "parent_id", Type: ddl.Text}, {Name: "held", Type: ddl.Integer}},
		PrimaryKey: []string{"parent_id"},
	})
}

// TestADerivedTableIsFilledOnEveryLoadBeforeTheChecks: what is derived is
// there from the files and from the copy, a definition and a check read it,
// and a check that finds a row of it refuses the load.
// Risk: a load below the threshold answers a search from no words.
func TestADerivedTableIsFilledOnEveryLoadBeforeTheChecks(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	defs := []port.Definition{{Name: "held", Query: "SELECT parent_id, held FROM tally"}}
	none := []port.TableCheck{{Name: "no parent has five", Query: "SELECT parent_id FROM tally WHERE held = 5"}}
	one := []port.TableCheck{{Name: "no parent has one", Query: "SELECT parent_id FROM tally WHERE held = 1"}}
	for name, s := range map[string]port.Store{
		"files": New(fileOf(), nil, tally),
		"copy":  WithCache(fileOf(), c, tally),
	} {
		for range 2 {
			rb, err := s.Load(t.Context(), tallied(), none, defs, threeRows("p2"))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			t.Cleanup(func() { _ = rb.Close() })
			got, err := rb.Select(t.Context(), "SELECT parent_id, held FROM held")
			if err != nil || !reflect.DeepEqual(got.Rows, [][]any{{"p1", int64(1)}}) {
				t.Errorf("%s: the tally is %v, %v; want one child of p1", name, got.Rows, err)
			}
		}
		if _, err := s.Load(t.Context(), tallied(), one, defs, threeRows("p2")); !errors.Is(err, ErrBroken) {
			t.Errorf("%s: Load over a check that finds a derived row = %v, want ErrBroken", name, err)
		}
	}
	if builds.Load() != 1 {
		t.Errorf("%d copies were built, want 1", builds.Load())
	}
	rb, err := WithCache(fileOf(), c, "INSERT INTO tally VALUES ('p2', 7)").Load(t.Context(), tallied(), none, defs, threeRows("p2"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	if got, err := rb.Select(t.Context(), "SELECT parent_id, held FROM held"); err != nil || !reflect.DeepEqual(got.Rows, [][]any{{"p2", int64(7)}}) || builds.Load() != 2 {
		t.Errorf("another fill over the same files has the tally %v, %v after %d builds; want its own", got.Rows, err, builds.Load())
	}
}

// TestAFillThatFailsFailsTheLoadAndIsNoRefusalOfTheRulebook: a statement
// that fails is a fault of the program, and leaves no copy. A statement that
// reads a file of the host that is there is refused by DuckDB and fails so too.
// Risk: a rulebook is blamed for a mistake of the build, or a statement the
// store is handed reaches the host.
func TestAFillThatFailsFailsTheLoadAndIsNoRefusalOfTheRulebook(t *testing.T) {
	t.Parallel()
	const hostFile = "a file of the host"
	held := filepath.Join(testenv.TempDir(t), "held.txt")
	if err := os.WriteFile(held, []byte("p1"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"no such table": "INSERT INTO tally SELECT parent_id, 1 FROM nowhere",
		hostFile:        "INSERT INTO tally SELECT content, 1 FROM read_text(" + sqlText(held) + ")",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var builds atomic.Int32
			c := cacheOf(t, 1, &builds)
			_, err := WithCache(fileOf(), c, stmt).Load(t.Context(), tallied(), nil, nil, threeRows("p2"))
			if err == nil || !strings.Contains(err.Error(), "store: the derived tables:") || errors.Is(err, port.ErrRulebookRefused) {
				t.Errorf("Load = %v, want the fill's fault and no refusal of the rulebook", err)
			}
			if refusedByEngine(err) != (name == hostFile) {
				t.Errorf("Load = %v, want DuckDB's refusal of the read for a file of the host alone", err)
			}
			if n := len(copies(t, c)); n != 0 {
				t.Errorf("%d copies are kept, want none", n)
			}
		})
	}
}

// TestARowAConstraintRefusesInAFillHasNoPlace: a row refused as one table is
// filled from others is a refusal of the rulebook that says it has no place,
// and a refused line of a file is one that has.
// Risk: a refused rule is looked for though its line is named, or not looked
// for where it is not.
func TestARowAConstraintRefusesInAFillHasNoPlace(t *testing.T) {
	t.Parallel()
	const twice = "INSERT INTO tally SELECT 'p1', 1 FROM parents"
	for name, c := range map[string]struct {
		stmt, second, says string
		unplaced           bool
	}{
		"a row of a fill":  {twice, "p2", "a row of tally was not loaded", true},
		"a line of a file": {tally, "p1", "line 2", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := New(fileOf(), nil, c.stmt).Load(t.Context(), tallied(), nil, nil, threeRows(c.second))
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("Load = %v, want the rulebook refused with %q", err, c.says)
			}
			if errors.Is(err, port.ErrRowUnplaced) != c.unplaced {
				t.Errorf("Load = %v, matches ErrRowUnplaced = %t, want %t", err, !c.unplaced, c.unplaced)
			}
		})
	}
}
