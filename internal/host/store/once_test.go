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
	if count(second) != 1 || count(third) != 2 {
		t.Errorf("the held rulebooks answer %d and %d rows, want 1 and 2", count(second), count(third))
	}
	for _, rb := range []port.Rulebook{second, second, third} {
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

// TestOnceClosesTheNewRulebookWhenTheOldOneFailsToClose: the load that evicts
// a rulebook which does not close answers that error and leaves none open.
// Risk: the new rulebook is dropped, open, with its folder.
func TestOnceClosesTheNewRulebookWhenTheOldOneFailsToClose(t *testing.T) {
	t.Parallel()
	inner := &shutStore{shut: errors.New("not removed")}
	s := store.Once(inner)
	rb, err := s.Load(t.Context(), nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rb.Close(); err != nil {
		t.Fatal(err)
	}
	load := func(name string) error {
		rb, err := s.Load(t.Context(), nil, nil, nil, []model.StoreFile{{Name: name}})
		if err != nil {
			return err
		}
		return rb.Close()
	}
	if err := load("second"); err != nil {
		t.Fatal(err)
	}
	if err := load("third"); !errors.Is(err, inner.shut) {
		t.Fatalf("the load answered %v, want the old rulebook's error", err)
	}
	if inner.open != 3 || inner.closed != 2 {
		t.Errorf("%d rulebooks loaded and %d closed, want 3 and 2", inner.open, inner.closed)
	}
}

// TestOnceKeepsTheTwoAskedForLast: two rulebooks asked for in turn are two
// loads; a third takes the place of the one asked for longest ago, which alone
// is loaded again. The store's Close closes both it keeps.
// Risk: the rows of one step push out the rulebook, and the next step loads
// the whole of it again.
func TestOnceKeepsTheTwoAskedForLast(t *testing.T) {
	t.Parallel()
	inner := &shutStore{}
	s := store.Once(inner)
	for _, c := range []struct {
		name  string
		loads int
	}{{"a", 1}, {"b", 2}, {"a", 2}, {"b", 2}, {"a", 2}, {"c", 3}, {"a", 3}, {"b", 4}} {
		rb, err := s.Load(t.Context(), nil, nil, nil, []model.StoreFile{{Name: c.name}})
		if err != nil {
			t.Fatal(err)
		}
		if err := rb.Close(); err != nil {
			t.Fatal(err)
		}
		if inner.open != c.loads {
			t.Fatalf("after %q: %d loads, want %d", c.name, inner.open, c.loads)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if inner.closed != inner.open {
		t.Errorf("%d rulebooks loaded and %d closed", inner.open, inner.closed)
	}
}
