package store

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/go-sql/query"
	testenv "github.com/birdtable/go-testkit"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// The hostile cases of the protected query, each taken through the adapter
// against real DuckDB. go-sql tests its guards; these hold that the adapter
// answers every Select through them, and that a refusal changes nothing.

// testLimits are small enough for a test to pass each one with a short query.
func testLimits() query.Limits {
	return query.Limits{Rows: 3, Timeout: 2 * time.Second, Memory: 64 << 20, Threads: 1}
}

// guarded is a rulebook of the test tables under testLimits but for the time,
// which is unhurriedTime, and the files of its private folder as Load left them.
func guarded(t *testing.T) (*rulebook, map[string]string) {
	t.Helper()
	return guardedFor(t, unhurriedTime)
}

// guardedFor is guarded with limit as the time a query may take. The opening of
// the file runs under it too, so a short one can end the Load on a slow machine.
func guardedFor(t *testing.T, limit time.Duration) (*rulebook, map[string]string) {
	t.Helper()
	l := testLimits()
	l.Timeout = limit
	rb, err := newStore(nil, nil, l).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	r := rb.(*rulebook)
	return r, folder(t, r.dir)
}

// folder is every file in dir, by its path, with its bytes.
func folder(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, e := range repotest.ListOrNone(t, dir, "") {
		if e.Dir {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(e.Path))
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read the private folder: %v", err)
		}
		files[path] = string(b)
	}
	return files
}

// unchanged fails the test when the private folder or the tables are not as
// Load left them.
func unchanged(t *testing.T, rb *rulebook, before map[string]string) {
	t.Helper()
	got, err := rb.Select(t.Context(), `SELECT table_name, estimated_size FROM duckdb_tables() ORDER BY table_name`)
	want := [][]any{{"children", int64(0)}, {"parents", int64(0)}}
	if err != nil || !reflect.DeepEqual(got.Rows, want) {
		t.Errorf("the tables after the refusals = %v, %v; want %v", got.Rows, err, want)
	}
	if after := folder(t, rb.dir); !reflect.DeepEqual(after, before) {
		t.Error("the private folder changed under the refusals")
	}
}

// refused fails the test when Select answers q, and, where want is set, when
// its error does not match want.
func refused(t *testing.T, rb *rulebook, q string, want error) {
	t.Helper()
	got, err := rb.Select(t.Context(), q)
	if err == nil {
		t.Errorf("Select(%q) = %v, <nil>; want a refusal", q, got)
		return
	}
	if want != nil && !errors.Is(err, want) {
		t.Errorf("Select(%q) error = %v, want %v", q, err, want)
	}
}

// pastMemory fails the test unless Select refuses q, a query past the memory
// limit, with DuckDB's out-of-memory error or the time limit, whichever ends
// it first under load, and with nothing else.
func pastMemory(t *testing.T, rb *rulebook, q string) {
	t.Helper()
	got, err := rb.Select(t.Context(), q)
	var de *duckdb.Error
	if errors.As(err, &de) && de.Type == duckdb.ErrorTypeOutOfMemory || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	t.Errorf("Select(%q) = %v, %v; want DuckDB's out-of-memory error or %v", q, got, err, context.DeadlineExceeded)
}

// A sort past the memory limit would spill, so it is refused as a query that
// reaches for a file, which is what tells its caller to ask for less. It has
// unhurriedTime, so the time limit does not end it first.
func TestAQueryThatWouldSpillIsRefusedAsReachingForAFile(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	refused(t, rb, "SELECT range FROM range(50000000) ORDER BY hash(range)", port.ErrReachesFile)
	unchanged(t, rb, before)
}

// A write is no SELECT, and reaches for no file.
func TestAWriteIsNotRefusedAsReachingForAFile(t *testing.T) {
	t.Parallel()
	rb, _ := guarded(t)
	_, err := rb.Select(t.Context(), "DELETE FROM parents")
	if !errors.Is(err, port.ErrNotSelect) || errors.Is(err, port.ErrReachesFile) {
		t.Errorf("a write = %v, want ErrNotSelect and not ErrReachesFile", err)
	}
}

// The out-of-memory answer is in gragas's own words: the database advises a
// setting no query may change.
func TestAQueryOutOfMemoryIsToldToAskForLess(t *testing.T) {
	t.Parallel()
	err := stopped(&duckdb.Error{Type: duckdb.ErrorTypeOutOfMemory, Msg: "Out of Memory Error: raise memory_limit"}, maxTime)
	stop, ok := errors.AsType[*model.QueryStopped](err)
	const want = "the query needs more memory than a query may take; ask for fewer rows or columns"
	if !ok || stop.Why != want {
		t.Errorf("stopped = %v, want it to say %q", err, want)
	}
}

// sqlText is s as a quoted SQL text.
func sqlText(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func TestAWriteIsRefusedAndChangesNothing(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	for _, q := range []string{
		"INSERT INTO parents VALUES ('p9')",
		"UPDATE parents SET parent_id = 'x'",
		"DELETE FROM parents",
		"DROP TABLE children",
		"CREATE TABLE more (id VARCHAR)",
		"ALTER TABLE parents ADD COLUMN extra VARCHAR",
		"CHECKPOINT",
		"SELECT 1; DROP TABLE children",
		"WITH d AS (DELETE FROM parents RETURNING parent_id) SELECT * FROM d",
		"WITH i AS (INSERT INTO parents VALUES ('p9') RETURNING parent_id) SELECT * FROM i",
		"WITH u AS (UPDATE parents SET parent_id = 'x' RETURNING parent_id) SELECT * FROM u",
	} {
		refused(t, rb, q, port.ErrNotSelect)
	}
	unchanged(t, rb, before)
}

// TestAFunctionThatDoesMoreThanReadIsRefusedByName: a SELECT may not call a
// function that writes, makes tables, or changes a setting or a registry. The
// control is a function DuckDB does not have, which is refused as the
// database's error, so the name is what refuses the rest.
// Risk: a query that reads by its form changes the store by what it calls.
func TestAFunctionThatDoesMoreThanReadIsRefusedByName(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	for _, name := range []string{
		"create_external_resource", "destroy_external_resource", "register_external_resource",
		"deregister_external_resource", "register_external_resource_type", "duckdb_external_resources",
		"check_peg_parser", "dbgen", "dsdgen", "enable_profiling", "disable_profiling",
		"add_grammar_extension", "remove_grammar_extension", "nextval", "setval",
	} {
		refused(t, rb, "SELECT "+name+"()", port.ErrNotSelect)
		refused(t, rb, "SELECT * FROM "+name+"()", port.ErrNotSelect)
	}
	if _, err := rb.Select(t.Context(), "SELECT no_such_function()"); err == nil || errors.Is(err, port.ErrNotSelect) {
		t.Errorf("a function that is not there = %v, want the database's error and not ErrNotSelect", err)
	}
	unchanged(t, rb, before)
}

func TestAFileReadIsRefusedAndReadsNothing(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	csv := filepath.Join(testenv.TempDir(t), "outside.csv")
	if err := os.WriteFile(csv, []byte("secret\nfound\n"), 0o600); err != nil {
		t.Fatalf("write the outside file: %v", err)
	}
	lit := sqlText(csv)
	for _, q := range []string{
		"SELECT * FROM read_csv(" + lit + ")",
		"SELECT * FROM read_text(" + lit + ")",
		"SELECT * FROM read_blob(" + lit + ")",
		"SELECT * FROM read_json(" + lit + ")",
		"SELECT * FROM " + lit,
		"SELECT * FROM glob(" + lit + ")",
	} {
		refused(t, rb, q, port.ErrReachesFile)
	}
	refused(t, rb, "COPY parents TO "+sqlText(filepath.Join(testenv.TempDir(t), "out.csv")), port.ErrNotSelect)
	unchanged(t, rb, before)
}

// visits is a listener on this machine that counts every connection made to
// it, whatever it says: its address and the count.
func visits(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	hits := &atomic.Int64{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			hits.Add(1)
			_ = c.Close()
		}
	}()
	return "http://" + ln.Addr().String(), hits
}

// guardsHold ends the test unless rb refuses to install an extension from the
// listener at url, and has external access, autoload and autoinstall off. It
// comes before every query that names another server or none: with a guard
// broken, DuckDB would fetch an extension for one from its own server.
func guardsHold(t *testing.T, rb *rulebook, url string, hits *atomic.Int64) {
	t.Helper()
	if got, err := rb.Select(t.Context(), "INSTALL nosuch FROM "+sqlText(url)); !errors.Is(err, port.ErrNotSelect) || hits.Load() != 0 {
		t.Fatalf("an extension from the listener = %v, %v, reached %d times; want it refused, and nothing further is asked", got, err, hits.Load())
	}
	got, err := rb.Select(t.Context(), "SELECT current_setting('enable_external_access'), current_setting('autoload_known_extensions'), current_setting('autoinstall_known_extensions')")
	if err != nil || !reflect.DeepEqual(got.Rows, [][]any{{false, false, false}}) {
		t.Fatalf("external access, autoload and autoinstall = %v, %v; want all off, and nothing further is asked", got.Rows, err)
	}
}

func TestANetworkReadIsRefusedAndReachesNoServer(t *testing.T) {
	t.Parallel()
	url, hits := visits(t)
	rb, before := guarded(t)
	guardsHold(t, rb, url, hits)
	for _, q := range []string{
		"SELECT * FROM read_csv(" + sqlText(url+"/x.csv") + ")",
		"SELECT * FROM read_text(" + sqlText(url+"/x") + ")",
		"SELECT * FROM " + sqlText(url+"/x.parquet"),
		"SELECT * FROM read_parquet('s3://bucket/x.parquet')",
	} {
		refused(t, rb, q, port.ErrReachesFile)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the listener was reached %d times, want 0", n)
	}
	unchanged(t, rb, before)
}

func TestAnExtensionLoadIsRefused(t *testing.T) {
	t.Parallel()
	url, hits := visits(t)
	rb, before := guarded(t)
	guardsHold(t, rb, url, hits)
	for _, q := range []string{"LOAD httpfs", "INSTALL httpfs", "FORCE INSTALL spatial"} {
		refused(t, rb, q, port.ErrNotSelect)
	}
	// A SELECT whose function only an extension has, which DuckDB would
	// otherwise load for it.
	refused(t, rb, "SELECT ST_Point(1, 2)", nil)
	got, err := rb.Select(t.Context(), "SELECT current_setting('autoload_known_extensions'), current_setting('autoinstall_known_extensions')")
	if err != nil || !reflect.DeepEqual(got.Rows, [][]any{{false, false}}) {
		t.Errorf("the extension settings after the refusals = %v, %v; want autoload and autoinstall off", got.Rows, err)
	}
	unchanged(t, rb, before)
}

func TestASettingsChangeIsRefusedAndChangesNoSetting(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	for _, q := range []string{
		"SET enable_external_access = true",
		"SET GLOBAL threads = 8",
		"RESET lock_configuration",
		"PRAGMA enable_profiling",
		"ATTACH ':memory:' AS other",
		"SELECT 1; SET enable_external_access = true",
	} {
		refused(t, rb, q, port.ErrNotSelect)
	}
	got, err := rb.Select(t.Context(), "SELECT current_setting('enable_external_access'), current_setting('lock_configuration')")
	if err != nil || !reflect.DeepEqual(got.Rows, [][]any{{false, true}}) {
		t.Errorf("the settings after the refusals = %v, %v; want external access off and the configuration locked", got.Rows, err)
	}
	unchanged(t, rb, before)
}

func TestAHostileNameIsOnlyEverABoundValue(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	const hostile = "it's; \"two\"\nDROP TABLE children; --"
	q := "SELECT id FROM (VALUES ('a', 'plain'), ('b', " + sqlText(hostile) + ")) AS t(id, name) WHERE name = ?"
	for _, v := range []string{"'", "\"", ";", "\n", "--", "' OR '1'='1", "x'); DROP TABLE children; --", "a\nb; c"} {
		got, err := rb.Select(t.Context(), q, v)
		if err != nil || len(got.Rows) != 0 {
			t.Errorf("Select with the name %q = %v, %v; want no rows and no error", v, got.Rows, err)
		}
	}
	got, err := rb.Select(t.Context(), q, hostile)
	if err != nil || !reflect.DeepEqual(got.Rows, [][]any{{"b"}}) {
		t.Errorf("Select with the hostile name itself = %v, %v; want the one row that holds it", got.Rows, err)
	}
	unchanged(t, rb, before)
}

// TestANamedParamIsBoundToItsPlaceholder: a text and a list reach the
// placeholders of their names whatever order they are given in, and a hostile
// one is only ever a value. A name the query asks and nobody gave is refused.
// Risk: a file name from outside read as part of the query, or bound to
// another placeholder than its own. Planted: Named handed to the driver as it is.
func TestANamedParamIsBoundToItsPlaceholder(t *testing.T) {
	t.Parallel()
	rb, before := guarded(t)
	hostile := "x'); DROP TABLE children; --"
	q := `SELECT $who AS who, len($files) AS n, list_contains($files, $who) AS held`
	got, err := rb.Select(t.Context(), q, port.Named{Name: "files", Value: []string{"a.go", hostile}}, port.Named{Name: "who", Value: hostile})
	if want := [][]any{{hostile, int64(2), true}}; err != nil || !reflect.DeepEqual(got.Rows, want) {
		t.Errorf("Select(%q) = %v, %v; want %v", q, got.Rows, err, want)
	}
	got, err = rb.Select(t.Context(), `SELECT p.parent_id FROM parents p WHERE list_contains($files, p.parent_id)`, port.Named{Name: "files", Value: []string{}})
	if err != nil || len(got.Rows) != 0 {
		t.Errorf("a list of none = %v, %v; want no row", got.Rows, err)
	}
	if got, err := rb.Select(t.Context(), `SELECT $other`, port.Named{Name: "who", Value: "x"}); err == nil {
		t.Errorf("a name nobody gave = %v, <nil>; want a refusal", got)
	}
	unchanged(t, rb, before)
}

func TestAQueryPastALimitIsRefusedAndTheNextIsAnswered(t *testing.T) {
	t.Parallel()
	rb, before := guardedFor(t, maxTime)
	refused(t, rb, "SELECT * FROM range(4)", query.ErrTooManyRows)
	got, err := rb.Select(t.Context(), "SELECT * FROM range(3)")
	if err != nil || len(got.Rows) != 3 {
		t.Errorf("an answer at the row cap = %v, %v; want its 3 rows whole", got.Rows, err)
	}
	refused(t, rb, "SELECT sum(hash(range)) FROM range(1000000000000000)", context.DeadlineExceeded)
	pastMemory(t, rb, "SELECT list(range) FROM range(50000000)")
	unchanged(t, rb, before)
}
