package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestVerifyNamesEveryBrokenCheckAndItsRows: two checks broken at once are both
// in the one refusal, with their first rows and the count of the rest, and a
// value is quoted whole or only its length is said.
// Risk: a person fixes one row of a large rulebook per load and cannot find it,
// or a value from a file starts a line of its own in the refusal.
func TestVerifyNamesEveryBrokenCheckAndItsRows(t *testing.T) {
	t.Parallel()
	db := applied(t)
	ctx := context.Background()
	long := strings.Repeat("z", maxBrokenValue+1)
	plant := []string{
		`INSERT INTO children VALUES ('a' || chr(10) || chr(27), 'nobody', 'a', 'x0')`,
		`INSERT INTO children VALUES ('` + long + `', 'nobody', 'a', 'x1')`,
		`INSERT INTO children VALUES ('c1', 'p1', 'a', NULL), ('c2', 'p1', 'b', NULL)`,
	}
	for i := range maxBrokenRows + 1 {
		plant = append(plant, fmt.Sprintf(`INSERT INTO children VALUES ('d%02d', 'nobody', 'a', 'y%02d')`, i, i))
	}
	for _, q := range plant {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("plant: %v", err)
		}
	}
	ordered := danglingParent()
	ordered.Query += ` ORDER BY c.child_id`
	err := verify(ctx, db, []port.TableCheck{ordered, onePlaceless()})
	var broken *model.BrokenChecks
	if !errors.Is(err, ErrBroken) || !errors.Is(err, port.ErrRulebookRefused) || !errors.As(err, &broken) {
		t.Fatalf("verify = %v, want a refusal that carries the broken checks", err)
	}
	if len(broken.Checks) != 2 {
		t.Fatalf("%d checks are in the refusal, want 2: %v", len(broken.Checks), err)
	}
	keys := broken.Checks[0]
	if len(keys.Rows) != maxBrokenRows || keys.More != 3 {
		t.Errorf("%d rows and %d more, want %d and 3", len(keys.Rows), keys.More, maxBrokenRows)
	}
	if want := []string{`"a\n\x1b"`}; !slices.Equal(keys.Rows[0], want) {
		t.Errorf("the first row is %q, want %q", keys.Rows[0], want)
	}
	if got := broken.Checks[1]; got.Check != onePlaceless().Name || len(got.Rows) != 1 || got.Rows[0][0] != `"p1"` {
		t.Errorf("the second check is %+v", got)
	}
	msg := err.Error()
	for _, want := range []string{ordered.Name, onePlaceless().Name, "and 3 more", `"d00"`} {
		if !strings.Contains(msg, want) {
			t.Errorf("the refusal does not say %s: %s", want, msg)
		}
	}
	if strings.ContainsAny(msg, "\n\x1b") || strings.Contains(msg, "zzz") {
		t.Errorf("the refusal holds a control character or a part of a long value: %q", msg)
	}
}

// TestABrokenCheckSaysALongValueByItsLength: a value past the length is named
// by its length alone, and a NULL as NULL.
// Risk: half of a listed name is printed, which the mask does not find.
func TestABrokenCheckSaysALongValueByItsLength(t *testing.T) {
	t.Parallel()
	db := applied(t)
	got, err := brokenBy(context.Background(), db, port.TableCheck{Name: "n", Query: `SELECT repeat('z', 201), NULL, 7`})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a value of 201 bytes", "NULL", `"7"`}; len(got.Rows) != 1 || !slices.Equal(got.Rows[0], want) {
		t.Errorf("rows = %q, want %q", got.Rows, want)
	}
}

// TestARefusalHoldsItsBounds: a value at the bound is printed and one byte more
// is not, and the rows at the bound leave no rest and one more row leaves one.
// Risk: a bound that is off by one drops a row without counting it.
//
// boundary: maxBrokenValue
// boundary: maxBrokenRows
func TestARefusalHoldsItsBounds(t *testing.T) {
	t.Parallel()
	db := applied(t)
	ctx := context.Background()
	for n, want := range map[int]string{
		maxBrokenValue:     `"` + strings.Repeat("z", maxBrokenValue) + `"`,
		maxBrokenValue + 1: fmt.Sprintf("a value of %d bytes", maxBrokenValue+1),
	} {
		got, err := brokenBy(ctx, db, port.TableCheck{Name: "n", Query: fmt.Sprintf(`SELECT repeat('z', %d)`, n)})
		if err != nil || len(got.Rows) != 1 || got.Rows[0][0] != want {
			t.Errorf("a value of %d bytes = %q, %v; want %q", n, got.Rows, err, want)
		}
	}
	for n, more := range map[int]int{maxBrokenRows: 0, maxBrokenRows + 1: 1} {
		got, err := brokenBy(ctx, db, port.TableCheck{Name: "n", Query: fmt.Sprintf(`SELECT * FROM range(%d)`, n)})
		if err != nil || len(got.Rows) != maxBrokenRows || got.More != more {
			t.Errorf("%d rows = %d kept and %d more, %v; want %d and %d", n, len(got.Rows), got.More, err, maxBrokenRows, more)
		}
	}
}
