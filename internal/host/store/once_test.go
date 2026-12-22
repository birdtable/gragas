package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// askedStore counts the asks that reach the store beneath.
type askedStore struct {
	port.Store
	loads int
}

func (s *askedStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	s.loads++
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// TestOnceLoadsTheSameBytesOnce: two asks for one rulebook are one load of the
// store beneath, whatever order the files come in; a changed byte is another
// load, and a handle held over it still answers until it is closed.
// Risk: a command that reads the rulebook twice pays every row twice, or one
// that wrote a file is answered with what the file held before.
func TestOnceLoadsTheSameBytesOnce(t *testing.T) {
	t.Parallel()
	inner := &askedStore{Store: store.New(map[string]string{"t": "t.jsonl"}, nil)}
	s := store.Once(inner)
	// The store's own Close removes the folder of the rulebook it keeps.
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	tables := []ddl.Table{{Name: "t", Comment: "numbers", Columns: []ddl.Column{{Name: "n", Type: ddl.Integer, Comment: "a number"}}}}
	load := func(data string) port.Rulebook {
		t.Helper()
		// A file of no table is read by nobody, and is part of what was asked.
		rb, err := s.Load(t.Context(), tables, nil, nil, []model.StoreFile{{Name: "t.jsonl", Data: []byte(data)}})
		if err != nil {
			t.Fatal(err)
		}
		return rb
	}
	count := func(rb port.Rulebook) int64 {
		t.Helper()
		got, err := rb.Select(t.Context(), "SELECT count(*) FROM t")
		if err != nil {
			t.Fatal(err)
		}
		return got.Rows[0][0].(int64)
	}
	first := load("{\"n\":1}\n")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := load("{\"n\":1}\n")
	third := load("{\"n\":1}\n{\"n\":2}\n")
	if inner.loads != 2 {
		t.Fatalf("%d loads of two rulebooks, want 2", inner.loads)
	}
	// A third rulebook lets the first go while second is held on it.
	fourth := load("{\"n\":1}\n{\"n\":2}\n{\"n\":3}\n")
	if count(second) != 1 || count(third) != 2 || count(fourth) != 3 {
		t.Errorf("the held rulebooks answer %d, %d and %d rows, want 1, 2 and 3", count(second), count(third), count(fourth))
	}
	for _, rb := range []port.Rulebook{second, second, third, fourth} {
		if err := rb.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := second.Select(t.Context(), "SELECT 1"); !errors.Is(err, port.ErrClosed) {
		t.Errorf("a closed handle answered %v, want ErrClosed", err)
	}
}

// TestOnceKeepsARefusalAndNoFailure: the rulebook's own refusal is the same for
// the same bytes, and neither a failure of the store beneath nor a context that
// is over is kept.
// Risk: a load that failed once is answered to every later ask of the command.
func TestOnceKeepsARefusalAndNoFailure(t *testing.T) {
	t.Parallel()
	inner := &askedStore{Store: store.New(nil, nil)}
	s := store.Once(inner)
	for range 2 {
		if _, err := s.Load(t.Context(), nil, nil, nil, nil); !errors.Is(err, port.ErrRulebookRefused) {
			t.Fatalf("no tables got %v", err)
		}
	}
	if inner.loads != 1 {
		t.Errorf("a refusal was asked %d times, want 1", inner.loads)
	}
	failing := store.Once(&failingStore{left: 1})
	if _, err := failing.Load(t.Context(), nil, nil, nil, nil); !errors.Is(err, errDiskGone) {
		t.Fatalf("a store that failed got %v", err)
	}
	if _, err := failing.Load(t.Context(), nil, nil, nil, nil); err != nil {
		t.Errorf("the ask after a failure got %v, want the store asked again", err)
	}
	if err := failing.Close(); err != nil {
		t.Error(err)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Load(gone, nil, nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("a context that is over got %v", err)
	}
}

var errDiskGone = errors.New("the disk is gone")

// failingStore fails its first left loads, then answers a rulebook.
type failingStore struct {
	port.Store
	left int
}

func (s *failingStore) Load(context.Context, []ddl.Table, []port.TableCheck, []port.Definition, []model.StoreFile) (port.Rulebook, error) {
	if s.left > 0 {
		s.left--
		return nil, errDiskGone
	}
	return &shutBook{of: &shutStore{}}, nil
}

// shutStore answers rulebooks that count their closes and answer shut to each.
type shutStore struct {
	port.Store
	shut   error
	open   int
	closed int
}

func (s *shutStore) Load(context.Context, []ddl.Table, []port.TableCheck, []port.Definition, []model.StoreFile) (port.Rulebook, error) {
	s.open++
	return &shutBook{of: s}, nil
}

type shutBook struct {
	port.Rulebook
	of *shutStore
}

func (b *shutBook) Close() error {
	b.of.closed++
	return b.of.shut
}

// TestOnceCloseLetsGoOfTheRulebookKept: a handle's Close keeps the rulebook,
// and the store's Close closes it.
// Risk: every command leaves its database on disk.
func TestOnceCloseLetsGoOfTheRulebookKept(t *testing.T) {
	t.Parallel()
	inner := &shutStore{}
	s := store.Once(inner)
	rb, err := s.Load(t.Context(), nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rb.Close(); err != nil || inner.closed != 0 {
		t.Fatalf("a handle's close: %v, %d closed, want the rulebook kept", err, inner.closed)
	}
	for range 2 {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if inner.closed != 1 {
		t.Errorf("%d closes of the rulebook kept, want 1", inner.closed)
	}
}

// TestOnceKeepsTheLastTwoLoads: a change, its base and the change again are
// two loads; a third lets go of the one asked for longest ago, and Close closes
// the two left, joining what each answers.
// Risk: check builds the change's rulebook again after it read the base.
func TestOnceKeepsTheLastTwoLoads(t *testing.T) {
	t.Parallel()
	inner := &shutStore{}
	s := store.Once(inner)
	ask := func(name string) {
		t.Helper()
		rb, err := s.Load(t.Context(), nil, nil, nil, []model.StoreFile{{Name: name}})
		if err != nil {
			t.Fatal(err)
		}
		if err := rb.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		name         string
		open, closed int
	}{
		{"head", 1, 0},
		{"base", 2, 0},
		{"head", 2, 0},
		{"other", 3, 1},
		{"head", 3, 1},
		{"base", 4, 2},
	} {
		ask(step.name)
		if inner.open != step.open || inner.closed != step.closed {
			t.Fatalf("after %s: %d loaded and %d closed, want %d and %d", step.name, inner.open, inner.closed, step.open, step.closed)
		}
	}
	inner.shut = errors.New("not removed")
	if err := s.Close(); !errors.Is(err, inner.shut) || inner.closed != 4 {
		t.Errorf("Close = %v with %d closed, want the error and 4", err, inner.closed)
	}
}

// TestOnceClosesARulebookLetGoWithItsLastHandle: a third load takes the place
// of a rulebook a caller holds, which is closed when that caller is done.
// Risk: a rulebook is closed under its reader, or stays on disk.
func TestOnceClosesARulebookLetGoWithItsLastHandle(t *testing.T) {
	t.Parallel()
	inner := &shutStore{}
	s := store.Once(inner)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	var held []port.Rulebook
	for _, name := range []string{"head", "base", "other"} {
		rb, err := s.Load(t.Context(), nil, nil, nil, []model.StoreFile{{Name: name}})
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, rb)
	}
	if inner.closed != 0 {
		t.Fatalf("%d closed with every rulebook held, want none", inner.closed)
	}
	if err := held[0].Close(); err != nil || inner.closed != 1 {
		t.Errorf("the last handle's close: %v, %d closed, want 1", err, inner.closed)
	}
}

// TestOnceLoadsNothingWhenTheOldestFailsToClose: the load that would let go of
// a rulebook which does not close answers that error, and builds none.
// Risk: a third rulebook is built beside two, or one is left open.
func TestOnceLoadsNothingWhenTheOldestFailsToClose(t *testing.T) {
	t.Parallel()
	inner := &shutStore{shut: errors.New("not removed")}
	s := store.Once(inner)
	for _, name := range []string{"head", "base"} {
		rb, err := s.Load(t.Context(), nil, nil, nil, []model.StoreFile{{Name: name}})
		if err != nil {
			t.Fatal(err)
		}
		if err := rb.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Load(t.Context(), nil, nil, nil, []model.StoreFile{{Name: "other"}}); !errors.Is(err, inner.shut) {
		t.Fatalf("the load answered %v, want the oldest rulebook's error", err)
	}
	if inner.open != 2 || inner.closed != 1 {
		t.Errorf("%d rulebooks loaded and %d closed, want 2 and 1", inner.open, inner.closed)
	}
}
