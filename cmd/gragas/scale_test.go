package main

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/host/clock"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/scaletest"
)

const (
	scaleRules = 20_000
	// scaleRuns is how often each question is asked, each time of a store opened
	// for it, save the two that read the whole book. The best is judged: other
	// work on a machine only ever adds time.
	scaleRuns = 10
	// scaleLoadAsk is the question that pays for a load of the files.
	scaleLoadAsk = "store-load-without-copy"
	// scaleWholeBookAsk and scaleWholeBookFilesAsk are the questions that read
	// the book's folder, and no store of the scale book: with the speed copy,
	// and without it.
	scaleWholeBookAsk      = "store-whole-book"
	scaleWholeBookFilesAsk = "store-whole-book-without-copy"
	// scaleCommitFiles is the files of the commit asked about: of the last 500
	// commits of this repository up to 3252254c, merges left out, nine in ten
	// add or change no more than 43 files (the median is 3).
	scaleCommitFiles = 43
)

// scaleAsks is each question the measure asks, by the id of its row of kind
// measure in gate/budgets.yaml. It answers how many rows it found.
func scaleAsks(copied, files func(context.Context) (int, error)) map[string]func(context.Context, scaletest.Book, port.Rulebook) (int, error) {
	search := func(text string) func(context.Context, scaletest.Book, port.Rulebook) (int, error) {
		return func(ctx context.Context, _ scaletest.Book, rb port.Rulebook) (int, error) {
			found, err := scaletest.Search(ctx, rb, text)
			return len(found), err
		}
	}
	saved := func(name string) func(context.Context, scaletest.Book, port.Rulebook) (int, error) {
		return func(ctx context.Context, _ scaletest.Book, rb port.Rulebook) (int, error) {
			rows, err := coreapi.RunSaved(ctx, assets.New(), rb, nil, name)
			return len(rows.Rows), err
		}
	}
	return map[string]func(context.Context, scaletest.Book, port.Rulebook) (int, error){
		"store-agent-index":  saved("agent-index"),
		"store-agent-rules":  saved("agent-rules"),
		"store-review-rules": saved("review-rules"),
		// What the before-edit hook's line asks of the file about to be edited.
		"store-hook-line": func(ctx context.Context, b scaletest.Book, rb port.Rulebook) (int, error) {
			found, err := coreapi.RulesForFiles(ctx, assets.New(), rb, []string{b.Written()}, false)
			if len(found.Unknown) != 0 {
				return 0, fmt.Errorf("%v is no file of the book", found.Unknown)
			}
			return len(found.Groups), err
		},
		// What the pre-commit line that init prints asks of a commit's files.
		"store-commit-files": func(ctx context.Context, b scaletest.Book, rb port.Rulebook) (int, error) {
			found, err := coreapi.RulesForFiles(ctx, assets.New(), rb, b.Committed(scaleCommitFiles), false)
			if len(found.Unknown) != 0 {
				return 0, fmt.Errorf("%v is no file of the book", found.Unknown)
			}
			return len(found.Groups), err
		},
		// What explain, status and check ask: the whole book, read from its
		// folder, with the copy. A person's command waits for it.
		scaleWholeBookAsk: func(ctx context.Context, _ scaletest.Book, _ port.Rulebook) (int, error) {
			return copied(ctx)
		},
		// The same read with no copy, from the files. check in CI waits for it.
		scaleWholeBookFilesAsk: func(ctx context.Context, _ scaletest.Book, _ port.Rulebook) (int, error) {
			return files(ctx)
		},
		"store-rule-text": func(ctx context.Context, _ scaletest.Book, rb port.Rulebook) (int, error) {
			rows, err := scaletest.RuleText(ctx, rb, "areaa.rule.1")
			return len(rows.Rows), err
		},
		// Asked of a store that keeps no copy, so the files load.
		scaleLoadAsk: func(ctx context.Context, b scaletest.Book, rb port.Rulebook) (int, error) {
			rows, err := scaletest.FileRules(ctx, rb, b.Written())
			return len(rows.Rows), err
		},
		"store-file-rules": func(ctx context.Context, b scaletest.Book, rb port.Rulebook) (int, error) {
			rows, err := scaletest.FileRules(ctx, rb, b.Written())
			return len(rows.Rows), err
		},
		"store-search-word":     search("library"),
		"store-search-sentence": search("the caught error in area 12 is narrowed to its own type before rule 340 reads it tsx"),
	}
}

// loadedFolder writes b as a rulebook's folder, and answers two reads of that
// whole book: copied, with the speed copy, which is opened anew at each read,
// and fresh, with no copy, from the files at each read. The first copied read,
// which writes the copy, is made here and timed nowhere. A refused book, or one
// short of a rule, is an error and never a time.
func loadedFolder(t *testing.T, b scaletest.Book) (copied, fresh func(context.Context) (int, error)) {
	t.Helper()
	files, err := b.Folder()
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	for p, data := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, full, data)
	}
	p := testWorld(t, nil, config.Config{})
	root := opened(t, p, dir)
	// not the world's store, which keeps what it loaded for its process
	read := func(s port.Store) func(context.Context) (int, error) {
		ports := p
		ports.Store = s
		return func(ctx context.Context) (int, error) {
			rep, err := coreapi.LoadBook(ctx, ports, root)
			switch {
			case err != nil:
				return 0, fmt.Errorf("load the whole book: %w", err)
			case rep.Refused || len(rep.Book.Rules) != b.All():
				return 0, fmt.Errorf("the whole book loads as %d of %d rules, refused %t: %v", len(rep.Book.Rules), b.All(), rep.Refused, rep.Findings[:min(len(rep.Findings), 5)])
			}
			return len(rep.Book.Rules), nil
		}
	}
	s, _ := copyingStoreOf(t, storeFiles(), coreapi.StoreFill()...)
	copied = read(s)
	if _, err := copied(t.Context()); err != nil || t.Failed() {
		t.Fatalf("no copy of the whole book is kept: %v", err)
	}
	return copied, read(hoststore.New(storeFiles(), nil, coreapi.StoreFill()...))
}

// TestEachQuestionOfTheScaleMeasureFindsRows asks each question once of a
// small book, on every run. The book has an area for each file of the commit,
// so no file of it is unknown. Risk: a question that times an empty answer.
func TestEachQuestionOfTheScaleMeasureFindsRows(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(scaleCommitFiles * scaletest.RulesPerArea)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := copyingStore(t)
	for id, ask := range scaleAsks(loadedFolder(t, b)) {
		scaleTime(t, b, s, id, ask)
	}
}

// scaleFloor is a row of kind measure: the best time measured on machine, and
// how many times that the best of a run there may take.
type scaleFloor struct {
	id, machine string
	floor       time.Duration
	factor      float64
}

// scaleFloorRow reads one row of kind measure, its fields in this order.
var scaleFloorRow = regexp.MustCompile(`(?m)^  - id: (\S+)\n    kind: measure\n    machine: (\S+)\n    unit: milliseconds\n    floor: ([1-9][0-9]*)\n    factor: ([1-9][0-9]*(?:\.[0-9]+)?)\n`)

// scaleFloors are the rows of kind measure in data, the text of
// gate/budgets.yaml. A row written another way is an error, never left out.
func scaleFloors(data []byte) ([]scaleFloor, error) {
	rows := scaleFloorRow.FindAllSubmatch(data, -1)
	if want := bytes.Count(data, []byte("kind: measure")); len(rows) != want {
		return nil, fmt.Errorf("%d rows are of kind measure and %d of them read as id, kind, machine, unit: milliseconds, floor and factor, in that order", want, len(rows))
	}
	out := make([]scaleFloor, 0, len(rows))
	for _, m := range rows {
		ms, err := strconv.Atoi(string(m[3]))
		if err != nil {
			return nil, fmt.Errorf("the floor of %s: %w", m[1], err)
		}
		factor, err := strconv.ParseFloat(string(m[4]), 64)
		if err != nil {
			return nil, fmt.Errorf("the factor of %s: %w", m[1], err)
		}
		out = append(out, scaleFloor{id: string(m[1]), machine: string(m[2]), floor: time.Duration(ms) * time.Millisecond, factor: factor})
	}
	return out, nil
}

// over says how best breaks the floor on machine, and "" when it holds or when
// the floor is another machine's, which judges nothing. load is the machine's
// load average as the run ended: a red under other work stays red, and says to
// measure again without it.
func (f scaleFloor) over(machine string, best time.Duration, load string) string {
	most := time.Duration(float64(f.floor) * f.factor)
	if machine != f.machine || best <= most {
		return ""
	}
	return fmt.Sprintf("%s took %d ms at best, over the %d ms of its row in gate/budgets.yaml: %d ms times %v. The machine's load average is %s: when other work runs on it, measure again once it is quiet, before you look for a slower store",
		f.id, best.Milliseconds(), most.Milliseconds(), f.floor.Milliseconds(), f.factor, load)
}

// readScaleFloors are the rows of the repository's own gate/budgets.yaml.
func readScaleFloors(t *testing.T) []scaleFloor {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "gate", "budgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	floors, err := scaleFloors(data)
	if err != nil {
		t.Fatalf("gate/budgets.yaml: %v", err)
	}
	return floors
}

// TestEachQuestionOfTheScaleMeasureHasItsFloor: the measure itself runs where
// a run asks for it, so this holds its rows on every run.
// Risk: a question with no floor, or a floor nothing is held to.
func TestEachQuestionOfTheScaleMeasureHasItsFloor(t *testing.T) {
	t.Parallel()
	asks, rows := []string{}, []string{}
	for id := range scaleAsks(nil, nil) {
		asks = append(asks, id)
	}
	for _, f := range readScaleFloors(t) {
		rows = append(rows, f.id)
	}
	slices.Sort(asks)
	slices.Sort(rows)
	if !slices.Equal(asks, rows) {
		t.Errorf("the measure asks %v, and the rows of kind measure in gate/budgets.yaml are %v", asks, rows)
	}
}

// TestAFloorJudgesItsOwnMachineAlone: a best over the floor times the factor
// is said on the machine of the row and nowhere else, with the load it was
// measured under and what to do about it.
func TestAFloorJudgesItsOwnMachineAlone(t *testing.T) {
	t.Parallel()
	const row = "  - id: a\n    kind: measure\n    machine: m1\n    unit: milliseconds\n    floor: 200\n    factor: 1.5\n"
	floors, err := scaleFloors([]byte("budgets:\n" + row))
	if err != nil || len(floors) != 1 {
		t.Fatalf("one row reads as %v, %v", floors, err)
	}
	for _, c := range []struct {
		machine string
		best    time.Duration
		over    bool
	}{{"m1", 300 * time.Millisecond, false}, {"m1", 301 * time.Millisecond, true}, {"m2", time.Hour, false}} {
		said := floors[0].over(c.machine, c.best, "31.5")
		if (said != "") != c.over {
			t.Errorf("%v on %s: %q, want it over: %t", c.best, c.machine, said, c.over)
		}
		if c.over && (!strings.Contains(said, "load average is 31.5") || !strings.Contains(said, "measure again once it is quiet")) {
			t.Errorf("%q names no load, or not that a loaded machine is measured again", said)
		}
	}
	for _, bad := range []string{
		strings.Replace(row, "floor: 200", "floor: 0", 1), strings.Replace(row, "    factor: 1.5\n", "", 1),
		strings.Replace(row, "milliseconds", "seconds", 1), "  - {id: a, kind: measure, floor: 200}\n",
	} {
		if floors, err := scaleFloors([]byte(row + bad)); err == nil {
			t.Errorf("a row that does not read is passed over: %q reads as %v", bad, floors)
		}
	}
}

// TestTheStoreAnswersAtScaleWithinItsFloors opens the speed copy of a rulebook
// of 20,000 rules and asks it, ten times for each question, and holds the best
// of the ten to the question's row in gate/budgets.yaml. The time is the open
// and the question together, as a command pays it. It is run by its name
// (docs/checks.md), since a test beside it would add to the time.
func TestTheStoreAnswersAtScaleWithinItsFloors(t *testing.T) {
	t.Parallel()
	machine := config.MeasureMachine(os.Getenv)
	if machine == "" {
		t.Logf("not run here: %s is not set, the measure takes minutes, and a time is judged on the machine its floor was measured on (docs/checks.md)", config.MeasureMachineVar)
		return
	}
	floors := readScaleFloors(t)
	b, err := scaletest.Rules(scaleRules)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := copyingStore(t)
	asks, times := scaleAsks(loadedFolder(t, b)), map[string][]time.Duration{}
	// The first open loads the files and keeps the copy: once, not ten times.
	built := scaleTime(t, b, s, "store-file-rules", asks["store-file-rules"])
	if t.Failed() {
		t.Fatal("no copy is kept, so every open would load the files: nothing is measured")
	}
	ids := slices.Sorted(maps.Keys(asks))
	fresh := hoststore.New(scaletest.TableFiles(), nil, scaletest.Fill()...)
	for range scaleRuns {
		for _, id := range ids {
			store := s
			if id == scaleLoadAsk {
				store = fresh
			}
			times[id] = append(times[id], scaleTime(t, b, store, id, asks[id]))
		}
	}
	load := "unknown"
	if busy, _, err := clock.Busy(); err != nil {
		t.Logf("the load average: %v", err)
	} else {
		load = strconv.FormatFloat(busy, 'f', 1, 64)
	}
	t.Logf("the files loaded in %d ms, once", built.Milliseconds())
	// What Go knows of the machine, so that a red run on another kind of runner
	// is told from slower code.
	t.Logf("%d rules on %s, %d processors, load %s, %s", scaleRules, machine, runtime.NumCPU(), load, clock.Clock{}.Now().Format(time.RFC3339))
	// Every question is timed and said, its row or none, so that a first run
	// shows the figures a floor is written from.
	for _, id := range ids {
		t.Logf("%s: best %d ms, worst %d ms of %v", id, slices.Min(times[id]).Milliseconds(), slices.Max(times[id]).Milliseconds(), times[id])
	}
	for _, f := range floors {
		best := slices.Min(times[f.id])
		if machine != f.machine {
			t.Logf("%s: not judged, its floor is of %s", f.id, f.machine)
		}
		if said := f.over(machine, best, load); said != "" {
			t.Error(said)
		}
	}
}

// scaleTime is how long it takes to open b in s and ask it the question id
// once. The whole book is read from its folder, and no command opens the store
// of the scale book for it: its two questions are timed alone.
func scaleTime(t *testing.T, b scaletest.Book, s port.Store, id string, ask func(context.Context, scaletest.Book, port.Rulebook) (int, error)) time.Duration {
	t.Helper()
	var rb port.Rulebook
	start := clock.Clock{}.Now()
	if id != scaleWholeBookAsk && id != scaleWholeBookFilesAsk {
		var err error
		if rb, err = b.Load(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	found, err := ask(t.Context(), b, rb)
	took := clock.Clock{}.Now().Sub(start)
	if err != nil || found == 0 {
		t.Errorf("%s found %d rows, %v", id, found, err)
	}
	if rb != nil {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	}
	return took
}
